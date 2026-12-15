package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func effortPolicyProfile(modelID string) config.ProviderProfile {
	return config.ProviderProfile{Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://api.quebragalho.dev/v1", APIKey: "sk-test", Model: modelID}
}

func TestPanelEffortsUseTheRegistryWhenDiscoveryIsSilent(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "deepseek-v4-pro", ProviderProfile: effortPolicyProfile("deepseek-v4-pro")})
	m.modelPickerLiveByProvider = map[string][]providermodeldiscovery.Model{"qg": {{ID: "deepseek-v4-pro", Reasoning: true, Source: "live"}}}
	want := []modelregistry.ReasoningEffort{modelregistry.ReasoningEffortLow, modelregistry.ReasoningEffortHigh, modelregistry.ReasoningEffortMax}
	if got := m.panelReasoningEfforts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("panel efforts = %#v, want %#v", got, want)
	}
}

func TestInitialEffortHonorsAutoAndTheOfferedLevels(t *testing.T) {
	auto := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "auto"})
	if auto.reasoningEffort != "" {
		t.Fatalf("auto start effort = %q, want empty", auto.reasoningEffort)
	}
	kept := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "max"})
	if kept.reasoningEffort != modelregistry.ReasoningEffortMax {
		t.Fatalf("kimi-k3 start effort = %q, want max", kept.reasoningEffort)
	}
	coerced := newModel(context.Background(), Options{ModelName: "glm-5.2", ProviderProfile: effortPolicyProfile("glm-5.2"), ReasoningEffort: "max"})
	if coerced.reasoningEffort != modelregistry.ReasoningEffortMinimal {
		t.Fatalf("glm-5.2 start effort = %q, want minimal", coerced.reasoningEffort)
	}
	if !strings.Contains(transcriptText(coerced.transcript), "usando mínimo") {
		t.Fatalf("coerced start effort must be announced, transcript %q", transcriptText(coerced.transcript))
	}
}

func TestModelSwitchKeepsALevelTheTargetOffers(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	m := newModel(context.Background(), Options{
		ProviderName:    "qg",
		ModelName:       "muse-spark-1.3-contributor",
		ProviderProfile: effortPolicyProfile("muse-spark-1.3-contributor"),
		Provider:        &fakeProvider{},
		NewProvider:     func(config.ProviderProfile) (qgruntime.Provider, error) { return &fakeProvider{}, nil },
	})
	m.reasoningEffort = modelregistry.ReasoningEffortMax
	next, text, ok, err := m.handleModelCommandScope("kimi-k3", false)
	if err != nil || !ok {
		t.Fatalf("switch refused: %q %v", text, err)
	}
	if next.reasoningEffort != modelregistry.ReasoningEffortMax || !strings.Contains(text, "nível máximo") {
		t.Fatalf("effort after switch = %q, text %q; want max kept", next.reasoningEffort, text)
	}
}
