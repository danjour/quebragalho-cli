package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
)

func TestOutputSchemaValidJSONPassesFirstTurn(t *testing.T) {
	schema := `{"type":"object","properties":{"answer":{"type":"integer"}},"required":["answer"],"additionalProperties":false}`
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		textTurn(`{"answer": 42}`),
	}}

	result, err := Run(context.Background(), "compute answer", provider, Options{
		Registry:     tools.NewRegistry(),
		MaxTurns:     5,
		OutputSchema: schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Incomplete {
		t.Fatalf("expected complete result, got IncompleteReason=%q", result.IncompleteReason)
	}
	if result.FinalAnswer != `{"answer": 42}` {
		t.Fatalf("got FinalAnswer=%q, want %q", result.FinalAnswer, `{"answer": 42}`)
	}
	if len(provider.requests) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(provider.requests))
	}
	if !strings.Contains(provider.requests[0].Messages[0].Content, schema) {
		t.Fatalf("expected system prompt to include output schema")
	}
}

func TestOutputSchemaExtractsFencedJSON(t *testing.T) {
	schema := `{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		textTurn("Sure, here is the JSON:\n```json\n{\"ok\": true}\n```"),
	}}

	result, err := Run(context.Background(), "return ok", provider, Options{
		Registry:     tools.NewRegistry(),
		MaxTurns:     5,
		OutputSchema: schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Incomplete {
		t.Fatalf("expected complete result, got IncompleteReason=%q", result.IncompleteReason)
	}
	if result.FinalAnswer != `{"ok": true}` {
		t.Fatalf("got FinalAnswer=%q, want %q", result.FinalAnswer, `{"ok": true}`)
	}
	if len(provider.requests) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(provider.requests))
	}
}

func TestOutputSchemaRetriesOnInvalidOutputAndSucceeds(t *testing.T) {
	schema := `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		textTurn(`{"name": 123}`),
		textTurn(`{"name": "alice"}`),
	}}

	result, err := Run(context.Background(), "get name", provider, Options{
		Registry:     tools.NewRegistry(),
		MaxTurns:     5,
		OutputSchema: schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Incomplete {
		t.Fatalf("expected complete result after retry, got IncompleteReason=%q", result.IncompleteReason)
	}
	if result.FinalAnswer != `{"name": "alice"}` {
		t.Fatalf("got FinalAnswer=%q, want %q", result.FinalAnswer, `{"name": "alice"}`)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("expected 2 turns, got %d", len(provider.requests))
	}
	if !someRequestContains(provider.requests[1:], "$.name: expected string, got number") {
		t.Fatalf("expected validation error feedback in retry request")
	}
}

func TestOutputSchemaExhaustedRetriesMarksIncomplete(t *testing.T) {
	schema := `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		textTurn(`not json`),
		textTurn(`{"name": 1}`),
		textTurn(`{"name": 2}`),
	}}

	result, err := Run(context.Background(), "get name", provider, Options{
		Registry:     tools.NewRegistry(),
		MaxTurns:     6,
		OutputSchema: schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Incomplete {
		t.Fatalf("expected Incomplete=true when retries exhausted")
	}
	if !strings.HasPrefix(result.IncompleteReason, "output did not match json schema: ") {
		t.Fatalf("unexpected IncompleteReason=%q", result.IncompleteReason)
	}
	if !strings.Contains(result.IncompleteReason, "$.name: expected string, got number") {
		t.Fatalf("expected path-scoped error in IncompleteReason, got %q", result.IncompleteReason)
	}
	if result.FinalAnswer != `{"name": 2}` {
		t.Fatalf("expected last raw output as FinalAnswer, got %q", result.FinalAnswer)
	}
	if len(provider.requests) != 3 {
		t.Fatalf("expected 3 turns (1 initial + 2 default retries), got %d", len(provider.requests))
	}
}

func TestOutputSchemaInvalidSchemaFailsImmediately(t *testing.T) {
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		textTurn(`{}`),
	}}
	_, err := Run(context.Background(), "hi", provider, Options{
		Registry:     tools.NewRegistry(),
		OutputSchema: `{"type":"bogus"}`,
	})
	if err == nil {
		t.Fatal("expected error for invalid output schema")
	}
	if len(provider.requests) != 0 {
		t.Fatalf("expected provider not to be called, got %d requests", len(provider.requests))
	}
}

