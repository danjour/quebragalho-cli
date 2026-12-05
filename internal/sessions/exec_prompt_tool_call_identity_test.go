package sessions

import (
	"fmt"
	"strings"
	"testing"
)

func TestResumePromptCarriesToolCallIdentityWithoutPayload(t *testing.T) {
	const secret = "AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG"
	const token = "Bearer sk-live-4eC39HqLyjWDarjtT1zdp7dc"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "rotate the deploy key"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "write_file", "arguments": `{"path":"deploy/prod.env","content":"` + secret + `"}`})},
		{Sequence: 3, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "write_file", "status": "ok", "output": "written"})},
		{Sequence: 4, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c2", "name": "edit_file", "arguments": `{"path":"deploy/prod.env","old_string":"` + secret + `","new_string":"rotated"}`})},
		{Sequence: 5, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "edit_file", "status": "ok"})},
		{Sequence: 6, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c3", "name": "exec_command", "arguments": `{"cmd":"curl -H '` + token + `' https://api.example/rotate","workdir":"deploy"}`})},
		{Sequence: 7, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "exec_command", "status": "ok"})},
		{Sequence: 8, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c4", "name": "apply_patch", "arguments": `{"patch":"*** Begin Patch\n*** Update File: deploy/prod.env\n-` + secret + `\n+rotated\n*** End Patch"}`})},
		{Sequence: 9, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "apply_patch", "status": "ok"})},
		{Sequence: 10, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c5", "name": "read_file", "arguments": `{"path":"deploy/prod.env","offset":1,"limit":40}`})},
		{Sequence: 11, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "status": "ok", "output": secret})},
		{Sequence: 12, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error: upstream timeout"})},
	}
	out := resumePrompt(t, events)

	for _, leaked := range []string{secret, secret[:16], token, token[:14], "rotated", "Begin Patch", "curl -H"} {
		if strings.Contains(out, leaked) {
			t.Errorf("tool call payload %q reached the resume prompt:\n%s", leaked, out)
		}
	}

	want := map[int]struct {
		kind   string
		fields []string
	}{
		2:  {"tool_call", []string{"c1", "write_file", `{"path":"deploy/prod.env"}`}},
		4:  {"tool_call", []string{"c2", "edit_file", `{"path":"deploy/prod.env"}`}},
		6:  {"tool_call", []string{"c3", "exec_command", `{"workdir":"deploy"}`}},
		8:  {"tool_call", []string{"c4", "apply_patch"}},
		10: {"tool_call", []string{"c5", "read_file"}},
	}
	seen := map[int]bool{}
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "- #") || !strings.Contains(line, "tool_call:") {
			continue
		}
		var sequence int
		var kind string
		rest, _ := strings.CutPrefix(line, "- #")
		if _, err := fmt.Sscanf(rest, "%d %s", &sequence, &kind); err != nil {
			t.Fatalf("unparsable context line %q: %v", line, err)
		}
		expected, wanted := want[sequence]
		if !wanted {
			t.Errorf("unexpected tool_call line %q", line)
			continue
		}
		seen[sequence] = true
		_, payload, _ := strings.Cut(rest, ": ")
		fields := strings.Fields(payload)
		for _, field := range expected.fields {
			if !containsField(fields, field) {
				t.Errorf("line #%d lost identity field %q: %q", sequence, field, line)
			}
		}
	}
	for sequence := range want {
		if !seen[sequence] {
			t.Errorf("tool_call #%d did not reach the resume prompt at all, so the interrupted work is invisible again", sequence)
		}
	}
	if !strings.Contains(out, `"offset":1`) || !strings.Contains(out, `"limit":40`) {
		t.Errorf("read_file lost its offset/limit window:\n%s", out)
	}
}

func containsField(fields []string, want string) bool {
	for _, field := range fields {
		if field == want {
			return true
		}
	}
	if strings.HasPrefix(want, "{") {
		key := strings.TrimSuffix(strings.TrimPrefix(want, "{"), "}")
		for _, field := range fields {
			if strings.HasPrefix(field, "{") && strings.Contains(field, key) {
				return true
			}
		}
	}
	return false
}

func TestResumePromptDropsUnreadableToolCallArguments(t *testing.T) {
	const secret = "sk-live-unparseable-9f8e7d6c"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "bash", "arguments": `not json at all ` + secret})},
		{Sequence: 3, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)
	if strings.Contains(out, secret) {
		t.Errorf("unparseable arguments were rendered as text:\n%s", out)
	}
	if !strings.Contains(out, "bash") {
		t.Errorf("the call's identity was lost along with its unreadable arguments:\n%s", out)
	}
}

