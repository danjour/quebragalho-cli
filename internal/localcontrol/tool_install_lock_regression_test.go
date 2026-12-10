package localcontrol

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAcquireToolInstallLockRefusesSymlinkedLockFile(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	lockPath := filepath.Join(root, agentBrowserLockFileName)
	if err := os.Symlink(outside, lockPath); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	release, err := acquireToolInstallLock(context.Background(), lockPath, "agent-browser")
	if err == nil {
		if release != nil {
			_ = release()
		}
		t.Fatal("tool install lock followed a symlinked lock file")
	}
	if _, statErr := os.Lstat(outside); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("lock symlink target exists after the rejected lock: %v", statErr)
	}
}
