package acp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
)

const thoughtLevelContract = "thought_level"

func TestACPThoughtLevelReachesTheHTTPRequest(t *testing.T) {
	transport := &testutil.ChatTransport{}
	deps := testDeps(t)
	deps.ResolveConfig = func(_ string, o config.Overrides) (config.ResolvedConfig, error) {
		model := "kimi-k3"
		if o.Provider.Model != "" {
			model = o.Provider.Model
		}
		return config.ResolvedConfig{Provider: config.ProviderProfile{
			Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible,
			BaseURL: "http://qg.test/v1", APIKey: "sk-test", Model: model,
		}, MaxTurns: 1}, nil
	}
	deps.DiscoverModels = func(context.Context, config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
		return []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true}, {ID: "glm-5.2", Reasoning: true}}, nil
	}
	deps.NewProvider = func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		return providers.New(profile, providers.Options{HTTPClient: &http.Client{Transport: transport}})
	}
	h := newHarness(t, deps)
	defer h.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var created NewSessionResult
	if err := h.client.Call(ctx, MethodSessionNew, NewSessionParams{Cwd: t.TempDir()}, &created); err != nil {
		t.Fatalf("session/new: %v", err)
	}
	assertThoughtLevel(t, created.ConfigOptions, "auto", "auto", "low", "medium", "high", "xhigh", "max")

	prompt := func(want string) {
		t.Helper()
		before := len(transport.Bodies())
		if err := h.client.Call(ctx, MethodSessionPrompt, PromptParams{SessionID: created.SessionID, Prompt: []ContentBlock{TextBlock("hi")}}, &PromptResult{}); err != nil {
			t.Fatalf("session/prompt: %v", err)
		}
		bodies := transport.Bodies()
		if len(bodies) == before {
			t.Fatal("prompt sent no chat request")
		}
		got, present := bodies[len(bodies)-1]["reasoning_effort"]
		if want == "" && present {
			t.Fatalf("reasoning_effort = %v, want it omitted", got)
		}
		if want != "" && got != want {
			t.Fatalf("reasoning_effort = %v, want %q", got, want)
		}
	}
	set := func(configID, value string) []SessionConfigOption {
		t.Helper()
		var result SetSessionConfigOptionResult
		if err := h.client.Call(ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: created.SessionID, ConfigID: configID, Value: value}, &result); err != nil {
			t.Fatalf("set %s=%s: %v", configID, value, err)
		}
		return result.ConfigOptions
	}

	prompt("")
	assertThoughtLevel(t, set(thoughtLevelContract, "low"), "low", "auto", "low", "medium", "high", "xhigh", "max")
	prompt("low")
	set(thoughtLevelContract, "max")
	prompt("max")

	err := h.client.Call(ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: created.SessionID, ConfigID: thoughtLevelContract, Value: "ultra"}, &SetSessionConfigOptionResult{})
	var rpcErr *rpcError
	if !errors.As(err, &rpcErr) || rpcErr.Code != codeInvalidParams {
		t.Fatalf("unsupported level error = %v, want invalid params", err)
	}

	assertThoughtLevel(t, set(configIDModel, "glm-5.2"), "auto", "auto", "minimal", "low", "medium", "high")
	prompt("")
	set(thoughtLevelContract, "high")
	assertThoughtLevel(t, set(configIDModel, "kimi-k3"), "high", "auto", "low", "medium", "high", "xhigh", "max")
	prompt("high")
	set(thoughtLevelContract, "auto")
	prompt("")
}

