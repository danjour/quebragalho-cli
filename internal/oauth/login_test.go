package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type tokenServer struct {
	*httptest.Server
	calls    atomic.Int32
	lastForm atomic.Value
}

func newTokenServer(t *testing.T) *tokenServer {
	t.Helper()
	ts := &tokenServer{}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.calls.Add(1)
		_ = r.ParseForm()
		ts.lastForm.Store(r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "at-1",
			"refresh_token": "rt-1",
			"token_type":    "Bearer",
			"expires_in":    3600,
		})
	}))
	t.Cleanup(ts.Close)
	return ts
}

func loginCfg(ts *tokenServer) Config {
	return Config{
		ClientID:              "client-1",
		AuthorizationEndpoint: "https://idp.example.com/authorize",
		TokenEndpoint:         ts.URL + "/token",
		Scopes:                []string{"openid", "offline_access"},
	}
}

func callback(t *testing.T, authURL string, mutate func(url.Values)) {
	t.Helper()
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	query := parsed.Query()
	values := url.Values{"code": {"code-1"}, "state": {query.Get("state")}}
	if mutate != nil {
		mutate(values)
	}
	resp, err := http.Get(query.Get("redirect_uri") + "?" + values.Encode())
	if err != nil {
		t.Fatalf("callback request: %v", err)
	}
	_ = resp.Body.Close()
}

func TestLoginLoopbackExchangesCodeWithPKCE(t *testing.T) {
	ts := newTokenServer(t)
	var challenge, redirect string
	open := func(authURL string) error {
		parsed, _ := url.Parse(authURL)
		q := parsed.Query()
		challenge, redirect = q.Get("code_challenge"), q.Get("redirect_uri")
		if q.Get("code_challenge_method") != "S256" || q.Get("client_id") != "client-1" || q.Get("response_type") != "code" {
			t.Errorf("auth url params = %v", q)
		}
		if q.Get("scope") != "openid offline_access" {
			t.Errorf("scope = %q", q.Get("scope"))
		}
		if !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
			t.Errorf("redirect_uri = %q, want a 127.0.0.1 loopback", q.Get("redirect_uri"))
		}
		callback(t, authURL, nil)
		return nil
	}

	token, err := LoginLoopback(context.Background(), nil, loginCfg(ts), open, nil)
	if err != nil {
		t.Fatalf("LoginLoopback: %v", err)
	}
	if token.AccessToken != "at-1" || token.RefreshToken != "rt-1" {
		t.Fatalf("token = %+v", token)
	}
	form := ts.lastForm.Load().(url.Values)
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if got := base64.RawURLEncoding.EncodeToString(sum[:]); got != challenge {
		t.Fatalf("code_verifier does not match the S256 challenge sent to the browser: %q vs %q", got, challenge)
	}
	if form.Get("code") != "code-1" || form.Get("grant_type") != "authorization_code" || form.Get("redirect_uri") != redirect {
		t.Fatalf("token request form = %v", form)
	}
}

func TestLoginLoopbackRejectsStateMismatchWithoutExchange(t *testing.T) {
	ts := newTokenServer(t)
	open := func(authURL string) error {
		callback(t, authURL, func(v url.Values) { v.Set("state", "forged") })
		return nil
	}
	_, err := LoginLoopback(context.Background(), nil, loginCfg(ts), open, nil)
	if !errors.Is(err, ErrStateMismatch) {
		t.Fatalf("err = %v, want ErrStateMismatch", err)
	}
	if ts.calls.Load() != 0 {
		t.Fatal("token endpoint was called despite a state mismatch")
	}
}

func TestLoginLoopbackSurfacesProviderDenialWithoutExchange(t *testing.T) {
	ts := newTokenServer(t)
	open := func(authURL string) error {
		callback(t, authURL, func(v url.Values) {
			v.Del("code")
			v.Set("error", "access_denied")
			v.Set("error_description", "secret-looking <script>")
		})
		return nil
	}
	_, err := LoginLoopback(context.Background(), nil, loginCfg(ts), open, nil)
	if err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("err = %v, want it to name access_denied", err)
	}
	if strings.Contains(err.Error(), "script") {
		t.Fatalf("err echoed the provider-controlled description: %v", err)
	}
	if ts.calls.Load() != 0 {
		t.Fatal("token endpoint was called after a denial")
	}
}

