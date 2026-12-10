package sessions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const presenceLockName = "presence.lock"

const presenceSidecarName = "presence.pid"

type SessionLockedError struct {
	SessionID string
	PID       int
}

func (err *SessionLockedError) Error() string {
	if err == nil {
		return ""
	}
	if err.PID > 0 {
		return fmt.Sprintf("Esta sessão está aberta em outro terminal (PID %d). Feche lá ou use /fork.", err.PID)
	}
	return "Esta sessão está aberta em outro terminal. Feche lá ou use /fork."
}

type SessionLock struct {
	store     *Store
	sessionID string
	path      string
	file      *os.File
	release   func()
	closed    bool
}

func (lock *SessionLock) SessionID() string {
	if lock == nil {
		return ""
	}
	return lock.sessionID
}

func (lock *SessionLock) IsClosed() bool {
	if lock == nil {
		return true
	}
	return lock.closed
}

func (lock *SessionLock) Release() {
	if lock == nil || lock.closed {
		return
	}
	lock.closed = true
	presenceRegistry.Lock()
	holder, ok := presenceRegistry.held[lock.path]
	switch {
	case !ok || holder.file != lock.file:
		presenceRegistry.Unlock()
		if lock.release != nil {
			lock.release()
		}
		if lock.file != nil {
			_ = lock.file.Close()
		}
		return
	case holder.refs <= 1:
		delete(presenceRegistry.held, lock.path)
		presenceRegistry.Unlock()
		if lock.release != nil {
			lock.release()
		}
		if lock.file != nil {
			_ = lock.file.Close()
		}
		return
	default:
		holder.refs--
		presenceRegistry.Unlock()
		return
	}
}

var presenceRegistry = struct {
	sync.Mutex
	held map[string]*presenceHolder
}{held: map[string]*presenceHolder{}}

func ReleaseSessionLocksUnderForTest(root string) {
	base := filepath.Clean(strings.TrimSpace(root))
	if base == "" || base == "." {
		return
	}
	prefix := base + string(filepath.Separator)
	presenceRegistry.Lock()
	defer presenceRegistry.Unlock()
	for path, holder := range presenceRegistry.held {
		if path != base && !strings.HasPrefix(path, prefix) {
			continue
		}
		delete(presenceRegistry.held, path)
		if holder.release != nil {
			holder.release()
		}
		if holder.file != nil {
			_ = holder.file.Close()
		}
	}
}

type presenceHolder struct {
	file    *os.File
	release func()
	refs    int
}

func (store *Store) presenceLockPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), presenceLockName)
}

func (store *Store) presenceSidecarPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), presenceSidecarName)
}

func (store *Store) TryAcquireSessionLock(sessionID string) (*SessionLock, error) {
	if !ValidSessionID(sessionID) {
		return nil, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	if err := os.MkdirAll(store.sessionPath(sessionID), 0o700); err != nil {
		return nil, fmt.Errorf("create qg session directory: %w", err)
	}
	path := store.presenceLockPath(sessionID)
	presenceRegistry.Lock()
	if holder, ok := presenceRegistry.held[path]; ok {
		holder.refs++
		presenceRegistry.Unlock()
		return &SessionLock{store: store, sessionID: sessionID, path: path, file: holder.file, release: holder.release}, nil
	}
	presenceRegistry.Unlock()
	sidecarPath := store.presenceSidecarPath(sessionID)
	release, file, err := tryAcquireFileLock(path)
	if err != nil {
		holder := 0
		if data, readErr := os.ReadFile(sidecarPath); readErr == nil {
			if pid, convErr := strconv.Atoi(strings.TrimSpace(string(data))); convErr == nil && pid > 0 {
				holder = pid
			}
		}
		if errors.Is(err, errSessionLockHeld) {
			return nil, &SessionLockedError{SessionID: sessionID, PID: holder}
		}
		return nil, err
	}
	pidText := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(sidecarPath, []byte(pidText), 0o600); err != nil {
		_ = os.Remove(sidecarPath)
	}
	presenceRegistry.Lock()
	presenceRegistry.held[path] = &presenceHolder{file: file, release: release, refs: 1}
	presenceRegistry.Unlock()
	return &SessionLock{store: store, sessionID: sessionID, path: path, file: file, release: release}, nil
}
