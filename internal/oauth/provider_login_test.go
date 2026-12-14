package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testHuggingFaceBaseURL = "https://router.huggingface.co/v1"
	testBoundBaseURL       = "https://gw.example.com/v1"
)

type providerTokenServer struct {
	*httptest.Server
	calls atomic.Int32
	mu    sync.Mutex
	form  url.Values
}

func newProviderTokenServer(t *testing.T, response map[string]any) *providerTokenServer {
	t.Helper()
	ts := &providerTokenServer{}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.calls.Add(1)
		_ = r.ParseForm()
		ts.mu.Lock()
		ts.form = r.PostForm
		ts.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func (ts *providerTokenServer) lastForm() url.Values {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.form
}

func newTestManager(t *testing.T, env map[string]string, allowPresets bool) *Manager {
	t.Helper()
	store, err := NewStore(StoreOptions{FilePath: filepath.Join(t.TempDir(), "tok.json")})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	m, err := NewManager(ManagerOptions{Store: store, Env: env, AllowPresets: allowPresets})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return m
}

type recordingListener struct {
	mu        sync.Mutex
	requested []string
	actual    string
}

func (r *recordingListener) listen(network, address string) (net.Listener, error) {
	listener, err := net.Listen(network, "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.requested = append(r.requested, address)
	r.actual = listener.Addr().String()
	r.mu.Unlock()
	return listener, nil
}

func (r *recordingListener) callback(t *testing.T, authURL string) {
	t.Helper()
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	redirect, err := url.Parse(parsed.Query().Get("redirect_uri"))
	if err != nil {
		t.Fatalf("parse redirect_uri: %v", err)
	}
	r.mu.Lock()
	actual := r.actual
	r.mu.Unlock()
	values := url.Values{"code": {"code-1"}, "state": {parsed.Query().Get("state")}}
	resp, err := http.Get("http://" + actual + redirect.Path + "?" + values.Encode())
	if err != nil {
		t.Fatalf("callback request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback answered %d", resp.StatusCode)
	}
}

func TestLoginBoundHuggingFaceLoopbackOverrideUsesAnyPortWithOfflineAccess(t *testing.T) {
	ts := newProviderTokenServer(t, map[string]any{
		"access_token":  "hf-access",
		"refresh_token": "hf-refresh",
		"token_type":    "Bearer",
		"expires_in":    3600,
	})
	m := newTestManager(t, map[string]string{
		"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "hf-client",
		"QG_OAUTH_HUGGINGFACE_TOKEN_URL": ts.URL + "/token",
		"QG_OAUTH_HUGGINGFACE_FLOW":      "loopback",
		"QG_OAUTH_HUGGINGFACE_SCOPES":    "openid offline_access",
	}, true)
	listener := &recordingListener{}
	m.listen = listener.listen

	var authQuery url.Values
	token, err := m.LoginBound(context.Background(), "huggingface", testHuggingFaceBaseURL, func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		if parsed.Host != "huggingface.co" || parsed.Path != "/oauth/authorize" {
			t.Errorf("authorize URL = %s", authURL)
		}
		authQuery = parsed.Query()
		listener.callback(t, authURL)
		return nil
	})
	if err != nil {
		t.Fatalf("LoginBound: %v", err)
	}
	if got := strings.Join(listener.requested, ","); got != "127.0.0.1:0" {
		t.Fatalf("listener bound %q, want any 127.0.0.1 port", got)
	}
	_, port, _ := net.SplitHostPort(listener.actual)
	if got, want := authQuery.Get("redirect_uri"), "http://127.0.0.1:"+port+"/callback"; got != want {
		t.Fatalf("redirect_uri = %q, want %q", got, want)
	}
	if got, want := authQuery.Get("client_id"), "hf-client"; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if !strings.Contains(authQuery.Get("scope"), "offline_access") {
		t.Fatalf("scope = %q, want offline_access for refresh", authQuery.Get("scope"))
	}
	if form := ts.lastForm(); form.Get("redirect_uri") != authQuery.Get("redirect_uri") || form.Get("code") != "code-1" {
		t.Fatalf("token exchange form = %v", form)
	}
	want := Binding{BaseURL: testHuggingFaceBaseURL, ClientID: "hf-client", TokenEndpoint: ts.URL + "/token"}
	if token.Binding == nil || *token.Binding != want {
		t.Fatalf("binding = %+v, want %+v", token.Binding, want)
	}
}

func TestLoginBoundEnvProviderUsesLoopbackAndStoresTokens(t *testing.T) {
	ts := newProviderTokenServer(t, map[string]any{
		"access_token":  "at-env",
		"refresh_token": "rt-env",
		"token_type":    "Bearer",
		"expires_in":    3600,
		"id_token":      "id-env",
	})
	env := map[string]string{
		"QG_OAUTH_ACME_CLIENT_ID":     "env-client",
		"QG_OAUTH_ACME_CLIENT_SECRET": "env-secret",
		"QG_OAUTH_ACME_AUTHORIZE_URL": "https://idp.example.com/authorize",
		"QG_OAUTH_ACME_TOKEN_URL":     ts.URL + "/token",
		"QG_OAUTH_ACME_SCOPES":        "openid offline_access",
	}
	m := newTestManager(t, env, false)
	listener := &recordingListener{}
	m.listen = listener.listen

	var authQuery url.Values
	token, err := m.LoginBound(context.Background(), "acme", testBoundBaseURL, func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		if parsed.Host != "idp.example.com" || parsed.Path != "/authorize" {
			t.Errorf("authorize URL = %s", authURL)
		}
		authQuery = parsed.Query()
		listener.callback(t, authURL)
		return nil
	})
	if err != nil {
		t.Fatalf("LoginBound: %v", err)
	}
	if got := strings.Join(listener.requested, ","); got != "127.0.0.1:0" {
		t.Fatalf("listener bound %q, want any 127.0.0.1 port", got)
	}
	_, port, _ := net.SplitHostPort(listener.actual)
	if got, want := authQuery.Get("redirect_uri"), "http://127.0.0.1:"+port+"/callback"; got != want {
		t.Fatalf("redirect_uri = %q, want %q", got, want)
	}
	for key, value := range map[string]string{
		"client_id":             "env-client",
		"code_challenge_method": "S256",
		"response_type":         "code",
		"scope":                 "openid offline_access",
	} {
		if got := authQuery.Get(key); got != value {
			t.Fatalf("authorize %s = %q, want %q", key, got, value)
		}
	}
	if form := ts.lastForm(); form.Get("redirect_uri") != authQuery.Get("redirect_uri") || form.Get("code") != "code-1" || form.Get("client_secret") != "env-secret" {
		t.Fatalf("token exchange form = %v", form)
	}
	if token.AccessToken != "at-env" || token.IDToken != "id-env" {
		t.Fatalf("token = %+v, want the access token and id token", token)
	}
	want := Binding{BaseURL: testBoundBaseURL, ClientID: "env-client", ClientSecret: "env-secret", TokenEndpoint: ts.URL + "/token"}
	if token.Binding == nil || *token.Binding != want {
		t.Fatalf("binding = %+v, want %+v", token.Binding, want)
	}
	if _, ok, _ := m.store.Load(ProviderKey("acme-work")); ok {
		t.Fatal("LoginBound must not save; the caller saves under the profile name")
	}
	if err := m.Save("acme-work", token); err != nil {
		t.Fatalf("Save: %v", err)
	}
	header, value, ok, err := m.BoundResolver(ProviderKey("acme-work"), testBoundBaseURL)(context.Background(), false)
	if err != nil || !ok || header != "Authorization" || value != "Bearer at-env" {
		t.Fatalf("BoundResolver = (%q, %q, %v, %v)", header, value, ok, err)
	}
}

