package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func redirectedSandboxLockTarget(t *testing.T, lockPath string) string {
	t.Helper()
	outside := filepath.Join(t.TempDir(), "redirected-lock")
	if err := os.Symlink(outside, lockPath); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	return outside
}

func requireMissingSandboxLockTarget(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock symlink target exists after the rejected acquire: %v", err)
	}
}

func TestGrantStoreRefusesSymlinkedLockFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sandbox-grants.json")
	outside := redirectedSandboxLockTarget(t, path+".lockfile")
	store, err := NewGrantStore(StoreOptions{FilePath: path})
	if err != nil {
		t.Fatalf("NewGrantStore: %v", err)
	}
	if _, err := store.Grant(GrantInput{ToolName: "write_file", Decision: GrantAllow}); err == nil {
		t.Fatal("Grant followed a symlinked lock file")
	}
	requireMissingSandboxLockTarget(t, outside)
}

func TestWindowsStateStoresRefuseSymlinkedLockFiles(t *testing.T) {
	tests := []struct {
		name     string
		lockPath func(string) string
		operate  func(string) error
	}{
		{
			name:     "capability SIDs",
			lockPath: func(home string) string { return WindowsCapabilitySIDPath(home) + ".lockfile" },
			operate: func(home string) error {
				_, err := LoadOrCreateWindowsCapabilitySIDs(home)
				return err
			},
		},
		{
			name:     "setup marker",
			lockPath: func(home string) string { return WindowsSandboxSetupMarkerPath(home) + ".lockfile" },
			operate: func(home string) error {
				return recordWindowsSandboxSetupAppliedPlan(home, WindowsSandboxSetupAppliedPlan{ACLPlanHash: "plan", ACLPlanEntries: 1})
			},
		},
		{
			name:     "unelevated marker",
			lockPath: func(home string) string { return WindowsUnelevatedSetupMarkerPath(home) + ".lockfile" },
			operate: func(home string) error {
				return recordWindowsUnelevatedAppliedPlan(home, WindowsUnelevatedAppliedPlan{ACLPlanHash: "plan", ACLPlanEntries: 1})
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "sandbox")
			if err := os.MkdirAll(home, 0o700); err != nil {
				t.Fatal(err)
			}
			outside := redirectedSandboxLockTarget(t, tc.lockPath(home))
			if err := tc.operate(home); err == nil {
				t.Fatal("operation followed a symlinked lock file")
			}
			requireMissingSandboxLockTarget(t, outside)
		})
	}
}

func TestSandboxRuntimeLeasesShareAndSerializeCleanup(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runtime")
	first, err := acquireSandboxRuntimeLease(root)
	if err != nil {
		t.Fatalf("first shared lease: %v", err)
	}
	type result struct {
		lease *sandboxRuntimeLease
		err   error
	}
	done := make(chan result, 1)
	go func() {
		lease, err := acquireSandboxRuntimeLease(root)
		done <- result{lease: lease, err: err}
	}()
	var second *sandboxRuntimeLease
	select {
	case got := <-done:
		if got.err != nil {
			first.release()
			t.Fatalf("second shared lease: %v", got.err)
		}
		second = got.lease
	case <-time.After(2 * time.Second):
		first.release()
		t.Fatal("second shared lease blocked behind another shared lease")
	}
	if cleanup, inUse, err := tryAcquireSandboxRuntimeCleanupLease(root); err != nil || !inUse {
		if cleanup != nil {
			cleanup.release()
		}
		t.Fatalf("cleanup lease with shared holders = inUse %v, err %v", inUse, err)
	}
	first.release()
	if cleanup, inUse, err := tryAcquireSandboxRuntimeCleanupLease(root); err != nil || !inUse {
		if cleanup != nil {
			cleanup.release()
		}
		t.Fatalf("cleanup lease with one shared holder = inUse %v, err %v", inUse, err)
	}
	second.release()
	cleanup, inUse, err := tryAcquireSandboxRuntimeCleanupLease(root)
	if err != nil || inUse || cleanup == nil {
		t.Fatalf("cleanup lease after shared releases = lease %v inUse %v err %v", cleanup, inUse, err)
	}
	cleanup.release()
}

func TestSandboxRuntimeLeaseRefusesSymlinkedLeaseFile(t *testing.T) {
	t.Run("shared", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "runtime")
		outside := redirectedSandboxLockTarget(t, sandboxRuntimeLeasePath(root))
		lease, err := acquireSandboxRuntimeLease(root)
		if err == nil {
			lease.release()
			t.Fatal("shared runtime lease followed a symlinked lease file")
		}
		requireMissingSandboxLockTarget(t, outside)
	})
	t.Run("exclusive cleanup", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "runtime")
		outside := redirectedSandboxLockTarget(t, sandboxRuntimeLeasePath(root))
		lease, inUse, err := tryAcquireSandboxRuntimeCleanupLease(root)
		if err == nil {
			if lease != nil {
				lease.release()
			}
			t.Fatalf("exclusive runtime lease followed a symlinked lease file (inUse=%v)", inUse)
		}
		requireMissingSandboxLockTarget(t, outside)
	})
}
