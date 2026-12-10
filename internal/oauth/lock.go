package oauth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
)

const fileLockTimeout = 5 * time.Second

func acquireFileLock(lockPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), fileLockTimeout)
	defer cancel()
	lock, err := lockutil.AcquireFileLockWithRetry(ctx, 10*time.Millisecond, lockPath)
	if err == nil {
		return func() { _ = lock.Release() }, nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("oauth: timed out acquiring token lock %s", filepath.Base(lockPath))
	}
	return nil, fmt.Errorf("oauth: acquire token lock: %w", err)
}
