package sandbox

import (
	"errors"
	"fmt"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

const sandboxRuntimeLeaseSuffix = ".lease"

type sandboxRuntimeLease struct {
	lock *lockutil.FileLock
	once sync.Once
}

func sandboxRuntimeLeasePath(root string) string {
	return root + sandboxRuntimeLeaseSuffix
}

func acquireSandboxRuntimeLease(root string) (*sandboxRuntimeLease, error) {
	lock, err := lockutil.AcquireSharedFileLock(sandboxRuntimeLeasePath(root), lockutil.WithLegacyLockCompatibility())
	if err != nil {
		return nil, fmt.Errorf("acquire sandbox runtime lease: %w", err)
	}
	return &sandboxRuntimeLease{lock: lock}, nil
}

func tryAcquireSandboxRuntimeCleanupLease(root string) (*sandboxRuntimeLease, bool, error) {
	lock, err := lockutil.TryAcquireFileLock(sandboxRuntimeLeasePath(root), lockutil.WithLegacyLockCompatibility())
	if errors.Is(err, lockutil.ErrLockHeld) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &sandboxRuntimeLease{lock: lock}, false, nil
}

func (lease *sandboxRuntimeLease) release() {
	if lease == nil || lease.lock == nil {
		return
	}
	lease.once.Do(func() { _ = lease.lock.Release() })
}
