package oauth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

func TestAcquireFileLockKeepsStableLockFileOnRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oauth-tokens.json.lockfile")
	unlock, err := acquireFileLock(path)
	if err != nil {
		t.Fatalf("acquireFileLock: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file should exist while held: %v", err)
	}
	unlock()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file must remain stable after release so waiters cannot lock an unlinked inode: %v", err)
	}
}

func TestAcquireFileLockKeepsLockFileWhileContended(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oauth-tokens.json.lockfile")
	held, err := lockutil.TryAcquireFileLock(path)
	if err != nil {
		t.Fatalf("external holder: %v", err)
	}
	defer func() { _ = held.Release() }()

	unlock, err := acquireFileLock(path)
	if err == nil {
		if unlock != nil {
			unlock()
		}
		t.Fatal("expected a timeout while another holder owns the lock")
	}
	if !strings.Contains(err.Error(), "oauth: timed out acquiring token lock ") {
		t.Fatalf("contended lock error = %v, want the oauth timeout", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("lock file must survive while contended: %v", statErr)
	}
}
