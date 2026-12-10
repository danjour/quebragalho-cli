package lockutil

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireFileLockWaitsForRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := AcquireFileLock(path)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	type result struct {
		lock *FileLock
		err  error
	}
	done := make(chan result, 1)
	go func() {
		lock, err := AcquireFileLock(path)
		done <- result{lock: lock, err: err}
	}()
	select {
	case got := <-done:
		if got.lock != nil {
			_ = got.lock.Release()
		}
		t.Fatalf("blocking acquire completed while the first handle was held: %v", got.err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := first.Release(); err != nil {
		t.Fatalf("release first: %v", err)
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("blocking acquire after release: %v", got.err)
		}
		if err := got.lock.Release(); err != nil {
			t.Fatalf("release second: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocking acquire did not continue after release")
	}
}

func TestSharedFileLocksOverlapAndExcludeExclusiveLocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := AcquireSharedFileLock(path)
	if err != nil {
		t.Fatalf("first shared acquire: %v", err)
	}
	type result struct {
		lock *FileLock
		err  error
	}
	done := make(chan result, 1)
	go func() {
		lock, err := AcquireSharedFileLock(path)
		done <- result{lock: lock, err: err}
	}()
	var second *FileLock
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("second shared acquire: %v", got.err)
		}
		second = got.lock
	case <-time.After(2 * time.Second):
		_ = first.Release()
		t.Fatal("second shared acquire blocked behind another shared lock")
	}
	if err := second.WriteMetadata([]byte("bad")); !errors.Is(err, ErrLockShared) {
		t.Fatalf("metadata write through a shared lock = %v, want ErrLockShared", err)
	}
	if lock, err := TryAcquireFileLock(path); !errors.Is(err, ErrLockHeld) {
		if lock != nil {
			_ = lock.Release()
		}
		t.Fatalf("exclusive acquire with shared holders = %v, want ErrLockHeld", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("release first shared lock: %v", err)
	}
	if lock, err := TryAcquireFileLock(path); !errors.Is(err, ErrLockHeld) {
		if lock != nil {
			_ = lock.Release()
		}
		t.Fatalf("exclusive acquire with one shared holder = %v, want ErrLockHeld", err)
	}
	if err := second.Release(); err != nil {
		t.Fatalf("release second shared lock: %v", err)
	}
	exclusive, err := TryAcquireFileLock(path)
	if err != nil {
		t.Fatalf("exclusive acquire after shared release: %v", err)
	}
	if err := exclusive.Release(); err != nil {
		t.Fatalf("release exclusive lock: %v", err)
	}
}

func TestAcquireFileLockWithRetryAcquiresAfterRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := TryAcquireFileLock(path)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		lock *FileLock
		err  error
	}
	done := make(chan result, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		lock, err := AcquireFileLockWithRetry(ctx, 5*time.Millisecond, path)
		done <- result{lock: lock, err: err}
	}()
	time.Sleep(20 * time.Millisecond)
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("retrying acquire: %v", got.err)
		}
		if err := got.lock.Release(); err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("retrying acquire did not finish")
	}
}

func TestAcquireFileLockWithRetryReturnsContextDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := TryAcquireFileLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Release() }()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	started := time.Now()
	if lock, err := AcquireFileLockWithRetry(ctx, 5*time.Millisecond, path); !errors.Is(err, context.DeadlineExceeded) {
		if lock != nil {
			_ = lock.Release()
		}
		t.Fatalf("retrying acquire error = %v, want context deadline", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("retrying acquire returned after %s, long past the context deadline", elapsed)
	}
}

func TestLegacyLockCompatibilityLeavesLockFileBytesAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.lock")
	if err := os.WriteFile(path, []byte("legacy holder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireFileLock(path, WithLegacyLockCompatibility())
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "legacy holder\n" {
		t.Fatalf("legacy lock bytes changed: %q", data)
	}
}

func TestFileLockRefusesSymlinkedEntry(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "lock")
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	if err := os.Symlink(outside, lockPath); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	if lock, err := TryAcquireFileLock(lockPath); err == nil {
		_ = lock.Release()
		t.Fatal("TryAcquireFileLock accepted a symlinked lock file")
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlink target exists after the rejected acquire: %v", err)
	}
}
