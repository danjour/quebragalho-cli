package sessions

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizePayloadTextRendersFieldsInKeyOrder(t *testing.T) {
	payload := map[string]any{
		"id":        "c1",
		"name":      "read_file",
		"arguments": `{"path":"deploy/prod.env"}`,
		"status":    "ok",
	}

	const want = `{"path":"deploy/prod.env"} c1 read_file ok`
	for attempt := range 50 {
		if got := normalizePayloadText(payload); got != want {
			t.Fatalf("attempt %d rendered %q, want %q", attempt, got, want)
		}
	}
}

func TestNormalizePayloadTextRendersRawJSONInKeyOrder(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"zulu":  "last",
		"alpha": "first",
		"mike":  "middle",
	})
	if err != nil {
		t.Fatal(err)
	}

	const want = "first middle last"
	for attempt := range 50 {
		if got := normalizePayloadText(json.RawMessage(raw)); got != want {
			t.Fatalf("attempt %d rendered %q, want %q", attempt, got, want)
		}
	}
}

func TestNormalizePayloadTextStillPrefersASummary(t *testing.T) {
	payload := map[string]any{
		"alpha":   "not this",
		"summary": "this one",
		"zulu":    "nor this",
	}
	if got := normalizePayloadText(payload); got != "this one" {
		t.Fatalf("rendered %q, want the summary alone", got)
	}
}

func TestNormalizePayloadTextKeepsListOrder(t *testing.T) {
	payload := map[string]any{"items": []any{"third", "first", "second"}}
	if got := normalizePayloadText(payload); got != "third first second" {
		t.Fatalf("rendered %q, want the list in its written order", got)
	}
}

func TestResumeContextBlockIsIdenticalAcrossRenders(t *testing.T) {
	events := []Event{
		{Sequence: 1, Type: EventMessage, Payload: mustOrderPayload(t, map[string]any{"role": "user", "content": "rotate the deploy key"})},
		{Sequence: 2, Type: EventMessage, Payload: mustOrderPayload(t, map[string]any{"role": "assistant", "content": "reading the env file"})},
		{Sequence: 3, Type: EventMessage, Payload: mustOrderPayload(t, map[string]any{"role": "user", "content": "and the hooks"})},
	}

	want := strings.Join([]string{
		"Continuing QG session order.",
		"Previous session context:",
		"- #1 user: rotate the deploy key",
		"- #2 assistant: reading the env file",
		"- #3 user: and the hooks",
		"",
		"Current user request:",
		"continue",
	}, "\n")

	for attempt := range 50 {
		got := FormatExecPrompt("continue", PreparedExec{
			Mode:          ModeResume,
			Session:       Metadata{SessionID: "order"},
			ContextEvents: events,
		})
		if got != want {
			t.Fatalf("attempt %d rendered:\n%s\nwant:\n%s", attempt, got, want)
		}
	}
}

func mustOrderPayload(t *testing.T, payload map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
