package sessions

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func slowRehydratedForSuffix(t *testing.T, store *Store, sessionID string) ([]Event, error) {
	t.Helper()
	raw, err := store.ReadEvents(sessionID)
	if err != nil {
		return nil, err
	}
	return RehydrateEvents(raw)
}

func assertSuffixEquivalent(t *testing.T, store *Store, sessionID string) []Event {
	t.Helper()
	fast, fastErr := store.ReadRehydratedEvents(sessionID)
	slow, slowErr := slowRehydratedForSuffix(t, store, sessionID)
	if (fastErr == nil) != (slowErr == nil) {
		t.Fatalf("error mismatch fast=%v slow=%v", fastErr, slowErr)
	}
	if fastErr != nil {
		if fastErr.Error() != slowErr.Error() {
			t.Fatalf("error text mismatch fast=%q slow=%q", fastErr.Error(), slowErr.Error())
		}
		return nil
	}
	if len(fast) != len(slow) {
		t.Fatalf("length mismatch fast=%d slow=%d fastIDs=%v slowIDs=%v", len(fast), len(slow), eventIDs(fast), eventIDs(slow))
	}
	for i := range fast {
		if fast[i].ID != slow[i].ID || fast[i].Sequence != slow[i].Sequence || fast[i].Type != slow[i].Type {
			t.Fatalf("event %d mismatch fast=%v slow=%v", i, fast[i], slow[i])
		}
		if string(fast[i].Payload) != string(slow[i].Payload) {
			t.Fatalf("payload %d mismatch fast=%s slow=%s", i, string(fast[i].Payload), string(slow[i].Payload))
		}
	}
	return fast
}

func seedSuffixSession(t *testing.T, store *Store, sessionID string, initial int, compactions int, between int) {
	t.Helper()
	cycle := realisticTurnEventsForBench()
	seed := make([]AppendEventInput, initial)
	for i := range seed {
		seed[i] = cycle[i%len(cycle)]
	}
	if _, err := store.AppendEvents(sessionID, seed); err != nil {
		t.Fatalf("seed events: %v", err)
	}
	for i := 0; i < compactions; i++ {
		plan, err := store.PlanCompaction(sessionID, CompactionOptions{PreserveLast: 6, SkipPrompt: true})
		if err != nil {
			t.Fatalf("plan compaction: %v", err)
		}
		if _, err := store.RecordCompaction(sessionID, RecordCompactionInput{Plan: plan, Summary: strings.Repeat("summary ", 20)}); err != nil {
			t.Fatalf("record compaction: %v", err)
		}
		if i+1 < compactions {
			tail := make([]AppendEventInput, between)
			for j := range tail {
				tail[j] = cycle[(j+i)%len(cycle)]
			}
			if _, err := store.AppendEvents(sessionID, tail); err != nil {
				t.Fatalf("seed tail: %v", err)
			}
		}
	}
}

func TestRehydratedSuffixNoCompaction(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_nocompact"})
	if err != nil {
		t.Fatal(err)
	}
	cycle := realisticTurnEventsForBench()
	seed := make([]AppendEventInput, 20)
	for i := range seed {
		seed[i] = cycle[i%len(cycle)]
	}
	if _, err := store.AppendEvents(session.SessionID, seed); err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, session.SessionID)
}

func TestRehydratedSuffixCompactionCounts(t *testing.T) {
	for _, compactions := range []int{1, 5, 20} {
		t.Run(strings.Repeat("c", compactions), func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			sessionID := strings.Repeat("k", compactions) + "suffixcounts"
			session, err := store.Create(CreateInput{SessionID: sessionID})
			if err != nil {
				t.Fatal(err)
			}
			seedSuffixSession(t, store, session.SessionID, 100, compactions, 20)
			got := assertSuffixEquivalent(t, store, session.SessionID)
			if len(got) != 7 {
				t.Fatalf("rehydrated len = %d, want 7", len(got))
			}
			if got[0].Type != EventCompaction {
				t.Fatalf("first rehydrated event type = %s, want compaction", got[0].Type)
			}
		})
	}
}

func TestRehydratedSuffixEventsAfterCompaction(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_after"})
	if err != nil {
		t.Fatal(err)
	}
	seedSuffixSession(t, store, session.SessionID, 30, 2, 10)
	cycle := realisticTurnEventsForBench()
	tail := make([]AppendEventInput, 12)
	for i := range tail {
		tail[i] = cycle[i%len(cycle)]
	}
	if _, err := store.AppendEvents(session.SessionID, tail); err != nil {
		t.Fatal(err)
	}
	got := assertSuffixEquivalent(t, store, session.SessionID)
	if len(got) != 19 {
		t.Fatalf("rehydrated len = %d, want 19", len(got))
	}
}

