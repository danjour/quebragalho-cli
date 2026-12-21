package sessions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var (
	ErrSessionNotFound = errors.New("qg session not found")
	ErrSessionLocked   = errors.New("qg session is locked")
)

type PruneOptions struct {
	OlderThan time.Duration
	Keep      int
	Kind      SessionKind
	DryRun    bool
	Exclude   map[string]bool
	Now       func() time.Time
}

type PruneResult struct {
	Deleted       []Metadata `json:"deleted"`
	SkippedLocked []string   `json:"skippedLocked,omitempty"`
	Kept          int        `json:"kept"`
	DryRun        bool       `json:"dryRun"`
}

func (store *Store) Delete(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if !ValidSessionID(sessionID) {
		return fmt.Errorf("invalid qg session id %q", sessionID)
	}
	session, err := store.Get(sessionID)
	if err != nil {
		return err
	}
	if session == nil {
		return fmt.Errorf("%w: %s", ErrSessionNotFound, sessionID)
	}
	root := filepath.Clean(store.RootDir)
	target := filepath.Clean(store.sessionPath(sessionID))
	if target == root || !strings.HasPrefix(target, root+string(filepath.Separator)) {
		return fmt.Errorf("refusing to delete qg session path outside root: %s", target)
	}
	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrSessionNotFound, sessionID)
		}
		return fmt.Errorf("stat qg session directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete symlinked qg session directory: %s", sessionID)
	}
	mu := store.sessionLock(sessionID)
	mu.Lock()
	defer mu.Unlock()
	fileLock, err := tryAcquireFileLock(store.presenceLockPath(sessionID))
	if err != nil {
		if errors.Is(err, errSessionLockHeld) {
			return fmt.Errorf("%w: %w", ErrSessionLocked, &SessionLockedError{SessionID: sessionID, PID: store.presenceHolderPID(sessionID)})
		}
		return err
	}
	_ = fileLock.Release()
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("delete qg session directory: %w", err)
	}
	if err := syncDir(root); err != nil {
		return fmt.Errorf("sync qg session root: %w", err)
	}
	return nil
}

func (store *Store) Prune(options PruneOptions) (PruneResult, error) {
	if options.OlderThan < 0 || options.Keep < 0 {
		return PruneResult{}, fmt.Errorf("invalid qg sessions prune options")
	}
	if options.OlderThan <= 0 && options.Keep <= 0 {
		return PruneResult{}, fmt.Errorf("qg sessions prune requires OlderThan or Keep")
	}
	items, err := store.List()
	if err != nil {
		return PruneResult{}, err
	}
	sort.SliceStable(items, func(left int, right int) bool {
		leftTime := sessionTimestamp(items[left])
		rightTime := sessionTimestamp(items[right])
		if leftTime.Equal(rightTime) {
			return items[left].SessionID < items[right].SessionID
		}
		return leftTime.After(rightTime)
	})
	now := time.Now
	if options.Now != nil {
		now = options.Now
	}
	current := now()
	result := PruneResult{Deleted: []Metadata{}, DryRun: options.DryRun}
	protected := 0
	for _, meta := range items {
		if options.Kind != "" && meta.SessionKind != options.Kind {
			continue
		}
		if options.Exclude[meta.SessionID] {
			result.Kept++
			continue
		}
		if options.Keep > 0 && protected < options.Keep {
			protected++
			result.Kept++
			continue
		}
		if options.OlderThan > 0 && current.Sub(sessionTimestamp(meta)) < options.OlderThan {
			result.Kept++
			continue
		}
		if options.DryRun {
			result.Deleted = append(result.Deleted, meta)
			continue
		}
		if err := store.Delete(meta.SessionID); err != nil {
			if errors.Is(err, ErrSessionLocked) {
				result.SkippedLocked = append(result.SkippedLocked, meta.SessionID)
				continue
			}
			return PruneResult{}, err
		}
		result.Deleted = append(result.Deleted, meta)
	}
	return result, nil
}

func sessionTimestamp(meta Metadata) time.Time {
	for _, value := range []string{meta.UpdatedAt, meta.CreatedAt} {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
