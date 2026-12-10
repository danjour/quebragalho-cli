package credstore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRefusesSymlinkedLockFile(t *testing.T) {
	dir := t.TempDir()
	store := fileStore(t, dir)
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	if err := os.Symlink(outside, store.lockPath()); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	if err := store.Set("openai", "sk-test"); err == nil {
		t.Fatal("Set followed a symlinked credential lock file")
	}
	if _, _, err := store.Get("openai"); err == nil {
		t.Fatal("Get followed a symlinked credential lock file")
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock symlink target exists after the rejected operations: %v", err)
	}
}
