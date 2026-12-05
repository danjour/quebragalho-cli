package sessions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/quebragalho-dev/quebragalho-cli/internal/envbool"
)

const CheckpointsDir = "checkpoints"

const defaultMaxCheckpointBytes = 5 << 20

type CheckpointFile struct {
	Path    string `json:"path"`
	Blob    string `json:"blob,omitempty"`
	Absent  bool   `json:"absent,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Mode    uint32 `json:"mode,omitempty"`
}

type checkpointKind int

const (
	checkpointInvalid checkpointKind = iota
	checkpointAbsent
	checkpointSkipped
	checkpointBlob
)

func (k checkpointKind) String() string {
	switch k {
	case checkpointAbsent:
		return "absent"
	case checkpointSkipped:
		return "skipped"
	case checkpointBlob:
		return "blob"
	default:
		return "invalid"
	}
}

func (f CheckpointFile) kindOf() checkpointKind {
	hasBlob := f.Blob != ""
	switch {
	case hasBlob && !f.Absent && !f.Skipped:
		return checkpointBlob
	case f.Absent && !hasBlob && !f.Skipped:
		return checkpointAbsent
	case f.Skipped && !hasBlob && !f.Absent:
		return checkpointSkipped
	default:
		return checkpointInvalid
	}
}

type restoreAction int

const (
	actionReportInvalid restoreAction = iota
	actionSkip
	actionDeleteAbsent
	actionRestoreBlob
)

func (a restoreAction) String() string {
	switch a {
	case actionSkip:
		return "skip"
	case actionDeleteAbsent:
		return "delete"
	case actionRestoreBlob:
		return "restore"
	default:
		return "report-invalid"
	}
}

var checkpointRestoreTable = map[checkpointKind]restoreAction{
	checkpointBlob:    actionRestoreBlob,
	checkpointAbsent:  actionDeleteAbsent,
	checkpointSkipped: actionSkip,
	checkpointInvalid: actionReportInvalid,
}

func transitionKind(kind checkpointKind) restoreAction {
	if action, ok := checkpointRestoreTable[kind]; ok {
		return action
	}
	return actionReportInvalid
}

func transitionCheckpointFile(f CheckpointFile) (checkpointKind, restoreAction) {
	kind := f.kindOf()
	return kind, transitionKind(kind)
}

type CheckpointPayload struct {
	Tool  string           `json:"tool"`
	Files []CheckpointFile `json:"files"`
}

func CheckpointsEnabled() bool {
	return envbool.Parse(os.Getenv("QG_CHECKPOINTS"), true)
}

func maxCheckpointBytes() int {
	if raw := os.Getenv("QG_CHECKPOINT_MAX_BYTES"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultMaxCheckpointBytes
}

func (store *Store) blobsDir(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), CheckpointsDir, "blobs")
}

func (store *Store) blobPath(sessionID, hash string) string {
	return filepath.Join(store.blobsDir(sessionID), hash)
}

func (store *Store) CaptureToolCheckpoint(sessionID, workspaceRoot, tool string, paths []string) (Event, error) {
	if !ValidSessionID(sessionID) {
		return Event{}, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	if !CheckpointsEnabled() || len(paths) == 0 {
		return Event{}, nil
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return Event{}, err
	}
	defer unlock()

	payload, ok := store.SnapshotForCheckpoint(sessionID, workspaceRoot, tool, paths)
	if !ok {
		return Event{}, nil
	}
	return store.appendEventLocked(sessionID, AppendEventInput{Type: EventSessionCheckpoint, Payload: payload})
}

func (store *Store) SnapshotForCheckpoint(sessionID, workspaceRoot, tool string, paths []string) (CheckpointPayload, bool) {
	if !ValidSessionID(sessionID) {
		return CheckpointPayload{}, false
	}
	if !CheckpointsEnabled() || len(paths) == 0 {
		return CheckpointPayload{}, false
	}
	capBytes := int64(maxCheckpointBytes())
	files := make([]CheckpointFile, 0, len(paths))
	for _, rel := range paths {
		entry := CheckpointFile{Path: rel}
		abs, ok := resolveWithinWorkspace(workspaceRoot, rel)
		if !ok {
			entry.Skipped = true
			files = append(files, entry)
			continue
		}
		info, statErr := os.Stat(abs)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				entry.Absent = true
			} else {
				entry.Skipped = true
			}
			files = append(files, entry)
			continue
		}
		if info.IsDir() {
			continue
		}
		if info.Size() > capBytes {
			entry.Skipped = true
			if info.Size() <= int64(^uint(0)>>1) {
				entry.Bytes = int(info.Size())
			}
			files = append(files, entry)
			continue
		}
		entry.Mode = uint32(info.Mode().Perm())
		content, readErr := os.ReadFile(abs)
		if readErr != nil {
			entry.Skipped = true
			files = append(files, entry)
			continue
		}
		hash, writeErr := store.writeBlob(sessionID, content)
		if writeErr != nil {
			entry.Skipped = true
			files = append(files, entry)
			continue
		}
		entry.Blob = hash
		entry.Bytes = len(content)
		files = append(files, entry)
	}
	if len(files) == 0 {
		return CheckpointPayload{}, false
	}
	return CheckpointPayload{Tool: tool, Files: files}, true
}

func (store *Store) writeBlob(sessionID string, content []byte) (string, error) {
	sum := sha256.Sum256(content)
	hash := hex.EncodeToString(sum[:])
	dir := store.blobsDir(sessionID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create checkpoint blob dir: %w", err)
	}
	path := store.blobPath(sessionID, hash)
	if _, err := os.Stat(path); err == nil {
		return hash, nil
	}
	if err := store.writeFileAtomicSync(path, content, 0o600); err != nil {
		return "", fmt.Errorf("write checkpoint blob: %w", err)
	}
	return hash, nil
}

func (store *Store) copyBlobs(srcSessionID, dstSessionID string) error {
	srcDir := store.blobsDir(srcSessionID)
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read checkpoint blobs: %w", err)
	}
	dstDir := store.blobsDir(dstSessionID)
	madeDir := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		dstPath := store.blobPath(dstSessionID, entry.Name())
		if _, err := os.Stat(dstPath); err == nil {
			continue
		}
		content, err := os.ReadFile(store.blobPath(srcSessionID, entry.Name()))
		if err != nil {
			return fmt.Errorf("read checkpoint blob %s: %w", entry.Name(), err)
		}
		if !madeDir {
			if err := os.MkdirAll(dstDir, 0o700); err != nil {
				return fmt.Errorf("create checkpoint blob dir: %w", err)
			}
			madeDir = true
		}
		if err := store.writeFileAtomicSync(dstPath, content, 0o600); err != nil {
			return fmt.Errorf("write checkpoint blob: %w", err)
		}
	}
	return nil
}

func (store *Store) readBlob(sessionID, hash string) ([]byte, error) {
	content, err := os.ReadFile(store.blobPath(sessionID, hash))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(content)
	if got := hex.EncodeToString(sum[:]); got != hash {
		return nil, fmt.Errorf("checkpoint blob %s failed integrity check (got %s)", hash, got)
	}
	return content, nil
}

func (store *Store) pruneOrphanBlobsLocked(sessionID string) (int, error) {
	referenced, err := store.referencedBlobs(sessionID)
	if err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(store.blobsDir(sessionID))
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || referenced[e.Name()] {
			continue
		}
		if err := os.Remove(store.blobPath(sessionID, e.Name())); err == nil {
			removed++
		}
	}
	return removed, nil
}

func (store *Store) referencedBlobs(sessionID string) (map[string]bool, error) {
	events, err := store.ReadEvents(sessionID)
	if err != nil {
		return nil, err
	}
	refs := map[string]bool{}
	for _, ev := range events {
		if ev.Type != EventSessionCheckpoint {
			continue
		}
		var payload CheckpointPayload
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			continue
		}
		for _, f := range payload.Files {
			if f.Blob != "" {
				refs[f.Blob] = true
			}
		}
	}
	return refs, nil
}

func (store *Store) sortedCheckpointsAfter(sessionID string, targetSeq int) ([]Event, error) {
	events, err := store.ReadEvents(sessionID)
	if err != nil {
		return nil, err
	}
	var checkpoints []Event
	for _, ev := range events {
		if ev.Type == EventSessionCheckpoint && ev.Sequence > targetSeq {
			checkpoints = append(checkpoints, ev)
		}
	}
	sort.Slice(checkpoints, func(i, j int) bool {
		return checkpoints[i].Sequence > checkpoints[j].Sequence
	})
	return checkpoints, nil
}