func assertThoughtLevel(t *testing.T, options []SessionConfigOption, current string, values ...string) {
	t.Helper()
	for _, option := range options {
		if option.ID != thoughtLevelContract {
			continue
		}
		if option.Category != thoughtLevelContract || option.Type != configOptionTypeSelect || option.CurrentValue != current {
			t.Fatalf("thought_level option = %+v, want category %q, select, current %q", option, thoughtLevelContract, current)
		}
		if len(option.Options) != len(values) {
			t.Fatalf("thought_level values = %+v, want %v", option.Options, values)
		}
		for index, value := range values {
			if option.Options[index].Value != value {
				t.Fatalf("thought_level values = %+v, want %v", option.Options, values)
			}
		}
		return
	}
	t.Fatalf("no thought_level option in %+v", options)
}

func TestACPTurnSendsTheModelAndThoughtLevelItStartedWith(t *testing.T) {
	transport := &testutil.ChatTransport{}
	deps := testDeps(t)
	deps.ResolveConfig = func(_ string, o config.Overrides) (config.ResolvedConfig, error) {
		model := "glm-5.2"
		if o.Provider.Model != "" {
			model = o.Provider.Model
		}
		return config.ResolvedConfig{Provider: config.ProviderProfile{
			Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible,
			BaseURL: "http://qg.test/v1", APIKey: "sk-test", Model: model,
		}, MaxTurns: 1}, nil
	}
	deps.DiscoverModels = func(context.Context, config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
		return []providermodeldiscovery.Model{{ID: "glm-5.2", Reasoning: true}, {ID: "kimi-k3", Reasoning: true}}, nil
	}
	building := make(chan struct{})
	release := make(chan struct{})
	deps.NewProvider = func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		close(building)
		<-release
		return providers.New(profile, providers.Options{HTTPClient: &http.Client{Transport: transport}})
	}
	h := newHarness(t, deps)
	defer h.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var created NewSessionResult
	if err := h.client.Call(ctx, MethodSessionNew, NewSessionParams{Cwd: t.TempDir()}, &created); err != nil {
		t.Fatalf("session/new: %v", err)
	}
	set := func(configID, value string) {
		t.Helper()
		if err := h.client.Call(ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: created.SessionID, ConfigID: configID, Value: value}, &SetSessionConfigOptionResult{}); err != nil {
			t.Fatalf("set %s=%s: %v", configID, value, err)
		}
	}
	set(thoughtLevelContract, "high")

	done := make(chan error, 1)
	go func() {
		done <- h.client.Call(ctx, MethodSessionPrompt, PromptParams{SessionID: created.SessionID, Prompt: []ContentBlock{TextBlock("hi")}}, &PromptResult{})
	}()
	<-building
	set(configIDModel, "kimi-k3")
	set(thoughtLevelContract, "max")
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("session/prompt: %v", err)
	}

	bodies := transport.Bodies()
	if len(bodies) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(bodies))
	}
	if model, effort := bodies[0]["model"], bodies[0]["reasoning_effort"]; model != "glm-5.2" || effort != "high" {
		t.Fatalf("HTTP model=%v effort=%v, want the pair the turn started with: glm-5.2/high", model, effort)
	}
}

type liveOffer struct {
	mu     sync.Mutex
	now    time.Time
	models []providermodeldiscovery.Model
	err    error
	gate   func()
	host   string
	urls   []string
}

func (o *liveOffer) hold() (entered <-chan struct{}, release func()) {
	in := make(chan struct{})
	out := make(chan struct{})
	o.mu.Lock()
	o.gate = func() {
		close(in)
		<-out
	}
	o.mu.Unlock()
	return in, func() { close(out) }
}

func (o *liveOffer) set(models []providermodeldiscovery.Model, err error, advance time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.models, o.err, o.now = models, err, o.now.Add(advance)
}

func (o *liveOffer) discover(_ context.Context, profile config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
	o.mu.Lock()
	o.urls = append(o.urls, profile.BaseURL)
	models, err, gate := o.models, o.err, o.gate
	o.gate = nil
	o.mu.Unlock()
	if gate != nil {
		gate()
	}
	return models, err
}

func (o *liveOffer) clock() time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.now
}

