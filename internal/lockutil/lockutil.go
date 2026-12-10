package lockutil

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrLockHeld     = errors.New("lockutil: lock is held")
	ErrLockReleased = errors.New("lockutil: lock is released")
	ErrLockShared   = errors.New("lockutil: lock is shared")
)

var holderSequence atomic.Uint64

const defaultWindowsLockOffset = uint64(1) << 32

type FileLockOption func(*fileLockOptions)

type fileLockOptions struct {
	windowsLockOffset uint64
	writeMetadata     bool
}

func WithLegacyLockCompatibility() FileLockOption {
	return func(options *fileLockOptions) {
		options.windowsLockOffset = 0
		options.writeMetadata = false
	}
}

func resolveFileLockOptions(options []FileLockOption) fileLockOptions {
	resolved := fileLockOptions{windowsLockOffset: defaultWindowsLockOffset, writeMetadata: true}
	for _, option := range options {
		if option != nil {
			option(&resolved)
		}
	}
	return resolved
}

type FileLock struct {
	mu         sync.Mutex
	file       *os.File
	state      platformLockState
	shared     bool
	released   bool
	releaseErr error
}

func TryAcquireFileLock(path string, options ...FileLockOption) (*FileLock, error) {
	return TryAcquireFileLockAt(filepath.Dir(path), path, options...)
}

func AcquireFileLockWithRetry(ctx context.Context, interval time.Duration, path string, options ...FileLockOption) (*FileLock, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		lock, err := TryAcquireFileLock(path, options...)
		if err == nil || !errors.Is(err, ErrLockHeld) {
			return lock, err
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			_ = timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func AcquireFileLock(path string, options ...FileLockOption) (*FileLock, error) {
	return acquireFileLockAt(filepath.Dir(path), path, false, true, options...)
}

func AcquireSharedFileLock(path string, options ...FileLockOption) (*FileLock, error) {
	return acquireFileLockAt(filepath.Dir(path), path, true, true, options...)
}

func TryAcquireFileLockAt(root, path string, options ...FileLockOption) (*FileLock, error) {
	return acquireFileLockAt(root, path, false, false, options...)
}

func acquireFileLockAt(root, path string, shared, blocking bool, options ...FileLockOption) (*FileLock, error) {
	if root == "" {
		return nil, errors.New("lockutil: lock root is empty")
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return nil, fmt.Errorf("lockutil: resolve lock path relative to root: %w", err)
	}
	relative = filepath.Clean(relative)
	if relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("lockutil: lock path %q escapes root %q", path, root)
	}

	file, err := openLockFileAt(root, relative, path)
	if err != nil {
		return nil, fmt.Errorf("lockutil: open lock file: %w", err)
	}
	return acquireOpenedFileLock(file, shared, blocking, resolveFileLockOptions(options))
}

func TryAcquireFileLockRoot(root *os.Root, name, displayPath string, options ...FileLockOption) (*FileLock, error) {
	if root == nil {
		return nil, errors.New("lockutil: lock root is nil")
	}
	name = filepath.Clean(name)
	if name == "." || name == ".." || filepath.IsAbs(name) || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("lockutil: lock name %q escapes root", name)
	}
	file, err := openLockFileRoot(root, name, displayPath)
	if err != nil {
		return nil, fmt.Errorf("lockutil: open rooted lock file: %w", err)
	}
	return acquireOpenedFileLock(file, false, false, resolveFileLockOptions(options))
}

func acquireOpenedFileLock(file *os.File, shared, blocking bool, options fileLockOptions) (*FileLock, error) {
	var (
		state     platformLockState
		contended bool
		err       error
	)
	if blocking {
		state, err = lockFile(file, shared, options.windowsLockOffset)
	} else {
		state, contended, err = tryLockFile(file, shared, options.windowsLockOffset)
	}
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lockutil: acquire advisory lock: %w", err)
	}
	if contended {
		_ = file.Close()
		return nil, ErrLockHeld
	}

	lock := &FileLock{file: file, state: state, shared: shared}
	if shared || !options.writeMetadata {
		return lock, nil
	}
	metadata := []byte(fmt.Sprintf("%d-%d\n", os.Getpid(), holderSequence.Add(1)))
	if err := lock.WriteMetadata(metadata); err != nil {
		return nil, errors.Join(err, lock.Release())
	}
	return lock, nil
}

func openLockFileRoot(root *os.Root, name, displayPath string) (*os.File, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		file, createErr := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if createErr != nil {
			return nil, createErr
		}
		if err := validateRootLockFile(file); err != nil {
			return nil, errors.Join(err, file.Close())
		}
		return file, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("refusing non-regular rooted lock file")
	}
	file, err := root.OpenFile(name, os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if !os.SameFile(info, opened) {
		return nil, errors.Join(errors.New("rooted lock file changed while opening"), file.Close())
	}
	if err := validateRootLockFile(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func (lock *FileLock) WriteMetadata(data []byte) error {
	if lock == nil {
		return ErrLockReleased
	}
	lock.mu.Lock()
	defer lock.mu.Unlock()
	if lock.released || lock.file == nil {
		return ErrLockReleased
	}
	if lock.shared {
		return ErrLockShared
	}
	if err := lock.file.Truncate(0); err != nil {
		return fmt.Errorf("lockutil: truncate lock metadata: %w", err)
	}
	if _, err := lock.file.Seek(0, 0); err != nil {
		return fmt.Errorf("lockutil: seek lock metadata: %w", err)
	}
	if _, err := lock.file.Write(data); err != nil {
		return fmt.Errorf("lockutil: write lock metadata: %w", err)
	}
	return nil
}

func (lock *FileLock) Release() error {
	if lock == nil {
		return nil
	}
	lock.mu.Lock()
	defer lock.mu.Unlock()
	if lock.released {
		return lock.releaseErr
	}
	lock.released = true
	unlockErr := unlockFile(lock.file, &lock.state)
	closeErr := lock.file.Close()
	lock.file = nil
	if err := errors.Join(unlockErr, closeErr); err != nil {
		lock.releaseErr = fmt.Errorf("lockutil: release advisory lock: %w", err)
	}
	return lock.releaseErr
}
