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
	if auto.currentEffort() != "" {
		t.Fatalf("auto start effort = %q, want empty", auto.currentEffort())
	}
	kept := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "max"})
	if kept.currentEffort() != modelregistry.ReasoningEffortMax {
		t.Fatalf("kimi-k3 start effort = %q, want max", kept.currentEffort())
	}
	coerced := newModel(context.Background(), Options{ModelName: "glm-5.2", ProviderProfile: effortPolicyProfile("glm-5.2"), ReasoningEffort: "max"})
	if coerced.currentEffort() != modelregistry.ReasoningEffortMinimal {
		t.Fatalf("glm-5.2 start effort = %q, want minimal", coerced.currentEffort())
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

func effortHTTPModel(t *testing.T, store *sessions.Store, transport *testutil.ChatTransport, profile config.ProviderProfile, effort modelregistry.ReasoningEffort, keepFlagModel bool) model {
	t.Helper()
	build := func(p config.ProviderProfile) (qgruntime.Provider, error) {
		return providers.New(p, providers.Options{HTTPClient: &http.Client{Transport: transport}})
	}
	provider, err := build(profile)
	if err != nil {
		t.Fatal(err)
	}
	return newModel(context.Background(), Options{
		Cwd:                  t.TempDir(),
		ProviderName:         profile.Name,
		ModelName:            profile.Model,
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

func effortNames(efforts []modelregistry.ReasoningEffort) string {
	names := make([]string, 0, len(efforts))
	for _, effort := range efforts {
		names = append(names, string(effort))
	}
	return strings.Join(names, ",")
}

type effortHarness struct {
	t         *testing.T
	transport *testutil.ChatTransport
	turns     int
}

func (h *effortHarness) boot(profile config.ProviderProfile, flag modelregistry.ReasoningEffort) model {
	return effortHTTPModel(h.t, nil, h.transport, profile, flag, false)
}

func (h *effortHarness) resume(savedModel string, saved modelregistry.ReasoningEffort, bootModel string, flag modelregistry.ReasoningEffort, keepFlagModel bool, discoveredFirst ...providermodeldiscovery.Model) model {
	h.t.Helper()
	store := testSessionStore(h.t)
	first := runTextTurn(h.t, effortHTTPModel(h.t, store, &testutil.ChatTransport{}, effortPolicyProfile(savedModel), saved, false), "saved turn")
	fresh := effortHTTPModel(h.t, store, h.transport, effortPolicyProfile(bootModel), flag, keepFlagModel)
	if discoveredFirst != nil {
		fresh = discoverEfforts(fresh, discoveredFirst...)
	}
	resumed, notice := fresh.handleResumeCommand(first.activeSession.SessionID)
	if strings.TrimSpace(notice) != "" || !resumed.resumedExact {
		h.t.Fatalf("resume notice %q, exact %v", notice, resumed.resumedExact)
	}
	return resumed
}

func discoverEfforts(m model, models ...providermodeldiscovery.Model) model {
	updated, _ := m.Update(modelPickerModelsDiscoveredMsg{profile: "qg", models: models})
	return updated.(model)
}

func liveEffortModel(id string, levels ...string) providermodeldiscovery.Model {
	return providermodeldiscovery.Model{ID: id, Reasoning: levels != nil, ReasoningEfforts: levels, Source: "live"}
}

func (h *effortHarness) turn(m model, want string) model {
	h.t.Helper()
	h.turns++
	prompt := fmt.Sprintf("turn %d", h.turns)
	m = runTextTurn(h.t, m, prompt)
	raw, present := sentReasoningEffort(h.t, h.transport, prompt)
	sent := ""
	if present {
		sent = fmt.Sprint(raw)
	}
	offered := effortNames(m.panelReasoningEfforts())
	shown := m.effortDisplay()
	h.t.Logf("%s: http=%q shown=%q offered=%q", prompt, sent, shown, offered)
	if sent != want {
		h.t.Fatalf("%s: reasoning_effort = %q, want %q (shown %q, offered %q)", prompt, sent, want, shown, offered)
	}
	if !present {
		if shown != "auto" {
			h.t.Fatalf("%s: field omitted but the screen shows %q", prompt, shown)
		}
		return m
	}
	if shown != sent || m.statusEffort() != effortDisplayLabel(sent) {
		h.t.Fatalf("%s: http %q, screen shows %q / status %q", prompt, sent, shown, m.statusEffort())
	}
	if !reasoningEffortAllowed(m.panelReasoningEfforts(), modelregistry.ReasoningEffort(sent)) {
		h.t.Fatalf("%s: http %q is not offered by the panel %q", prompt, sent, offered)
	}
	return m
}

func TestTUISendsTheReasoningEffortItShowsAndOffers(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	localProfile := config.ProviderProfile{Name: "local", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://llm.example.test/v1", APIKey: "sk-test", Model: "kimi-k3"}
	kimi := effortPolicyProfile("kimi-k3")
	reduced := liveEffortModel("kimi-k3", "low", "high")
	emptied := liveEffortModel("kimi-k3", []string{}...)
	for _, tc := range []struct {
		name string
		run  func(h *effortHarness)
	}{
		{"flag offered", func(h *effortHarness) { h.turn(h.boot(kimi, "max"), "max") }},
		{"flag auto", func(h *effortHarness) { h.turn(h.boot(kimi, "auto"), "") }},
		{"flag none", func(h *effortHarness) {
			m := h.turn(h.boot(kimi, "none"), "")
			if text := transcriptText(m.transcript); strings.Contains(text, "não suportado") || strings.Contains(text, "ignorando") {
				h.t.Fatalf("flag none must not warn, transcript %q", text)
			}
		}},
		{"flag then discovery reduces the offer", func(h *effortHarness) {
			h.turn(discoverEfforts(h.boot(kimi, "max"), reduced), "low")
		}},
		{"flag then discovery arrives late", func(h *effortHarness) {
			m := h.turn(h.boot(kimi, "max"), "max")
			m = h.turn(discoverEfforts(m, reduced), "low")
			h.turn(discoverEfforts(m, liveEffortModel("kimi-k3", "low", "max")), "max")
		}},
		{"flag then discovery offers a default", func(h *effortHarness) {
			withDefault := reduced
			withDefault.DefaultReasoningEffort = "high"
			h.turn(discoverEfforts(h.boot(kimi, "max"), withDefault), "high")
		}},
		{"flag then discovery empties the offer", func(h *effortHarness) {
			h.turn(discoverEfforts(h.boot(kimi, "max"), emptied), "")
		}},
		{"flag on a registry model without reasoning", func(h *effortHarness) {
			h.turn(discoverEfforts(h.boot(effortPolicyProfile("jev-1.13"), "high"), liveEffortModel("jev-1.13")), "")
		}},
		{"chosen before discovery then the offer shrinks", func(h *effortHarness) {
			m, _ := h.boot(kimi, "").handleEffortCommand("max")
			m = h.turn(m, "max")
			h.turn(discoverEfforts(m, reduced), "low")
		}},
		{"chosen before discovery then the offer empties", func(h *effortHarness) {
			m, _ := h.boot(kimi, "").handleEffortCommand("max")
			h.turn(discoverEfforts(m, emptied), "")
		}},
		{"chosen after discovery", func(h *effortHarness) {
			m, _ := discoverEfforts(h.boot(kimi, "max"), reduced).handleEffortCommand("high")
			h.turn(m, "high")
		}},
		{"cycled before discovery", func(h *effortHarness) {
			m := h.boot(kimi, "")
			for range 5 {
				m, _ = m.cycleReasoningEffort()
			}
			m = h.turn(m, "max")
			h.turn(discoverEfforts(m, reduced), "low")
		}},
		{"cycled after discovery", func(h *effortHarness) {
			m := discoverEfforts(h.boot(kimi, ""), reduced)
			m, _ = m.cycleReasoningEffort()
			m = h.turn(m, "low")
			m, _ = m.cycleReasoningEffort()
			h.turn(m, "high")
		}},
		{"model switch keeps an offered level", func(h *effortHarness) {
			m, _ := h.boot(kimi, "").handleEffortCommand("max")
			m, _, _, _ = m.handleModelCommandScope("deepseek-v4-pro", false)
			h.turn(m, "max")
		}},
		{"reselecting the same model keeps the preference", func(h *effortHarness) {
			m, _ := h.boot(kimi, "").handleEffortCommand("max")
			m = h.turn(discoverEfforts(m, reduced), "low")
			m, text, ok, err := m.handleModelCommandScope("kimi-k3", false)
			if !ok || err != nil || strings.Contains(text, "redefinido") {
				h.t.Fatalf("reselect: ok=%v err=%v text %q; want the preference kept", ok, err, text)
			}
			h.turn(discoverEfforts(m, liveEffortModel("kimi-k3", "low", "high", "max")), "max")
		}},
		{"model switch to an api-only model without reasoning", func(h *effortHarness) {
			m := discoverEfforts(h.boot(kimi, ""), reduced, liveEffortModel("plain-api-model"))
			m, _ = m.handleEffortCommand("low")
			m, text, ok, err := m.handleModelCommandScope("plain-api-model", false)
			if !ok || err != nil {
				h.t.Fatalf("switch refused: %q %v", text, err)
			}
			if m.effortPreference() != "auto" || !strings.Contains(text, "nível automático (redefinido)") {
				h.t.Fatalf("preference after switch = %q, text %q; want it cleared", m.effortPreference(), text)
			}
			h.turn(m, "")
		}},
		{"resume keeps the saved level", func(h *effortHarness) { h.turn(h.resume("kimi-k3", "low", "kimi-k3", "", false), "low") }},
		{"resume with saved level then the offer shrinks", func(h *effortHarness) {
			h.turn(discoverEfforts(h.resume("kimi-k3", "max", "kimi-k3", "", false), reduced), "low")
		}},
		{"resume with saved level then the offer empties", func(h *effortHarness) {
			h.turn(discoverEfforts(h.resume("kimi-k3", "max", "kimi-k3", "", false), emptied), "")
		}},
		{"resume with flag over the saved level", func(h *effortHarness) { h.turn(h.resume("kimi-k3", "low", "kimi-k3", "max", true), "max") }},
		{"resume with flag auto over the saved level", func(h *effortHarness) { h.turn(h.resume("kimi-k3", "low", "kimi-k3", "auto", true), "") }},
		{"resume with flag then the offer shrinks", func(h *effortHarness) {
			h.turn(discoverEfforts(h.resume("kimi-k3", "low", "kimi-k3", "max", true), reduced), "low")
		}},
		{"resume with flag restores a model with fewer levels", func(h *effortHarness) {
			h.turn(h.resume("glm-5.2", "low", "kimi-k3", "max", false), "minimal")
		}},
		{"non-qg profile with flag", func(h *effortHarness) { h.turn(h.boot(localProfile, "max"), "") }},
		{"non-qg profile with a chosen level", func(h *effortHarness) {
			m, _ := h.boot(localProfile, "").handleEffortCommand("max")
			h.turn(m, "")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.run(&effortHarness{t: t, transport: &testutil.ChatTransport{}})
		})
	}
}

func TestResumeKeepsTheSavedEffortWhicheverArrivesFirst(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	for _, tc := range []struct {
		model                string
		saved                modelregistry.ReasoningEffort
		restricted, widened  []string
		restrictedSubstitute string
	}{
		{"kimi-k3", "max", []string{"low", "high"}, []string{"low", "high", "max"}, "low"},
		{"glm-5.2", "high", []string{"low", "medium"}, []string{"low", "medium", "high"}, "low"},
	} {
		restricted := liveEffortModel(tc.model, tc.restricted...)
		widened := liveEffortModel(tc.model, tc.widened...)
		for _, order := range []struct {
			name   string
			resume func(h *effortHarness) model
		}{
			{"resume then discover", func(h *effortHarness) model {
				return discoverEfforts(h.resume(tc.model, tc.saved, tc.model, "", false), restricted)
			}},
			{"discover then resume", func(h *effortHarness) model {
				return h.resume(tc.model, tc.saved, tc.model, "", false, restricted)
			}},
		} {
			t.Run(tc.model+" "+string(tc.saved)+" "+order.name, func(t *testing.T) {
				h := &effortHarness{t: t, transport: &testutil.ChatTransport{}}
				m := h.turn(order.resume(h), tc.restrictedSubstitute)
				h.turn(discoverEfforts(m, widened), string(tc.saved))
			})
		}
	}
}

func TestTUIForwardsTheEffortLikeExecForAModelNothingIsKnownAbout(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	h := &effortHarness{t: t, transport: &testutil.ChatTransport{}}
	profile := config.ProviderProfile{Name: "local", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://llm.example.test/v1", APIKey: "sk-test", Model: "deepseek-local"}
	m := runTextTurn(t, h.boot(profile, "medium"), "unknown model")
	got, _ := sentReasoningEffort(t, h.transport, "unknown model")
	if got != "medium" || m.effortDisplay() != "medium" || len(m.panelReasoningEfforts()) != 0 {
		t.Fatalf("http %v, shown %q, panel %q; want medium forwarded and shown with an empty panel", got, m.effortDisplay(), effortNames(m.panelReasoningEfforts()))
	}
}

func TestEffortSubstitutionIsAnnouncedOncePerChange(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	h := &effortHarness{t: t, transport: &testutil.ChatTransport{}}
	for _, tc := range []struct {
		name string
		m    func() model
		want string
	}{
		{"boot", func() model { return h.boot(effortPolicyProfile("glm-5.2"), "max") }, "usando mínimo"},
		{"resume on the same model", func() model { return h.resume("glm-5.2", "low", "glm-5.2", "max", true) }, "usando mínimo"},
		{"resume that restores the model", func() model { return h.resume("glm-5.2", "low", "kimi-k3", "max", false) }, "usando mínimo"},
		{"late discovery", func() model {
			return discoverEfforts(h.boot(effortPolicyProfile("kimi-k3"), "max"), liveEffortModel("kimi-k3", "low", "high"))
		}, "usando baixo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.t = t
			m := tc.m()
			if got := strings.Count(transcriptText(m.transcript), tc.want); got != 1 {
				t.Fatalf("notice %q shown %d times before the turn, transcript %q", tc.want, got, transcriptText(m.transcript))
			}
			m = runTextTurn(t, runTextTurn(t, m, "first"), "second")
			if got := strings.Count(transcriptText(m.transcript), tc.want); got != 1 {
				t.Fatalf("notice %q shown %d times after two turns", tc.want, got)
			}
		})
	}
}

func TestAnExplicitEffortChoiceOutlivesTheRequestedOne(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "max"})
	m, _ = m.handleEffortCommand("low")
	updated, _ := m.Update(modelPickerModelsDiscoveredMsg{profile: "qg", models: []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, Source: "live"}}})
	if got := updated.(model).reasoningEffort; got != modelregistry.ReasoningEffortLow {
		t.Fatalf("effort after discovery = %q, want the chosen low", got)
	}
}

func BenchmarkEffortResolution(b *testing.B) {
	m := newModel(context.Background(), Options{ModelName: "kimi-k3", ProviderProfile: effortPolicyProfile("kimi-k3"), ReasoningEffort: "max"})
	m = discoverEfforts(m, liveEffortModel("kimi-k3", "low", "high"))
	b.Run("currentEffort", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			m.currentEffort()
		}
	})
	b.Run("panelReasoningEfforts", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			m.panelReasoningEfforts()
		}
	})
}

