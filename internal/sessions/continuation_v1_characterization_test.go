package sessions

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestContinuationV1RoundTripExact(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v1_exact"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]any{"role": "user", "content": "hi"}}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "frozen system"},
		{Role: qgruntime.MessageRoleUser, Content: "look at this", Images: []qgruntime.ImageBlock{{MediaType: "image/png", Data: []byte{0, 1, 2, 3, 250, 251, 252, 253, 254, 255}}}},
		{
			Role:    qgruntime.MessageRoleAssistant,
			Content: "working",
			Reasoning: []qgruntime.ReasoningBlock{{
				Provider:  "anthropic",
				Type:      "thinking",
				Text:      "private reasoning with signed bytes",
				Signature: "reasoning-signature",
				Data:      "opaque-provider-data",
			}},
			ToolCalls: []qgruntime.ToolCall{{
				ID:             "call-internal-1",
				ProviderCallID: "fc-provider-1",
				Name:           "read_file",
				Arguments:      `{"path":"internal/sessions/continuation.go"}`,
				Freeform:       true,
				Signature:      "call-signature",
			}},
			ChangedFiles: []string{"internal/sessions/continuation.go", "internal/tui/session.go"},
		},
		{Role: qgruntime.MessageRoleTool, Content: "tool result", ToolCallID: "call-internal-1", ToolCallProviderID: "fc-provider-1", IsError: true},
		{Role: qgruntime.MessageRoleAssistant, Content: "done"},
	}
	snap := ContinuationSnapshot{
		SessionID:       session.SessionID,
		ModelID:         "model-v1",
		Provider:        "provider-v1",
		ReasoningEffort: "high",
		GoalKey:         "goal-key-1",
		EventSeq:        1,
		RunID:           42,
		Messages:        messages,
		LoadedTools:     []string{"read_file", "write_file", "mcp__srv__tool"},
		SavedAt:         "2026-12-10T12:00:00Z",
	}
	if err := (&continuationV1Backend{store: store}).Write(snap); err != nil {
		t.Fatalf("WriteContinuation v1: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil")
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV1ValidationCharacterization(t *testing.T) {
	valid := ContinuationSnapshot{
		Version:   continuationVersion,
		SessionID: "cont_valid",
		ModelID:   "model",
		EventSeq:  1,
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "system"},
			{Role: qgruntime.MessageRoleUser, Content: "hi"},
			{Role: qgruntime.MessageRoleAssistant, ToolCalls: []qgruntime.ToolCall{{ID: "c1", Name: "read_file", Arguments: "{}"}}},
			{Role: qgruntime.MessageRoleTool, Content: "ok", ToolCallID: "c1"},
		},
	}
	if err := ValidateContinuationSnapshot(valid.SessionID, &valid); err != nil {
		t.Fatalf("valid snapshot rejected: %v", err)
	}
	cases := map[string]func(*ContinuationSnapshot){
		"unsupported version": func(s *ContinuationSnapshot) { s.Version++ },
		"session mismatch":    func(s *ContinuationSnapshot) { s.SessionID = "other" },
		"empty messages":      func(s *ContinuationSnapshot) { s.Messages = nil },
		"bad first role":      func(s *ContinuationSnapshot) { s.Messages[0].Role = qgruntime.MessageRoleAssistant },
		"unknown role":        func(s *ContinuationSnapshot) { s.Messages[1].Role = "wizard" },
		"missing result":      func(s *ContinuationSnapshot) { s.Messages = s.Messages[:3] },
		"result without id":   func(s *ContinuationSnapshot) { s.Messages[3].ToolCallID = "" },
		"nameless call":       func(s *ContinuationSnapshot) { s.Messages[2].ToolCalls[0].ID = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			snap := valid
			snap.Messages = append([]qgruntime.Message(nil), valid.Messages...)
			snap.Messages[2].ToolCalls = append([]qgruntime.ToolCall(nil), valid.Messages[2].ToolCalls...)
			mutate(&snap)
			if err := ValidateContinuationSnapshot(valid.SessionID, &snap); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestContinuationV1FreshnessCharacterization(t *testing.T) {
	payload := func(t *testing.T, value map[string]any) json.RawMessage {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	snap := func(seq int) *ContinuationSnapshot {
		return &ContinuationSnapshot{
			SessionID: "cont_fresh_char",
			EventSeq:  seq,
			Messages: []qgruntime.Message{
				{Role: qgruntime.MessageRoleSystem, Content: "system"},
				{Role: qgruntime.MessageRoleAssistant, ToolCalls: []qgruntime.ToolCall{{ID: "covered", Name: "read_file", Arguments: "{}"}}},
				{Role: qgruntime.MessageRoleTool, Content: "ok", ToolCallID: "covered"},
			},
		}
	}
	cases := []struct {
		name      string
		events    []Event
		seq       int
		wantFresh bool
		wantDelta int
	}{
		{name: "empty log", events: nil, seq: 1, wantFresh: true},
		{name: "exact head", events: []Event{{Sequence: 1, Type: EventMessage}}, seq: 1, wantFresh: true},
		{name: "tolerated tail", events: []Event{{Sequence: 1, Type: EventMessage}, {Sequence: 2, Type: EventUsage}}, seq: 1, wantFresh: true, wantDelta: 1},
		{name: "message tail", events: []Event{{Sequence: 1, Type: EventMessage}, {Sequence: 2, Type: EventMessage}}, seq: 1, wantFresh: false, wantDelta: 1},
		{name: "covered tool call", events: []Event{{Sequence: 1, Type: EventMessage}, {Sequence: 2, Type: EventToolCall, Payload: payload(t, map[string]any{"id": "covered"})}}, seq: 1, wantFresh: true, wantDelta: 1},
		{name: "uncovered tool call", events: []Event{{Sequence: 1, Type: EventMessage}, {Sequence: 2, Type: EventToolCall, Payload: payload(t, map[string]any{"id": "uncovered"})}}, seq: 1, wantFresh: false, wantDelta: 1},
		{name: "rewound log", events: []Event{{Sequence: 1, Type: EventMessage}}, seq: 3, wantFresh: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fresh, delta := CheckContinuationFreshness(testCase.events, snap(testCase.seq))
			if fresh != testCase.wantFresh || len(delta) != testCase.wantDelta {
				t.Fatalf("CheckContinuationFreshness = (%v, %d events), want (%v, %d events)", fresh, len(delta), testCase.wantFresh, testCase.wantDelta)
			}
		})
	}
}

func TestContinuationV1RewindInvalidation(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_rewind"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for _, content := range []string{"one", "two", "three"} {
		if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]any{"role": "user", "content": content}}); err != nil {
			t.Fatalf("AppendEvent: %v", err)
		}
	}
	snap := ContinuationSnapshot{
		SessionID: session.SessionID,
		ModelID:   "model",
		EventSeq:  3,
		Messages:  []qgruntime.Message{{Role: qgruntime.MessageRoleSystem, Content: "system"}},
	}
	if err := (&continuationV1Backend{store: store}).Write(snap); err != nil {
		t.Fatalf("WriteContinuation v1: %v", err)
	}
	if _, err := store.ApplyRewind(session.SessionID, t.TempDir(), 1); err != nil {
		t.Fatalf("ApplyRewind: %v", err)
	}
	stored, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if stored == nil {
		t.Fatal("pre-rewind snapshot must exist before invalidation")
	}
	fresh, _, err := store.CheckContinuationFresh(session.SessionID, stored)
	if err != nil {
		t.Fatalf("CheckContinuationFresh: %v", err)
	}
	if fresh {
		t.Fatal("pre-rewind snapshot must be stale after the rewind marker")
	}
	if err := store.InvalidateContinuation(session.SessionID); err != nil {
		t.Fatalf("InvalidateContinuation: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil || loaded != nil {
		t.Fatalf("invalidated continuation = (%#v, %v), want (nil, nil)", loaded, err)
	}
}
