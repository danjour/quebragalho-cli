package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func customEndpointProfile(key string) config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "meu-gw",
		CatalogID:    "qg",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      "https://openrouter.ai/api/v1",
		APIKey:       key,
		Model:        "llama3",
	}
}

func gatewayProfile(key string) config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "qg",
		CatalogID:    "qg",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      "https://api.quebragalho.dev/v1",
		APIKey:       key,
	}
}

func TestFindQGProfileSkipsCustomEndpointProfiles(t *testing.T) {
	custom, gateway := customEndpointProfile("sk-third-party"), gatewayProfile("sk-qg")

	got, err := findQGProfile(config.ResolvedConfig{Provider: custom, Providers: []config.ProviderProfile{custom, gateway}})
	if err != nil || got.Name != "qg" || got.APIKey != "sk-qg" {
		t.Fatalf("findQGProfile = (%q, %v), want the real qg profile even when the custom one came first", got.Name, err)
	}
	if got, err := findQGProfile(config.ResolvedConfig{Provider: custom, Providers: []config.ProviderProfile{custom}}); err == nil {
		t.Fatalf("findQGProfile picked %q with only a custom endpoint profile configured", got.Name)
	}
}

func TestQGAccountClientNeverCarriesCustomEndpointKey(t *testing.T) {
	custom, gateway := customEndpointProfile("sk-third-party"), gatewayProfile("sk-qg")
	resolveWith := func(providers ...config.ProviderProfile) appDeps {
		deps := commandCenterDeps(t)
		deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{ActiveProvider: custom.Name, Provider: custom, Providers: providers}, nil
		}
		return deps
	}

	var stderr bytes.Buffer
	if client, code := resolveQGAccountClient(&stderr, resolveWith(custom), false); client != nil || code == exitSuccess {
		t.Fatalf("custom-only config built a QG account client (code %d); balance/usage/key/models would send its key to the gateway", code)
	}

	client, code := resolveQGAccountClient(&stderr, resolveWith(custom, gateway), false)
	account, ok := client.(*qgaccount.Client)
	if code != exitSuccess || !ok || account.APIKey != "sk-qg" {
		t.Fatalf("client = %#v code=%d, want a client carrying the qg key", client, code)
	}
}

func TestQGCredentialProfileIgnoresCustomEndpointProfiles(t *testing.T) {
	withAuthStore(t)
	custom, gateway := customEndpointProfile("sk-third-party"), gatewayProfile("sk-qg")

	if got, ok := qgCredentialProfile(config.ResolvedConfig{Provider: custom, Providers: []config.ProviderProfile{custom}}); ok {
		t.Fatalf("qgCredentialProfile fell back to %q", got.Name)
	}
	got, ok := qgCredentialProfile(config.ResolvedConfig{Provider: custom, Providers: []config.ProviderProfile{custom, gateway}})
	if !ok || got.Name != "qg" {
		t.Fatalf("qgCredentialProfile = (%q, %v), want the real qg profile", got.Name, ok)
	}
}

func TestInteractiveSetupDoesNotSwitchToCustomEndpointProfile(t *testing.T) {
	withAuthStore(t)
	keyless := config.ProviderProfile{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible}
	custom := customEndpointProfile("sk-third-party")
	resolved := config.ResolvedConfig{
		ActiveProvider: "work",
		Provider:       keyless,
		Providers:      []config.ProviderProfile{keyless, custom},
	}
	got, onboarding := resolveInteractiveSetup(resolved)
	if !onboarding || got.Provider.Name != "work" || got.ActiveProvider != "work" {
		t.Fatalf("provider=%q active=%q onboarding=%v, want work/work/true: a custom endpoint key must not stand in for the qg login", got.Provider.Name, got.ActiveProvider, onboarding)
	}
}

func loginForLogoutTest(t *testing.T, deps appDeps, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := runWithDeps(append([]string{"login"}, args...), &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("login %v exit = %d: %s", args, code, stderr.String())
	}
}

func logoutCustomEndpointDeps(t *testing.T) (appDeps, string) {
	t.Helper()
	deps, configPath := logoutEnv(t)
	deps.validateLoginKey = func(context.Context, string) error { return nil }
	deps.validateEndpointKey = func(context.Context, string, string) error { return nil }
	return deps, configPath
}

func assertCustomEndpointKeyKept(t *testing.T, configPath string) {
	t.Helper()
	if key, ok, _ := credentialStore(t, configPath).Get("meu-gw"); !ok || key != "sk-third-party" {
		t.Fatalf("vault key for meu-gw = (%q, %v), want sk-third-party kept", key, ok)
	}
	for _, p := range readLoginConfig(t, configPath).Providers {
		if p.Name == "meu-gw" && p.APIKeyStored {
			return
		}
	}
	t.Fatal("meu-gw lost its apiKeyStored marker or profile")
}

func TestLogoutLeavesCustomEndpointKeyAlone(t *testing.T) {
	deps, configPath := logoutCustomEndpointDeps(t)
	loginForLogoutTest(t, deps, "--base-url", "https://openrouter.ai/api/v1", "--name", "meu-gw", "--api-key", "sk-third-party")
	loginForLogoutTest(t, deps, "--api-key", "sk-qg")

	result, err := logoutQG(deps, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.KeyRemoved {
		t.Fatalf("result = %+v, want the qg key removed", result)
	}
	if _, ok, _ := credentialStore(t, configPath).Get("qg"); ok {
		t.Error("qg vault key still present")
	}
	assertCustomEndpointKeyKept(t, configPath)
}

func TestLogoutWithOnlyCustomEndpointRemovesNothing(t *testing.T) {
	deps, configPath := logoutCustomEndpointDeps(t)
	loginForLogoutTest(t, deps, "--base-url", "https://openrouter.ai/api/v1", "--name", "meu-gw", "--api-key", "sk-third-party")

	result, err := logoutQG(deps, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed || result.KeyRemoved || result.InlineCleared {
		t.Fatalf("result = %+v, want nothing removed: the only saved key belongs to a custom endpoint", result)
	}
	assertCustomEndpointKeyKept(t, configPath)
}
