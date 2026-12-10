package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ContinuationBackend interface {
	Write(snap ContinuationSnapshot) error
	Rewrite(snap ContinuationSnapshot) error
	Read(sessionID string) (*ContinuationSnapshot, error)
	Invalidate(sessionID string) error
}

type continuationV1Backend struct {
	store *Store
}

func (store *Store) Continuations() ContinuationBackend {
	if store == nil {
		return nil
	}
	if store.continuations != nil {
		return store.continuations
	}
	return &continuationV1Backend{store: store}
}

func (store *Store) continuationPath(sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), ContinuationFile)
}

func (store *Store) WriteContinuation(snap ContinuationSnapshot) error {
	return store.Continuations().Write(snap)
}

func (store *Store) ReadContinuation(sessionID string) (*ContinuationSnapshot, error) {
	return store.Continuations().Read(sessionID)
}

func (store *Store) InvalidateContinuation(sessionID string) error {
	return store.Continuations().Invalidate(sessionID)
}

func (backend *continuationV1Backend) Write(snap ContinuationSnapshot) error {
	if !ValidSessionID(snap.SessionID) {
		return fmt.Errorf("invalid qg session id %q", snap.SessionID)
	}
	if len(snap.Messages) == 0 {
		return fmt.Errorf("qg continuation requires messages")
	}
	snap.Version = continuationVersion
	if strings.TrimSpace(snap.SavedAt) == "" {
		snap.SavedAt = backend.store.timestamp()
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("encode qg continuation: %w", err)
	}
	data = append(data, '\n')
	path := backend.store.continuationPath(snap.SessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create qg session dir: %w", err)
	}
	if err := backend.store.writeFileAtomicSync(path, data, 0o600); err != nil {
		return fmt.Errorf("write qg continuation: %w", err)
	}
	return nil
}

func (backend *continuationV1Backend) Rewrite(snap ContinuationSnapshot) error {
	return backend.Write(snap)
}

func (backend *continuationV1Backend) Read(sessionID string) (*ContinuationSnapshot, error) {
	if !ValidSessionID(sessionID) {
		return nil, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	data, err := os.ReadFile(backend.store.continuationPath(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var snap ContinuationSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("invalid qg continuation %s: %w", sessionID, err)
	}
	if err := ValidateContinuationSnapshot(sessionID, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (backend *continuationV1Backend) Invalidate(sessionID string) error {
	if !ValidSessionID(sessionID) {
		return fmt.Errorf("invalid qg session id %q", sessionID)
	}
	err := os.Remove(backend.store.continuationPath(sessionID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
