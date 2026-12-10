package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

type sessionEventScriptProvider struct {
	scripts [][]qgruntime.StreamEvent
	calls   int
}

func (provider *sessionEventScriptProvider) StreamCompletion(_ context.Context, _ qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	index := provider.calls
	provider.calls++
	if len(provider.scripts) == 0 {
		ch := make(chan qgruntime.StreamEvent)
		close(ch)
		return ch, nil
	}
	if index >= len(provider.scripts) {
		index = len(provider.scripts) - 1
	}
	ch := make(chan qgruntime.StreamEvent, len(provider.scripts[index]))
	for _, event := range provider.scripts[index] {
		ch <- event
	}
	close(ch)
	return ch, nil
}

func toolCallStream(id, name, arguments string) []qgruntime.StreamEvent {
	return []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventToolCallStart, ToolCallID: id, ToolName: name},
		{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: id, ArgumentsFragment: arguments},
		{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: id},
		{Type: qgruntime.StreamEventDone},
	}
}

func assertSessionEventPayload(t *testing.T, event sessions.Event, want string) {
	t.Helper()
	var gotValue any
	if err := json.Unmarshal(event.Payload, &gotValue); err != nil {
		t.Fatalf("decode %s payload: %v\n%s", event.Type, err, event.Payload)
	}
	var wantValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("decode want payload: %v", err)
	}
	got := canonicalWireJSON(t, gotValue)
	canonicalWant := canonicalWireJSON(t, wantValue)
	if got != canonicalWant {
		t.Fatalf("%s payload:\n got %s\nwant %s", event.Type, got, canonicalWant)
	}
}

func assertSessionEventTypes(t *testing.T, events []sessions.Event, want []sessions.EventType) {
	t.Helper()
	if len(events) != len(want) {
		t.Fatalf("event count = %d, want %d: %#v", len(events), len(want), events)
	}
	for index := range want {
		if events[index].Type != want[index] {
			t.Fatalf("event %d type = %s, want %s; all events %#v", index, events[index].Type, want[index], events)
		}
	}
}

func TestExecSessionEventPayloadCharacterization(t *testing.T) {
	isolateCLIUserState(t)
	workspace := t.TempDir()
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	provider := &sessionEventScriptProvider{scripts: [][]qgruntime.StreamEvent{
		toolCallStream("call_write", "write_file", `{"path":"notes.txt","content":"hello"}`),
		toolCallStream("call_glob", "glob", `{"pattern":"*.txt"}`),
		{
			{Type: qgruntime.StreamEventUsage, Usage: qgruntime.Usage{InputTokens: 11, OutputTokens: 5, CachedInputTokens: 3, CacheWriteTokens: 2, ReasoningTokens: 1}},
			{Type: qgruntime.StreamEventText, Content: "exec done"},
			{Type: qgruntime.StreamEventDone},
		},
	}}
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec",
		"--cwd", workspace,
		"--output-format", "stream-json",
		"--init-session-id", "exec_event_characterization",
		"write then glob",
	}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return workspace, nil },
		resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
			resolved := execResolvedConfig()
			resolved.MaxTurns = 5
			return resolved, nil
		},
		resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return provider, nil
		},
		newSessionStore: func() *sessions.Store { return store },
		newSandboxStore: func() (*sandbox.GrantStore, error) {
			return sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "grants.json")})
		},
		selectSandboxBackend: availableSandboxBackendStub,
	})
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
	}

	events, err := store.ReadEvents("exec_event_characterization")
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	assertSessionEventTypes(t, events, []sessions.EventType{
		sessions.EventMessage,
		sessions.EventToolCall,
		sessions.EventSessionCheckpoint,
		sessions.EventPermissionDecision,
		sessions.EventToolResult,
		sessions.EventToolCall,
		sessions.EventToolResult,
		sessions.EventUsage,
		sessions.EventMessage,
	})
	assertSessionEventPayload(t, events[1], `{"id":"call_write","name":"write_file","arguments":"{\"path\":\"notes.txt\",\"content\":\"hello\"}"}`)
	assertSessionEventPayload(t, events[3], `{"toolCallId":"call_write","name":"write_file","action":"allow","permission":"prompt","permissionMode":"auto","autonomy":"low","sideEffect":"write","reason":"workspace write is allowed","scope":"notes.txt","risk":{"level":"medium","categories":["write"],"reason":"medium risk: write"}}`)
	assertSessionEventPayload(t, events[4], `{"toolCallId":"call_write","name":"write_file","status":"ok","output":"Created notes.txt (1 lines).","changedFiles":["notes.txt"],"meta":{"emitted_bytes":"28","estimated_tokens":"7","output_budget_category":"default","output_budget_estimated_original_tokens":"7","output_budget_estimated_retained_tokens":"7","output_budget_original_bytes":"28","output_budget_retained_bytes":"28","output_budget_spill_created":"false"}}`)
	assertSessionEventPayload(t, events[5], `{"id":"call_glob","name":"glob","arguments":"{\"pattern\":\"*.txt\"}"}`)
	assertSessionEventPayload(t, events[6], `{"toolCallId":"call_glob","name":"glob","status":"ok","output":"notes.txt","meta":{"emitted_bytes":"9","estimated_tokens":"3","output_budget_category":"search","output_budget_estimated_original_tokens":"3","output_budget_estimated_retained_tokens":"3","output_budget_original_bytes":"9","output_budget_retained_bytes":"9","output_budget_spill_created":"false","pattern":"*.txt"}}`)
	assertSessionEventPayload(t, events[7], `{"promptTokens":11,"completionTokens":5,"totalTokens":16,"cachedInputTokens":3,"cacheWriteTokens":2,"reasoningTokens":1}`)
}

