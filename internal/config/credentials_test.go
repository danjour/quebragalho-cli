package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeKeyGetter struct {
	keys map[string]string
	err  error
}

func (f fakeKeyGetter) Get(provider string) (string, bool, error) {
	if f.err != nil {
		return "", false, f.err
	}
	v, ok := f.keys[provider]
	return v, ok, nil
}

type fakeKeySetter struct {
	keys   map[string]string
	setErr error
}

func (f *fakeKeySetter) Set(provider, key string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.keys[provider] = key
	return nil
}

func TestApplyStoredAPIKey(t *testing.T) {
	store := fakeKeyGetter{keys: map[string]string{"openai": "sk-stored"}}

	got := ApplyStoredAPIKey(ProviderProfile{Name: "openai", APIKeyStored: true}, store)
	if got.APIKey != "sk-stored" {
		t.Fatalf("expected stored key to fill empty APIKey, got %q", got.APIKey)
	}

	got = ApplyStoredAPIKey(ProviderProfile{Name: "openai"}, store)
	if got.APIKey != "" {
		t.Fatalf("expected no load without APIKeyStored, got %q", got.APIKey)
	}

	got = ApplyStoredAPIKey(ProviderProfile{Name: "openai", APIKeyStored: true, APIKey: "sk-inline"}, store)
	if got.APIKey != "sk-inline" {
		t.Fatalf("inline key must win, got %q", got.APIKey)
	}

	got = ApplyStoredAPIKey(ProviderProfile{Name: "anthropic", APIKeyStored: true}, store)
	if got.APIKey != "" {
		t.Fatalf("expected no key for unstored provider, got %q", got.APIKey)
	}

	got = ApplyStoredAPIKey(ProviderProfile{Name: "openai", APIKeyStored: true}, nil)
	if got.APIKey != "" {
		t.Fatalf("nil store must leave profile unchanged, got %q", got.APIKey)
	}

	got = ApplyStoredAPIKey(ProviderProfile{APIKeyStored: true}, store)
	if got.APIKey != "" {
		t.Fatalf("empty name must not be filled, got %q", got.APIKey)
	}
}

func TestMigratePlaintextProviderKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfgJSON := `{"activeProvider":"openai","providers":[` +
		`{"name":"openai","apiKey":"sk-PLAINTEXT","model":"gpt"},` +
		`{"name":"local","baseURL":"http://localhost"},` +
		`{"name":"acme","apiKeyEnv":"ACME_KEY"}]}`
	if err := os.WriteFile(path, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &fakeKeySetter{keys: map[string]string{}}

	n, err := MigratePlaintextProviderKeys(path, store)
	if err != nil || n != 1 {
		t.Fatalf("migrate = %d,%v; want 1,nil", n, err)
	}
	if store.keys["openai"] != "sk-PLAINTEXT" {
		t.Fatalf("key not moved to store: %v", store.keys)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "sk-PLAINTEXT") {
		t.Fatalf("plaintext key still in config.json:\n%s", raw)
	}
	if !strings.Contains(string(raw), "apiKeyStored") {
		t.Fatalf("apiKeyStored marker not written:\n%s", raw)
	}
	if n2, _ := MigratePlaintextProviderKeys(path, store); n2 != 0 {
		t.Fatalf("second migrate = %d, want 0", n2)
	}
}

