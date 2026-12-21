package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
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

// lastModelTestModel opens a qg session on the default QG model (modelregistry.DefaultModelID) with "open last model"
// on, and returns the model, its config path and the profiles NewProvider built.
func lastModelTestModel(t *testing.T) (model, string, *[]config.ProviderProfile) {
	t.Helper()
	isolateSkillTestEnv(t)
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
	qg := config.ProviderProfile{
		Name:         "qg",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      config.QGBaseURL,
		APIKey:       "sk-test",
		Model:        modelregistry.DefaultModelID,
	}
	if _, err := config.UpsertProvider(configPath, qg, true); err != nil {
		t.Fatalf("write user config: %v", err)
	}
	built := &[]config.ProviderProfile{}
	active := qg
	active.CatalogID = "qg"
	m := newModel(context.Background(), Options{
		UserConfigPath:  configPath,
		ProviderName:    "qg",
		ModelName:       modelregistry.DefaultModelID,
		ProviderProfile: active,
		Provider:        &fakeProvider{},
		NewProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			*built = append(*built, profile)
			return &fakeProvider{}, nil
		},
		OpenLastModel: true,
		LastModel:     config.LastModelEntry{Provider: "qg", Model: modelregistry.DefaultModelID},
	})
	return m, configPath, built
}

func TestOpenLastModelRecordsSwitchAndNewSessionRestoresIt(t *testing.T) {
	m, configPath, _ := lastModelTestModel(t)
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

	m.modelName = modelregistry.DefaultModelID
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

func TestPanelEffortIsRecordedWithTheLastModel(t *testing.T) {
	m, configPath, _ := lastModelTestModel(t)
	m.reasoningEffort = "high"
	m, _, switched, err := m.applyModelEffortSwitch("", "qwen3.8-omni-flash", "low", false)
	if !switched || err != nil {
		t.Fatalf("switch failed: switched=%v err=%v", switched, err)
	}
	persisted, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := persisted.Preferences.LastModelSelection()
	if m.lastModelEffort != "low" || entry.ReasoningEffort != "low" {
		t.Fatalf("recorded effort = %q, persisted %q; want the picked low", m.lastModelEffort, entry.ReasoningEffort)
	}
}

func TestRecordLastModelWarnsWhenSaveFails(t *testing.T) {
	m, _, _ := lastModelTestModel(t)
	m.userConfigPath = t.TempDir() // a directory cannot be written as the config file
	m = m.recordLastModelUse(nil)
	if !transcriptContains(m.transcript, "Não foi possível salvar o último modelo usado") {
		t.Fatalf("save failure must be reported, transcript=%q", transcriptText(m.transcript))
	}
	if m.lastModelName != modelregistry.DefaultModelID {
		t.Fatalf("in-memory selection = %q, want kept", m.lastModelName)
	}
}

func TestLastModelAtStartKeepsExplicitEffortAndRestoresAuto(t *testing.T) {
	m, _, _ := lastModelTestModel(t)
	m.lastModelEffort = "high"
	m.requestedEffort = "low"
	m.reasoningEffort = "low"
	if got := m.applyLastModelSelection().reasoningEffort; got != "low" {
		t.Fatalf("explicit --reasoning-effort low became %q", got)
	}
	m.requestedEffort = ""
	m.reasoningEffort = "high"
	m.lastModelEffort = ""
	if got := m.applyLastModelSelection().reasoningEffort; got != "" {
		t.Fatalf("remembered auto effort became %q at start", got)
	}
}

func TestNewSessionRestoresRememberedAutoEffort(t *testing.T) {
	m, _, _ := lastModelTestModel(t)
	m.defaultReasoningEffort = "high"
	m.lastModelEffort = ""
	if got := m.startNewSession().reasoningEffort; got != "" {
		t.Fatalf("/new effort = %q, want remembered auto", got)
	}
}

func TestNewSessionLeavesDisconnectedActiveProvider(t *testing.T) {
	m, _, _ := lastModelTestModel(t)
	m.modelName = "qwen3.8-omni-flash"
	m.lastModelName = "qwen3.8-omni-flash"
	m.activeProviderDisconnected = true
	if got := m.startNewSession().modelName; got != modelregistry.DefaultModelID {
		t.Fatalf("/new kept the disconnected provider's model %q, want default %s", got, modelregistry.DefaultModelID)
	}
}

func TestLastModelAtStartRebuildsSavedModelAfterProviderSwitch(t *testing.T) {
	m, configPath, built := lastModelTestModel(t)
	beta := config.ProviderProfile{
		Name:         "beta",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      "https://beta.example/v1",
		APIKey:       "sk-beta",
		Model:        "qwen3.8-omni-flash",
	}
	if _, err := config.UpsertProvider(configPath, beta, false); err != nil {
		t.Fatal(err)
	}
	m.savedProviders = append(m.savedProviders, beta)
	m.lastModelProvider = "beta"
	m.lastModelName = m.modelName // same name as the current model
	*built = nil
	next := m.applyLastModelSelection()
	if len(*built) == 0 || (*built)[len(*built)-1].Model != modelregistry.DefaultModelID {
		t.Fatalf("provider built with %#v, want the saved model %s last", *built, modelregistry.DefaultModelID)
	}
	if next.providerName != "beta" {
		t.Fatalf("provider = %q, want beta", next.providerName)
	}
}
