package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionLocksRefuseSymlinkedLockFiles(t *testing.T) {
	tests := []struct {
		name     string
		lockPath func(*Store, string) string
		acquire  func(*Store, string) error
	}{
		{
			name:     "session_state",
			lockPath: func(store *Store, id string) string { return store.lockPath(id) },
			acquire: func(store *Store, id string) error {
				unlock, err := store.lockSession(id)
				if err == nil && unlock != nil {
					unlock()
				}
				return err
			},
		},
		{
			name:     "presence",
			lockPath: func(store *Store, id string) string { return store.presenceLockPath(id) },
			acquire: func(store *Store, id string) error {
				lock, err := store.TryAcquireSessionLock(id)
				if err == nil && lock != nil {
					lock.Release()
				}
				return err
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			store := NewStore(StoreOptions{RootDir: root})
			sessionID := "lock_symlink_" + tc.name
			if _, err := store.Create(CreateInput{SessionID: sessionID}); err != nil {
				t.Fatalf("Create: %v", err)
			}
			lockPath := tc.lockPath(store, sessionID)
			if err := os.Remove(lockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("remove existing lock file: %v", err)
			}
			outside := filepath.Join(t.TempDir(), "redirected-lock")
			if err := os.Symlink(outside, lockPath); err != nil {
				t.Skipf("creating a symlink requires privilege: %v", err)
			}
			if err := tc.acquire(store, sessionID); err == nil {
				t.Fatal("session lock acquisition followed a symlinked lock file")
			}
			if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("lock symlink target exists after the rejected acquire: %v", err)
			}
		})
	}
}