func TestMigrateLeavesKeyWhenStoreSetFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"providers":[{"name":"openai","apiKey":"sk-KEEP"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &fakeKeySetter{keys: map[string]string{}, setErr: errors.New("keychain locked")}
	n, err := MigratePlaintextProviderKeys(path, store)
	if err != nil || n != 0 {
		t.Fatalf("migrate with failing store = %d,%v; want 0,nil", n, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "sk-KEEP") {
		t.Fatalf("a failed Set must not strand the key; config.json:\n%s", raw)
	}
}

func TestClearProviderKeyStored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"providers":[{"name":"openai","apiKeyStored":true},{"name":"other","apiKeyStored":true}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cleared, err := ClearProviderKeyStored(path, "openai")
	if err != nil || !cleared {
		t.Fatalf("clear = %v,%v; want true,nil", cleared, err)
	}
	raw, _ := os.ReadFile(path)
	var cfg FileConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, p := range cfg.Providers {
		if p.Name == "openai" && p.APIKeyStored {
			t.Fatal("openai marker should be cleared")
		}
		if p.Name == "other" && !p.APIKeyStored {
			t.Fatal("other marker should be untouched")
		}
	}
	if cleared, _ := ClearProviderKeyStored(path, "openai"); cleared {
		t.Fatal("second clear should report no change")
	}
	if cleared, _ := ClearProviderKeyStored(path, "nope"); cleared {
		t.Fatal("unknown provider should report no change")
	}
}

func TestProviderProfileAPIKeyStoredRoundTrips(t *testing.T) {
	var p ProviderProfile
	if err := p.UnmarshalJSON([]byte(`{"name":"openai","apiKeyStored":true}`)); err != nil {
		t.Fatal(err)
	}
	if !p.APIKeyStored {
		t.Fatal("expected apiKeyStored=true to decode")
	}
	if p.APIKey != "" {
		t.Fatalf("no inline key expected, got %q", p.APIKey)
	}
}

func TestSecureProviderProfileReportsStoreFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	profile := ProviderProfile{Name: "qg", APIKey: "sk-fallback-test"}

	t.Setenv("QG_CRED_STORAGE", "bogus")
	secured, fellBack := SecureProviderProfile(profile, path)
	if !fellBack {
		t.Fatal("expected fallback flag when the credential store is unavailable")
	}
	if secured.APIKey != "sk-fallback-test" {
		t.Fatalf("fail-soft must keep the inline key, got %q", secured.APIKey)
	}
	if secured.APIKeyStored {
		t.Fatal("fallback profile must not claim apiKeyStored")
	}

	t.Setenv("QG_CRED_STORAGE", "encrypted-file")
	secured, fellBack = SecureProviderProfile(profile, path)
	if fellBack {
		t.Fatal("expected no fallback when the store accepts the key")
	}
	if secured.APIKey != "" || !secured.APIKeyStored {
		t.Fatalf("capture flip expected (key moved to store), got %#v", secured)
	}

	if _, fellBack := SecureProviderProfile(ProviderProfile{Name: "qg"}, path); fellBack {
		t.Fatal("a profile with no key must not report a fallback")
	}
}

func TestOAuthLoginCandidates(t *testing.T) {
	cases := []struct {
		name    string
		profile ProviderProfile
		want    []string
	}{
		{
			name:    "renamed keyless profile falls back to catalog id",
			profile: ProviderProfile{Name: "galho", CatalogID: "qg"},
			want:    []string{"galho", "qg"},
		},
		{
			name:    "case-variant name keeps distinct catalog-id candidate",
			profile: ProviderProfile{Name: "QG", CatalogID: "qg"},
			want:    []string{"QG", "qg"},
		},
		{
			name:    "exact-duplicate name and catalog id collapse",
			profile: ProviderProfile{Name: "qg", CatalogID: "qg"},
			want:    []string{"qg"},
		},
		{
			name:    "own inline key blocks every candidate",
			profile: ProviderProfile{Name: "galho-work", CatalogID: "qg", APIKey: "sk-work"},
			want:    nil,
		},
		{
			name:    "own auth header blocks every candidate",
			profile: ProviderProfile{Name: "acme", CatalogID: "qg", AuthHeaderValue: "Bearer x"},
			want:    nil,
		},
		{
			name:    "stored-key profile blocks every candidate",
			profile: ProviderProfile{Name: "galho-stored", CatalogID: "qg", APIKeyStored: true},
			want:    nil,
		},
		{
			name:    "env-only profile still yields candidates",
			profile: ProviderProfile{Name: "galho-env", CatalogID: "qg", APIKeyEnv: "QUEBRAGALHO_API_KEY"},
			want:    []string{"galho-env", "qg"},
		},
		{
			name:    "an official client holds the login, so no stored OAuth login is looked up",
			profile: ProviderProfile{Name: "gemini", CatalogID: "gemini-agent", AuthMethod: AuthMethodAgent},
			want:    nil,
		},
		{
			name:    "empty profile yields no candidates",
			profile: ProviderProfile{},
			want:    nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.profile.OAuthLoginCandidates()
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("OAuthLoginCandidates() = %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestProviderProfileMissingCredentialEnv(t *testing.T) {
	cases := []struct {
		name    string
		profile ProviderProfile
		wantEnv string
		want    bool
	}{
		{
			name:    "catalog provider requiring auth",
			profile: ProviderProfile{Name: "qg", CatalogID: "qg"},
			wantEnv: "QUEBRAGALHO_API_KEY",
			want:    true,
		},
		{
			name:    "local catalog provider",
			profile: ProviderProfile{Name: "local", CatalogID: "ollama"},
			want:    false,
		},
		{
			name: "hosted profile still requires its key",
			profile: ProviderProfile{
				Name:         "atomic-chat",
				ProviderKind: ProviderKindOpenAICompatible,
				BaseURL:      "https://api.atomic.chat/v1",
				APIKeyEnv:    "ATOMIC_CHAT_API_KEY",
			},
			wantEnv: "ATOMIC_CHAT_API_KEY",
			want:    true,
		},
		{
			name:    "local atomic chat runtime needs no credential",
			profile: ProviderProfile{Name: "atomic-local", CatalogID: "atomic-chat-local"},
			want:    false,
		},
		{
			name:    "credential resolved via inline key",
			profile: ProviderProfile{Name: "openai", ProviderKind: ProviderKindOpenAI, APIKey: "sk-test"},
			want:    false,
		},
		{
			name: "custom openai compatible with no credential configured",
			profile: ProviderProfile{
				Name:      "local-llama",
				CatalogID: "custom-openai-compatible",
				BaseURL:   "http://192.168.1.50:8080/v1",
			},
			want: false,
		},
		{
			name: "openai compatible with explicit non-default api key env",
			profile: ProviderProfile{
				Name:         "local-llama",
				ProviderKind: ProviderKindOpenAICompatible,
				APIKeyEnv:    "LLAMA_CPP_API_KEY",
			},
			wantEnv: "LLAMA_CPP_API_KEY",
			want:    true,
		},
		{
			name: "custom openai compatible with stale legacy default env",
			profile: ProviderProfile{
				Name:      "local-llama",
				CatalogID: "custom-openai-compatible",
				APIKeyEnv: "OPENAI_API_KEY",
			},
			want: false,
		},
		{
			name:    "openai compatible without catalog falls back to provider kind",
			profile: ProviderProfile{Name: "custom", ProviderKind: ProviderKindOpenAICompatible},
			wantEnv: "OPENAI_API_KEY",
			want:    true,
		},
		{
			name:    "legacy Provider string field fallback",
			profile: ProviderProfile{Name: "legacy", Provider: "anthropic"},
			wantEnv: "ANTHROPIC_API_KEY",
			want:    true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotEnv, got := c.profile.MissingCredentialEnv()
			if got != c.want || gotEnv != c.wantEnv {
				t.Fatalf("MissingCredentialEnv() = (%q, %v), want (%q, %v)", gotEnv, got, c.wantEnv, c.want)
			}
		})
	}
}

func TestClearProviderInlineKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"providers":[{"name":"qg","apiKey":"sk-qg","apiKeyStored":true},{"name":"other","apiKey":"sk-other"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cleared, err := ClearProviderInlineKey(path, "qg")
	if err != nil || !cleared {
		t.Fatalf("clear = %v,%v; want true,nil", cleared, err)
	}
	raw, _ := os.ReadFile(path)
	var cfg FileConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 || cfg.Providers[0].Name != "qg" || cfg.Providers[0].APIKey != "" || cfg.Providers[0].APIKeyStored {
		t.Fatalf("qg profile = %+v, want kept with empty apiKey", cfg.Providers)
	}
	if cfg.Providers[1].APIKey != "sk-other" {
		t.Fatalf("other apiKey = %q, want untouched", cfg.Providers[1].APIKey)
	}
	if cleared, _ := ClearProviderInlineKey(path, "qg"); cleared {
		t.Fatal("second clear should report no change")
	}
}