func TestSavedNoneOmitsEffort(t *testing.T) {
	h := effortHarness{t: t, transport: &testutil.ChatTransport{}}
	m := h.boot(effortPolicyProfile("kimi-k3"), "")
	m.userConfigPath = t.TempDir() + "/config.json"
	if _, err := config.SetReasoningEffort(m.userConfigPath, m.effortPreferenceKey(), "none"); err != nil {
		t.Fatal(err)
	}
	h.turn(m.loadPanelEffort(), "")
}

func TestControllerFreezesEffort(t *testing.T) {
	h := effortHarness{t: t, transport: &testutil.ChatTransport{}}
	m := discoverEfforts(h.boot(effortPolicyProfile("kimi-k3"), "max"), liveEffortModel("kimi-k3", "low", "max"))
	c := newRunController(m, 1, t.Context(), "freeze", nil, tuiAgentRunOptions{})
	m.modelPickerLiveByProvider["qg"] = []providermodeldiscovery.Model{liveEffortModel("kimi-k3", "low")}
	c.execute()
	got, present := sentReasoningEffort(t, h.transport, "freeze")
	t.Logf("reasoning_effort=%v present=%v", got, present)
	if got != "max" {
		t.Fatal("turn changed effort after submission")
	}
}

func TestGatewayWithoutCatalogOffersQGLevels(t *testing.T) {
	h := effortHarness{t: t, transport: &testutil.ChatTransport{}}
	p := effortPolicyProfile("live-only")
	p.Name, p.CatalogID = "custom", ""
	m := h.boot(p, "max")
	m.modelPickerLiveByProvider = map[string][]providermodeldiscovery.Model{"custom": {{ID: p.Model, Reasoning: true}}}
	if got := m.currentEffort(); got != "max" {
		t.Fatalf("gateway effort = %q", got)
	}
}

