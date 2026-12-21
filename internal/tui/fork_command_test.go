package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func forkTestModel(t *testing.T) (model, *sessions.Store, sessions.Metadata) {
	t.Helper()
	store := testSessionStore(t)
	cwd := t.TempDir()
	parent, err := store.Create(sessions.CreateInput{
		Title:           "Parent session",
		Cwd:             cwd,
		ModelID:         "gpt-5",
		Provider:        "openai",
		ReasoningEffort: string(modelregistry.ReasoningEffortMedium),
	})
	if err != nil {
		t.Fatalf("create parent session: %v", err)
	}
	ev1, err := store.AppendEvent(parent.SessionID, sessions.AppendEventInput{
		Type:    sessions.EventMessage,
		Payload: map[string]any{"role": "user", "content": "hello from parent"},
	})
	if err != nil {
		t.Fatalf("append user event: %v", err)
	}
	ev2, err := store.AppendEvent(parent.SessionID, sessions.AppendEventInput{
		Type:    sessions.EventMessage,
		Payload: map[string]any{"role": "assistant", "content": "answer from parent"},
	})
	if err != nil {
		t.Fatalf("append assistant event: %v", err)
	}
	reloaded, err := store.Get(parent.SessionID)
	if err != nil || reloaded == nil {
		t.Fatalf("reload parent session: %v", err)
	}
	lock, err := store.TryAcquireSessionLock(parent.SessionID)
	if err != nil {
		t.Fatalf("acquire parent session lock: %v", err)
	}
	t.Cleanup(func() {
		lock.Release()
	})
	m := newModel(context.Background(), Options{
		SessionStore:    store,
		Cwd:             cwd,
		ModelName:       "gpt-5",
		ProviderName:    "openai",
		ReasoningEffort: modelregistry.ReasoningEffortMedium,
	})
	m.activeSession = *reloaded
	m.sessionEvents = []sessions.Event{ev1, ev2}
	m.sessionLock = lock
	return m, store, *reloaded
}

func TestForkCommandCreatesForkAndPreservesParent(t *testing.T) {
	m, store, parent := forkTestModel(t)
	parentEventsBefore, err := store.ReadEvents(parent.SessionID)
	if err != nil {
		t.Fatalf("read parent events before fork: %v", err)
	}

	m.input.SetValue("/fork")
	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	t.Cleanup(func() {
		next.releaseSessionLock()
	})
	if cmd != nil {
		t.Fatal("/fork must not start an agent or background command")
	}

	forkID := next.activeSession.SessionID
	if forkID == "" || forkID == parent.SessionID {
		t.Fatalf("activeSession.SessionID = %q, want new fork ID distinct from %q", forkID, parent.SessionID)
	}
	if next.activeSession.SessionKind != sessions.SessionKindFork {
		t.Fatalf("activeSession.SessionKind = %q, want %q", next.activeSession.SessionKind, sessions.SessionKindFork)
	}
	if next.activeSession.ParentSessionID != parent.SessionID {
		t.Fatalf("activeSession.ParentSessionID = %q, want %q", next.activeSession.ParentSessionID, parent.SessionID)
	}
	if next.activeSession.Title != "Parent session (fork)" {
		t.Fatalf("activeSession.Title = %q, want %q", next.activeSession.Title, "Parent session (fork)")
	}
	if next.sessionLock == nil || next.sessionLock.SessionID() != forkID {
		t.Fatalf("expected session lock on fork %q, got %v", forkID, next.sessionLock)
	}

	storedFork, err := store.Get(forkID)
	if err != nil || storedFork == nil {
		t.Fatalf("get stored fork: %v", err)
	}
	if storedFork.ParentSessionID != parent.SessionID {
		t.Fatalf("storedFork.ParentSessionID = %q, want %q", storedFork.ParentSessionID, parent.SessionID)
	}

	parentEventsAfter, err := store.ReadEvents(parent.SessionID)
	if err != nil {
		t.Fatalf("read parent events after fork: %v", err)
	}
	if len(parentEventsAfter) != len(parentEventsBefore) {
		t.Fatalf("parent event count changed: got %d, want %d", len(parentEventsAfter), len(parentEventsBefore))
	}
	for i := range parentEventsBefore {
		if parentEventsAfter[i].ID != parentEventsBefore[i].ID || string(parentEventsAfter[i].Payload) != string(parentEventsBefore[i].Payload) {
			t.Fatalf("parent event %d mutated: got %#v, want %#v", i, parentEventsAfter[i], parentEventsBefore[i])
		}
	}

	if !transcriptContains(next.transcript, "hello from parent") || !transcriptContains(next.transcript, "answer from parent") {
		t.Fatalf("forked transcript missing parent messages: %#v", next.transcript)
	}
	wantConfirm := i18n.T(i18n.KeyTUISessionForkSuccess, forkID, parent.SessionID)
	if !transcriptContains(next.transcript, wantConfirm) {
		t.Fatalf("forked transcript missing confirmation %q: %#v", wantConfirm, next.transcript)
	}

	if next.continuation.sessionID != forkID {
		t.Fatalf("continuation.sessionID = %q, want %q", next.continuation.sessionID, forkID)
	}
	if len(next.continuation.messages) < 2 {
		t.Fatalf("expected continuation messages to be preserved, got %#v", next.continuation.messages)
	}
	foundUser := false
	foundAssistant := false
	for _, msg := range next.continuation.messages {
		if strings.Contains(msg.Content, "hello from parent") {
			foundUser = true
		}
		if strings.Contains(msg.Content, "answer from parent") {
			foundAssistant = true
		}
	}
	if !foundUser || !foundAssistant {
		t.Fatalf("continuation missing parent history: %#v", next.continuation.messages)
	}
}

