package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreDeleteRemovesSessionDirectory(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(StoreOptions{RootDir: dir, Now: fixedClock("2026-06-04T10:00:00Z")})
	session, err := store.Create(CreateInput{SessionID: "qg_del_1", Title: "Delete me", Cwd: "/repo"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, AppendEventInput{Type: EventMessage, Payload: map[string]any{"content": "hi"}}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}

	if err := store.Delete(session.SessionID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	loaded, err := store.Get(session.SessionID)
	if err != nil {
		t.Fatalf("Get after delete: %v", err)
	}
	if loaded != nil {
		t.Fatalf("session still loads after delete: %#v", loaded)
	}
	if _, err := os.Stat(filepath.Join(dir, session.SessionID)); !os.IsNotExist(err) {
		t.Fatalf("session directory still exists, stat err = %v", err)
	}
}

func TestStoreDeleteRejectsInvalidAndMissingIDs(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir(), Now: fixedClock("2026-06-04T10:00:00Z")})

	for _, id := range []string{"", "../escape", "bad id!", "a/b"} {
		err := store.Delete(id)
		if err == nil {
			t.Fatalf("Delete(%q) succeeded, want error", id)
		}
		if errors.Is(err, ErrSessionNotFound) || errors.Is(err, ErrSessionLocked) {
			t.Fatalf("Delete(%q) error = %v, want plain invalid-id error", id, err)
		}
	}

	err := store.Delete("qg_missing_1")
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Delete(missing) error = %v, want ErrSessionNotFound", err)
	}
}

func TestStoreDeleteRefusesLiveLockedSession(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(StoreOptions{RootDir: dir, Now: fixedClock("2026-06-04T10:00:00Z")})
	session, err := store.Create(CreateInput{SessionID: "qg_locked_1", Title: "Locked"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { ReleaseSessionLocksUnderForTest(dir) })

	lock, err := store.TryAcquireSessionLock(session.SessionID)
	if err != nil {
		t.Fatalf("TryAcquireSessionLock: %v", err)
	}
	defer lock.Release()

	err = store.Delete(session.SessionID)
	if !errors.Is(err, ErrSessionLocked) {
		t.Fatalf("Delete(locked) error = %v, want ErrSessionLocked", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, session.SessionID)); statErr != nil {
		t.Fatalf("locked session directory was removed anyway, stat err = %v", statErr)
	}

	lock.Release()
	if err := store.Delete(session.SessionID); err != nil {
		t.Fatalf("Delete after release: %v", err)
	}
}

func pruneTestStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	store := NewStore(StoreOptions{RootDir: t.TempDir(), Now: func() time.Time { return now }})
	return store, &now
}

func createPruneSession(t *testing.T, store *Store, id string, kind SessionKind) Metadata {
	t.Helper()
	session, err := store.Create(CreateInput{SessionID: id, Title: id, SessionKind: kind})
	if err != nil {
		t.Fatalf("Create(%s): %v", id, err)
	}
	return session
}

func TestStorePruneRequiresCriteria(t *testing.T) {
	store, _ := pruneTestStore(t)
	createPruneSession(t, store, "qg_p_1", "")

	if _, err := store.Prune(PruneOptions{}); err == nil {
		t.Fatal("Prune without OlderThan or Keep succeeded, want validation error")
	}
	if _, err := store.Prune(PruneOptions{OlderThan: -time.Hour}); err == nil {
		t.Fatal("Prune with negative OlderThan succeeded, want validation error")
	}
	if _, err := store.Prune(PruneOptions{Keep: -1}); err == nil {
		t.Fatal("Prune with negative Keep succeeded, want validation error")
	}
}

