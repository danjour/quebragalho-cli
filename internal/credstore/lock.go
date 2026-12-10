package credstore

import (
	"fmt"
	"os"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

func (s *Store) acquireFileLock(exclusive bool) (func() error, error) {
	path := s.lockPath()
	if err := os.MkdirAll(filepathDir(path), 0o700); err != nil {
		return nil, fmt.Errorf("credstore: lock dir: %w", err)
	}
	var (
		lock *lockutil.FileLock
		err  error
	)
	if exclusive {
		lock, err = lockutil.AcquireFileLock(path, lockutil.WithLegacyLockCompatibility())
	} else {
		lock, err = lockutil.AcquireSharedFileLock(path, lockutil.WithLegacyLockCompatibility())
	}
	if err != nil {
		return nil, fmt.Errorf("credstore: lock: %w", err)
	}
	return func() error {
		if err := lock.Release(); err != nil {
			return fmt.Errorf("credstore: release lock: %w", err)
		}
		return nil
	}, nil
}