func TestExecSpecSessionEventPayloadCharacterization(t *testing.T) {
	isolateCLIUserState(t)
	workspace := t.TempDir()
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLISpecTime})
	provider := &submitSpecExecProvider{}
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec",
		"--cwd", workspace,
		"--use-spec",
		"--spec-model", "draft-model",
		"-o", "json",
		"plan the review flow",
	}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return workspace, nil },
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			model := "default-model"
			if overrides.Provider.Model != "" {
				model = overrides.Provider.Model
			}
			return config.ResolvedConfig{
				ActiveProvider: "test",
				Provider: config.ProviderProfile{
					Name:         "test",
					ProviderKind: config.ProviderKindOpenAICompatible,
					BaseURL:      "http://127.0.0.1/v1",
					Model:        model,
				},
				MaxTurns: 3,
			}, nil
		},
		resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return provider, nil
		},
		newSessionStore: func() *sessions.Store { return store },
		newSandboxStore: func() (*sandbox.GrantStore, error) {
			return sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "grants.json")})
		},
		now: fixedCLISpecTime,
	})
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
	}
	items, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("session count = %d, want 1", len(items))
	}
	events, err := store.ReadEvents(items[0].SessionID)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	assertSessionEventTypes(t, events, []sessions.EventType{
		sessions.EventMessage,
		sessions.EventToolCall,
		sessions.EventToolResult,
		sessions.EventSpecDraft,
	})
	assertSessionEventPayload(t, events[1], `{"id":"call-1","name":"submit_spec","arguments":"{\"plan\":\"# Goal\\n\\nAdd the review flow.\",\"title\":\"Review Flow\"}"}`)
	var resultPayload map[string]any
	if err := json.Unmarshal(events[2].Payload, &resultPayload); err != nil {
		t.Fatalf("decode spec tool result: %v", err)
	}
	relativePath := ".qg/specs/2026-06-08-review-flow.md"
	specPath := filepath.Join(workspace, filepath.FromSlash(relativePath))
	wantResult := map[string]any{
		"toolCallId":   "call-1",
		"name":         "submit_spec",
		"status":       "ok",
		"output":       "Spec saved for review: " + relativePath,
		"changedFiles": []any{relativePath},
		"meta": map[string]any{
			"control":                "spec_review_required",
			"emitted_bytes":          "58",
			"estimated_tokens":       "14",
			"output_budget_category": "default",
			"output_budget_estimated_original_tokens": "14",
			"output_budget_estimated_retained_tokens": "14",
			"output_budget_original_bytes":            "58",
			"output_budget_retained_bytes":            "58",
			"output_budget_spill_created":             "false",
			"relativePath":                            relativePath,
			"specFilePath":                            specPath,
			"specId":                                  "2026-06-08-review-flow",
			"specTitle":                               "Review Flow",
		},
	}
	if got, want := canonicalWireJSON(t, resultPayload), canonicalWireJSON(t, wantResult); got != want {
		t.Fatalf("spec tool result payload:\n got %s\nwant %s", got, want)
	}
}