func TestLoginBoundHuggingFacePresetNeedsOptIn(t *testing.T) {
	m := newTestManager(t, map[string]string{"QG_OAUTH_HUGGINGFACE_CLIENT_ID": "hf-client"}, false)
	opened := false
	_, err := m.LoginBound(context.Background(), "huggingface", testHuggingFaceBaseURL, func(string) error { opened = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "QG_OAUTH_HUGGINGFACE_TOKEN_URL") {
		t.Fatalf("err = %v, want the preset endpoints withheld without the opt-in", err)
	}
	if opened {
		t.Fatal("browser opened without the preset opt-in")
	}
}

func TestLoginBoundRejectsInvalidBaseURLBeforeOpening(t *testing.T) {
	m := newTestManager(t, map[string]string{}, true)
	listener := &recordingListener{}
	m.listen = listener.listen
	for _, baseURL := range []string{"", "  ", "http://router.huggingface.co/v1", "router.huggingface.co/v1"} {
		opened := false
		if _, err := m.LoginBound(context.Background(), "huggingface", baseURL, func(string) error { opened = true; return nil }); err == nil {
			t.Fatalf("LoginBound(%q) succeeded, want a base URL error", baseURL)
		}
		if opened {
			t.Fatalf("browser opened for invalid base URL %q", baseURL)
		}
	}
	if len(listener.requested) != 0 {
		t.Fatalf("listener started for invalid base URLs: %v", listener.requested)
	}
}

func TestLoginLoopbackFixedPortInUseNamesThePort(t *testing.T) {
	cfg := Config{
		ClientID:              "client",
		AuthorizationEndpoint: "https://idp.example.com/authorize",
		TokenEndpoint:         "https://idp.example.com/token",
		Redirect:              LoopbackRedirect{Port: 18155, Path: "/auth/callback"},
	}
	listen := func(string, string) (net.Listener, error) { return nil, errors.New("address already in use") }
	opened := false
	_, err := loginLoopback(context.Background(), nil, cfg, func(string) error { opened = true; return nil }, nil, listen)
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:18155") {
		t.Fatalf("err = %v, want it to name the busy callback port", err)
	}
	if opened {
		t.Fatal("browser opened although the callback port was unavailable")
	}
}

