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

func callbackStatus(t *testing.T, authURL string, mutate func(url.Values)) int {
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
	return resp.StatusCode
}

func callback(t *testing.T, authURL string, mutate func(url.Values)) {
	t.Helper()
	callbackStatus(t, authURL, mutate)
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

func TestLoginLoopbackAnswers400ToForgedStateAndKeepsWaiting(t *testing.T) {
	ts := newTokenServer(t)
	var forged []int
	open := func(authURL string) error {
		forged = append(forged,
			callbackStatus(t, authURL, func(v url.Values) { v.Set("state", "forged") }),
			callbackStatus(t, authURL, func(v url.Values) { v.Set("state", "forged"); v.Del("code"); v.Set("error", "access_denied") }),
			callbackStatus(t, authURL, func(v url.Values) { v.Del("state") }),
		)
		if ts.calls.Load() != 0 {
			t.Error("token endpoint was called for a forged callback")
		}
		callback(t, authURL, nil)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	token, err := LoginLoopback(ctx, nil, loginCfg(ts), open, nil)
	if err != nil {
		t.Fatalf("LoginLoopback: %v, want the real callback after the forged ones to complete the login", err)
	}
	if token.AccessToken != "at-1" {
		t.Fatalf("token = %+v", token)
	}
	for i, status := range forged {
		if status != http.StatusBadRequest {
			t.Fatalf("forged callback %d answered %d, want 400", i, status)
		}
	}
	if ts.calls.Load() != 1 {
		t.Fatalf("token endpoint hit %d times, want exactly the one real exchange", ts.calls.Load())
	}
}

func TestLoginLoopbackForgedStateStillHonoursTheDeadline(t *testing.T) {
	ts := newTokenServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	open := func(authURL string) error {
		callback(t, authURL, func(v url.Values) { v.Set("state", "forged") })
		return nil
	}
	_, err := LoginLoopback(ctx, nil, loginCfg(ts), open, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline after only forged callbacks", err)
	}
	if ts.calls.Load() != 0 {
		t.Fatal("token endpoint was called despite only forged callbacks")
	}
}

func TestLoginLoopbackCorrectStateWithErrorStillAborts(t *testing.T) {
	ts := newTokenServer(t)
	var status int
	open := func(authURL string) error {
		status = callbackStatus(t, authURL, func(v url.Values) { v.Del("code"); v.Set("error", "access_denied") })
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := LoginLoopback(ctx, nil, loginCfg(ts), open, nil)
	if err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("err = %v, want the denial to abort the login", err)
	}
	if status != http.StatusBadRequest {
		t.Fatalf("denied callback answered %d, want 400", status)
	}
	if ts.calls.Load() != 0 {
		t.Fatal("token endpoint was called after a denial")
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

func TestLoginLoopbackRefusesBadTokenEndpointBeforeOpening(t *testing.T) {
	cases := []struct {
		name          string
		tokenEndpoint string
		wantInsecure  bool
	}{
		{"cleartext non-loopback", "http://idp.example.com/token", true},
		{"cleartext private host", "http://10.0.0.5/token", true},
		{"unsupported scheme", "ftp://idp.example.com/token", true},
		{"empty", "", false},
		{"no host", "https:///token", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{ClientID: "c", AuthorizationEndpoint: "https://idp.example.com/authorize", TokenEndpoint: tc.tokenEndpoint}
			opened := false
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err := LoginLoopback(ctx, nil, cfg, func(string) error { opened = true; return nil }, nil)
			if err == nil {
				t.Fatal("expected an error for the token endpoint")
			}
			if tc.wantInsecure && !errors.Is(err, ErrInsecureTokenEndpoint) {
				t.Fatalf("err = %v, want ErrInsecureTokenEndpoint", err)
			}
			if opened {
				t.Fatal("browser was opened before the token endpoint was validated")
			}
		})
	}
}

func TestSafeErrorCode(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"access_denied", "access_denied", "access_denied"},
		{"every allowed class", "aZ09_-.", "aZ09_-."},
		{"exactly 64", strings.Repeat("a", 64), strings.Repeat("a", 64)},
		{"65 truncated", strings.Repeat("a", 65), strings.Repeat("a", 64)},
		{"200 truncated", strings.Repeat("b", 200), strings.Repeat("b", 64)},
		{"script tag", "<script>alert(1)</script>", "invalid_error_code"},
		{"space", "access denied", "invalid_error_code"},
		{"newline", "access_denied\nSet-Cookie: x=1", "invalid_error_code"},
		{"carriage return", "a\rb", "invalid_error_code"},
		{"ansi escape", "\x1b[31mred", "invalid_error_code"},
		{"non ascii", "acesso_negado_\u00e7", "invalid_error_code"},
		{"percent encoded crlf", "a%0d%0a", "invalid_error_code"},
		{"url", "https://evil.example/x", "invalid_error_code"},
		{"hostile past the cap", strings.Repeat("a", 70) + "<", strings.Repeat("a", 64)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeErrorCode(tc.in); got != tc.want {
				t.Fatalf("safeErrorCode(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestParseLoopbackCallbackNeverEchoesProviderError(t *testing.T) {
	hostile := []string{
		"<script>alert(1)</script>",
		"access_denied\nHTTP/1.1 200 OK",
		"\x1b[31m\x1b]0;pwned\x07",
		"https://evil.example/phish?token=x",
		strings.Repeat("x", 5000),
		"acesso_negado_\u00e7",
	}
	for _, code := range hostile {
		query := url.Values{"state": {"s1"}, "error": {code}, "error_description": {code}}
		_, err := parseLoopbackCallback(query, "s1")
		if err == nil {
			t.Fatalf("error=%q: expected the callback to be rejected", code)
		}
		msg := err.Error()
		for _, bad := range []string{"<", ">", "\n", "\r", "\x1b", "://", "\u00e7"} {
			if strings.Contains(msg, bad) {
				t.Fatalf("error=%q: message %q echoes %q", code, msg, bad)
			}
		}
		if len(msg) > 128 {
			t.Fatalf("error=%q: message is %d bytes, want it bounded", code, len(msg))
		}
	}
	if _, err := parseLoopbackCallback(url.Values{"state": {"wrong"}, "error": {"access_denied"}}, "s1"); !errors.Is(err, ErrStateMismatch) {
		t.Fatalf("wrong state err = %v, want ErrStateMismatch", err)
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
	if token.Binding == nil || token.Binding.ClientID != "client-1" || token.Binding.TokenEndpoint != ts.URL+"/token" || token.Binding.ClientSecret != "" || token.Binding.BaseURL != "" {
		t.Fatalf("login binding = %+v, want the resolved client and token endpoint (the caller adds the base URL)", token.Binding)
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

func TestManagerLoginRecordsDiscoveredTokenEndpointAndSecret(t *testing.T) {
	ts := newTokenServer(t)
	mux := http.NewServeMux()
	idp := httptest.NewServer(mux)
	defer idp.Close()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"issuer":"` + idp.URL + `","token_endpoint":"` + ts.URL + `/discovered-token","authorization_endpoint":"` + idp.URL + `/authorize"}`))
	})
	m := loginManager(t, map[string]string{
		"QG_OAUTH_ISSUERONLY_CLIENT_ID":     "client-9",
		"QG_OAUTH_ISSUERONLY_CLIENT_SECRET": "s3cret",
		"QG_OAUTH_ISSUERONLY_ISSUER_URL":    idp.URL,
	})
	token, err := m.Login(context.Background(), "issueronly", func(authURL string) error {
		callback(t, authURL, nil)
		return nil
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	want := Binding{ClientID: "client-9", ClientSecret: "s3cret", TokenEndpoint: ts.URL + "/discovered-token"}
	if token.Binding == nil || *token.Binding != want {
		t.Fatalf("binding = %+v, want %+v (the post-discovery token endpoint)", token.Binding, want)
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