type thoughtLevelSession struct {
	failProvider *atomic.Bool
	t            *testing.T
	h            *clientHarness
	ctx          context.Context
	id           string
	transport    *testutil.ChatTransport
}

func newThoughtLevelSession(t *testing.T, ctx context.Context, model string, offer *liveOffer) *thoughtLevelSession {
	t.Helper()
	transport := &testutil.ChatTransport{}
	deps := testDeps(t)
	deps.ResolveConfig = func(_ string, o config.Overrides) (config.ResolvedConfig, error) {
		selected := model
		if o.Provider.Model != "" {
			selected = o.Provider.Model
		}
		offer.mu.Lock()
		defer offer.mu.Unlock()
		return config.ResolvedConfig{Provider: config.ProviderProfile{
			Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible,
			BaseURL: "http://" + offer.host + "qg.test/v1", APIKey: "sk-test", Model: selected,
		}, MaxTurns: 1}, nil
	}
	deps.DiscoverModels = offer.discover
	deps.Now = offer.clock
	failProvider := &atomic.Bool{}
	deps.NewProvider = func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		if failProvider.CompareAndSwap(true, false) {
			return nil, errors.New("provider unavailable")
		}
		return providers.New(profile, providers.Options{HTTPClient: &http.Client{Transport: transport}})
	}
	h := newHarness(t, deps)
	t.Cleanup(h.stop)
	var created NewSessionResult
	if err := h.client.Call(ctx, MethodSessionNew, NewSessionParams{Cwd: t.TempDir()}, &created); err != nil {
		t.Fatalf("session/new: %v", err)
	}
	return &thoughtLevelSession{failProvider: failProvider, t: t, h: h, ctx: ctx, id: created.SessionID, transport: transport}
}

func (s *thoughtLevelSession) failNextProvider() { s.failProvider.Store(true) }

func (s *thoughtLevelSession) set(value string) ([]SessionConfigOption, error) {
	var result SetSessionConfigOptionResult
	err := s.h.client.Call(s.ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: s.id, ConfigID: thoughtLevelContract, Value: value}, &result)
	return result.ConfigOptions, err
}

func (s *thoughtLevelSession) prompt(wantEffort string, wantNotice string) {
	s.t.Helper()
	before := len(s.transport.Bodies())
	if err := s.h.client.Call(s.ctx, MethodSessionPrompt, PromptParams{SessionID: s.id, Prompt: []ContentBlock{TextBlock("hi")}}, &PromptResult{}); err != nil {
		s.t.Fatalf("session/prompt: %v", err)
	}
	bodies := s.transport.Bodies()
	if len(bodies) == before {
		s.t.Fatal("prompt sent no chat request")
	}
	got, present := bodies[len(bodies)-1]["reasoning_effort"]
	s.t.Logf("HTTP model=%v reasoning_effort=%v present=%v", bodies[len(bodies)-1]["model"], got, present)
	if wantEffort == "" && present || wantEffort != "" && got != wantEffort {
		s.t.Fatalf("reasoning_effort = %v (present %v), want %q", got, present, wantEffort)
	}
	if wantNotice == "" {
		return
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case text := <-s.h.updates:
			if strings.Contains(text, wantNotice) {
				s.t.Logf("notice %q", strings.TrimSpace(text))
				return
			}
		case <-deadline:
			s.t.Fatalf("no session/update text with %q", wantNotice)
		}
	}
}

func TestACPThoughtLevelFollowsDiscoveryThatArrivesAfterTheSessionOpens(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{err: errors.New("models endpoint unavailable")}
	s := newThoughtLevelSession(t, ctx, "live-reasoner", offer)
	offer.set([]providermodeldiscovery.Model{{ID: "live-reasoner", Reasoning: true}}, nil, 0)
	offer.set([]providermodeldiscovery.Model{{ID: "live-reasoner", Reasoning: true}}, nil, 6*time.Minute)
	options, err := s.set("high")
	t.Logf("set high after late discovery: err=%v", err)
	if err != nil {
		t.Fatalf("set high after discovery answered: %v", err)
	}
	assertThoughtLevel(t, options, "high", "auto", "low", "medium", "high", "xhigh", "max")
	s.prompt("high", "")
}

