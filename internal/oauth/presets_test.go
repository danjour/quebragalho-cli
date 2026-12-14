package oauth

import (
	"strings"
	"testing"
)

func TestScopesOrPresetReturnsACopy(t *testing.T) {
	preset := []string{"openid", "profile"}
	got := scopesOrPreset("", preset)
	if len(got) != 2 || got[0] != "openid" {
		t.Fatalf("got %v, want the preset scopes", got)
	}
	got[0] = "MUTATED"
	if preset[0] != "openid" {
		t.Fatalf("scopesOrPreset aliased the shared preset slice: %v", preset)
	}
}

func TestResolveConfigUsesHuggingFacePreset(t *testing.T) {
	r := NewRegistry()
	env := map[string]string{
		"QG_OAUTH_ALLOW_PRESETS":         "1",
		"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "hf-client",
	}
	cfg, flow, err := r.ResolveConfig("huggingface", env)
	if err != nil {
		t.Fatalf("ResolveConfig(huggingface): %v", err)
	}
	if cfg.ClientID != "hf-client" {
		t.Fatalf("client_id = %q", cfg.ClientID)
	}
	if cfg.AuthorizationEndpoint != "https://huggingface.co/oauth/authorize" {
		t.Fatalf("authorize = %q", cfg.AuthorizationEndpoint)
	}
	if cfg.TokenEndpoint != "https://huggingface.co/oauth/token" {
		t.Fatalf("token = %q", cfg.TokenEndpoint)
	}
	if cfg.DeviceAuthorizationEndpoint != "https://huggingface.co/oauth/device" {
		t.Fatalf("device = %q", cfg.DeviceAuthorizationEndpoint)
	}
	if cfg.IssuerURL != "https://huggingface.co" {
		t.Fatalf("issuer = %q", cfg.IssuerURL)
	}
	if flow != FlowDevice {
		t.Fatalf("flow = %q, want device", flow)
	}
	wantScopes := []string{"openid", "profile", "email", "inference-api"}
	if len(cfg.Scopes) != len(wantScopes) {
		t.Fatalf("preset scopes = %v, want %v", cfg.Scopes, wantScopes)
	}
	for i, want := range wantScopes {
		if cfg.Scopes[i] != want {
			t.Fatalf("preset scopes = %v, want %v", cfg.Scopes, wantScopes)
		}
	}
}