func TestStorePruneOlderThanDeletesOnlyStaleSessions(t *testing.T) {
	store, now := pruneTestStore(t)
	old := createPruneSession(t, store, "qg_old", "")
	*now = now.Add(100 * time.Hour)
	recent := createPruneSession(t, store, "qg_recent", "")

	result, err := store.Prune(PruneOptions{OlderThan: 72 * time.Hour, Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(result.Deleted) != 1 || result.Deleted[0].SessionID != old.SessionID {
		t.Fatalf("Prune deleted = %#v, want only %s", result.Deleted, old.SessionID)
	}
	if result.Kept != 1 || result.DryRun {
		t.Fatalf("unexpected prune result: %#v", result)
	}
	if loaded, _ := store.Get(old.SessionID); loaded != nil {
		t.Fatalf("old session still exists: %#v", loaded)
	}
	if loaded, _ := store.Get(recent.SessionID); loaded == nil {
		t.Fatal("recent session was deleted")
	}
}

func TestStorePruneKeepNewestAndKindFilter(t *testing.T) {
	store, now := pruneTestStore(t)
	createPruneSession(t, store, "qg_k1", "")
	*now = now.Add(time.Hour)
	createPruneSession(t, store, "qg_k2", SessionKindFork)
	*now = now.Add(time.Hour)
	createPruneSession(t, store, "qg_k3", "")

	result, err := store.Prune(PruneOptions{Keep: 2, Kind: "", Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatalf("Prune keep: %v", err)
	}
	if len(result.Deleted) != 1 || result.Deleted[0].SessionID != "qg_k1" {
		t.Fatalf("Prune keep deleted = %#v, want oldest qg_k1", result.Deleted)
	}
	if result.Kept != 2 {
		t.Fatalf("Prune keep kept = %d, want 2", result.Kept)
	}

	result, err = store.Prune(PruneOptions{Keep: 1, Kind: SessionKindFork, Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatalf("Prune kind: %v", err)
	}
	if len(result.Deleted) != 0 {
		t.Fatalf("Prune kind deleted = %#v, want none (only one fork, kept by Keep)", result.Deleted)
	}
	if result.Kept != 1 {
		t.Fatalf("Prune kind kept = %d, want 1", result.Kept)
	}
}

func TestStorePruneDryRunExcludeAndLocked(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	store := NewStore(StoreOptions{RootDir: dir, Now: func() time.Time { return now }})
	t.Cleanup(func() { ReleaseSessionLocksUnderForTest(dir) })

	victim := createPruneSession(t, store, "qg_victim", "")
	locked := createPruneSession(t, store, "qg_locked", "")
	excluded := createPruneSession(t, store, "qg_excluded", "")
	now = now.Add(200 * time.Hour)

	dry, err := store.Prune(PruneOptions{
		OlderThan: 72 * time.Hour,
		DryRun:    true,
		Exclude:   map[string]bool{excluded.SessionID: true},
		Now:       func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("Prune dry-run: %v", err)
	}
	if !dry.DryRun {
		t.Fatal("dry-run result missing DryRun flag")
	}
	deletedIDs := map[string]bool{}
	for _, meta := range dry.Deleted {
		deletedIDs[meta.SessionID] = true
	}
	if !deletedIDs[victim.SessionID] || !deletedIDs[locked.SessionID] || deletedIDs[excluded.SessionID] {
		t.Fatalf("dry-run deleted set = %v, want victim+locked, not excluded", deletedIDs)
	}
	if loaded, _ := store.Get(victim.SessionID); loaded == nil {
		t.Fatal("dry-run deleted a session for real")
	}

	lock, err := store.TryAcquireSessionLock(locked.SessionID)
	if err != nil {
		t.Fatalf("TryAcquireSessionLock: %v", err)
	}
	defer lock.Release()

	result, err := store.Prune(PruneOptions{
		OlderThan: 72 * time.Hour,
		Exclude:   map[string]bool{excluded.SessionID: true},
		Now:       func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(result.SkippedLocked) != 1 || result.SkippedLocked[0] != locked.SessionID {
		t.Fatalf("SkippedLocked = %#v, want [%s]", result.SkippedLocked, locked.SessionID)
	}
	if len(result.Deleted) != 1 || result.Deleted[0].SessionID != victim.SessionID {
		t.Fatalf("Deleted = %#v, want only %s", result.Deleted, victim.SessionID)
	}
	if loaded, _ := store.Get(locked.SessionID); loaded == nil {
		t.Fatal("locked session was deleted")
	}
	if loaded, _ := store.Get(excluded.SessionID); loaded == nil {
		t.Fatal("excluded session was deleted")
	}
}