func TestACPTurnResolvesThePreferenceAgainstTheCurrentOffer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{models: []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true}}}
	s := newThoughtLevelSession(t, ctx, "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatalf("set max: %v", err)
	}
	s.prompt("max", "")
	stale := 6 * time.Minute
	offer.set([]providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low", "high"}, DefaultReasoningEffort: "high"}}, nil, stale)
	s.prompt("high", `reasoning effort "max" is not supported by kimi-k3; using high instead`)
	offer.set([]providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low", "high"}}}, nil, stale)
	s.prompt("low", "using low instead")
	offer.set([]providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low", "high", "max"}}}, nil, stale)
	s.prompt("max", "")
}

func TestACPThoughtLevelIgnoresCaseAndSpaces(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s := newThoughtLevelSession(t, ctx, "kimi-k3", &liveOffer{models: []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true}}})
	for _, tc := range []struct{ value, current string }{{"HIGH", "high"}, {" Auto ", "auto"}} {
		options, err := s.set(tc.value)
		t.Logf("set %q: err=%v", tc.value, err)
		if err != nil {
			t.Fatalf("set %q: %v", tc.value, err)
		}
		assertThoughtLevel(t, options, tc.current, "auto", "low", "medium", "high", "xhigh", "max")
	}
}

func (s *thoughtLevelSession) setModel(model string) []SessionConfigOption {
	s.t.Helper()
	var result SetSessionConfigOptionResult
	if err := s.h.client.Call(s.ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: s.id, ConfigID: configIDModel, Value: model}, &result); err != nil {
		s.t.Fatalf("set model %s: %v", model, err)
	}
	return result.ConfigOptions
}

func (s *thoughtLevelSession) promptAsync() <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- s.h.client.Call(s.ctx, MethodSessionPrompt, PromptParams{SessionID: s.id, Prompt: []ContentBlock{TextBlock("hi")}}, &PromptResult{})
	}()
	return done
}

func (s *thoughtLevelSession) lastRequest() (any, any) {
	s.t.Helper()
	bodies := s.transport.Bodies()
	if len(bodies) == 0 {
		s.t.Fatal("no chat request")
	}
	body := bodies[len(bodies)-1]
	s.t.Logf("HTTP #%d model=%v reasoning_effort=%v", len(bodies), body["model"], body["reasoning_effort"])
	return body["model"], body["reasoning_effort"]
}

var (
	kimiFull    = []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true}, {ID: "glm-5.2", Reasoning: true}}
	kimiReduced = []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low", "high"}}, {ID: "glm-5.2", Reasoning: true}}
	kimiWidened = []providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low", "high", "max"}}, {ID: "glm-5.2", Reasoning: true}}
)

func TestACPModelSwitchDuringTheTurnDiscoveryWaitsForTheNextTurn(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, ctx, "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatalf("set max: %v", err)
	}
	offer.set(kimiFull, nil, 6*time.Minute)
	entered, release := offer.hold()
	done := s.promptAsync()
	<-entered
	setDone := make(chan error, 1)
	go func() {
		var result SetSessionConfigOptionResult
		setDone <- s.h.client.Call(s.ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{SessionID: s.id, ConfigID: configIDModel, Value: "glm-5.2"}, &result)
	}()
	release()
	if err := <-setDone; err != nil {
		t.Fatalf("set model glm-5.2: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("prompt: %v", err)
	}
	if model, effort := s.lastRequest(); model != "kimi-k3" || effort != "max" {
		t.Fatalf("turn in progress sent %v/%v, want kimi-k3/max captured before the switch", model, effort)
	}
	s.prompt("", "")
	if model, _ := s.lastRequest(); model != "glm-5.2" {
		t.Fatalf("next turn model = %v, want glm-5.2", model)
	}
}

