package tui

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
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

func effortHTTPModel(t *testing.T, store *sessions.Store, transport *testutil.ChatTransport, modelID string, effort modelregistry.ReasoningEffort, keepFlagModel bool) model {
	t.Helper()
	profile := effortPolicyProfile(modelID)
	build := func(p config.ProviderProfile) (qgruntime.Provider, error) {
		return providers.New(p, providers.Options{HTTPClient: &http.Client{Transport: transport}})
	}
	provider, err := build(profile)
	if err != nil {
		t.Fatal(err)
	}
	return newModel(context.Background(), Options{
		Cwd:                  t.TempDir(),
		ProviderName:         "qg",
		ModelName:            modelID,
		Provider:             provider,
		NewProvider:          build,
		Registry:             tools.NewRegistry(),
		SessionStore:         store,
		ProviderProfile:      profile,
		ReasoningEffort:      effort,
		ResumeKeepsFlagModel: keepFlagModel,
	})
}

func sentReasoningEffort(t *testing.T, transport *testutil.ChatTransport, prompt string) (any, bool) {
	t.Helper()
	for _, body := range transport.Bodies() {
		if strings.Contains(fmt.Sprint(body["messages"]), prompt) {
			effort, present := body["reasoning_effort"]
			return effort, present
		}
	}
	t.Fatalf("no chat request carried %q", prompt)
	return nil, false
}

func TestResumeSendsTheExplicitReasoningEffortOverTheSavedOne(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	for _, tc := range []struct {
		flag modelregistry.ReasoningEffort
		want string
	}{
		{"max", "max"},
		{"auto", ""},
	} {
		t.Run(string(tc.flag), func(t *testing.T) {
			store := testSessionStore(t)
			saved := &testutil.ChatTransport{}
			first := runTextTurn(t, effortHTTPModel(t, store, saved, "kimi-k3", "low", false), "first turn")
			if got, _ := sentReasoningEffort(t, saved, "first turn"); got != "low" {
				t.Fatalf("setup sent %v, want low", got)
			}
			transport := &testutil.ChatTransport{}
			resumed, notice := effortHTTPModel(t, store, transport, "kimi-k3", tc.flag, true).handleResumeCommand(first.activeSession.SessionID)
			if strings.TrimSpace(notice) != "" || !resumed.resumedExact {
				t.Fatalf("resume notice %q, exact %v", notice, resumed.resumedExact)
			}
			runTextTurn(t, resumed, "after resume")
			got, present := sentReasoningEffort(t, transport, "after resume")
			if tc.want == "" && present {
				t.Fatalf("reasoning_effort = %v, want the field omitted", got)
			}
			if tc.want != "" && got != tc.want {
				t.Fatalf("reasoning_effort = %v, want %s", got, tc.want)
			}
		})
	}
}

func TestDiscoveryAfterBootReconcilesTheRequestedReasoningEffort(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	for _, tc := range []struct {
		name   string
		model  string
		flag   modelregistry.ReasoningEffort
		levels []string
		want   string
	}{
		{"api says the model takes no level", "kimi-k3", "max", []string{}, ""},
		{"api levels without the request", "kimi-k3", "max", []string{"low", "high"}, "low"},
		{"api level the registry lacks", "glm-5.2", "max", []string{"max"}, "max"},
		{"registry model without reasoning", "jev-1.13", "high", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := &testutil.ChatTransport{}
			m := effortHTTPModel(t, nil, transport, tc.model, tc.flag, false)
			updated, _ := m.Update(modelPickerModelsDiscoveredMsg{providerID: "qg", models: []providermodeldiscovery.Model{
				{ID: tc.model, Reasoning: tc.levels != nil, ReasoningEfforts: tc.levels, Source: "live"},
			}})
			m = updated.(model)
			offered := effortNames(m.panelReasoningEfforts())
			runTextTurn(t, m, "after discovery")
			got, present := sentReasoningEffort(t, transport, "after discovery")
			if tc.want == "" && present {
				t.Fatalf("reasoning_effort = %v, want the field omitted (panel offers %q)", got, offered)
			}
			if tc.want != "" && (got != tc.want || !strings.Contains(offered, tc.want)) {
				t.Fatalf("reasoning_effort = %v, panel offers %q; want %s", got, offered, tc.want)
			}
		})
	}
}

func effortNames(efforts []modelregistry.ReasoningEffort) string {
	names := make([]string, 0, len(efforts))
	for _, effort := range efforts {
		names = append(names, string(effort))
	}
	return strings.Join(names, ",")
}

func TestAnExplicitEffortChoiceOutlivesTheRequestedOne(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "max"})
	m, _ = m.handleEffortCommand("low")
	updated, _ := m.Update(modelPickerModelsDiscoveredMsg{providerID: "qg", models: []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, Source: "live"}}})
	if got := updated.(model).reasoningEffort; got != modelregistry.ReasoningEffortLow {
		t.Fatalf("effort after discovery = %q, want the chosen low", got)
	}
}
