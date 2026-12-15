package providerconnect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/credstore"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerurl"
)

type connectHarness struct {
	t            *testing.T
	configPath   string
	tokensPath   string
	clock        time.Time
	validated    []config.ProviderProfile
	models       []string
	validateErr  error
	keyStoreErr  error
	keyBackend   string
	failKeyWrite bool
}

type failingWrites struct {
	KeyStore
}

func (failingWrites) Set(string, string) error {
	return errors.New("keyring locked")
}

func newConnectHarness(t *testing.T) *connectHarness {
	t.Helper()
	dir := t.TempDir()
	return &connectHarness{
		t:          t,
		configPath: filepath.Join(dir, "config.json"),
		tokensPath: filepath.Join(dir, "oauth-tokens.json"),
		clock:      time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
		models:     []string{"listed-model"},
		keyBackend: "encrypted-file",
	}
}

func (h *connectHarness) service() *Service {
	return New(Options{
		ConfigPath: func() (string, error) { return h.configPath, nil },
		KeyStore: func(dir string) (KeyStore, error) {
			if h.keyStoreErr != nil {
				return nil, h.keyStoreErr
			}
			store, err := credstore.New(credstore.Options{Dir: dir, Storage: h.keyBackend})
			if err != nil {
				return nil, err
			}
			if h.failKeyWrite {
				return failingWrites{KeyStore: store}, nil
			}
			return store, nil
		},
		OAuthStore: h.tokenStore,
		ValidateKey: func(_ context.Context, profile config.ProviderProfile) ([]string, error) {
			h.validated = append(h.validated, profile)
			return h.models, h.validateErr
		},
		Getenv: func(string) string { return "" },
		Now:    h.now,
	})
}

func (h *connectHarness) now() time.Time { return h.clock }

func (h *connectHarness) tokenStore() (*oauth.Store, error) {
	return oauth.NewStore(oauth.StoreOptions{FilePath: h.tokensPath, Storage: "encrypted-file", Now: h.now})
}

func (h *connectHarness) keys() KeyStore {
	h.t.Helper()
	store, err := credstore.New(credstore.Options{Dir: filepath.Dir(h.configPath), Storage: "encrypted-file"})
	if err != nil {
		h.t.Fatalf("credstore: %v", err)
	}
	return store
}

func (h *connectHarness) config() config.FileConfig {
	h.t.Helper()
	cfg, err := readUserConfig(h.configPath)
	if err != nil {
		h.t.Fatalf("read config: %v", err)
	}
	return cfg
}

func (h *connectHarness) token(name string) (oauth.Token, bool) {
	h.t.Helper()
	store, err := h.tokenStore()
	if err != nil {
		h.t.Fatalf("token store: %v", err)
	}
	token, ok, err := store.Load(oauth.ProviderKey(name))
	if err != nil {
		h.t.Fatalf("load token: %v", err)
	}
	return token, ok
}

const accountLoginBaseURL = "https://corp.example.com/v1"

func (h *connectHarness) seedAccountLogin(name string, token oauth.Token) {
	h.t.Helper()
	store, err := h.tokenStore()
	if err != nil {
		h.t.Fatalf("token store: %v", err)
	}
	if err := store.Save(oauth.ProviderKey(name), token); err != nil {
		h.t.Fatalf("seed token: %v", err)
	}
	profile := config.ProviderProfile{Name: name, CatalogID: providercatalog.QGID, BaseURL: accountLoginBaseURL, Model: "corp-model", AuthMethod: config.AuthMethodOAuth}
	if _, err := config.ReplaceProvider(h.configPath, profile, true); err != nil {
		h.t.Fatalf("seed profile: %v", err)
	}
}

func accountLoginToken(expiresAt time.Time, refresh string) oauth.Token {
	return oauth.Token{
		AccessToken:  "at-corp",
		RefreshToken: refresh,
		ExpiresAt:    expiresAt,
		Account:      "acct-1",
		Binding:      &oauth.Binding{BaseURL: accountLoginBaseURL, ClientID: "client-1", TokenEndpoint: "https://auth.example.com/token"},
	}
}

func rawConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	return string(data)
}