func TestResumePromptKeepsIdentityForUnknownTools(t *testing.T) {
	const body = "large opaque payload that must not be replayed"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "mcp_uploader", "arguments": `{"url":"https://files.example/x","blob":"` + body + `"}`})},
		{Sequence: 3, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)
	if strings.Contains(out, body) {
		t.Errorf("an unlisted body field was replayed:\n%s", out)
	}
	if !strings.Contains(out, "https://files.example/x") {
		t.Errorf("an unlisted tool lost its url identity:\n%s", out)
	}
}

func TestResumePromptRedactsCredentialsInsideRetainedValues(t *testing.T) {
	const token = "secret-value-9f8e7d6c5b4a"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "check the feed"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "web_fetch", "arguments": `{"url":"https://api.example/data?access_token=` + token + `&page=2"}`})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c2", "name": "web_fetch", "arguments": `{"url":"https://reader:hunter2@api.example/feed"}`})},
		{Sequence: 4, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error: upstream timeout"})},
	}
	out := resumePrompt(t, events)

	for _, leaked := range []string{token, token[:12], "hunter2"} {
		if strings.Contains(out, leaked) {
			t.Errorf("credential %q reached the resume prompt:\n%s", leaked, out)
		}
	}
	for _, kept := range []string{"api.example", "/data", "page=2", "/feed"} {
		if !strings.Contains(out, kept) {
			t.Errorf("URL identity %q was lost to the scrub:\n%s", kept, out)
		}
	}
}

func TestResumePromptKeepsOrdinaryIdentitiesThroughTheScrub(t *testing.T) {
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "read_file", "arguments": `{"path":"internal/sessions/exec_session.go","offset":1,"limit":40}`})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c2", "name": "grep", "arguments": `{"pattern":"func toolCallIdentity","glob":"src/**/*.tsx"}`})},
		{Sequence: 4, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)
	for _, kept := range []string{"internal/sessions/exec_session.go", "func toolCallIdentity", "src/**/*.tsx"} {
		if !strings.Contains(out, kept) {
			t.Errorf("identity %q was lost to the scrub:\n%s", kept, out)
		}
	}
	if !strings.Contains(out, "40") {
		t.Errorf("a numeric read window did not survive the scrub:\n%s", out)
	}
}

func TestResumePromptProjectsTopLevelToolCallFields(t *testing.T) {
	const body = "opaque top-level payload that must not be replayed"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c1", "name": "write_file", "arguments": `{"path":"deploy/prod.env"}`, "rawInput": body,
		})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c2", "name": "read_file", "stashedContent": body,
		})},
		{Sequence: 4, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)

	for _, leaked := range []string{body, "rawInput", "stashedContent"} {
		if strings.Contains(out, leaked) {
			t.Errorf("an unnamed top-level field %q reached the resume prompt:\n%s", leaked, out)
		}
	}
	for _, kept := range []string{"c1", "write_file", "deploy/prod.env", "c2", "read_file"} {
		if !strings.Contains(out, kept) {
			t.Errorf("call identity %q was lost to the projection:\n%s", kept, out)
		}
	}
}

func TestResumePromptDropsNestedArgumentContainers(t *testing.T) {
	const body = "private body text with no credential shape at all"
	const token = "secret-value-9f8e7d6c5b4a"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c1", "name": "mcp_search",
			"arguments": `{"query":{"api_key":"` + token + `","content":"` + body + `"}}`,
		})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c2", "name": "web_fetch",
			"arguments": `{"url":["https://api.example/data?access_token=` + token + `"]}`,
		})},
		{Sequence: 4, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)

	for _, leaked := range []string{body, body[:20], token, token[:12], "api_key"} {
		if strings.Contains(out, leaked) {
			t.Errorf("nested argument content %q reached the resume prompt:\n%s", leaked, out)
		}
	}
	for _, kept := range []string{"c1", "mcp_search", "c2", "web_fetch"} {
		if !strings.Contains(out, kept) {
			t.Errorf("call identity %q was lost along with the container:\n%s", kept, out)
		}
	}
}

func TestResumePromptKeepsGrepSearchAndDropsEditSearch(t *testing.T) {
	const oldText = "OLD FILE CONTENTS THAT MUST NOT BE REPLAYED"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c1", "name": "grep", "arguments": `{"search":"func toolCallIdentity","path":"internal/sessions"}`,
		})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c2", "name": "edit_file", "arguments": `{"path":"a.go","search":"` + oldText + `","replace":"new"}`,
		})},
		{Sequence: 4, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)

	if !strings.Contains(out, "func toolCallIdentity") {
		t.Errorf("grep lost the pattern it was searching for:\n%s", out)
	}
	if strings.Contains(out, oldText) || strings.Contains(out, oldText[:20]) {
		t.Errorf("edit_file replayed the text it was replacing:\n%s", out)
	}
	for _, kept := range []string{"internal/sessions", "a.go"} {
		if !strings.Contains(out, kept) {
			t.Errorf("path identity %q was lost:\n%s", kept, out)
		}
	}
}

