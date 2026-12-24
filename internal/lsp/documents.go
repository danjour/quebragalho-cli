package lsp

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

const maxOpenFiles = 8

type lspServer interface {
	Client() *Client
	Shutdown(ctx context.Context) error
}

type session struct {
	server       lspServer
	client       *Client
	catchUpGrace time.Duration

	usedAt time.Time // guarded by Manager.mu

	syncMu sync.Mutex

	mu          sync.Mutex
	open        map[string]bool
	versions    map[string]int
	diagnostics map[string][]Diagnostic
	lastPublish map[string]time.Time
	publishSeq  map[string]int64
	lastUsed    map[string]time.Time
	holds       map[string]int
	waiters     map[string][]chan struct{}
}

func newSession(server lspServer) *session {
	s := &session{
		server:       server,
		client:       server.Client(),
		catchUpGrace: notificationCatchUpGrace,

		open:        map[string]bool{},
		versions:    map[string]int{},
		diagnostics: map[string][]Diagnostic{},
		lastPublish: map[string]time.Time{},
		publishSeq:  map[string]int64{},
		lastUsed:    map[string]time.Time{},
		holds:       map[string]int{},
		waiters:     map[string][]chan struct{}{},
	}
	s.client.SetNotificationHandler(s.handleNotification)
	return s
}

func (s *session) handleNotification(method string, params json.RawMessage, seq int64) {
	if method != "textDocument/publishDiagnostics" {
		return
	}
	var payload PublishDiagnosticsParams
	if err := json.Unmarshal(params, &payload); err != nil {
		return
	}
	s.mu.Lock()
	if payload.Version > 0 && s.versions[payload.URI] > payload.Version {
		s.mu.Unlock()
		return
	}
	s.diagnostics[payload.URI] = payload.Diagnostics
	s.lastPublish[payload.URI] = time.Now()
	s.publishSeq[payload.URI] = seq
	waiters := s.waiters[payload.URI]
	delete(s.waiters, payload.URI)
	s.mu.Unlock()
	for _, ch := range waiters {
		close(ch)
	}
}

// hold pins uri against LRU eviction until the caller finishes using it.
func (s *session) hold(uri string) func() {
	s.mu.Lock()
	s.holds[uri]++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		if s.holds[uri] <= 1 {
			delete(s.holds, uri)
		} else {
			s.holds[uri]--
		}
		s.mu.Unlock()
	}
}

func (s *session) sync(ctx context.Context, absPath, languageID, text string) error {
	uri := PathToURI(absPath)
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	s.mu.Lock()
	first := !s.open[uri]
	nextVersion := 1
	if !first {
		nextVersion = s.versions[uri] + 1
	} else {
		// Drop any stale publish emitted after a prior didClose before reopening.
		delete(s.diagnostics, uri)
		delete(s.lastPublish, uri)
		delete(s.publishSeq, uri)
	}
	s.mu.Unlock()

	var err error
	if first {
		// Evict before opening: gopls prioritizes the latest change, so a
		// trailing didClose delays diagnostics for the new file by ~1s.
		s.closeLeastRecent(ctx)
		err = s.client.Notify(ctx, "textDocument/didOpen", map[string]any{
			"textDocument": TextDocumentItem{URI: uri, LanguageID: languageID, Version: nextVersion, Text: text},
		})
	} else {
		err = s.client.Notify(ctx, "textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": nextVersion},
			"contentChanges": []any{map[string]any{"text": text}},
		})
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.open[uri] = true
	s.versions[uri] = nextVersion
	s.lastUsed[uri] = time.Now()
	s.mu.Unlock()
	return nil
}

func (s *session) closeLeastRecent(ctx context.Context) {
	for {
		s.mu.Lock()
		if len(s.open) < maxOpenFiles {
			s.mu.Unlock()
			return
		}
		var victim string
		var oldest time.Time
		for uri := range s.open {
			if s.holds[uri] > 0 {
				continue
			}
			used := s.lastUsed[uri]
			if victim == "" || used.Before(oldest) || (used.Equal(oldest) && uri < victim) {
				victim = uri
				oldest = used
			}
		}
		if victim == "" {
			s.mu.Unlock()
			return
		}
		delete(s.open, victim)
		delete(s.versions, victim)
		delete(s.diagnostics, victim)
		delete(s.lastPublish, victim)
		delete(s.publishSeq, victim)
		delete(s.lastUsed, victim)
		s.mu.Unlock()

		_ = s.client.Notify(ctx, "textDocument/didClose", map[string]any{
			"textDocument": map[string]any{"uri": victim},
		})
	}
}

func (s *session) diagnosticsFor(uri string) []Diagnostic {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Diagnostic(nil), s.diagnostics[uri]...)
}

func (s *session) publishBaseline() int64 {
	return s.client.ReceiptSeq()
}

const notificationCatchUpGrace = 50 * time.Millisecond

func (s *session) waitForDiagnostics(ctx context.Context, uri string, debounce time.Duration, baseline int64) bool {
	for {
		s.mu.Lock()
		ch := make(chan struct{})
		s.waiters[uri] = append(s.waiters[uri], ch)
		seq := s.publishSeq[uri]
		last := s.lastPublish[uri]
		s.mu.Unlock()

		if seq <= baseline {
			select {
			case <-ctx.Done():
				s.cancelWaiter(uri, ch)
				return s.freshAfterCatchUp(uri, baseline)
			case <-s.client.closed:
				s.cancelWaiter(uri, ch)
				return s.freshAfterCatchUp(uri, baseline)
			case <-ch:
				continue
			}
		}

		remaining := debounce - time.Since(last)
		if remaining <= 0 {
			s.cancelWaiter(uri, ch)
			s.catchUpNotifications()
			return true
		}
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			s.cancelWaiter(uri, ch)
			s.catchUpNotifications()
			return true
		case <-s.client.closed:
			timer.Stop()
			s.cancelWaiter(uri, ch)
			s.catchUpNotifications()
			return true
		case <-ch:
			timer.Stop()
			continue
		case <-timer.C:
			s.cancelWaiter(uri, ch)
			s.catchUpNotifications()
			return true
		}
	}
}

func (s *session) freshAfterCatchUp(uri string, baseline int64) bool {
	s.catchUpNotifications()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publishSeq[uri] > baseline
}

func (s *session) catchUpNotifications() {
	drained := s.client.notificationsDone()
	if drained == nil {
		return
	}
	if s.client.IsClosed() {
		<-drained
		return
	}
	timer := time.NewTimer(s.catchUpGrace)
	defer timer.Stop()
	for {
		handled, advanced := s.client.handledThrough()
		if handled >= s.client.acceptedNotificationSeq() {
			return
		}
		select {
		case <-advanced:
		case <-drained:
			return
		case <-timer.C:
			return
		}
	}
}

func (s *session) cancelWaiter(uri string, target chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.waiters[uri]
	for i, ch := range list {
		if ch == target {
			s.waiters[uri] = append(list[:i], list[i+1:]...)
			return
		}
	}
}
