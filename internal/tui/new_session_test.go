package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func TestStartNewSessionResetsState(t *testing.T) {
	m := newModel(context.Background(), Options{})
	m.activeSession = sessions.Metadata{SessionID: "sess-old"}
	m.sessionEvents = []sessions.Event{{Type: sessions.EventMessage}}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendUser, text: "hello"})
	m.pendingImages = make([]qgruntime.ImageBlock, 1)
	m.pendingImageLabels = []string{"pic.png"}
	m.pendingDocuments = []pendingDocument{{label: "doc.pdf"}}
	m.queuedMessages = []string{"queued"}
	m.lastImages = make([]qgruntime.ImageBlock, 1)
	m.lastImageLabels = []string{"pic.png"}
	m.lastDocuments = []pendingDocument{{label: "doc.pdf"}}

	next := m.startNewSession()

	if next.activeSession.SessionID != "" {
		t.Fatalf("expected active session id cleared, got %q", next.activeSession.SessionID)
	}
	if len(next.sessionEvents) != 0 {
		t.Fatalf("expected session events cleared, got %d", len(next.sessionEvents))
	}
	if len(next.transcript) != 2 || next.transcript[0].kind != rowWelcome {
		t.Fatalf("expected transcript reset to welcome + note, got %#v", next.transcript)
	}
	if !transcriptContains(next.transcript, "sess-old") {
		t.Fatalf("expected note to reference previous session id, got %#v", next.transcript)
	}
	if len(next.pendingImages) != 0 || len(next.pendingImageLabels) != 0 || len(next.pendingDocuments) != 0 || len(next.queuedMessages) > 0 {
		t.Fatalf("startNewSession must clear staged input, got images=%d labels=%d docs=%d queued=%v",
			len(next.pendingImages), len(next.pendingImageLabels), len(next.pendingDocuments), next.queuedMessages)
	}
	if len(next.lastImages) != 0 || len(next.lastImageLabels) != 0 || len(next.lastDocuments) != 0 {
		t.Fatalf("startNewSession must clear the retry snapshot, got images=%d labels=%d docs=%d",
			len(next.lastImages), len(next.lastImageLabels), len(next.lastDocuments))
	}
}

func TestNewCommandStartsFreshSession(t *testing.T) {
	m := newModel(context.Background(), Options{})
	m.activeSession = sessions.Metadata{SessionID: "sess-old"}
	m.input.SetValue("/new")

	updated, _ := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)

	if next.activeSession.SessionID != "" {
		t.Fatalf("expected /new to clear the active session, got %q", next.activeSession.SessionID)
	}
}

func TestNewCommandDoesNotResetDuringRun(t *testing.T) {
	m := newModel(context.Background(), Options{})
	m.activeSession = sessions.Metadata{SessionID: "sess-old"}
	m.pending = true
	m.input.SetValue("/new")

	updated, _ := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)

	if next.activeSession.SessionID != "sess-old" {
		t.Fatalf("/new must not reset an in-flight session, got %q", next.activeSession.SessionID)
	}
}

func TestOpenLastModelRecordsSwitchAndNewSessionRestoresIt(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	stateRoot := t.TempDir()
	t.Setenv("HOME", stateRoot)
	t.Setenv("USERPROFILE", stateRoot)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(stateRoot, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(stateRoot, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(stateRoot, "state"))
	t.Setenv("APPDATA", filepath.Join(stateRoot, "appdata"))
	t.Setenv("LOCALAPPDATA", filepath.Join(stateRoot, "localappdata"))
	configPath := filepath.Join(t.TempDir(), "qg.json")
	if _, err := config.UpsertProvider(configPath, config.ProviderProfile{
		Name:         "qg",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      config.QGBaseURL,
		APIKey:       "sk-test",
		Model:        "muse-spark-1.3-contributor",
	}, true); err != nil {
		t.Fatalf("write user config: %v", err)
	}

	m := newModel(context.Background(), Options{
		UserConfigPath: configPath,
		ProviderName:   "qg",
		ModelName:      "muse-spark-1.3-contributor",
		ProviderProfile: config.ProviderProfile{
			Name:         "qg",
			CatalogID:    "qg",
			ProviderKind: config.ProviderKindOpenAICompatible,
			BaseURL:      config.QGBaseURL,
			APIKey:       "sk-test",
			Model:        "muse-spark-1.3-contributor",
		},
		Provider: &fakeProvider{},
		NewProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return &fakeProvider{}, nil
		},
		OpenLastModel: true,
		LastModel:     config.LastModelEntry{Provider: "qg", Model: "muse-spark-1.3-contributor"},
	})
	m.input.SetValue("/model qwen3.8-omni-flash")
	updated, _ := m.Update(testKey(tea.KeyEnter))
	m = updated.(model)
	if m.modelName != "qwen3.8-omni-flash" {
		t.Fatalf("modelName = %q, want qwen3.8-omni-flash", m.modelName)
	}
	persisted, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath})
	if err != nil {
		t.Fatalf("resolve persisted config: %v", err)
	}
	entry, ok := persisted.Preferences.LastModelSelection()
	if !ok || entry.Provider != "qg" || entry.Model != "qwen3.8-omni-flash" {
		t.Fatalf("persisted lastModel = %#v ok=%v, want qg/qwen3.8-omni-flash", entry, ok)
	}

	m.modelName = "muse-spark-1.3-contributor"
	m.lastModelEffort = "low"
	next := m.startNewSession()
	if next.modelName != "qwen3.8-omni-flash" {
		t.Fatalf("new session model = %q, want last used qwen3.8-omni-flash", next.modelName)
	}
	if !strings.EqualFold(string(next.reasoningEffort), "low") {
		t.Fatalf("new session effort = %q, want recorded last effort low", next.reasoningEffort)
	}
	after, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath})
	if err != nil {
		t.Fatalf("resolve config after new session: %v", err)
	}
	if afterEntry, _ := after.Preferences.LastModelSelection(); afterEntry.Model != "qwen3.8-omni-flash" {
		t.Fatalf("lastModel after new session = %#v, want unchanged qwen3.8-omni-flash", afterEntry)
	}
}
