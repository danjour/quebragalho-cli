package sessions

import (
	"errors"
	"fmt"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

var errSessionLockHeld = errors.New("qg session lock held")

func (store *Store) acquireFileLock(sessionID string) (func(), error) {
	lock, err := lockutil.AcquireFileLock(store.lockPath(sessionID), lockutil.WithLegacyLockCompatibility())
	if err != nil {
		return nil, fmt.Errorf("lock qg session: %w", err)
	}
	return func() { _ = lock.Release() }, nil
}

func tryAcquireFileLock(path string) (*lockutil.FileLock, error) {
	lock, err := lockutil.TryAcquireFileLock(path, lockutil.WithLegacyLockCompatibility())
	if err == nil {
		return lock, nil
	}
	if errors.Is(err, lockutil.ErrLockHeld) {
		return nil, fmt.Errorf("%w: %v", errSessionLockHeld, err)
	}
	return nil, fmt.Errorf("lock qg session: %w", err)
}
