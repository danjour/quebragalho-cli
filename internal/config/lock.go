package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

var ErrLockUnavailable = errors.New("config lock unavailable")

const (
	configLockTimeout    = 10 * time.Second
	configLockRetryDelay = 20 * time.Millisecond
)

func LockFile(path string) (func() error, error) {
	return lockConfigFileFn(path)
}

var lockConfigFileFn = lockConfigFile

func lockConfigFile(path string) (func() error, error) {
	lockPath := path + ".lock"
	if dir := filepath.Dir(lockPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create config directory %s: %w", dir, err)
		}
	}
	deadline := time.Now().Add(configLockTimeout)
	for {
		lock, err := lockutil.TryAcquireFileLock(lockPath)
		if err == nil {
			return lock.Release, nil
		}
		if !errors.Is(err, lockutil.ErrLockHeld) {
			return nil, fmt.Errorf("config: acquire config lock: %w", err)
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("config: timed out acquiring config lock for %s: %w", path, ErrLockUnavailable)
		}
		time.Sleep(configLockRetryDelay)
	}
}
