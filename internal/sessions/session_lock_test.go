package sessions

import (
	"os"
	"testing"
)

func TestTryAcquireSessionLockClearsUnwritableOwnerRecord(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(StoreOptions{RootDir: dir})
	session, err := store.Create(CreateInput{SessionID: "sidecar_unwritable"})
	if err != nil {
		t.Fatal(err)
	}
	sidecar := store.presenceSidecarPath(session.SessionID)
	if err := os.MkdirAll(sidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(sidecar)
		ReleaseSessionLocksUnderForTest(dir)
	})

	lock, err := store.TryAcquireSessionLock(session.SessionID)
	if err != nil {
		t.Fatalf("acquire must proceed when only the informational owner record fails: %v", err)
	}
	t.Cleanup(lock.Release)
	if _, statErr := os.Stat(sidecar); !os.IsNotExist(statErr) {
		t.Fatalf("a stale owner record must not survive a failed write, stat err = %v", statErr)
	}
}
