package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func paletteBaseModel(t *testing.T) model {
	t.Helper()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}
	t.Setenv(config.ActiveProviderEnv, "")
	m := newModel(context.Background(), Options{
		Cwd: "/workspace/qg", ProviderName: "qg", ModelName: "muse-spark-1.3-contributor",
		Provider: &fakeProvider{},
		ProviderProfile: config.ProviderProfile{
			Name: "qg", CatalogID: "qg", Model: "muse-spark-1.3-contributor",
			APIKeyEnv: "QUEBRAGALHO_API_KEY",
			Provider:  string(config.ProviderKindOpenAICompatible),
		},
		NewProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return &fakeProvider{}, nil
		},
	})
	live := func(id string) providermodeldiscovery.Model {
		return providermodeldiscovery.Model{ID: id, Source: "live", APIModel: &qgaccount.ModelInfo{ID: id}}
	}
	m.modelPickerLiveByProvider = map[string][]providermodeldiscovery.Model{"qg": {
		live("muse-spark-1.3-contributor"), live("glm-5.3"),
	}}
	return m
}

func typeTextZZ(m model, s string, t *testing.T) model {
	t.Helper()
	for _, ch := range s {
		next, _ := m.Update(testKeyText(string(ch)))
		m = next.(model)
	}
	return m
}

func TestTypingLongerCommandNameInsertsNoSpace(t *testing.T) {
	m := typeTextZZ(paletteBaseModel(t), "/imagem", t)
	if got := m.input.Value(); got != "/imagem" {
		t.Fatalf("typed /imagem became %q, want the command name intact", got)
	}
}

func TestTypingAfterCompleteCommandStillSeparatesArgs(t *testing.T) {
	m := typeTextZZ(paletteBaseModel(t), "/search", t)
	m = typeTextZZ(m, "q", t)
	if got := m.input.Value(); got != "/search q" {
		t.Fatalf("typed /search+q became %q, want %q", got, "/search q")
	}
}

func TestTypingModelCommandClosesListAfterSwitch(t *testing.T) {
	m := typeTextZZ(paletteBaseModel(t), "/model glm-5.3", t)
	if got := m.input.Value(); got != "/model glm-5.3" {
		t.Fatalf("typed text became %q", got)
	}
	updated, _ := m.Update(testKey(tea.KeyEnter))
	m = updated.(model)
	if m.modelName != "glm-5.3" {
		t.Fatalf("modelName = %q, want the switch to apply", m.modelName)
	}
	if m.suggestionsActive() {
		t.Fatalf("command list still open after /model switch (palette=%v n=%d)", m.commandPaletteOpen, len(m.suggestions))
	}
}