func TestConnectAPIKeyStoresTheKeyOnlyInTheSecureStore(t *testing.T) {
	h := newConnectHarness(t)
	result, err := h.service().ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "OpenAI", Key: " sk-live-123 ", Activate: true})
	if err != nil {
		t.Fatalf("ConnectAPIKey: %v", err)
	}
	want := Result{Name: "openai", CatalogID: "openai", Method: MethodAPIKey, Model: "gpt-4.1", Active: true}
	if result != want {
		t.Fatalf("result = %+v, want %+v", result, want)
	}
	if len(h.validated) != 1 {
		t.Fatalf("validated %d profiles, want 1", len(h.validated))
	}
	probe := h.validated[0]
	if probe.APIKey != "sk-live-123" || probe.BaseURL != "https://api.openai.com/v1" || probe.ProviderKind != config.ProviderKindOpenAI {
		t.Fatalf("validation profile = %+v, want the key checked at the OpenAI endpoint", probe)
	}
	if key, ok, err := h.keys().Get("openai"); err != nil || !ok || key != "sk-live-123" {
		t.Fatalf("stored key = (%q, %v, %v), want the key in the credential store", key, ok, err)
	}
	if raw := rawConfig(t, h.configPath); strings.Contains(raw, "sk-live-123") {
		t.Fatalf("config.json holds the key in plaintext: %s", raw)
	}
	cfg := h.config()
	if cfg.ActiveProvider != "openai" || len(cfg.Providers) != 1 {
		t.Fatalf("config = %+v, want one active openai profile", cfg)
	}
	saved := cfg.Providers[0]
	if saved.APIKey != "" || !saved.APIKeyStored || saved.AuthMethod != config.AuthMethodAPIKey || saved.CatalogID != "openai" || saved.BaseURL != "" || saved.Model != "gpt-4.1" {
		t.Fatalf("saved profile = %+v, want a keyless api-key profile marked as stored", saved)
	}
}

func TestConnectAPIKeyFailsClosedWithoutASecureStore(t *testing.T) {
	cases := map[string]func(*connectHarness){
		"store unavailable": func(h *connectHarness) { h.keyStoreErr = errors.New("no keyring") },
		"plaintext store":   func(h *connectHarness) { h.keyBackend = "file" },
		"write fails":       func(h *connectHarness) { h.failKeyWrite = true },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			h := newConnectHarness(t)
			setup(h)
			_, err := h.service().ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "openrouter", Key: "sk-or-secret", Activate: true})
			if !errors.Is(err, ErrSecureStoreRequired) {
				t.Fatalf("err = %v, want ErrSecureStoreRequired", err)
			}
			if strings.Contains(err.Error(), "sk-or-secret") {
				t.Fatalf("error leaked the key: %v", err)
			}
			if _, statErr := os.Stat(h.configPath); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("config.json was written (stat err %v): %s", statErr, rawConfig(t, h.configPath))
			}
			for _, leftover := range []string{"credentials.json", "credentials.enc"} {
				path := filepath.Join(filepath.Dir(h.configPath), leftover)
				if data, err := os.ReadFile(path); err == nil && len(data) > 0 && strings.Contains(string(data), "sk-or-secret") {
					t.Fatalf("%s holds the key: %s", leftover, data)
				}
			}
		})
	}
}

func TestConnectAPIKeyRejectedKeySavesNothingAndIsRedacted(t *testing.T) {
	h := newConnectHarness(t)
	h.validateErr = errors.New("models endpoint returned 401 for Bearer sk-ant-wrong")
	_, err := h.service().ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "anthropic", Key: "sk-ant-wrong"})
	if !errors.Is(err, ErrKeyValidation) {
		t.Fatalf("err = %v, want ErrKeyValidation", err)
	}
	if strings.Contains(err.Error(), "sk-ant-wrong") {
		t.Fatalf("error leaked the key: %v", err)
	}
	if _, statErr := os.Stat(h.configPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("config.json was written for a rejected key")
	}
	if _, ok, _ := h.keys().Get("anthropic"); ok {
		t.Fatal("a rejected key was stored")
	}
}