func TestLoginLoopbackRequiresCodeOnCallback(t *testing.T) {
	ts := newTokenServer(t)
	open := func(authURL string) error {
		callback(t, authURL, func(v url.Values) { v.Del("code") })
		return nil
	}
	if _, err := LoginLoopback(context.Background(), nil, loginCfg(ts), open, nil); err == nil {
		t.Fatal("expected an error for a callback without a code")
	}
	if ts.calls.Load() != 0 {
		t.Fatal("token endpoint was called without a code")
	}
}

func TestLoginLoopbackStopsWhenContextEnds(t *testing.T) {
	ts := newTokenServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err := LoginLoopback(ctx, nil, loginCfg(ts), func(string) error { return nil }, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context deadline", err)
	}
}

func TestLoginLoopbackRefusesInsecureEndpointsBeforeOpening(t *testing.T) {
	cfg := Config{ClientID: "c", AuthorizationEndpoint: "http://idp.example.com/authorize", TokenEndpoint: "https://idp.example.com/token"}
	opened := false
	_, err := LoginLoopback(context.Background(), nil, cfg, func(string) error { opened = true; return nil }, nil)
	if !errors.Is(err, ErrInsecureTokenEndpoint) {
		t.Fatalf("err = %v, want ErrInsecureTokenEndpoint", err)
	}
	if opened {
		t.Fatal("browser was opened for an insecure authorization endpoint")
	}
}

func TestLoginLoopbackOpenFailureIsReported(t *testing.T) {
	ts := newTokenServer(t)
	boom := errors.New("no browser")
	_, err := LoginLoopback(context.Background(), nil, loginCfg(ts), func(string) error { return boom }, nil)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap the open error", err)
	}
}

func loginManager(t *testing.T, env map[string]string) *Manager {
	t.Helper()
	store, err := NewStore(StoreOptions{FilePath: filepath.Join(t.TempDir(), "tok.json")})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	m, err := NewManager(ManagerOptions{Store: store, Env: env})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return m
}

func TestManagerLoginResolvesEnvAndReturnsTokenWithoutSaving(t *testing.T) {
	ts := newTokenServer(t)
	m := loginManager(t, map[string]string{
		"QG_OAUTH_MY_GW_CLIENT_ID":     "client-1",
		"QG_OAUTH_MY_GW_AUTHORIZE_URL": "https://idp.example.com/authorize",
		"QG_OAUTH_MY_GW_TOKEN_URL":     ts.URL + "/token",
	})
	token, err := m.Login(context.Background(), "my-gw", func(authURL string) error {
		callback(t, authURL, nil)
		return nil
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token.AccessToken != "at-1" {
		t.Fatalf("token = %+v", token)
	}
	if _, ok, _ := m.store.Load(ProviderKey("my-gw")); ok {
		t.Fatal("Login saved the token itself; the caller must validate before Save")
	}
	if err := m.Save("my-gw", token); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := m.GetFresh(context.Background(), ProviderKey("my-gw")); err != nil || got != "at-1" {
		t.Fatalf("GetFresh = (%q, %v), want at-1", got, err)
	}
}

func TestManagerLoginRejectsUnconfiguredProviderAndDeviceFlow(t *testing.T) {
	m := loginManager(t, map[string]string{})
	if _, err := m.Login(context.Background(), "nope", func(string) error { return nil }); err == nil || !strings.Contains(err.Error(), "QG_OAUTH_NOPE_CLIENT_ID") {
		t.Fatalf("err = %v, want a hint naming QG_OAUTH_NOPE_CLIENT_ID", err)
	}
	m = loginManager(t, map[string]string{
		"QG_OAUTH_DEV_CLIENT_ID": "c",
		"QG_OAUTH_DEV_TOKEN_URL": "https://idp.example.com/token",
		"QG_OAUTH_DEV_FLOW":      "device",
	})
	opened := false
	_, err := m.Login(context.Background(), "dev", func(string) error { opened = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "device") {
		t.Fatalf("err = %v, want a clear device-flow-unsupported error", err)
	}
	if opened {
		t.Fatal("browser was opened for an unsupported flow")
	}
}
