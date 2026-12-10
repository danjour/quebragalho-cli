package sessions

import (
	"os"
	"strings"
	"testing"
)

func writeRawEvents(t *testing.T, store *Store, sessionID string, content string) {
	t.Helper()
	if err := os.WriteFile(store.eventsPath(sessionID), []byte(content), 0o600); err != nil {
		t.Fatalf("write events: %v", err)
	}
}

func TestScanEventsUntilStopsBeforeInvalidTail(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "scan-stop"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventToolCall, Payload: map[string]any{"id": "c1"}}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	file, err := os.OpenFile(store.eventsPath(session.SessionID), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatalf("open events: %v", err)
	}
	if _, err := file.WriteString("{\"type\":\n"); err != nil {
		_ = file.Close()
		t.Fatalf("append invalid: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close events: %v", err)
	}

	matched, err := store.ScanEventsUntil(session.SessionID, func(event Event) bool {
		return event.Type == EventToolCall
	})
	if err != nil || !matched {
		t.Fatalf("ScanEventsUntil match = %v, err = %v; want true, nil", matched, err)
	}
	matched, err = store.ScanEventsUntil(session.SessionID, func(event Event) bool { return false })
	if err == nil || matched {
		t.Fatalf("ScanEventsUntil without match = %v, %v; want false and the invalid JSON error", matched, err)
	}
}

func TestScanEventsUntilMatchesReadEventsTornTailRules(t *testing.T) {
	valid := "{\"id\":\"e1\",\"sessionId\":\"scan-rules\",\"sequence\":1,\"type\":\"message\",\"createdAt\":\"2026-01-01T00:00:00Z\",\"payload\":{\"role\":\"user\",\"content\":\"hi\"}}\n"
	tests := []struct {
		name    string
		content string
	}{
		{"torn tail", valid + "{\"type\":"},
		{"torn tail before whitespace", valid + "{\"type\":\n \t"},
		{"invalid final newline", valid + "{\"type\":\n"},
		{"invalid middle", valid + "{\"type\":\n" + valid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			session, err := store.Create(CreateInput{SessionID: "scan-rules"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			writeRawEvents(t, store, session.SessionID, test.content)
			_, readErr := store.ReadEvents(session.SessionID)
			matched, scanErr := store.ScanEventsUntil(session.SessionID, func(event Event) bool { return false })
			if matched {
				t.Fatal("never-matching predicate must return false")
			}
			if (readErr == nil) != (scanErr == nil) {
				t.Fatalf("error mismatch: read=%v scan=%v", readErr, scanErr)
			}
			if readErr != nil && scanErr != nil && readErr.Error() != scanErr.Error() {
				t.Fatalf("error text mismatch: read=%q scan=%q", readErr, scanErr)
			}
		})
	}
}

func TestScanEventsUntilCountsEmptyLinesInError(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "scan-lines"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeRawEvents(t, store, session.SessionID, "\n\n{\"type\":\n")
	_, err = store.ScanEventsUntil(session.SessionID, func(event Event) bool { return false })
	if err == nil || !strings.Contains(err.Error(), "at line 3") {
		t.Fatalf("scan error = %v, want line 3", err)
	}
}

func TestScanEventsUntilReadsLongLines(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "scan-long"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]any{"role": "user", "content": strings.Repeat("x", 70*1024)}}); err != nil {
		t.Fatalf("AppendEvent user: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]any{"role": "assistant", "content": "done"}}); err != nil {
		t.Fatalf("AppendEvent assistant: %v", err)
	}
	matched, err := store.ScanEventsUntil(session.SessionID, func(event Event) bool {
		return event.Sequence == 2
	})
	if err != nil || !matched {
		t.Fatalf("ScanEventsUntil after long line match = %v, err = %v; want true, nil", matched, err)
	}
}

func TestScanEventsUntilMissingFileIsEmpty(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "scan-missing"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := os.Remove(store.eventsPath(session.SessionID)); err != nil {
		t.Fatalf("remove events: %v", err)
	}
	matched, err := store.ScanEventsUntil(session.SessionID, func(event Event) bool { return true })
	if err != nil || matched {
		t.Fatalf("missing file match = %v, err = %v; want false, nil", matched, err)
	}
}