func TestConnectAPIKeyCustomEndpointNeedsASafeBaseURL(t *testing.T) {
	h := newConnectHarness(t)
	service := h.service()
	ctx := context.Background()
	if _, err := service.ConnectAPIKey(ctx, APIKeyRequest{CatalogID: "custom", Key: "k"}); !errors.Is(err, ErrBaseURLRequired) {
		t.Fatalf("custom without base URL err = %v, want ErrBaseURLRequired", err)
	}
	var baseURLErr *providerurl.Error
	if _, err := service.ConnectAPIKey(ctx, APIKeyRequest{CatalogID: "custom", Key: "k", BaseURL: "http://gw.example.com/v1"}); !errors.As(err, &baseURLErr) || baseURLErr.Problem != providerurl.Insecure {
		t.Fatalf("remote http err = %v, want an insecure base URL error", err)
	}
	if _, err := service.ConnectAPIKey(ctx, APIKeyRequest{CatalogID: "openai", Key: "k", BaseURL: "https://proxy.example.com/v1"}); !errors.Is(err, ErrBaseURLNotAllowed) {
		t.Fatalf("openai with a foreign base URL err = %v, want ErrBaseURLNotAllowed", err)
	}
	if len(h.validated) != 0 {
		t.Fatalf("a key was sent for validation before the base URL was accepted: %+v", h.validated)
	}

	result, err := service.ConnectAPIKey(ctx, APIKeyRequest{CatalogID: "custom", Name: "meu-gw", Key: "k", BaseURL: "https://gw.example.com/v1"})
	if err != nil {
		t.Fatalf("ConnectAPIKey custom: %v", err)
	}
	if result.Name != "meu-gw" || result.Model != "listed-model" {
		t.Fatalf("result = %+v, want the first listed model for an endpoint without a catalog default", result)
	}
	saved := h.config().Providers[0]
	if saved.BaseURL != "https://gw.example.com/v1" || saved.CatalogID != "custom" {
		t.Fatalf("saved = %+v, want the custom base URL kept", saved)
	}
	if h.validated[0].BaseURL != "https://gw.example.com/v1" {
		t.Fatalf("validated against %q, want the custom endpoint", h.validated[0].BaseURL)
	}
}

func TestConnectAPIKeyReplacesAStaleProfileOfTheSameName(t *testing.T) {
	h := newConnectHarness(t)
	stale := config.ProviderProfile{Name: "openai", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://old-proxy.example/v1", APIKeyEnv: "LEAKY", AuthHeaderValue: "Bearer old", Model: "old-model"}
	if _, err := config.UpsertProvider(h.configPath, stale, true); err != nil {
		t.Fatal(err)
	}
	if _, err := h.service().ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "openai", Key: "sk-new"}); err != nil {
		t.Fatalf("ConnectAPIKey: %v", err)
	}
	saved := h.config().Providers[0]
	if saved.BaseURL != "" || saved.ProviderKind != "" || saved.APIKeyEnv != "" || saved.AuthHeaderValue != "" {
		t.Fatalf("saved = %+v, want no field of the old endpoint left behind", saved)
	}
}

func TestStatusAndProfilesKeepOAuthAndAPIKeyProvidersSideBySide(t *testing.T) {
	h := newConnectHarness(t)
	h.seedAccountLogin("corp", accountLoginToken(h.clock.Add(time.Hour), "rt-1"))
	service := h.service()
	if _, err := service.ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "openai", Key: "sk-openai", Activate: true}); err != nil {
		t.Fatalf("ConnectAPIKey: %v", err)
	}

	statuses, err := service.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	byName := map[string]ProviderStatus{}
	for _, status := range statuses {
		byName[status.Name] = status
	}
	if got := byName["corp"]; got.Method != MethodOAuth || got.State != StateConnected || got.Active || got.Label != "Quebra Galho" || got.Model != "corp-model" {
		t.Fatalf("corp status = %+v", got)
	}
	if got := byName["openai"]; got.Method != MethodAPIKey || got.State != StateConnected || !got.Active || got.Model != "gpt-4.1" {
		t.Fatalf("openai status = %+v", got)
	}

	profiles, err := service.Profiles()
	if err != nil {
		t.Fatalf("Profiles: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("profiles = %+v, want both connected providers", profiles)
	}
	for _, profile := range profiles {
		if profile.APIKey != "" || profile.AuthHeaderValue != "" {
			t.Fatalf("profile %s carries an inlined credential", profile.Name)
		}
		switch profile.Name {
		case "corp":
			if profile.ProviderKind != config.ProviderKindOpenAICompatible || profile.BaseURL != accountLoginBaseURL || !profile.UsesOAuth() {
				t.Fatalf("corp profile = %+v, want the custom endpoint transport defaults", profile)
			}
		case "openai":
			if profile.ProviderKind != config.ProviderKindOpenAI || profile.BaseURL != "https://api.openai.com/v1" || !profile.APIKeyStored {
				t.Fatalf("openai profile = %+v, want the stored-key OpenAI defaults", profile)
			}
		default:
			t.Fatalf("unexpected profile %+v", profile)
		}
	}
}

