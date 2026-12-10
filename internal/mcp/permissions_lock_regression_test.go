package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPermissionStoreRefusesSymlinkedLockFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp-permissions.json")
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	if err := os.Symlink(outside, path+".lockfile"); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	store, err := NewPermissionStore(StoreOptions{FilePath: path})
	if err != nil {
		t.Fatalf("NewPermissionStore: %v", err)
	}
	if _, err := store.GrantServer(GrantServerInput{ServerName: "docs", ServerIdentity: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", MaxAutonomy: AutonomyLow}); err == nil {
		t.Fatal("GrantServer followed a symlinked lock file")
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock symlink target exists after the rejected grant: %v", err)
	}
}
