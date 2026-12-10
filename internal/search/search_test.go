package search

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func TestSearchSessionsFindsRedactedEventContextAndCachesIndex(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T14:00:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "searchable", Title: "Search", Cwd: "/repo", ModelID: "gpt-4.1", Provider: "openai"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": "please rotate apiKey=sk-secret1234567890 before deploy"}}); err != nil {
		t.Fatalf("AppendEvent returned error: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventToolResult, Payload: map[string]any{"output": "deployment finished"}}); err != nil {
		t.Fatalf("AppendEvent returned error: %v", err)
	}

	result, err := Sessions("rotate deploy", Options{Store: store, Limit: 5, ContextChars: 120})
	if err != nil {
		t.Fatalf("Sessions returned error: %v", err)
	}
	if result.TotalHits != 1 || result.SearchedSessions != 1 {
		t.Fatalf("unexpected result counts: %#v", result)
	}
	if hit := result.Hits[0]; hit.Session.SessionID != "searchable" || hit.Event.Sequence != 1 {
		t.Fatalf("unexpected hit: %#v", hit)
	}
	if strings.Contains(result.Hits[0].Context, "sk-secret") {
		t.Fatalf("search context leaked secret: %#v", result.Hits[0])
	}

	indexPath := filepath.Join(store.RootDir, "searchable", IndexFileName)
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("expected search index to be written: %v", err)
	}
	formatted := FormatResult(result)
	if !strings.Contains(formatted, "Encontrado 1 evento de sessão local") || strings.Contains(formatted, "sk-secret") {
		t.Fatalf("unexpected formatted result: %q", formatted)
	}
}

func TestSearchSessionsSupportsFiltersAndEmptyQuery(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T14:30:00Z")})
	one, err := store.Create(sessions.CreateInput{SessionID: "one"})
	if err != nil {
		t.Fatalf("Create one returned error: %v", err)
	}
	two, err := store.Create(sessions.CreateInput{SessionID: "two"})
	if err != nil {
		t.Fatalf("Create two returned error: %v", err)
	}
	if _, err := store.AppendEvent(one.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: "needle in message"}); err != nil {
		t.Fatalf("AppendEvent one returned error: %v", err)
	}
	if _, err := store.AppendEvent(two.SessionID, sessions.AppendEventInput{Type: sessions.EventToolResult, Payload: "needle in tool result"}); err != nil {
		t.Fatalf("AppendEvent two returned error: %v", err)
	}

	result, err := Sessions("needle", Options{Store: store, SessionID: "two", Type: sessions.EventToolResult})
	if err != nil {
		t.Fatalf("Sessions returned error: %v", err)
	}
	if result.TotalHits != 1 || result.Hits[0].Session.SessionID != "two" {
		t.Fatalf("unexpected filtered result: %#v", result)
	}

	empty, err := Sessions("   ", Options{Store: store})
	if err != nil {
		t.Fatalf("empty Sessions returned error: %v", err)
	}
	if empty.TotalHits != 0 || empty.SearchedSessions != 0 {
		t.Fatalf("empty query should not search sessions: %#v", empty)
	}
}

func TestSearchSessionsMatchesMapKeys(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T14:45:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "map_keys"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventError, Payload: map[string]any{"error": "", "status": "success"}}); err != nil {
		t.Fatalf("AppendEvent returned error: %v", err)
	}

	result, err := Sessions("error", Options{Store: store})
	if err != nil {
		t.Fatalf("Sessions returned error: %v", err)
	}
	if result.TotalHits != 1 || result.Hits[0].Event.Type != sessions.EventError {
		t.Fatalf("expected map key search hit, got %#v", result)
	}
}

func TestLoadIndexMatchesEventsAfterAppendAndRewind(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T15:00:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "incremental"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	for _, text := range []string{"first needle", "second obsolete"} {
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": text}}); err != nil {
			t.Fatalf("AppendEvent returned error: %v", err)
		}
	}
	loaded, err := store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if _, err := RebuildIndex(store, *loaded, fixedSearchClock("2026-06-04T15:01:00Z")); err != nil {
		t.Fatalf("RebuildIndex returned error: %v", err)
	}
	for _, text := range []string{"third needle", "fourth tail"} {
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": text}}); err != nil {
			t.Fatalf("AppendEvent returned error: %v", err)
		}
	}
	loaded, err = store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	index, err := LoadIndex(store, *loaded, LoadOptions{Now: fixedSearchClock("2026-06-04T15:02:00Z")})
	if err != nil {
		t.Fatalf("LoadIndex returned error: %v", err)
	}
	if len(index.Entries) != 4 || index.Entries[2].Text != "content third needle" || index.Entries[3].Text != "content fourth tail" {
		t.Fatalf("unexpected appended index entries: %#v", index.Entries)
	}

	first, err := store.ReadEvents(session.SessionID)
	if err != nil {
		t.Fatalf("ReadEvents returned error: %v", err)
	}
	if err := store.TruncateEvents(session.SessionID, first[0].Sequence); err != nil {
		t.Fatalf("TruncateEvents returned error: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": "replacement needle"}}); err != nil {
		t.Fatalf("AppendEvent after truncate returned error: %v", err)
	}
	loaded, err = store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get after truncate returned error: %v", err)
	}
	index, err = LoadIndex(store, *loaded, LoadOptions{Now: fixedSearchClock("2026-06-04T15:03:00Z")})
	if err != nil {
		t.Fatalf("LoadIndex after truncate returned error: %v", err)
	}
	for _, entry := range index.Entries {
		if strings.Contains(entry.Text, "obsolete") {
			t.Fatalf("truncated event remained in search index: %#v", index.Entries)
		}
	}
}