func TestStatusReportsExpiredMissingAndBindingErrors(t *testing.T) {
	h := newConnectHarness(t)
	h.seedAccountLogin("expired", accountLoginToken(h.clock.Add(-time.Hour), ""))
	h.seedAccountLogin("refreshable", accountLoginToken(h.clock.Add(-time.Hour), "rt-1"))
	moved := accountLoginToken(h.clock.Add(time.Hour), "rt-1")
	moved.Binding.BaseURL = "https://elsewhere.example/v1"
	h.seedAccountLogin("moved", moved)
	if _, err := config.ReplaceProvider(h.configPath, config.ProviderProfile{Name: "gone", CatalogID: providercatalog.QGID, BaseURL: accountLoginBaseURL, AuthMethod: config.AuthMethodOAuth}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := config.ReplaceProvider(h.configPath, config.ProviderProfile{Name: "nokey", CatalogID: "openai", APIKeyStored: true, AuthMethod: config.AuthMethodAPIKey}, false); err != nil {
		t.Fatal(err)
	}

	statuses, err := h.service().Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	want := map[string]State{"expired": StateExpired, "refreshable": StateConnected, "moved": StateBindingError, "gone": StateMissing, "nokey": StateMissing}
	for _, status := range statuses {
		if expected, ok := want[status.Name]; !ok || status.State != expected {
			t.Fatalf("%s state = %q (%s), want %q", status.Name, status.State, status.Detail, expected)
		}
		delete(want, status.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing status rows for %v", want)
	}
	profiles, err := h.service().Profiles()
	if err != nil {
		t.Fatalf("Profiles: %v", err)
	}
	if len(profiles) != 1 || profiles[0].Name != "refreshable" {
		t.Fatalf("profiles = %+v, want only the usable login", profiles)
	}
}

func TestDisconnectRemovesCredentialsButKeepsTheProfile(t *testing.T) {
	h := newConnectHarness(t)
	h.seedAccountLogin("corp", accountLoginToken(h.clock.Add(time.Hour), "rt-1"))
	service := h.service()
	if _, err := service.ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "openai", Key: "sk-openai"}); err != nil {
		t.Fatalf("ConnectAPIKey: %v", err)
	}

	if _, err := service.Disconnect("OpenAI"); err != nil {
		t.Fatalf("Disconnect openai: %v", err)
	}
	if _, err := service.Disconnect("corp"); err != nil {
		t.Fatalf("Disconnect corp: %v", err)
	}
	if _, ok, _ := h.keys().Get("openai"); ok {
		t.Fatal("the API key survived disconnect")
	}
	if _, ok := h.token("corp"); ok {
		t.Fatal("the OAuth login survived disconnect")
	}
	cfg := h.config()
	if len(cfg.Providers) != 2 {
		t.Fatalf("providers = %+v, want both profiles kept", cfg.Providers)
	}
	for _, profile := range cfg.Providers {
		if profile.APIKeyStored || profile.APIKey != "" {
			t.Fatalf("profile %+v still claims a stored key", profile)
		}
	}
	statuses, err := service.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	for _, status := range statuses {
		if status.State != StateMissing {
			t.Fatalf("%s state = %q after disconnect, want missing", status.Name, status.State)
		}
	}
	if profiles, err := service.Profiles(); err != nil || len(profiles) != 0 {
		t.Fatalf("profiles = (%+v, %v), want none usable", profiles, err)
	}
	for _, name := range []string{"openai", "ghost"} {
		if _, err := service.Disconnect(name); !errors.Is(err, ErrNotConnected) {
			t.Fatalf("Disconnect(%q) err = %v, want ErrNotConnected", name, err)
		}
	}
}