func TestResumePromptKeepsSupportedAliasesAndWindows(t *testing.T) {
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "go"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c1", "name": "glob", "arguments": `{"match":"src/**/*.go"}`,
		})},
		{Sequence: 3, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c2", "name": "read_file", "arguments": `{"path":"large.go","byte_offset":4096,"byte_limit":512}`,
		})},
		{Sequence: 4, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{
			"id": "c3", "name": "read_file", "arguments": `{"path":"big.go","start_line":40,"end_line":80,"max_lines":41}`,
		})},
		{Sequence: 5, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error"})},
	}
	out := resumePrompt(t, events)

	for _, kept := range []string{
		"src/**/*.go",
		`"byte_offset":4096`, `"byte_limit":512`,
		`"start_line":40`, `"end_line":80`, `"max_lines":41`,
	} {
		if !strings.Contains(out, kept) {
			t.Errorf("supported identity or window %s was lost:\n%s", kept, out)
		}
	}
}

func TestIdentityKeysNeverNameAMutatingToolBodyArgument(t *testing.T) {
	bodyAliases := map[string][]string{
		"edit_file":   {"old_string", "old", "search", "find", "old_str", "new_string", "new", "replace", "replacement", "new_str"},
		"write_file":  {"content", "contents", "text", "body", "data", "file_content"},
		"apply_patch": {"patch"},
	}
	for tool, aliases := range bodyAliases {
		for _, alias := range aliases {
			if toolCallIdentityKeys[alias] {
				t.Errorf("%s accepts %q for content it writes, and the shared identity table admits it: a resumed prompt would replay the body", tool, alias)
			}
		}
	}
	if !toolCallIdentityKeysByTool["grep"]["search"] {
		t.Error("grep lost its search alias, so an interrupted grep resumes without the pattern")
	}
}

func TestPersistedToolCallsAreProjectedOnResumeAndFork(t *testing.T) {
	const body = "private body text with no credential shape at all"
	const token = "secret-value-9f8e7d6c5b4a"
	const oldText = "OLD FILE CONTENTS THAT MUST NOT BE REPLAYED"

	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "projection_persisted"})
	if err != nil {
		t.Fatal(err)
	}
	appends := []AppendEventInput{
		{Type: EventMessage, Payload: map[string]any{"role": "user", "content": "go"}},
		{Type: EventToolCall, Payload: map[string]any{
			"id": "c1", "name": "mcp_search",
			"arguments": `{"query":{"api_key":"` + token + `","content":"` + body + `"}}`,
		}},
		{Type: EventToolCall, Payload: map[string]any{
			"id": "c2", "name": "edit_file",
			"arguments": `{"path":"a.go","search":"` + oldText + `","replace":"new"}`,
		}},
		{Type: EventToolCall, Payload: map[string]any{
			"id": "c3", "name": "read_file",
			"arguments": `{"path":{"nested":"` + body + `"},"start_line":40}`,
		}},
		{Type: EventToolCall, Payload: map[string]any{
			"id": "c4", "name": "grep",
			"arguments": `{"search":"func toolCallIdentity","path":"internal/sessions"}`,
		}},
		{Type: EventError, Payload: map[string]any{"message": "provider error: upstream timeout"}},
	}
	if _, err := store.AppendEvents(session.SessionID, appends); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []struct {
		name    string
		options PrepareExecOptions
	}{
		{"resume", PrepareExecOptions{Store: store, Resume: session.SessionID}},
		{"fork", PrepareExecOptions{Store: store, Fork: session.SessionID, SessionID: "projection_persisted_fork"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			prepared, err := PrepareExec(mode.options)
			if err != nil {
				t.Fatalf("PrepareExec: %v", err)
			}
			prompt := FormatExecPrompt("continue", prepared)

			for _, leaked := range []string{body, body[:20], token, token[:12], oldText, oldText[:20], "api_key"} {
				if strings.Contains(prompt, leaked) {
					t.Errorf("%q survived persistence into the %s prompt:\n%s", leaked, mode.name, prompt)
				}
			}
			for _, kept := range []string{"mcp_search", "edit_file", "read_file", "grep", "func toolCallIdentity", "internal/sessions", "a.go"} {
				if !strings.Contains(prompt, kept) {
					t.Errorf("identity %q was lost from the %s prompt:\n%s", kept, mode.name, prompt)
				}
			}
		})
	}

	events, err := store.ReadEvents(session.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	stored := ""
	for _, event := range events {
		stored += string(event.Payload)
	}
	for _, want := range []string{body, token, oldText} {
		if !strings.Contains(stored, want) {
			t.Errorf("the projection modified the persisted events: %q is no longer in the store", want)
		}
	}
}
