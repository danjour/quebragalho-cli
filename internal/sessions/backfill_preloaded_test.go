package sessions

import (
	"os"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestBackfillOrphanResultsWithEventsUsesPreloadedLog(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "backfill-preloaded"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := os.WriteFile(store.eventsPath(session.SessionID), []byte("{\"type\":\n"), 0o600); err != nil {
		t.Fatalf("write invalid events: %v", err)
	}
	snap := &ContinuationSnapshot{Messages: []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleAssistant, ToolCalls: []qgruntime.ToolCall{{ID: "orphan", Name: "read_file", Arguments: "{}"}}},
	}}
	added, err := store.BackfillOrphanResultsWithEvents(session.SessionID, nil, snap)
	if err != nil {
		t.Fatalf("BackfillOrphanResultsWithEvents: %v", err)
	}
	if added != 2 {
		t.Fatalf("added = %d, want missing call and result", added)
	}
}
