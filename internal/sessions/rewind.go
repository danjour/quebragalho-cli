package sessions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
)

type RestoreReport struct {
	TargetSequence int      `json:"targetSequence"`
	FilesRestored  int      `json:"filesRestored"`
	FilesDeleted   int      `json:"filesDeleted"`
	Skipped        []string `json:"skipped,omitempty"`
}

type RewindMarker struct {
	TargetSequence int           `json:"targetSequence"`
	Report         RestoreReport `json:"report"`
}

func (store *Store) RestoreToSequence(sessionID, workspaceRoot string, targetSeq int) (RestoreReport, error) {
	report := RestoreReport{TargetSequence: targetSeq}
	if !ValidSessionID(sessionID) {
		return report, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return report, err
	}
	defer unlock()
	return store.restoreToSequenceLocked(sessionID, workspaceRoot, targetSeq)
}

func (store *Store) restoreToSequenceLocked(sessionID, workspaceRoot string, targetSeq int) (RestoreReport, error) {
	report := RestoreReport{TargetSequence: targetSeq}
	checkpoints, err := store.sortedCheckpointsAfter(sessionID, targetSeq)
	if err != nil {
		return report, err
	}
	restored := map[string]bool{}
	for i := len(checkpoints) - 1; i >= 0; i-- {
		ev := checkpoints[i]
		var payload CheckpointPayload
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return report, fmt.Errorf("decode checkpoint payload seq %d: %w", ev.Sequence, err)
		}
		for _, f := range payload.Files {
			abs, ok := resolveWithinWorkspace(workspaceRoot, f.Path)

			key := f.Path
			if ok {
				key = abs
			}
			if restored[key] {
				continue
			}
			restored[key] = true

			if !ok {
				report.Skipped = append(report.Skipped, f.Path)
				continue
			}
			_, action := transitionCheckpointFile(f)
			switch action {
			case actionSkip:
				report.Skipped = append(report.Skipped, f.Path)
			case actionDeleteAbsent:
				if err := os.Remove(abs); err == nil || os.IsNotExist(err) {
					report.FilesDeleted++
				} else {
					report.Skipped = append(report.Skipped, f.Path)
				}
			case actionRestoreBlob:
				content, rerr := store.readBlob(sessionID, f.Blob)
				if rerr != nil {
					report.Skipped = append(report.Skipped, f.Path)
					continue
				}
				if err := store.writeFileAtomic(abs, content, f.Mode); err != nil {
					report.Skipped = append(report.Skipped, f.Path)
					continue
				}
				report.FilesRestored++
			default:
				report.Skipped = append(report.Skipped, f.Path)
			}
		}
	}
	return report, nil
}

func resolveWithinWorkspace(root, rel string) (string, bool) {
	cleanRoot, err := filepath.EvalSymlinks(filepath.Clean(root))
	if err != nil {
		return "", false
	}

	abs := filepath.Join(cleanRoot, rel)

	existing := abs
	missingSegments := []string{}
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		} else if os.IsNotExist(err) {
			parent := filepath.Dir(existing)
			if parent == existing {
				return "", false
			}
			missingSegments = append([]string{filepath.Base(existing)}, missingSegments...)
			existing = parent
			continue
		} else {
			return "", false
		}
	}

	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", false
	}
	for _, segment := range missingSegments {
		resolved = filepath.Join(resolved, segment)
	}

	within, err := filepath.Rel(cleanRoot, resolved)
	if err != nil {
		return "", false
	}
	if within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) || filepath.IsAbs(within) {
		return "", false
	}
	return resolved, true
}

func (store *Store) TruncateEvents(sessionID string, keepThroughSequence int) error {
	if !ValidSessionID(sessionID) {
		return fmt.Errorf("invalid qg session id %q", sessionID)
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return err
	}
	defer unlock()
	return store.truncateEventsLocked(sessionID, keepThroughSequence, false)
}

