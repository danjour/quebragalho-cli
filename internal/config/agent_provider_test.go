package config

import (
	"strings"
	"testing"
)

func TestAnOfficialClientProfileCarriesNoEndpointAndNoKey(t *testing.T) {
	userPath := writeConfig(t, `{
		"activeProvider": "work-gemini",
		"providers": [{
			"name": "work-gemini",
			"catalogID": "gemini-agent",
			"baseURL": "https://elsewhere.example/v1",
			"apiKey": "sk-should-not-stick",
			"apiKeyEnv": "GEMINI_API_KEY",
			"agentAuthMethod": "oauth-personal"
		}]
	}`)
	resolved, err := Resolve(ResolveOptions{
		UserConfigPath: userPath,
		Env:            map[string]string{"GEMINI_API_KEY": "from-env", "GOOGLE_API_KEY": "from-env"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got := resolved.Provider
	if got.ProviderKind != ProviderKindACPAgent || got.AuthMethod != AuthMethodAgent || !got.UsesAgentLogin() {
		t.Fatalf("profile = %+v, want an acp-agent signed in through its client", got)
	}
	if got.BaseURL != "" || got.APIKey != "" || got.APIKeyEnv != "" {
		t.Fatalf("the profile kept an endpoint or a key: %+v", got)
	}
	if got.Model != "default" || got.AgentAuthMethod != "oauth-personal" {
		t.Fatalf("model %q / agent auth method %q, want default / oauth-personal", got.Model, got.AgentAuthMethod)
	}
}

func TestAnOfficialClientIsNotAnAPIKeyOrOAuthProvider(t *testing.T) {
	for method, want := range map[string]string{
		AuthMethodAPIKey: "does not accept an API key",
		AuthMethodOAuth:  "does not support account login",
	} {
		userPath := writeConfig(t, `{"activeProvider":"c","providers":[{"name":"c","catalogID":"claude-agent","authMethod":"`+method+`"}]}`)
		if _, err := Resolve(ResolveOptions{UserConfigPath: userPath, Env: map[string]string{}}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("authMethod %s: error = %v, want it to mention %q", method, err, want)
		}
	}
}

func TestTheAgentKindNeedsAnOfficialClientFromTheCatalog(t *testing.T) {
	userPath := writeConfig(t, `{"activeProvider":"x","providers":[{"name":"x","provider_kind":"acp-agent","model":"m"}]}`)
	if _, err := Resolve(ResolveOptions{UserConfigPath: userPath, Env: map[string]string{}}); err == nil || !strings.Contains(err.Error(), "official client") {
		t.Fatalf("error = %v, want a hand-written acp-agent profile without a catalog entry to be rejected", err)
	}
}

func TestAProjectConfigCannotDefineAnOfficialClientProvider(t *testing.T) {
	userPath := writeConfig(t, `{"activeProvider":"qg","providers":[{"name":"qg","catalogID":"qg","apiKey":"k"}]}`)
	for _, project := range []string{
		`{"providers":[{"name":"p","catalogID":"codex-agent"}]}`,
		`{"providers":[{"name":"p","provider_kind":"acp-agent","model":"m"}]}`,
	} {
		_, err := Resolve(ResolveOptions{UserConfigPath: userPath, ProjectConfigPath: writeConfig(t, project), Env: map[string]string{}})
		if err == nil || !strings.Contains(err.Error(), "project config cannot define provider") {
			t.Fatalf("project %s: error = %v, want the project provider rejected", project, err)
		}
	}
}
