package sessions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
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
		return i18n.T(i18n.FinalSessionLockedPID, err.PID)
	}
	return i18n.T(i18n.FinalSessionLocked)
}

type SessionLock struct {
	store     *Store
	sessionID string
	path      string
	lock      *lockutil.FileLock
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
	case !ok || holder.lock != lock.lock:
		presenceRegistry.Unlock()
		if lock.lock != nil {
			_ = lock.lock.Release()
		}
		return
	case holder.refs <= 1:
		delete(presenceRegistry.held, lock.path)
		presenceRegistry.Unlock()
		if lock.lock != nil {
			_ = lock.lock.Release()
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
		if holder.lock != nil {
			_ = holder.lock.Release()
		}
	}
}

type presenceHolder struct {
	lock *lockutil.FileLock
	refs int
}

func (store *Store) presenceLockPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), presenceLockName)
}

func (store *Store) presenceSidecarPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), presenceSidecarName)
}

func (store *Store) presenceHolderPID(sessionID string) int {
	data, err := os.ReadFile(store.presenceSidecarPath(sessionID))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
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
		return &SessionLock{store: store, sessionID: sessionID, path: path, lock: holder.lock}, nil
	}
	presenceRegistry.Unlock()
	sidecarPath := store.presenceSidecarPath(sessionID)
	fileLock, err := tryAcquireFileLock(path)
	if err != nil {
		if errors.Is(err, errSessionLockHeld) {
			return nil, &SessionLockedError{SessionID: sessionID, PID: store.presenceHolderPID(sessionID)}
		}
		return nil, err
	}
	pidText := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(sidecarPath, []byte(pidText), 0o600); err != nil {
		_ = os.Remove(sidecarPath)
	}
	presenceRegistry.Lock()
	presenceRegistry.held[path] = &presenceHolder{lock: fileLock, refs: 1}
	presenceRegistry.Unlock()
	return &SessionLock{store: store, sessionID: sessionID, path: path, lock: fileLock}, nil
}
