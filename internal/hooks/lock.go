package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

const (
	auditLockTimeout    = 10 * time.Second
	auditLockRetryDelay = 20 * time.Millisecond
)

func acquireHooksLock(lockPath string, name string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(auditLockTimeout)
	for {
		lock, err := lockutil.TryAcquireFileLock(lockPath)
		if err == nil {
			return func() { _ = lock.Release() }, nil
		}
		if !errors.Is(err, lockutil.ErrLockHeld) {
			return nil, fmt.Errorf("hooks: acquire %s lock: %w", name, err)
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("hooks: timed out acquiring %s lock", name)
		}
		time.Sleep(auditLockRetryDelay)
	}
}

func (store *AuditStore) lockAudit() (func(), error) {
	return acquireHooksLock(store.auditPath+".lock", "audit")
}