func TestLoginLoopbackRefusesNonLoopbackRedirectHost(t *testing.T) {
	cfg := Config{
		ClientID:              "c",
		AuthorizationEndpoint: "https://idp.example.com/authorize",
		TokenEndpoint:         "https://idp.example.com/token",
		Redirect:              LoopbackRedirect{Host: "evil.example", Path: "/cb"},
	}
	opened := false
	if _, err := LoginLoopback(context.Background(), nil, cfg, func(string) error { opened = true; return nil }, nil); err == nil {
		t.Fatal("a non-loopback redirect host must be refused")
	}
	if opened {
		t.Fatal("browser opened for a non-loopback redirect")
	}
}

func TestRefreshKeepsBindingAndIDToken(t *testing.T) {
	cases := []struct {
		name     string
		response map[string]any
		want     string
	}{
		{"new id token", map[string]any{"access_token": "at-new", "expires_in": 3600, "id_token": "id-new"}, "id-new"},
		{"no id token", map[string]any{"access_token": "at-new", "expires_in": 3600}, "id-old"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := newProviderTokenServer(t, tc.response)
			m := newTestManager(t, map[string]string{}, false)
			key := ProviderKey("acme")
			binding := &Binding{BaseURL: testBoundBaseURL, ClientID: "env-client", ClientSecret: "env-secret", TokenEndpoint: ts.URL + "/token"}
			seed := Token{
				AccessToken:  "at-old",
				RefreshToken: "rt-old",
				ExpiresAt:    time.Now().Add(-time.Minute),
				IDToken:      "id-old",
				Binding:      binding,
			}
			if err := m.store.Save(key, seed); err != nil {
				t.Fatalf("seed: %v", err)
			}
			access, err := m.GetFreshFor(context.Background(), key, testBoundBaseURL)
			if err != nil || access != "at-new" {
				t.Fatalf("GetFreshFor = (%q, %v), want the refreshed token", access, err)
			}
			stored, _, _ := m.store.Load(key)
			if stored.IDToken != tc.want {
				t.Fatalf("stored id token = %q, want %q", stored.IDToken, tc.want)
			}
			if stored.Binding == nil || *stored.Binding != *binding || stored.RefreshToken != "rt-old" {
				t.Fatalf("refresh dropped the binding or refresh token: %+v", stored)
			}
			if form := ts.lastForm(); form.Get("grant_type") != "refresh_token" || form.Get("client_id") != binding.ClientID || form.Get("client_secret") != binding.ClientSecret {
				t.Fatalf("refresh form = %v", form)
			}
		})
	}
}

func TestBoundResolverForcesRefreshOnlyWithinBinding(t *testing.T) {
	ts := newProviderTokenServer(t, map[string]any{"access_token": "at-forced", "expires_in": 3600})
	m := newTestManager(t, map[string]string{}, false)
	key := ProviderKey("huggingface-work")
	seed := Token{
		AccessToken:  "at-valid",
		RefreshToken: "rt",
		ExpiresAt:    time.Now().Add(time.Hour),
		Binding:      &Binding{BaseURL: testHuggingFaceBaseURL, ClientID: "client", ClientSecret: "secret", TokenEndpoint: ts.URL + "/token"},
	}
	if err := m.store.Save(key, seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	resolve := m.BoundResolver(key, testHuggingFaceBaseURL+"/")
	if _, value, _, err := resolve(context.Background(), false); err != nil || value != "Bearer at-valid" || ts.calls.Load() != 0 {
		t.Fatalf("unforced = (%q, %v) after %d token calls, want the stored token without refresh", value, err, ts.calls.Load())
	}
	if _, value, _, err := resolve(context.Background(), true); err != nil || value != "Bearer at-forced" || ts.calls.Load() != 1 {
		t.Fatalf("forced = (%q, %v) after %d token calls, want one refresh", value, err, ts.calls.Load())
	}
	if form := ts.lastForm(); form.Get("client_secret") != "secret" {
		t.Fatalf("refresh must send the bound client secret, form = %v", form)
	}
	other := m.BoundResolver(key, "https://attacker.example")
	for _, force := range []bool{false, true} {
		if _, _, ok, err := other(context.Background(), force); ok || !errors.Is(err, ErrBindingMismatch) {
			t.Fatalf("force=%v on another URL = (%v, %v), want ErrBindingMismatch", force, ok, err)
		}
	}
	if ts.calls.Load() != 1 {
		t.Fatalf("token endpoint hit %d times, want no refresh for a mismatched URL", ts.calls.Load())
	}
	if _, _, ok, err := m.BoundResolver(ProviderKey("missing"), testHuggingFaceBaseURL)(context.Background(), false); ok || !errors.Is(err, ErrNoToken) {
		t.Fatalf("missing login = (%v, %v), want ErrNoToken", ok, err)
	}
}