func TestForkCommandCustomTitle(t *testing.T) {
	m, store, parent := forkTestModel(t)
	m.input.SetValue("/fork   custom title  ")

	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	t.Cleanup(func() {
		next.releaseSessionLock()
	})
	if cmd != nil {
		t.Fatal("/fork must not start an agent or background command")
	}
	if next.activeSession.SessionID == parent.SessionID {
		t.Fatal("expected active session to switch to new fork")
	}
	if next.activeSession.Title != "custom title" {
		t.Fatalf("activeSession.Title = %q, want %q", next.activeSession.Title, "custom title")
	}
	stored, err := store.Get(next.activeSession.SessionID)
	if err != nil || stored == nil {
		t.Fatalf("get stored fork: %v", err)
	}
	if stored.Title != "custom title" {
		t.Fatalf("stored.Title = %q, want %q", stored.Title, "custom title")
	}
	if !next.titledSessions[next.activeSession.SessionID] {
		t.Fatal("expected custom fork title to mark session as manually titled")
	}
}

func TestForkCommandGuards(t *testing.T) {
	t.Run("rejects while pending", func(t *testing.T) {
		m, store, parent := forkTestModel(t)
		m.pending = true

		updated, cmd := m.dispatchCommand(parseCommand("/fork"))
		next := updated.(model)
		if cmd != nil {
			t.Fatal("expected nil cmd when blocked")
		}
		if next.activeSession.SessionID != parent.SessionID {
			t.Fatalf("activeSession changed while pending: %q", next.activeSession.SessionID)
		}
		if !transcriptContains(next.transcript, i18n.T(i18n.KeyTUISessionForkBusy)) {
			t.Fatalf("missing busy guard notice: %#v", next.transcript)
		}
		metas, err := store.ListResumable()
		if err != nil {
			t.Fatalf("list sessions: %v", err)
		}
		if len(metas) != 1 {
			t.Fatalf("expected no fork created, got %d sessions", len(metas))
		}
	})

	t.Run("rejects while compacting", func(t *testing.T) {
		m, store, parent := forkTestModel(t)
		m.compactInFlight = true

		updated, cmd := m.dispatchCommand(parseCommand("/fork"))
		next := updated.(model)
		if cmd != nil {
			t.Fatal("expected nil cmd when blocked")
		}
		if next.activeSession.SessionID != parent.SessionID {
			t.Fatalf("activeSession changed while compacting: %q", next.activeSession.SessionID)
		}
		if !transcriptContains(next.transcript, i18n.T(i18n.KeyTUISessionForkCompacting)) {
			t.Fatalf("missing compacting guard notice: %#v", next.transcript)
		}
		metas, err := store.ListResumable()
		if err != nil {
			t.Fatalf("list sessions: %v", err)
		}
		if len(metas) != 1 {
			t.Fatalf("expected no fork created, got %d sessions", len(metas))
		}
	})

	t.Run("rejects inside btw", func(t *testing.T) {
		m, store, parent := forkTestModel(t)
		m.btw.active = true

		updated, cmd := m.dispatchCommand(parseCommand("/fork"))
		next := updated.(model)
		if cmd != nil {
			t.Fatal("expected nil cmd when blocked")
		}
		if next.activeSession.SessionID != parent.SessionID {
			t.Fatalf("activeSession changed inside btw: %q", next.activeSession.SessionID)
		}
		if !transcriptContains(next.transcript, i18n.T(i18n.KeyTUISessionForkBTW)) {
			t.Fatalf("missing btw guard notice: %#v", next.transcript)
		}
		metas, err := store.ListResumable()
		if err != nil {
			t.Fatalf("list sessions: %v", err)
		}
		if len(metas) != 1 {
			t.Fatalf("expected no fork created, got %d sessions", len(metas))
		}
	})

	t.Run("rejects with no active session", func(t *testing.T) {
		store := testSessionStore(t)
		m := newModel(context.Background(), Options{SessionStore: store})

		updated, cmd := m.dispatchCommand(parseCommand("/fork"))
		next := updated.(model)
		if cmd != nil {
			t.Fatal("expected nil cmd when blocked")
		}
		if next.activeSession.SessionID != "" {
			t.Fatalf("expected empty active session, got %q", next.activeSession.SessionID)
		}
		if !transcriptContains(next.transcript, i18n.T(i18n.KeyTUISessionForkNoSession)) {
			t.Fatalf("missing no-session guard notice: %#v", next.transcript)
		}
	})

	t.Run("rejects with nil session store", func(t *testing.T) {
		m := newModel(context.Background(), Options{})
		m.sessionStore = nil
		m.activeSession = sessions.Metadata{SessionID: "sess_orphan"}

		updated, cmd := m.dispatchCommand(parseCommand("/fork"))
		next := updated.(model)
		if cmd != nil {
			t.Fatal("expected nil cmd when blocked")
		}
		if next.activeSession.SessionID != "sess_orphan" {
			t.Fatalf("activeSession changed with nil store: %q", next.activeSession.SessionID)
		}
		if !transcriptContains(next.transcript, i18n.T(i18n.KeyTUISessionForkNoSession)) {
			t.Fatalf("missing no-session guard notice: %#v", next.transcript)
		}
	})
}

