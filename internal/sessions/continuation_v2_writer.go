package sessions

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const (
	continuationV2MaxDeltaLines             = 512
	continuationV2MaxDeltaBaseBytesMultiple = 1
)

type continuationV2WriteState struct {
	generation  string
	messages    []qgruntime.Message
	eventSeq    int
	baseBytes   int64
	deltaBytes  int64
	deltaLines  int
	modelID     string
	provider    string
	effort      string
	goalKey     string
	runID       int64
	loadedTools []string
}

func (backend *continuationStoreBackend) writeContinuationV2Locked(snap ContinuationSnapshot, forceCheckpoint bool) error {
	if !ValidSessionID(snap.SessionID) {
		return fmt.Errorf("invalid qg session id %q", snap.SessionID)
	}
	if len(snap.Messages) == 0 {
		return fmt.Errorf("qg continuation requires messages")
	}
	if strings.TrimSpace(snap.SavedAt) == "" {
		snap.SavedAt = backend.store.timestamp()
	}
	state := backend.states[snap.SessionID]
	if forceCheckpoint || state == nil {
		return backend.writeContinuationV2CheckpointLocked(snap)
	}
	if snap.EventSeq < state.eventSeq {
		return backend.writeContinuationV2CheckpointLocked(snap)
	}
	persisted := len(state.messages)
	if len(snap.Messages) < persisted || !continuationV2MessagesEqual(state.messages, snap.Messages[:persisted]) {
		return backend.writeContinuationV2CheckpointLocked(snap)
	}
	metadata := continuationV2MetadataFromSnapshot(snap, state.generation)
	deltaMessages := []qgruntime.Message{}
	if len(snap.Messages) > persisted {
		deltaMessages = copyContinuationV2Messages(snap.Messages[persisted:])
	}
	delta := continuationV2Delta{
		continuationV2Metadata: metadata,
		From:                   persisted,
		To:                     len(snap.Messages),
		Messages:               deltaMessages,
	}
	line, err := json.Marshal(delta)
	if err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("encode qg continuation v2 delta: %w", err)
	}
	line = append(line, '\n')
	if state.deltaLines+1 > continuationV2MaxDeltaLines || state.deltaBytes+int64(len(line)) > state.baseBytes*continuationV2MaxDeltaBaseBytesMultiple {
		return backend.writeContinuationV2CheckpointLocked(snap)
	}
	matches, err := backend.store.continuationV2CommitMatches(snap.SessionID, state.generation)
	if err != nil {
		delete(backend.states, snap.SessionID)
		return err
	}
	if !matches {
		return backend.writeContinuationV2CheckpointLocked(snap)
	}
	if len(snap.Messages) == persisted && snap.EventSeq == state.eventSeq && continuationV2SameWriteMetadata(state, snap) {
		if state.deltaLines > 0 {
			if _, err := os.Stat(backend.store.continuationV2DeltasPath(snap.SessionID, state.generation)); err != nil {
				return backend.writeContinuationV2CheckpointLocked(snap)
			}
		}
		return nil
	}
	if err := backend.store.appendContinuationV2Delta(snap.SessionID, state.generation, line); err != nil {
		delete(backend.states, snap.SessionID)
		return err
	}
	state.messages = append(state.messages, deltaMessages...)
	state.eventSeq = snap.EventSeq
	state.modelID = snap.ModelID
	state.provider = snap.Provider
	state.effort = snap.ReasoningEffort
	state.goalKey = snap.GoalKey
	state.runID = snap.RunID
	state.loadedTools = append([]string(nil), snap.LoadedTools...)
	state.deltaBytes += int64(len(line))
	state.deltaLines++
	return nil
}

func continuationV2SameWriteMetadata(state *continuationV2WriteState, snap ContinuationSnapshot) bool {
	return state.modelID == snap.ModelID && state.provider == snap.Provider && state.effort == snap.ReasoningEffort && state.goalKey == snap.GoalKey && state.runID == snap.RunID && continuationV2StringSlicesEqual(state.loadedTools, snap.LoadedTools)
}

