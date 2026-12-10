package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func appendRawSessionLine(t *testing.T, store *sessions.Store, sessionID string, line string) {
	t.Helper()
	path := filepath.Join(store.RootDir, sessionID, sessions.EventsFile)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatalf("open events: %v", err)
	}
	if _, err := file.WriteString(line); err != nil {
		_ = file.Close()
		t.Fatalf("append raw event: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close events: %v", err)
	}
}

func appendPerfSessionEvent(t *testing.T, store *sessions.Store, sessionID string, eventType sessions.EventType, payload any) {
	t.Helper()
	if _, err := store.AppendEvent(sessionID, sessions.AppendEventInput{Type: eventType, Payload: payload}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
}

func TestSessionHasResumableContentLogShapes(t *testing.T) {
	noProgress := "Agent stopped after 3 turns with no output (no visible text and no tool calls) to avoid consuming tokens without making progress."
	tests := []struct {
		name   string
		events []sessions.AppendEventInput
		raw    []string
		want   bool
	}{
		{
			name: "assistant content",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "assistant", "content": "done"}},
			},
			want: true,
		},
		{
			name: "user only",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
			},
			want: false,
		},
		{
			name: "no progress assistant",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "assistant", "content": noProgress}},
			},
			want: false,
		},
		{
			name: "tool call",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventToolCall, Payload: map[string]any{"id": "c1", "name": "read_file", "arguments": "{}"}},
			},
			want: true,
		},
		{
			name: "invalid middle line",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
			},
			raw: []string{
				"{\"type\":\n",
				"{\"id\":\"manual\",\"sessionId\":\"\",\"sequence\":90,\"type\":\"message\",\"createdAt\":\"2026-01-01T00:00:00Z\",\"payload\":{\"role\":\"assistant\",\"content\":\"after\"}}\n",
			},
			want: true,
		},
		{
			name: "invalid final newline",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
			},
			raw:  []string{"{\"type\":\n"},
			want: true,
		},
		{
			name: "torn tail",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
			},
			raw:  []string{"{\"type\":"},
			want: false,
		},
		{
			name: "torn tail before whitespace",
			events: []sessions.AppendEventInput{
				{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "do it"}},
			},
			raw:  []string{"{\"type\":\n", " \t"},
			want: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := testSessionStore(t)
			session, err := store.Create(sessions.CreateInput{SessionID: "perfshape", Title: "shape"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			for _, input := range test.events {
				appendPerfSessionEvent(t, store, session.SessionID, input.Type, input.Payload)
			}
			for _, line := range test.raw {
				appendRawSessionLine(t, store, session.SessionID, line)
			}
			m := newModel(context.Background(), Options{SessionStore: store})
			if got := m.sessionHasResumableContent(session.SessionID); got != test.want {
				t.Fatalf("sessionHasResumableContent = %v, want %v", got, test.want)
			}
		})
	}
}

func TestSessionPickerKeepsListedOrder(t *testing.T) {
	store := testSessionStore(t)
	includedA, err := store.Create(sessions.CreateInput{SessionID: "picker-a", Title: "A"})
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	appendPerfSessionEvent(t, store, includedA.SessionID, sessions.EventMessage, map[string]any{"role": "assistant", "content": "done"})
	excluded, err := store.Create(sessions.CreateInput{SessionID: "picker-x", Title: "X"})
	if err != nil {
		t.Fatalf("Create X: %v", err)
	}
	appendPerfSessionEvent(t, store, excluded.SessionID, sessions.EventMessage, map[string]any{"role": "user", "content": "only user"})
	includedB, err := store.Create(sessions.CreateInput{SessionID: "picker-b", Title: "B"})
	if err != nil {
		t.Fatalf("Create B: %v", err)
	}
	appendPerfSessionEvent(t, store, includedB.SessionID, sessions.EventToolResult, map[string]any{"id": "c1", "status": "ok"})

	metas, err := store.ListResumable()
	if err != nil {
		t.Fatalf("ListResumable: %v", err)
	}
	want := []string{}
	for _, meta := range metas {
		if meta.SessionID == includedA.SessionID || meta.SessionID == includedB.SessionID {
			want = append(want, meta.SessionID)
		}
	}
	picker := newModel(context.Background(), Options{SessionStore: store}).newSessionPicker()
	if picker == nil {
		t.Fatal("expected picker")
	}
	got := []string{}
	for _, item := range picker.items {
		got = append(got, item.Value)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("picker order = %#v, want included subsequence %#v", got, want)
	}
}