func TestForkCommandParsingAndAutocomplete(t *testing.T) {
	parsed := parseCommand("/fork")
	if parsed.kind != commandFork || parsed.name != "/fork" || parsed.text != "" {
		t.Fatalf("parseCommand(/fork) = %#v", parsed)
	}
	parsedWithTitle := parseCommand("/fork   experiment branch  ")
	if parsedWithTitle.kind != commandFork || parsedWithTitle.name != "/fork" || parsedWithTitle.text != "experiment branch" {
		t.Fatalf("parseCommand(/fork title) = %#v", parsedWithTitle)
	}
	def, ok := resolveCommand("/fork")
	if !ok || def.kind != commandFork || def.group != commandGroupSession || def.usage != "/fork [title]" {
		t.Fatalf("resolveCommand(/fork) = %#v, ok=%v", def, ok)
	}
	if !strings.Contains(formatGroupedCommandHelp(), "/fork [title]") {
		t.Fatal("expected /fork [title] in grouped command help")
	}

	m := newModel(context.Background(), Options{})
	m = typeRunes(t, m, "/fo")
	if !m.suggestionsActive() {
		t.Fatal("expected suggestions active after typing /fo")
	}
	names := suggestionNames(m)
	if !contains(names, "/fork") {
		t.Fatalf("expected /fork in autocomplete suggestions, got %v", names)
	}
}