func TestLoadIndexAfterAppendDoesNotReadIndexedEvents(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T15:10:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "incremental_tail"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	for _, text := range []string{"first needle", "second needle"} {
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": text}}); err != nil {
			t.Fatalf("AppendEvent returned error: %v", err)
		}
	}
	loaded, err := store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if _, err := RebuildIndex(store, *loaded, fixedSearchClock("2026-06-04T15:11:00Z")); err != nil {
		t.Fatalf("RebuildIndex returned error: %v", err)
	}
	eventsPath := filepath.Join(store.RootDir, session.SessionID, sessions.EventsFile)
	data, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	data[0] = '!'
	if err := os.WriteFile(eventsPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": "third needle"}}); err != nil {
		t.Fatalf("AppendEvent after fixture corruption returned error: %v", err)
	}
	loaded, err = store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get after append returned error: %v", err)
	}
	index, err := LoadIndex(store, *loaded, LoadOptions{Now: fixedSearchClock("2026-06-04T15:12:00Z")})
	if err != nil {
		t.Fatalf("LoadIndex returned error: %v", err)
	}
	if len(index.Entries) != 3 || index.Entries[2].Text != "content third needle" {
		t.Fatalf("unexpected incrementally extended index: %#v", index.Entries)
	}
}

func TestLoadIndexDetectsRewindWhenReplacementLinesHaveSameSize(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedSearchClock("2026-06-04T15:20:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "rewind_same_size"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	for index := 0; index < 4; index++ {
		text := fmt.Sprintf("%-16s", fmt.Sprintf("obsolete%d", index))
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": text}}); err != nil {
			t.Fatalf("AppendEvent returned error: %v", err)
		}
	}
	loaded, err := store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if _, err := RebuildIndex(store, *loaded, fixedSearchClock("2026-06-04T15:21:00Z")); err != nil {
		t.Fatalf("RebuildIndex returned error: %v", err)
	}
	first, err := store.ReadEvents(session.SessionID)
	if err != nil {
		t.Fatalf("ReadEvents returned error: %v", err)
	}
	if err := store.TruncateEvents(session.SessionID, first[0].Sequence); err != nil {
		t.Fatalf("TruncateEvents returned error: %v", err)
	}
	for index := 0; index < 5; index++ {
		text := fmt.Sprintf("%-16s", fmt.Sprintf("rewritten%d", index))
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"content": text}}); err != nil {
			t.Fatalf("AppendEvent after truncate returned error: %v", err)
		}
	}
	loaded, err = store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get after rewrite returned error: %v", err)
	}
	index, err := LoadIndex(store, *loaded, LoadOptions{Now: fixedSearchClock("2026-06-04T15:22:00Z")})
	if err != nil {
		t.Fatalf("LoadIndex returned error: %v", err)
	}
	for _, entry := range index.Entries {
		if strings.Contains(entry.Text, "obsolete1") || strings.Contains(entry.Text, "obsolete2") || strings.Contains(entry.Text, "obsolete3") {
			t.Fatalf("rewound event remained in search index: %#v", index.Entries)
		}
	}
}

func TestLowerWithOffsetsUnicodeCharacterization(t *testing.T) {
	lowered, offsets := lowerWithOffsets("AÉİ")
	if lowered != "aéi" {
		t.Fatalf("lowered = %q, want %q", lowered, "aéi")
	}
	want := []int{0, 1, 1, 3, 5}
	if len(offsets) != len(want) {
		t.Fatalf("offsets = %#v, want %#v", offsets, want)
	}
	for index := range want {
		if offsets[index] != want[index] {
			t.Fatalf("offsets = %#v, want %#v", offsets, want)
		}
	}
}

func TestLowerWithOffsetsDoesNotAllocatePerRune(t *testing.T) {
	text := strings.Repeat("Alpha beta gamma delta epsilon. ", 128)
	allocs := testing.AllocsPerRun(20, func() {
		lowerWithOffsets(text)
	})
	if allocs >= 20 {
		t.Fatalf("lowerWithOffsets uses %.1f allocations per run, want fewer than 20", allocs)
	}
}

func fixedSearchClock(value string) func() time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return func() time.Time { return parsed }
}