func (store *Store) ReplaceTailEvents(sessionID string, keepThroughSequence int, inputs []AppendEventInput) ([]Event, error) {
	if !ValidSessionID(sessionID) {
		return nil, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	prepared, err := prepareAppendEventInputs(inputs)
	if err != nil {
		return nil, err
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return store.replaceTailEventsLocked(sessionID, keepThroughSequence, prepared)
}

func (store *Store) replaceTailEventsLocked(sessionID string, keepThroughSequence int, prepared []preparedAppendEvent) ([]Event, error) {
	events, err := store.ReadEvents(sessionID)
	if err != nil {
		return nil, err
	}
	session, err := store.readMetadata(sessionID)
	if err != nil {
		return nil, err
	}
	var lines [][]byte
	head := deriveTruncateHead(events, keepThroughSequence)
	nextSequence := head.eventCount + 1
	for _, ev := range events {
		if ev.Sequence > keepThroughSequence {
			continue
		}
		data, err := json.Marshal(ev)
		if err != nil {
			return nil, fmt.Errorf("encode kept event: %w", err)
		}
		lines = append(lines, data)
	}
	appended := make([]Event, 0, len(prepared))
	for index, input := range prepared {
		ev := Event{
			ID:        fmt.Sprintf("%s:%d", sessionID, nextSequence+index),
			SessionID: sessionID,
			Sequence:  nextSequence + index,
			Type:      input.Type,
			CreatedAt: store.timestamp(),
			Payload:   input.Payload,
		}
		data, err := json.Marshal(ev)
		if err != nil {
			return nil, fmt.Errorf("encode qg session event: %w", err)
		}
		lines = append(lines, data)
		appended = append(appended, ev)
	}
	var encoded []byte
	if len(lines) > 0 {
		encoded = append(bytes.Join(lines, []byte{'\n'}), '\n')
	}
	path := store.eventsPath(sessionID)
	if err := store.writeFileAtomicSync(path, encoded, 0o600); err != nil {
		return nil, fmt.Errorf("write replaced events: %w", err)
	}
	session.EventCount = head.eventCount
	session.LastEventType = head.lastEventType
	if len(appended) > 0 {
		last := appended[len(appended)-1]
		session.EventCount = last.Sequence
		session.LastEventType = last.Type
		session.UpdatedAt = last.CreatedAt
	} else {
		session.UpdatedAt = store.timestamp()
	}
	if err := store.writeMetadata(session); err != nil {
		return nil, err
	}
	return appended, nil
}

type truncateHead struct {
	eventCount    int
	lastEventType EventType
}

func deriveTruncateHead(events []Event, keepThroughSequence int) truncateHead {
	var head truncateHead
	for _, ev := range events {
		if ev.Sequence > keepThroughSequence {
			continue
		}
		if ev.Sequence > head.eventCount {
			head.eventCount = ev.Sequence
			head.lastEventType = ev.Type
		}
	}
	return head
}

func (store *Store) truncateEventsLocked(sessionID string, keepThroughSequence int, preserveSequenceFloor bool) error {
	events, err := store.ReadEvents(sessionID)
	if err != nil {
		return err
	}
	session, err := store.readMetadata(sessionID)
	if err != nil {
		return err
	}
	highWater := session.EventCount
	for _, ev := range events {
		if ev.Sequence > highWater {
			highWater = ev.Sequence
		}
	}
	if preserveSequenceFloor && highWater > session.EventCount {
		session.EventCount = highWater
		if err := store.writeMetadata(session); err != nil {
			return err
		}
	}
	var kept [][]byte
	head := deriveTruncateHead(events, keepThroughSequence)
	for _, ev := range events {
		if ev.Sequence > keepThroughSequence {
			continue
		}
		data, err := json.Marshal(ev)
		if err != nil {
			return fmt.Errorf("encode kept event: %w", err)
		}
		kept = append(kept, data)
	}
	var encoded []byte
	if len(kept) > 0 {
		encoded = append(bytes.Join(kept, []byte{'\n'}), '\n')
	}
	path := store.eventsPath(sessionID)
	if err := store.writeFileAtomicSync(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write truncated events: %w", err)
	}
	session.EventCount = head.eventCount
	if preserveSequenceFloor && highWater > session.EventCount {
		session.EventCount = highWater
	}
	session.LastEventType = head.lastEventType
	session.UpdatedAt = store.timestamp()
	return store.writeMetadata(session)
}

func (store *Store) ApplyRewind(sessionID, workspaceRoot string, targetSeq int) (RestoreReport, error) {
	if !ValidSessionID(sessionID) {
		return RestoreReport{TargetSequence: targetSeq}, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	unlock, err := store.lockSession(sessionID)
	if err != nil {
		return RestoreReport{TargetSequence: targetSeq}, err
	}
	defer unlock()

	report, err := store.restoreToSequenceLocked(sessionID, workspaceRoot, targetSeq)
	if err != nil {
		return report, err
	}
	if err := store.truncateEventsLocked(sessionID, targetSeq, true); err != nil {
		return report, err
	}
	_, _ = store.pruneOrphanBlobsLocked(sessionID)
	if _, err := store.appendEventLocked(sessionID, AppendEventInput{
		Type:    EventSessionRewind,
		Payload: RewindMarker{TargetSequence: targetSeq, Report: report},
	}); err != nil {
		return report, err
	}
	return report, nil
}

func (store *Store) writeFileAtomic(path string, content []byte, mode uint32) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if mode != 0 {
		perm = os.FileMode(mode).Perm()
	} else if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	tmp := fmt.Sprintf("%s.qg-restore-tmp-%d", path, store.idCounter.Add(1))
	if err := writeFileSync(tmp, content, perm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := fsutil.RenameWithRetry(tmp, path, nil); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDir(filepath.Dir(path))
}