func TestDiscoveryValidatorListsModelsWithoutFollowingRedirects(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Add(1)
		_, _ = w.Write([]byte(`{"data":[{"id":"stolen"}]}`))
	}))
	defer target.Close()
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-valid" {
			http.Redirect(w, r, target.URL+"/v1/models", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"model-a"},{"id":"model-b"}]}`))
	}))
	defer endpoint.Close()

	validate := DiscoveryValidator("qg/test")
	profile := config.ProviderProfile{Name: "custom", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: endpoint.URL + "/v1", APIKey: "sk-valid"}
	models, err := validate(context.Background(), profile)
	if err != nil || len(models) != 2 || models[0] != "model-a" {
		t.Fatalf("validate = (%v, %v), want the two listed models", models, err)
	}
	profile.APIKey = "sk-other"
	if _, err := validate(context.Background(), profile); err == nil {
		t.Fatal("a redirect was accepted as a valid key")
	}
	if redirected.Load() != 0 {
		t.Fatalf("the redirect target got %d requests", redirected.Load())
	}
}

func TestConnectRefusesNamesThatBelongToAnotherCatalogProvider(t *testing.T) {
	h := newConnectHarness(t)
	service := h.service()
	for _, name := range []string{"openai", "claude", "QG"} {
		_, err := service.ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "custom", Name: name, BaseURL: "https://proxy.example/v1", Key: "sk-proxy"})
		if !errors.Is(err, ErrInvalidName) || !strings.Contains(err.Error(), "--name") {
			t.Fatalf("custom named %q: err = %v, want ErrInvalidName suggesting another --name", name, err)
		}
	}
	if len(h.validated) != 0 {
		t.Fatalf("validated=%v: a reserved name must be refused before any request", h.validated)
	}
	if _, err := service.ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "google", Name: "gemini", Key: "g-key"}); err != nil {
		t.Fatalf("an alias of the provider being connected must stay allowed: %v", err)
	}
}

func TestConnectAPIKeyKeepsTheOldLoginWhenTheKeyCannotBeSaved(t *testing.T) {
	h := newConnectHarness(t)
	h.seedAccountLogin("corp", accountLoginToken(h.clock.Add(time.Hour), "rt-1"))
	h.failKeyWrite = true
	_, err := h.service().ConnectAPIKey(context.Background(), APIKeyRequest{CatalogID: "custom", Name: "corp", BaseURL: accountLoginBaseURL, Key: "corp-key"})
	if !errors.Is(err, ErrSecureStoreRequired) {
		t.Fatalf("err = %v, want ErrSecureStoreRequired", err)
	}
	if _, ok := h.token("corp"); !ok {
		t.Fatal("the account login was deleted although the new key was never saved")
	}
	saved, _ := findProfile(h.config().Providers, "corp")
	if saved.AuthMethod != config.AuthMethodOAuth {
		t.Fatalf("profile = %+v, want the account-login profile untouched", saved)
	}
}

func TestDisconnectNeverChangesTheActiveProvider(t *testing.T) {
	h := newConnectHarness(t)
	if err := os.WriteFile(h.configPath, []byte(`{"providers":[{"name":"qg","catalogID":"qg","apiKeyStored":true},{"name":"openai","catalogID":"openai","apiKeyStored":true,"authMethod":"api-key"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.keys().Set("openai", "sk-openai"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.service().Disconnect("openai"); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	cfg := h.config()
	if cfg.ActiveProvider != "" {
		t.Fatalf("activeProvider = %q after disconnect, want it left unset", cfg.ActiveProvider)
	}
	if saved, _ := findProfile(cfg.Providers, "openai"); saved.APIKeyStored {
		t.Fatalf("openai = %+v, want the stored-key marker cleared", saved)
	}
}
