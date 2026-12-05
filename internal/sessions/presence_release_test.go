package sessions

import (
	"testing"
)

func TestPresenceLeaseHeldAcrossTempDirLifetime(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(StoreOptions{RootDir: dir})
	session, err := store.Create(CreateInput{SessionID: "presence_repro"})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := store.TryAcquireSessionLock(session.SessionID)
	if err != nil {
		t.Fatalf("acquire presence lease: %v", err)
	}
	_ = lease
	t.Cleanup(func() {
		release, file, err := tryAcquireFileLock(store.presenceLockPath(session.SessionID))
		if err != nil {
			t.Errorf("presence lease still held at cleanup, TempDir removal would fail on Windows: %v", err)
			return
		}
		if release != nil {
			release()
		}
		if file != nil {
			_ = file.Close()
		}
	})
	t.Cleanup(func() {
		ReleaseSessionLocksUnderForTest(dir)
	})
}

func TestReleaseSessionLocksUnderForTest(t *testing.T) {
	under := NewStore(StoreOptions{RootDir: t.TempDir()})
	underSession, err := under.Create(CreateInput{SessionID: "repro_under"})
	if err != nil {
		t.Fatal(err)
	}
	outside := NewStore(StoreOptions{RootDir: t.TempDir()})
	outsideSession, err := outside.Create(CreateInput{SessionID: "repro_outside"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := under.TryAcquireSessionLock(underSession.SessionID); err != nil {
		t.Fatalf("acquire under root: %v", err)
	}
	if _, err := under.TryAcquireSessionLock(underSession.SessionID); err != nil {
		t.Fatalf("re-acquire under root: %v", err)
	}
	held, err := outside.TryAcquireSessionLock(outsideSession.SessionID)
	if err != nil {
		t.Fatalf("acquire outside root: %v", err)
	}
	_ = held

	ReleaseSessionLocksUnderForTest("")
	assertLockHeld(t, under.presenceLockPath(underSession.SessionID), "empty root must not release anything")

	ReleaseSessionLocksUnderForTest(under.RootDir)
	assertLockFree(t, under.presenceLockPath(underSession.SessionID), "lease under root")
	assertLockHeld(t, outside.presenceLockPath(outsideSession.SessionID), "lease outside root")

	ReleaseSessionLocksUnderForTest(under.RootDir)
	assertLockFree(t, under.presenceLockPath(underSession.SessionID), "lease under root after repeated release")
	assertLockHeld(t, outside.presenceLockPath(outsideSession.SessionID), "lease outside root after repeated release")

	held.Release()
	assertLockFree(t, outside.presenceLockPath(outsideSession.SessionID), "lease outside root after its own release")
}

func assertLockFree(t *testing.T, path, what string) {
	t.Helper()
	release, file, err := tryAcquireFileLock(path)
	if err != nil {
		t.Fatalf("%s still held: %v", what, err)
	}
	if release != nil {
		release()
	}
	if file != nil {
		_ = file.Close()
	}
}

func assertLockHeld(t *testing.T, path, what string) {
	t.Helper()
	release, file, err := tryAcquireFileLock(path)
	if err == nil {
		if release != nil {
			release()
		}
		if file != nil {
			_ = file.Close()
		}
		t.Fatalf("%s must stay held", what)
	}
}
