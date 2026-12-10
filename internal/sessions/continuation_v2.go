package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const (
	continuationV2Version          = 2
	continuationV2DirName          = "continuation"
	continuationV2ManifestFile     = "manifest.json"
	continuationV2BaseFile         = "base.json"
	continuationV2DeltasFile       = "deltas.jsonl"
	continuationV2GenerationPrefix = "gen-"
)

type continuationV2Manifest struct {
	Version    int    `json:"v"`
	SessionID  string `json:"sessionId"`
	Generation string `json:"generation"`
	BaseCount  int    `json:"baseCount"`
	UpdatedAt  string `json:"updatedAt"`
}

type continuationV2Metadata struct {
	Version         int      `json:"v"`
	SessionID       string   `json:"sessionId"`
	Generation      string   `json:"generation"`
	ModelID         string   `json:"modelId"`
	Provider        string   `json:"provider,omitempty"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	GoalKey         string   `json:"goalKey,omitempty"`
	EventSeq        int      `json:"eventSeq"`
	RunID           int64    `json:"runId,omitempty"`
	LoadedTools     []string `json:"loadedTools,omitempty"`
	SavedAt         string   `json:"savedAt"`
}

type continuationV2Base struct {
	continuationV2Metadata
	Messages []qgruntime.Message `json:"messages"`
}

type continuationV2Delta struct {
	continuationV2Metadata
	From     int                 `json:"from"`
	To       int                 `json:"to"`
	Messages []qgruntime.Message `json:"messages"`
}

func (store *Store) continuationV2RootPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), continuationV2DirName)
}

func (store *Store) continuationV2ManifestPath(sessionID string) string {
	return filepath.Join(store.continuationV2RootPath(sessionID), continuationV2ManifestFile)
}

func (store *Store) continuationV2GenerationPath(sessionID, generation string) string {
	return filepath.Join(store.continuationV2RootPath(sessionID), continuationV2GenerationPrefix+generation)
}

func (store *Store) continuationV2BasePath(sessionID, generation string) string {
	return filepath.Join(store.continuationV2GenerationPath(sessionID, generation), continuationV2BaseFile)
}

func (store *Store) continuationV2DeltasPath(sessionID, generation string) string {
	return filepath.Join(store.continuationV2GenerationPath(sessionID, generation), continuationV2DeltasFile)
}

func (store *Store) readContinuationV2(sessionID string) (*ContinuationSnapshot, bool, error) {
	manifestData, err := os.ReadFile(store.continuationV2ManifestPath(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, true, fmt.Errorf("read qg continuation v2 manifest: %w", err)
	}
	var manifest continuationV2Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, true, nil
	}
	if !validContinuationV2Manifest(sessionID, manifest) {
		return nil, true, nil
	}
	baseData, err := os.ReadFile(store.continuationV2BasePath(sessionID, manifest.Generation))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, true, nil
		}
		return nil, true, fmt.Errorf("read qg continuation v2 base: %w", err)
	}
	var base continuationV2Base
	if err := json.Unmarshal(baseData, &base); err != nil {
		return nil, true, nil
	}
	if !validContinuationV2Metadata(sessionID, manifest.Generation, base.continuationV2Metadata) {
		return nil, true, nil
	}
	if len(base.Messages) != manifest.BaseCount {
		return nil, true, nil
	}
	deltas, valid, err := readContinuationV2Deltas(store.continuationV2DeltasPath(sessionID, manifest.Generation))
	if err != nil || !valid {
		return nil, true, err
	}
	messages := append([]qgruntime.Message(nil), base.Messages...)
	metadata := base.continuationV2Metadata
	count := len(base.Messages)
	eventSeq := base.EventSeq
	for _, delta := range deltas {
		if !validContinuationV2Metadata(sessionID, manifest.Generation, delta.continuationV2Metadata) {
			return nil, true, nil
		}
		if delta.From != count || delta.To <= delta.From {
			return nil, true, nil
		}
		if len(delta.Messages) != delta.To-delta.From {
			return nil, true, nil
		}
		if delta.EventSeq < eventSeq {
			return nil, true, nil
		}
		messages = append(messages, delta.Messages...)
		count = delta.To
		eventSeq = delta.EventSeq
		metadata = delta.continuationV2Metadata
	}
	snap := &ContinuationSnapshot{
		Version:         continuationVersion,
		SessionID:       sessionID,
		ModelID:         metadata.ModelID,
		Provider:        metadata.Provider,
		ReasoningEffort: metadata.ReasoningEffort,
		GoalKey:         metadata.GoalKey,
		EventSeq:        metadata.EventSeq,
		RunID:           metadata.RunID,
		Messages:        messages,
		LoadedTools:     append([]string(nil), metadata.LoadedTools...),
		SavedAt:         metadata.SavedAt,
	}
	if err := ValidateContinuationSnapshot(sessionID, snap); err != nil {
		return nil, true, nil
	}
	return snap, true, nil
}

func validContinuationV2Manifest(sessionID string, manifest continuationV2Manifest) bool {
	return manifest.Version == continuationV2Version &&
		manifest.SessionID == sessionID &&
		validContinuationV2Generation(manifest.Generation) &&
		manifest.BaseCount > 0
}

func validContinuationV2Metadata(sessionID, generation string, metadata continuationV2Metadata) bool {
	return metadata.Version == continuationV2Version &&
		metadata.SessionID == sessionID &&
		metadata.Generation == generation &&
		metadata.EventSeq >= 0
}

func validContinuationV2Generation(generation string) bool {
	if generation == "" || len(generation) > 128 {
		return false
	}
	for index := 0; index < len(generation); index++ {
		char := generation[index]
		alnum := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
		if alnum || index > 0 && (char == '_' || char == '-') {
			continue
		}
		return false
	}
	return true
}

func readContinuationV2Deltas(path string) ([]continuationV2Delta, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("read qg continuation v2 deltas: %w", err)
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	deltas := []continuationV2Delta{}
	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, false, fmt.Errorf("read qg continuation v2 deltas: %w", readErr)
		}
		if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				var delta continuationV2Delta
				if err := json.Unmarshal(line, &delta); err != nil {
					torn, tailErr := invalidEventLineIsTornTail(reader, readErr)
					if tailErr != nil {
						return nil, false, fmt.Errorf("read qg continuation v2 deltas: %w", tailErr)
					}
					if torn {
						return deltas, true, nil
					}
					return nil, false, nil
				}
				deltas = append(deltas, delta)
			}
		}
		if errors.Is(readErr, io.EOF) {
			return deltas, true, nil
		}
	}
}
