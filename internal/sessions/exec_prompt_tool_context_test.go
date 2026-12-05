package sessions

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func toolContextPayload(t *testing.T, value map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return json.RawMessage(raw)
}

func interruptedTurnEvents(t *testing.T) []Event {
	t.Helper()
	return []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "add retries to the http client"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "read_file", "arguments": `{"path":"internal/http/client.go"}`})},
		{Sequence: 3, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "content": "package http"})},
		{Sequence: 4, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c2", "name": "read_file", "arguments": `{"path":"internal/http/retry.go"}`})},
		{Sequence: 5, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "content": "var defaultBackoff = 250ms"})},
		{Sequence: 6, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error: upstream timeout"})},
	}
}

func resumePrompt(t *testing.T, events []Event) string {
	t.Helper()
	return FormatExecPrompt("continue", PreparedExec{
		Mode:          ModeResume,
		Session:       Metadata{SessionID: "s1"},
		ContextEvents: events,
	})
}

// Regression test for #913: an interrupted turn must say what it did.
func TestResumePromptCarriesInterruptedToolWork(t *testing.T) {
	out := resumePrompt(t, interruptedTurnEvents(t))

	for _, want := range []string{"internal/http/client.go", "internal/http/retry.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("the resume prompt does not name %s, so the next turn cannot know it was already read:\n%s", want, out)
		}
	}
	for _, want := range []string{"add retries to the http client", "upstream timeout"} {
		if !strings.Contains(out, want) {
			t.Errorf("the resume prompt lost conversation context %q:\n%s", want, out)
		}
	}
}

func TestResumePromptKeepsEventsInSequenceOrder(t *testing.T) {
	out := resumePrompt(t, interruptedTurnEvents(t))

	last := -1
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "- #") {
			continue
		}
		var seq int
		if _, err := fmt.Sscanf(line, "- #%d", &seq); err != nil {
			t.Fatalf("unparsable context line %q", line)
		}
		if seq <= last {
			t.Fatalf("context is out of order at %q (previous #%d):\n%s", line, last, out)
		}
		last = seq
	}
	if last < 0 {
		t.Fatal("SETUP INVALID: the prompt rendered no context lines")
	}
}

// Regression test for #460: tool events must not evict conversation.
func TestToolEventsNeverEvictConversation(t *testing.T) {
	var events []Event
	seq := 0
	next := func() int { seq++; return seq }
	events = append(events, Event{Sequence: next(), Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "EARLIEST-REQUEST-MARKER"})})
	for i := 0; i < 500; i++ {
		arguments := fmt.Sprintf(`{"path":"noise/%03d.go"}`, i)
		events = append(events, Event{Sequence: next(), Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "arguments": arguments})})
		events = append(events, Event{Sequence: next(), Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "content": "noise"})})
	}
	events = append(events, Event{Sequence: next(), Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "LATEST-REQUEST-MARKER"})})

	out := resumePrompt(t, events)
	for _, want := range []string{"EARLIEST-REQUEST-MARKER", "LATEST-REQUEST-MARKER"} {
		if !strings.Contains(out, want) {
			t.Errorf("a tool-heavy turn evicted conversation event %q, which is the regression the filter exists to prevent", want)
		}
	}

	selected := promptContextEvents(events)
	tools := 0
	for _, event := range selected {
		if event.Type == EventToolCall || event.Type == EventToolResult {
			tools++
		}
	}
	if tools == 0 {
		t.Error("no tool work survived at all, so an interrupted tool-heavy turn still says nothing about what it did")
	}
	if len(selected) > 80 {
		t.Errorf("selected %d events, over the 80 the prompt budget allows", len(selected))
	}
}

func TestResumePromptUnchangedWithoutToolEvents(t *testing.T) {
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "hello"})},
		{Sequence: 2, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "assistant", "content": "hi"})},
	}
	out := resumePrompt(t, events)
	if strings.Count(out, "- #") != 2 {
		t.Fatalf("a tool-free session rendered %d context lines, want 2:\n%s", strings.Count(out, "- #"), out)
	}
}

func TestResumePromptCarriesToolOutcomeWithoutOutput(t *testing.T) {
	secret := "AKIAIOSFODNN7EXAMPLE-and-more-file-contents"
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: toolContextPayload(t, map[string]any{"role": "user", "content": "look at the config"})},
		{Sequence: 2, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c1", "name": "read_file", "arguments": `{"path":"deploy/prod.env"}`})},
		{Sequence: 3, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "status": "ok", "output": secret})},
		{Sequence: 4, Type: EventToolCall, Payload: toolContextPayload(t, map[string]any{"id": "c2", "name": "read_file", "arguments": `{"path":"deploy/missing.env"}`})},
		{Sequence: 5, Type: EventToolResult, Payload: toolContextPayload(t, map[string]any{"name": "read_file", "status": "error", "output": "no such file"})},
		{Sequence: 6, Type: EventError, Payload: toolContextPayload(t, map[string]any{"message": "provider error: upstream timeout"})},
	}
	out := resumePrompt(t, events)

	want := []struct {
		sequence int
		kind     string
		fields   []string
	}{
		{2, "tool_call", []string{"c1", "read_file", `{"path":"deploy/prod.env"}`}},
		{3, "tool_result", []string{"read_file", "ok"}},
		{4, "tool_call", []string{"c2", "read_file", `{"path":"deploy/missing.env"}`}},
		{5, "tool_result", []string{"read_file", "error"}},
	}
	var toolLines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "- #") && (strings.Contains(line, "tool_call:") || strings.Contains(line, "tool_result:")) {
			toolLines = append(toolLines, line)
		}
	}
	if len(toolLines) != len(want) {
		t.Fatalf("the resume prompt carries %d tool lines, want %d:\n%s", len(toolLines), len(want), out)
	}
	for index, line := range toolLines {
		var sequence int
		var kind string
		rest, found := strings.CutPrefix(line, "- #")
		if !found {
			t.Fatalf("unparsable context line %q", line)
		}
		if _, err := fmt.Sscanf(rest, "%d %s", &sequence, &kind); err != nil {
			t.Fatalf("unparsable context line %q: %v", line, err)
		}
		kind = strings.TrimSuffix(kind, ":")
		_, payload, _ := strings.Cut(rest, ": ")
		fields := strings.Fields(payload)
		slices.Sort(fields)
		expected := slices.Clone(want[index].fields)
		slices.Sort(expected)
		if sequence != want[index].sequence || kind != want[index].kind || !slices.Equal(fields, expected) {
			t.Errorf("tool line %d is not what the trim promises.\ngot:  #%d %s %v\nwant: #%d %s %v\nfull prompt:\n%s",
				index, sequence, kind, fields, want[index].sequence, want[index].kind, expected, out)
		}
	}
	if strings.Contains(out, secret[:16]) {
		t.Errorf("tool output reached the resume prompt:\n%s", out)
	}
}