func continuationV2MetadataFromSnapshot(snap ContinuationSnapshot, generation string) continuationV2Metadata {
	return continuationV2Metadata{
		Version:         continuationV2Version,
		SessionID:       snap.SessionID,
		Generation:      generation,
		ModelID:         snap.ModelID,
		Provider:        snap.Provider,
		ReasoningEffort: snap.ReasoningEffort,
		GoalKey:         snap.GoalKey,
		EventSeq:        snap.EventSeq,
		RunID:           snap.RunID,
		LoadedTools:     append([]string(nil), snap.LoadedTools...),
		SavedAt:         snap.SavedAt,
	}
}

func (backend *continuationStoreBackend) writeContinuationV2CheckpointLocked(snap ContinuationSnapshot) error {
	generation := backend.store.newContinuationV2Generation()
	metadata := continuationV2MetadataFromSnapshot(snap, generation)
	messages := copyContinuationV2Messages(snap.Messages)
	base := continuationV2Base{continuationV2Metadata: metadata, Messages: messages}
	baseData, err := json.Marshal(base)
	if err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("encode qg continuation v2 base: %w", err)
	}
	baseData = append(baseData, '\n')
	generationDir := backend.store.continuationV2GenerationPath(snap.SessionID, generation)
	if err := os.MkdirAll(generationDir, 0o700); err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("create qg continuation v2 generation: %w", err)
	}
	if err := syncDir(filepath.Dir(generationDir)); err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("sync qg continuation v2 root: %w", err)
	}
	if err := backend.store.writeFileAtomicSync(backend.store.continuationV2BasePath(snap.SessionID, generation), baseData, 0o600); err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("write qg continuation v2 base: %w", err)
	}
	manifest := continuationV2Manifest{
		Version:    continuationV2Version,
		SessionID:  snap.SessionID,
		Generation: generation,
		BaseCount:  len(messages),
		UpdatedAt:  snap.SavedAt,
	}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("encode qg continuation v2 manifest: %w", err)
	}
	manifestData = append(manifestData, '\n')
	if err := backend.store.writeFileAtomicSync(backend.store.continuationPath(snap.SessionID), manifestData, 0o600); err != nil {
		delete(backend.states, snap.SessionID)
		return fmt.Errorf("write qg continuation v2 manifest: %w", err)
	}
	backend.states[snap.SessionID] = &continuationV2WriteState{
		generation:  generation,
		messages:    messages,
		eventSeq:    snap.EventSeq,
		baseBytes:   int64(len(baseData)),
		modelID:     snap.ModelID,
		provider:    snap.Provider,
		effort:      snap.ReasoningEffort,
		goalKey:     snap.GoalKey,
		runID:       snap.RunID,
		loadedTools: append([]string(nil), snap.LoadedTools...),
	}
	backend.store.cleanContinuationV2Generations(snap.SessionID, generation)
	return nil
}

func (store *Store) newContinuationV2Generation() string {
	var randomness [8]byte
	if _, err := rand.Read(randomness[:]); err == nil {
		return fmt.Sprintf("%d-%d-%x", time.Now().UnixNano(), store.idCounter.Add(1), randomness[:])
	}
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), store.idCounter.Add(1))
}