func TestACPConcurrentDiscoverySharesTheInFlightOffer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, ctx, "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatalf("set max: %v", err)
	}
	offer.set([]providermodeldiscovery.Model{{ID: "kimi-k3", Reasoning: true, ReasoningEfforts: []string{"low"}}}, nil, 6*time.Minute)
	entered, release := offer.hold()
	done := s.promptAsync()
	<-entered
	offer.set(kimiWidened, nil, time.Second)
	release()
	if err := <-done; err != nil {
		t.Fatalf("prompt: %v", err)
	}
	if _, effort := s.lastRequest(); effort != "low" {
		t.Fatalf("turn sent %v, want low from the shared in-flight offer", effort)
	}
	if _, err := s.set("max"); err == nil {
		t.Fatal("set max with the shared in-flight offer")
	}
	offer.mu.Lock()
	if len(offer.urls) != 2 {
		t.Fatalf("discovery attempts = %d, want 2", len(offer.urls))
	}
	offer.mu.Unlock()
	offer.set(kimiWidened, nil, 6*time.Minute)
	s.prompt("max", "")
}

func TestACPReselectingTheSameModelKeepsThePreference(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, ctx, "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatalf("set max: %v", err)
	}
	offer.set(kimiReduced, nil, 6*time.Minute)
	s.prompt("low", "using low instead")
	options := s.setModel("kimi-k3")
	assertThoughtLevel(t, options, "low", "auto", "low", "high")
	offer.set(kimiWidened, nil, 6*time.Minute)
	s.prompt("max", "")
}

func TestACPSubstitutionNoticeSurvivesATurnThatFailsToStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, ctx, "kimi-k3", offer)
	s.failNextProvider()
	if _, err := s.set("max"); err != nil {
		t.Fatalf("set max: %v", err)
	}
	offer.set(kimiReduced, nil, 6*time.Minute)
	if err := <-s.promptAsync(); err == nil {
		t.Fatal("first prompt must fail to build the provider")
	}
	s.prompt("low", "using low instead")
}

func TestACPProviderChangeRefreshesOffer(t *testing.T) {
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, t.Context(), "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatal(err)
	}
	offer.mu.Lock()
	offer.host, offer.models = "new.", kimiReduced
	offer.mu.Unlock()
	s.prompt("low", "using low instead")
	offer.mu.Lock()
	defer offer.mu.Unlock()
	if len(offer.urls) != 2 || offer.urls[1] != "http://new.qg.test/v1" {
		t.Fatalf("discovery endpoints: %v", offer.urls)
	}
}

func TestACPModelSwitchRefreshesOffer(t *testing.T) {
	offer := &liveOffer{models: kimiFull}
	s := newThoughtLevelSession(t, t.Context(), "kimi-k3", offer)
	if _, err := s.set("max"); err != nil {
		t.Fatal(err)
	}
	offer.set([]providermodeldiscovery.Model{{ID: "glm-5.2", ReasoningEfforts: []string{"low", "max"}}}, nil, 6*time.Minute)
	s.setModel("glm-5.2")
	s.prompt("max", "")
}

func TestACPFailedRefreshKeepsOfferForWindow(t *testing.T) {
	offer := &liveOffer{models: kimiReduced}
	s := newThoughtLevelSession(t, t.Context(), "kimi-k3", offer)
	offer.set(nil, errors.New("offline"), 6*time.Minute)
	for range 2 {
		if _, err := s.set("max"); err == nil {
			t.Fatal("lost last good offer")
		}
	}
	offer.mu.Lock()
	defer offer.mu.Unlock()
	if len(offer.urls) != 3 {
		t.Fatalf("discovery attempts = %d, want 3", len(offer.urls))
	}
}
