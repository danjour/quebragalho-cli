package installtxn

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockSerializesIndependentHolders(t *testing.T) {
	dir := t.TempDir()
	first, err := Lock(dir)
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		unlock, err := Lock(dir)
		if err == nil && unlock != nil {
			unlock()
		}
		done <- err
	}()
	<-started
	select {
	case err := <-done:
		first()
		t.Fatalf("second Lock completed while the first handle was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	first()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second Lock after release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second Lock did not complete after release")
	}
}

func TestLockRefusesSymlinkedLockFile(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	if err := os.Symlink(outside, filepath.Join(dir, lockFileName)); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	unlock, err := Lock(dir)
	if err == nil {
		if unlock != nil {
			unlock()
		}
		t.Fatal("Lock followed a symlinked install lock file")
	}
	if _, statErr := os.Lstat(outside); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("lock symlink target exists after the rejected lock: %v", statErr)
	}
}