func TestOutputSchemaEmptyDoesNotAlterSystemPrompt(t *testing.T) {
	dir := t.TempDir()
	base := buildSystemPromptParts(Options{Cwd: dir})
	empty := buildSystemPromptParts(Options{Cwd: dir, OutputSchema: ""})
	whitespace := buildSystemPromptParts(Options{Cwd: dir, OutputSchema: "   \n\t  "})
	if base.prompt != empty.prompt || base.prompt != whitespace.prompt {
		t.Fatalf("empty OutputSchema altered system prompt")
	}
	withSchema := buildSystemPromptParts(Options{Cwd: dir, OutputSchema: `{"type":"object"}`})
	if !strings.Contains(withSchema.prompt, "<output_schema>") || !strings.Contains(withSchema.prompt, `{"type":"object"}`) {
		t.Fatalf("expected <output_schema> section when OutputSchema is set")
	}
}

func TestOutputSchemaGuardStopsAreIncomplete(t *testing.T) {
	schema := `{"type":"object"}`
	registry := tools.NewRegistry()
	failing := func(id string) []qgruntime.StreamEvent {
		return toolTurn(id, "missing_tool", `{}`)
	}
	cases := map[string][][]qgruntime.StreamEvent{
		"no output":    {textTurn(""), textTurn(""), textTurn(""), textTurn(""), textTurn("")},
		"tool failure": {failing("1"), failing("2"), failing("3"), failing("4"), failing("5"), failing("6"), failing("7"), failing("8")},
	}
	for name, turns := range cases {
		t.Run(name, func(t *testing.T) {
			recorder := trace.NewRecorder("s", "r", "")
			result, err := Run(context.Background(), "go", &mockProvider{turns: turns}, Options{
				Registry: registry, MaxTurns: 20, OutputSchema: schema, Trace: recorder,
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Turns >= len(turns) {
				t.Fatalf("guard did not stop the run: %d turns", result.Turns)
			}
			if !result.Incomplete || !strings.Contains(result.IncompleteReason, "json schema") {
				t.Fatalf("prose stop reported as complete: incomplete=%v reason=%q answer=%q", result.Incomplete, result.IncompleteReason, result.FinalAnswer)
			}
		})
	}
}

func TestOutputSchemaDefersTaskCompletionUntilValidated(t *testing.T) {
	schema := `{"type":"object","required":["ok"]}`
	for name, tc := range map[string]struct {
		turns []string
		want  taskStatus
	}{
		"exhausted": {[]string{`{}`, `{}`, `{}`}, taskStatusIncomplete},
		"retried":   {[]string{`{}`, `{"ok":1}`}, taskStatusComplete},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &mockProvider{}
			for _, text := range tc.turns {
				provider.turns = append(provider.turns, textTurn(text))
			}
			recorder := trace.NewRecorder("s", "r", "")
			if _, err := Run(context.Background(), "go", provider, Options{
				Registry: tools.NewRegistry(), MaxTurns: 6, OutputSchema: schema, Trace: recorder,
			}); err != nil {
				t.Fatal(err)
			}
			states := recorder.Finish().TaskStates
			if len(states) == 0 || states[len(states)-1].Status != string(tc.want) {
				t.Fatalf("final task state = %#v, want %s", states, tc.want)
			}
			for _, state := range states[:len(states)-1] {
				if tc.want == taskStatusIncomplete && state.Status == string(taskStatusComplete) {
					t.Fatalf("premature completion event: %#v", states)
				}
			}
		})
	}
}