func TestEnvWithPresetsAllowedEnablesPreset(t *testing.T) {
	r := NewRegistry()
	base := map[string]string{"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "hf-client"}
	if _, _, err := r.ResolveConfig("huggingface", base); err == nil || !strings.Contains(err.Error(), "QG_OAUTH_HUGGINGFACE_TOKEN_URL") {
		t.Fatalf("err = %v, want the preset endpoints withheld without the opt-in", err)
	}
	cfg, _, err := r.ResolveConfig("huggingface", envWithPresetsAllowed(base))
	if err != nil {
		t.Fatalf("envWithPresetsAllowed should enable the huggingface preset: %v", err)
	}
	if cfg.TokenEndpoint != "https://huggingface.co/oauth/token" {
		t.Fatalf("token endpoint = %q", cfg.TokenEndpoint)
	}
}

func TestEnvWithPresetsAllowedPreservesOverrides(t *testing.T) {
	base := map[string]string{
		"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "custom-id",
		"QG_OAUTH_HUGGINGFACE_TOKEN_URL": "https://idp.example.com/token",
	}
	env := envWithPresetsAllowed(base)
	if env["QG_OAUTH_ALLOW_PRESETS"] != "1" {
		t.Fatalf("opt-in flag not set: %v", env)
	}
	if _, mutated := base["QG_OAUTH_ALLOW_PRESETS"]; mutated {
		t.Fatal("envWithPresetsAllowed mutated the caller's base map")
	}
	cfg, _, err := NewRegistry().ResolveConfig("huggingface", env)
	if err != nil {
		t.Fatalf("ResolveConfig with override env: %v", err)
	}
	if cfg.TokenEndpoint != "https://idp.example.com/token" {
		t.Fatalf("override dropped through the helper: token endpoint = %q", cfg.TokenEndpoint)
	}
}

func TestResolveConfigEnvOverridesPreset(t *testing.T) {
	r := NewRegistry()
	env := map[string]string{
		"QG_OAUTH_ALLOW_PRESETS":             "1",
		"QG_OAUTH_HUGGINGFACE_CLIENT_ID":     "custom-id",
		"QG_OAUTH_HUGGINGFACE_AUTHORIZE_URL": "https://idp.example.com/authorize",
		"QG_OAUTH_HUGGINGFACE_SCOPES":        "alpha beta",
		"QG_OAUTH_HUGGINGFACE_FLOW":          "loopback",
	}
	cfg, flow, err := r.ResolveConfig("huggingface", env)
	if err != nil {
		t.Fatalf("ResolveConfig(huggingface, env): %v", err)
	}
	if cfg.AuthorizationEndpoint != "https://idp.example.com/authorize" {
		t.Fatalf("env should override the authorize endpoint, got %q", cfg.AuthorizationEndpoint)
	}
	if len(cfg.Scopes) != 2 || cfg.Scopes[0] != "alpha" {
		t.Fatalf("env should override scopes, got %v", cfg.Scopes)
	}
	if flow != FlowLoopback {
		t.Fatalf("env should override flow, got %q", flow)
	}
	if cfg.TokenEndpoint != "https://huggingface.co/oauth/token" {
		t.Fatalf("non-overridden token endpoint = %q", cfg.TokenEndpoint)
	}
}

func TestResolveConfigNoPresetStillRequiresEnv(t *testing.T) {
	r := NewRegistry()
	if _, _, err := r.ResolveConfig("acme-no-preset", map[string]string{}); err == nil {
		t.Fatal("a provider with neither preset nor env config should error")
	}
}

func TestResolveConfigHuggingFaceWithoutEnvNamesClientIDAndPresetOptIn(t *testing.T) {
	r := NewRegistry()
	_, _, err := r.ResolveConfig("huggingface", map[string]string{})
	if err == nil {
		t.Fatal("huggingface must not resolve without a client ID")
	}
	for _, want := range []string{"QG_OAUTH_HUGGINGFACE_CLIENT_ID", "QG_OAUTH_ALLOW_PRESETS"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error should point at %s, got: %v", want, err)
		}
	}
}

func TestResolveConfigHuggingFaceRequiresClientID(t *testing.T) {
	r := NewRegistry()
	_, _, err := r.ResolveConfig("huggingface", map[string]string{"QG_OAUTH_ALLOW_PRESETS": "1"})
	if err == nil {
		t.Fatal("huggingface must not resolve from the preset alone (no baked-in client_id)")
	}
	if !strings.Contains(err.Error(), "QG_OAUTH_HUGGINGFACE_CLIENT_ID") {
		t.Fatalf("error should point at the env var, got: %v", err)
	}
}

func TestResolveConfigHuggingFaceWithEnvClientID(t *testing.T) {
	r := NewRegistry()
	env := map[string]string{
		"QG_OAUTH_ALLOW_PRESETS":         "1",
		"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "test-client-id-value",
		"QG_OAUTH_HUGGINGFACE_SCOPES":    "openid inference-api",
	}
	cfg, flow, err := r.ResolveConfig("huggingface", env)
	if err != nil {
		t.Fatalf("ResolveConfig(huggingface, env): %v", err)
	}
	if cfg.ClientID != "test-client-id-value" {
		t.Fatalf("client_id = %q", cfg.ClientID)
	}
	if cfg.AuthorizationEndpoint != "https://huggingface.co/oauth/authorize" {
		t.Fatalf("authorize endpoint = %q", cfg.AuthorizationEndpoint)
	}
	if cfg.DeviceAuthorizationEndpoint != "https://huggingface.co/oauth/device" {
		t.Fatalf("device endpoint = %q", cfg.DeviceAuthorizationEndpoint)
	}
	if flow != FlowDevice {
		t.Fatalf("flow = %q, want device (headless-first)", flow)
	}
	if len(cfg.Scopes) != 2 || cfg.Scopes[0] != "openid" || cfg.Scopes[1] != "inference-api" {
		t.Fatalf("env should override scopes, got %v", cfg.Scopes)
	}
}