func TestPickerRestoresOnlyOnSwitch(t *testing.T) {
	for _, target := range []string{"kimi-k3", "glm-5.2"} {
		t.Run(target, func(t *testing.T) {
			h := effortHarness{t: t, transport: &testutil.ChatTransport{}}
			m := discoverEfforts(h.boot(effortPolicyProfile("kimi-k3"), "high"), liveEffortModel("kimi-k3", "high", "max"), liveEffortModel("glm-5.2", "low"))
			m.userConfigPath = t.TempDir() + "/config.json"
			if _, err := config.SetReasoningEffort(m.userConfigPath, "qg/"+target, "max"); err != nil {
				t.Fatal(err)
			}
			m, detail, switched, err := m.applyModelEffortSwitch("qg", target, "", false)
			if err != nil || !switched {
				t.Fatalf("switch: %s %v", detail, err)
			}
			if target == "kimi-k3" && m.currentEffort() != "high" {
				t.Fatalf("session effort replaced by %q", m.currentEffort())
			}
			if target == "glm-5.2" && !strings.Contains(transcriptText(m.transcript), "usando baixo") {
				t.Fatalf("missing substitution notice for %q", m.reasoningEffort)
			}
		})
	}
}

func TestChoosePickerAnnouncesEffortSubstitution(t *testing.T) {
	for _, panel := range []bool{false, true} {
		h := effortHarness{t: t, transport: &testutil.ChatTransport{}}
		m := discoverEfforts(h.boot(effortPolicyProfile("kimi-k3"), "high"), liveEffortModel("kimi-k3", "high", "max"), liveEffortModel("glm-5.2", "low"))
		m.userConfigPath = t.TempDir() + "/config.json"
		if _, err := config.SetReasoningEffort(m.userConfigPath, "qg/glm-5.2", "max"); err != nil {
			t.Fatal(err)
		}
		m.picker = &commandPicker{kind: pickerModel, panel: panel, items: []pickerItem{{Value: "glm-5.2"}}}
		next, _ := m.choosePicker()
		m = next.(model)
		current := m.currentEffort()
		notice := strings.Contains(transcriptText(m.transcript), "usando baixo")
		t.Logf("panel=%t model=%s current=%q pref=%q notice=%t", panel, m.modelName, current, m.reasoningEffort, notice)
		if m.modelName != "glm-5.2" || current != "low" || m.reasoningEffort != "max" || !notice {
			t.Errorf("panel=%t: expected glm-5.2 to announce low and retain max", panel)
		}
	}
}