func (store *Store) continuationV2CommitMatches(sessionID, generation string) (bool, error) {
	data, err := os.ReadFile(store.continuationPath(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read qg continuation commit: %w", err)
	}
	var envelope struct {
		Version int `json:"v"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.Version != continuationV2Version {
		return false, nil
	}
	var manifest continuationV2Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return false, nil
	}
	if !validContinuationV2Manifest(sessionID, manifest) || manifest.Generation != generation {
		return false, nil
	}
	if _, err := os.Stat(store.continuationV2BasePath(sessionID, generation)); err != nil {
		return false, nil
	}
	return true, nil
}

func (store *Store) appendContinuationV2Delta(sessionID, generation string, line []byte) error {
	path := store.continuationV2DeltasPath(sessionID, generation)
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open qg continuation v2 deltas: %w", err)
	}
	if _, err := file.Write(line); err != nil {
		_ = file.Close()
		return fmt.Errorf("append qg continuation v2 delta: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync qg continuation v2 delta: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close qg continuation v2 delta: %w", err)
	}
	if created {
		if err := syncDir(filepath.Dir(path)); err != nil {
			return fmt.Errorf("sync qg continuation v2 generation dir: %w", err)
		}
	}
	return nil
}

func (store *Store) cleanContinuationV2Generations(sessionID, activeGeneration string) {
	root := store.continuationV2RootPath(sessionID)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	active := continuationV2GenerationPrefix + activeGeneration
	_ = os.Remove(filepath.Join(root, "manifest.json"))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), continuationV2GenerationPrefix) && entry.Name() != active {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}

func copyContinuationV2Messages(messages []qgruntime.Message) []qgruntime.Message {
	out := make([]qgruntime.Message, len(messages))
	for index, message := range messages {
		out[index] = message
		if message.ToolCalls != nil {
			out[index].ToolCalls = make([]qgruntime.ToolCall, len(message.ToolCalls))
			copy(out[index].ToolCalls, message.ToolCalls)
		}
		if message.Reasoning != nil {
			out[index].Reasoning = make([]qgruntime.ReasoningBlock, len(message.Reasoning))
			copy(out[index].Reasoning, message.Reasoning)
		}
		if message.ChangedFiles != nil {
			out[index].ChangedFiles = make([]string, len(message.ChangedFiles))
			copy(out[index].ChangedFiles, message.ChangedFiles)
		}
		if message.ClientTools != nil {
			out[index].ClientTools = make([]qgruntime.ClientToolUse, len(message.ClientTools))
			copy(out[index].ClientTools, message.ClientTools)
		}
		if message.Images != nil {
			out[index].Images = make([]qgruntime.ImageBlock, len(message.Images))
			for imageIndex, image := range message.Images {
				out[index].Images[imageIndex] = image
				if image.Data != nil {
					out[index].Images[imageIndex].Data = make([]byte, len(image.Data))
					copy(out[index].Images[imageIndex].Data, image.Data)
				}
			}
		}
	}
	return out
}

func continuationV2MessagesEqual(left, right []qgruntime.Message) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !continuationV2MessageEqual(left[index], right[index]) {
			return false
		}
	}
	return true
}

func continuationV2MessageEqual(left, right qgruntime.Message) bool {
	if left.Role != right.Role || left.Content != right.Content || left.ToolCallID != right.ToolCallID || left.ToolCallProviderID != right.ToolCallProviderID || left.IsError != right.IsError {
		return false
	}
	if !continuationV2ToolCallsEqual(left.ToolCalls, right.ToolCalls) {
		return false
	}
	if !continuationV2StringSlicesEqual(left.ChangedFiles, right.ChangedFiles) {
		return false
	}
	if (left.ClientTools == nil) != (right.ClientTools == nil) || len(left.ClientTools) != len(right.ClientTools) {
		return false
	}
	for index := range left.ClientTools {
		if left.ClientTools[index] != right.ClientTools[index] {
			return false
		}
	}
	if !continuationV2ImagesEqual(left.Images, right.Images) {
		return false
	}
	return continuationV2ReasoningEqual(left.Reasoning, right.Reasoning)
}

func continuationV2ToolCallsEqual(left, right []qgruntime.ToolCall) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func continuationV2StringSlicesEqual(left, right []string) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func continuationV2ImagesEqual(left, right []qgruntime.ImageBlock) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].MediaType != right[index].MediaType {
			return false
		}
		if (left[index].Data == nil) != (right[index].Data == nil) || !bytes.Equal(left[index].Data, right[index].Data) {
			return false
		}
	}
	return true
}

func continuationV2ReasoningEqual(left, right []qgruntime.ReasoningBlock) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