func TestRehydratedSuffixLargeLines(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_largeline"})
	if err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("abcdefghij", 10*1024)
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": huge}}); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": content}}); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := store.PlanCompaction(session.SessionID, CompactionOptions{PreserveLast: 2, SkipPrompt: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordCompaction(session.SessionID, RecordCompactionInput{Plan: plan, Summary: "large line summary"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": huge}}); err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, session.SessionID)
}

func TestRehydratedSuffixTornTail(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_torn"})
	if err != nil {
		t.Fatal(err)
	}
	seedSuffixSession(t, store, session.SessionID, 30, 1, 0)
	file, err := os.OpenFile(store.eventsPath(session.SessionID), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"id":"torn","type":"message","payload":{"content":"tru`); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, session.SessionID)
	raw, err := store.ReadEvents(session.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("expected raw events without torn tail")
	}
}

func TestRehydratedSuffixLargePayload(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_largepayload"})
	if err != nil {
		t.Fatal(err)
	}
	output := strings.Repeat("x", 50*1024)
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventToolResult, Payload: map[string]any{"toolCallId": "c1", "status": "ok", "output": output}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": strings.Repeat("y", 100)}}); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := store.PlanCompaction(session.SessionID, CompactionOptions{PreserveLast: 3, SkipPrompt: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordCompaction(session.SessionID, RecordCompactionInput{Plan: plan, Summary: "large payload summary"}); err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, session.SessionID)
}

func TestRehydratedSuffixPreservedUsageFork(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	parent, err := store.Create(CreateInput{SessionID: "suffix_usage_parent"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(parent.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": "hello"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(parent.SessionID, AppendEventInput{Type: EventUsage, Payload: map[string]any{"promptTokens": 10}}); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"m1", "m2", "m3", "m4", "m5"} {
		if _, err := store.AppendEvent(parent.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": content}}); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := store.PlanCompaction(parent.SessionID, CompactionOptions{PreserveLast: 6, SkipPrompt: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordCompaction(parent.SessionID, RecordCompactionInput{Plan: plan, Summary: "usage summary"}); err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, parent.SessionID)
	fork, err := store.Fork(parent.SessionID, ForkInput{SessionID: "suffix_usage_fork"})
	if err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, fork.SessionID)
	assertSuffixEquivalent(t, store, parent.SessionID)
}

func TestRehydratedSuffixCRLF(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_crlf"})
	if err != nil {
		t.Fatal(err)
	}
	seedSuffixSession(t, store, session.SessionID, 30, 2, 10)
	data, err := os.ReadFile(store.eventsPath(session.SessionID))
	if err != nil {
		t.Fatal(err)
	}
	crlf := []byte(strings.ReplaceAll(string(data), "\n", "\r\n"))
	if err := os.WriteFile(store.eventsPath(session.SessionID), crlf, 0o600); err != nil {
		t.Fatal(err)
	}
	raw, rawErr := store.ReadEvents(session.SessionID)
	if rawErr != nil {
		t.Skipf("CRLF not accepted by current format: %v", rawErr)
	}
	_ = raw
	assertSuffixEquivalent(t, store, session.SessionID)
}

func TestRehydratedSuffixCompactionBoundary(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_boundary"})
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"one", "two", "three", "four"} {
		if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": content}}); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := store.PlanCompaction(session.SessionID, CompactionOptions{PreserveLast: 2, SkipPrompt: true})
	if err != nil {
		t.Fatal(err)
	}
	compaction, err := store.RecordCompaction(session.SessionID, RecordCompactionInput{Plan: plan, Summary: "boundary summary"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": "five"}}); err != nil {
		t.Fatal(err)
	}
	got := assertSuffixEquivalent(t, store, session.SessionID)
	want := []string{"suffix_boundary:5", "suffix_boundary:3", "suffix_boundary:4", "suffix_boundary:6"}
	if !reflect.DeepEqual(eventIDs(got), want) {
		t.Fatalf("boundary ids = %v, want %v", eventIDs(got), want)
	}
	if got[0].ID != compaction.ID {
		t.Fatalf("boundary compaction id = %s, want %s", got[0].ID, compaction.ID)
	}
	var payload CompactionPayload
	if err := json.Unmarshal(got[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Summary != "boundary summary" {
		t.Fatalf("boundary summary = %q", payload.Summary)
	}
}

func TestRehydratedSuffixMalformedLatestCompaction(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_malformed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]string{"content": "before"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventCompaction, Payload: json.RawMessage(`{"summary":""}`)}); err != nil {
		t.Fatal(err)
	}
	_, fastErr := store.ReadRehydratedEvents(session.SessionID)
	_, slowErr := slowRehydratedForSuffix(t, store, session.SessionID)
	if (fastErr == nil) != (slowErr == nil) {
		t.Fatalf("error mismatch fast=%v slow=%v", fastErr, slowErr)
	}
	if fastErr == nil {
		t.Fatal("expected malformed compaction to fail")
	}
}

func TestRehydratedSuffixEmptyFile(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "suffix_empty"})
	if err != nil {
		t.Fatal(err)
	}
	assertSuffixEquivalent(t, store, session.SessionID)
	events, present, err := store.ReadRehydratedEventsWithPresence(session.SessionID)
	if err != nil || !present || len(events) != 0 {
		t.Fatalf("empty file = %v %v %v", events, present, err)
	}
}