func TestResumeWithoutSnapshotIgnoresTornTail(t *testing.T) {
	store := testSessionStore(t)
	session, err := store.Create(sessions.CreateInput{SessionID: "resume-torn", Title: "torn"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	appendPerfSessionEvent(t, store, session.SessionID, sessions.EventMessage, map[string]any{"role": "user", "content": "question"})
	appendPerfSessionEvent(t, store, session.SessionID, sessions.EventMessage, map[string]any{"role": "assistant", "content": "answer"})
	appendRawSessionLine(t, store, session.SessionID, "{\"type\":")

	resumed, notice := newModel(context.Background(), Options{SessionStore: store}).handleResumeCommand(session.SessionID)
	if strings.TrimSpace(notice) != "" {
		t.Fatalf("resume notice = %q", notice)
	}
	if resumed.resumedExact || !resumed.reconstructedResume {
		t.Fatalf("without snapshot resumedExact=%v reconstructed=%v", resumed.resumedExact, resumed.reconstructedResume)
	}
	if len(resumed.sessionEvents) != 2 {
		t.Fatalf("sessionEvents = %d, want stable prefix of 2", len(resumed.sessionEvents))
	}
	if !transcriptContains(resumed.transcript, "answer") {
		t.Fatalf("resumed transcript missing stable assistant row: %#v", resumed.transcript)
	}
}

func TestResumeExactSnapshotIgnoresTornTail(t *testing.T) {
	store := testSessionStore(t)
	session, err := store.Create(sessions.CreateInput{SessionID: "resume-snap-torn", Title: "snapshot torn"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	appendPerfSessionEvent(t, store, session.SessionID, sessions.EventMessage, map[string]any{"role": "user", "content": "question"})
	appendPerfSessionEvent(t, store, session.SessionID, sessions.EventMessage, map[string]any{"role": "assistant", "content": "answer"})
	snap := sessions.ContinuationSnapshot{
		SessionID: session.SessionID,
		EventSeq:  2,
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "system"},
			{Role: qgruntime.MessageRoleUser, Content: "question"},
			{Role: qgruntime.MessageRoleAssistant, Content: "answer"},
		},
	}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}
	appendRawSessionLine(t, store, session.SessionID, "{\"type\":")

	resumed, notice := newModel(context.Background(), Options{SessionStore: store}).handleResumeCommand(session.SessionID)
	if strings.TrimSpace(notice) != "" {
		t.Fatalf("resume notice = %q", notice)
	}
	if !resumed.resumedExact || resumed.reconstructedResume {
		t.Fatalf("with snapshot resumedExact=%v reconstructed=%v", resumed.resumedExact, resumed.reconstructedResume)
	}
	if len(resumed.sessionEvents) != 2 {
		t.Fatalf("sessionEvents = %d, want stable prefix of 2", len(resumed.sessionEvents))
	}
	if len(resumed.continuation.messages) != 3 {
		t.Fatalf("continuation messages = %d, want 3", len(resumed.continuation.messages))
	}
}

func TestResumeInvalidNonTailJSONIsAnError(t *testing.T) {
	store := testSessionStore(t)
	session, err := store.Create(sessions.CreateInput{SessionID: "resume-invalid", Title: "invalid"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	appendPerfSessionEvent(t, store, session.SessionID, sessions.EventMessage, map[string]any{"role": "assistant", "content": "answer"})
	appendRawSessionLine(t, store, session.SessionID, "{\"type\":\n")

	_, notice := newModel(context.Background(), Options{SessionStore: store}).handleResumeCommand(session.SessionID)
	if !strings.Contains(notice, "invalid json in qg session") {
		t.Fatalf("resume notice = %q, want invalid json error", notice)
	}
}
