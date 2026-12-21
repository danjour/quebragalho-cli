package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func createPickerSession(t *testing.T, store *sessions.Store, title string) sessions.Metadata {
	t.Helper()
	sess, err := store.Create(sessions.CreateInput{Title: title})
	if err != nil {
		t.Fatalf("Create(%q) returned error: %v", title, err)
	}
	appendTestEvent(t, store, sess.SessionID, sessions.EventMessage, map[string]any{"role": "assistant", "content": "hi"})
	return sess
}

func openResumePickerForTest(t *testing.T, store *sessions.Store) model {
	t.Helper()
	m := newModel(context.Background(), Options{SessionStore: store})
	m.input.SetValue("/resume")
	updated, _ := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	if next.picker == nil || next.picker.kind != pickerSession {
		t.Fatalf("expected /resume to open the session picker, got %#v", next.picker)
	}
	return next
}

func pickerSessionIDAt(m model, index int) string {
	if index < 0 || index >= len(m.picker.items) {
		return ""
	}
	return m.picker.items[index].Value
}

func TestSessionPickerCtrlDConfirmCancelAndDelete(t *testing.T) {
	store := testSessionStore(t)
	first := createPickerSession(t, store, "primeira")
	second := createPickerSession(t, store, "segunda")
	m := openResumePickerForTest(t, store)
	if len(m.picker.items) != 2 {
		t.Fatalf("expected 2 picker items, got %#v", m.picker.items)
	}
	m.picker.selected = 0
	target := pickerSessionIDAt(m, 0)

	updated, _ := m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker == nil || m.picker.deleteConfirmID != target {
		t.Fatalf("first Ctrl+D should arm delete confirm for %s, got %#v", target, m.picker)
	}

	updated, _ = m.Update(testKey(tea.KeyDown))
	m = updated.(model)
	if m.picker == nil || m.picker.deleteConfirmID != "" {
		t.Fatalf("arrow key should cancel delete confirm, got %#v", m.picker)
	}

	updated, _ = m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker == nil || m.picker.deleteConfirmID == "" {
		t.Fatalf("second Ctrl+D should re-arm confirm, got %#v", m.picker)
	}
	updated, _ = m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker == nil {
		t.Fatal("picker should stay open with one session remaining")
	}
	if len(m.picker.items) != 1 {
		t.Fatalf("expected 1 picker item after delete, got %#v", m.picker.items)
	}
	remaining := pickerSessionIDAt(m, 0)
	deletedID := ""
	for _, sess := range []sessions.Metadata{first, second} {
		if sess.SessionID != remaining {
			deletedID = sess.SessionID
		}
	}
	if loaded, _ := store.Get(deletedID); loaded != nil {
		t.Fatalf("session %s still exists after picker delete", deletedID)
	}
	if loaded, _ := store.Get(remaining); loaded == nil {
		t.Fatalf("remaining session %s was deleted", remaining)
	}
	if !strings.Contains(m.transientNotice.text, deletedID) {
		t.Fatalf("delete notice = %q, want it to mention %s", m.transientNotice.text, deletedID)
	}
}

func TestSessionPickerCtrlDRefusesActiveSession(t *testing.T) {
	store := testSessionStore(t)
	active := createPickerSession(t, store, "ativa")
	createPickerSession(t, store, "outra")
	m := openResumePickerForTest(t, store)
	m.activeSession = sessions.Metadata{SessionID: active.SessionID}
	for index := range m.picker.items {
		if m.picker.items[index].Value == active.SessionID {
			m.picker.selected = index
		}
	}

	updated, _ := m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker == nil || m.picker.deleteConfirmID != "" {
		t.Fatalf("Ctrl+D on the active session must not arm confirm, got %#v", m.picker)
	}
	if !strings.Contains(m.transientNotice.text, "sessão ativa") {
		t.Fatalf("active-session notice = %q", m.transientNotice.text)
	}
	if loaded, _ := store.Get(active.SessionID); loaded == nil {
		t.Fatal("active session was deleted")
	}
}

func TestSessionPickerCtrlDClosesPickerOnLastSession(t *testing.T) {
	store := testSessionStore(t)
	createPickerSession(t, store, "unica")
	m := openResumePickerForTest(t, store)

	updated, _ := m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker == nil || m.picker.deleteConfirmID == "" {
		t.Fatalf("first Ctrl+D should arm confirm, got %#v", m.picker)
	}
	updated, _ = m.Update(testKeyCtrl('d'))
	m = updated.(model)
	if m.picker != nil {
		t.Fatalf("picker should close after deleting the last session, got %#v", m.picker)
	}
	if m.transientNotice.text == "" {
		t.Fatal("expected a notice after the picker closed")
	}
}
