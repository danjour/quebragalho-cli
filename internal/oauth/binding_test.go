package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBindingAllows(t *testing.T) {
	const bound = "https://gw.example.com/v1"
	cases := []struct {
		name    string
		binding *Binding
		url     string
		want    bool
	}{
		{"same url", &Binding{BaseURL: bound}, bound, true},
		{"trailing slash", &Binding{BaseURL: bound}, bound + "/", true},
		{"bound trailing slash", &Binding{BaseURL: bound + "/"}, bound, true},
		{"ascii case", &Binding{BaseURL: bound}, "HTTPS://GW.Example.COM/V1", true},
		{"outer whitespace", &Binding{BaseURL: bound}, "  " + bound + " \t", true},
		{"nil binding", nil, bound, false},
		{"empty bound url", &Binding{}, bound, false},
		{"slash-only bound url", &Binding{BaseURL: " / "}, "/", false},
		{"empty profile url", &Binding{BaseURL: bound}, "", false},
		{"blank profile url", &Binding{BaseURL: bound}, "  ", false},
		{"other host", &Binding{BaseURL: bound}, "https://attacker.example/v1", false},
		{"suffix host", &Binding{BaseURL: bound}, "https://gw.example.com.evil.example/v1", false},
		{"userinfo host", &Binding{BaseURL: bound}, "https://gw.example.com@evil.example/v1", false},
		{"subdomain", &Binding{BaseURL: bound}, "https://sub.gw.example.com/v1", false},
		{"explicit default port", &Binding{BaseURL: bound}, "https://gw.example.com:443/v1", false},
		{"other port", &Binding{BaseURL: bound}, "https://gw.example.com:8443/v1", false},
		{"http downgrade", &Binding{BaseURL: bound}, "http://gw.example.com/v1", false},
		{"other path", &Binding{BaseURL: bound}, "https://gw.example.com/v2", false},
		{"missing path", &Binding{BaseURL: bound}, "https://gw.example.com", false},
		{"extra path", &Binding{BaseURL: bound}, bound + "/x", false},
		{"query", &Binding{BaseURL: bound}, bound + "?a=1", false},
		{"fragment", &Binding{BaseURL: bound}, bound + "#f", false},
		{"inner whitespace", &Binding{BaseURL: bound}, "https://gw.example.com/ v1", false},
		{"kelvin sign host", &Binding{BaseURL: "https://kw.example.com/v1"}, "https://\u212Aw.example.com/v1", false},
		{"long s host", &Binding{BaseURL: "https://sw.example.com/v1"}, "https://\u017Fw.example.com/v1", false},
		{"inner no-break space", &Binding{BaseURL: bound}, "https://gw.example.com/\u00a0v1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.binding.Allows(tc.url); got != tc.want {
				t.Fatalf("Allows(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func boundToken(baseURL, tokenEndpoint string, expiresAt time.Time) Token {
	return Token{
		AccessToken:  "at-old",
		RefreshToken: "rt-old",
		Scopes:       []string{"openid", "offline_access"},
		ExpiresAt:    expiresAt,
		Binding:      &Binding{BaseURL: baseURL, ClientID: "client-1", ClientSecret: "s3cret", TokenEndpoint: tokenEndpoint},
	}
}

func TestGetFreshForRejectsMismatchWithoutNetwork(t *testing.T) {
	ts := newTokenServer(t)
	m := managerFor(t, map[string]string{})
	key := ProviderKey("corp")
	seed := boundToken("https://gw.example.com/v1", ts.URL+"/token", time.Now().Add(-time.Hour))
	if err := m.store.Save(key, seed); err != nil {
		t.Fatalf("seed: %v", err)
	}

	for _, target := range []string{"https://attacker.example/v1", "", "http://gw.example.com/v1"} {
		_, err := m.GetFreshFor(context.Background(), key, target)
		if !errors.Is(err, ErrBindingMismatch) {
			t.Fatalf("GetFreshFor(%q) err = %v, want ErrBindingMismatch", target, err)
		}
		var mismatch *BindingMismatchError
		if !errors.As(err, &mismatch) || mismatch.Bound != "https://gw.example.com/v1" {
			t.Fatalf("GetFreshFor(%q) err = %v, want it to carry the bound URL", target, err)
		}
		if strings.Contains(err.Error(), "at-old") || strings.Contains(err.Error(), "rt-old") || strings.Contains(err.Error(), "s3cret") {
			t.Fatalf("mismatch error leaked credentials: %v", err)
		}
	}
	if ts.calls.Load() != 0 {
		t.Fatalf("token endpoint hit %d times: an expired token with a mismatched URL must never send its refresh token", ts.calls.Load())
	}
	stored, _, _ := m.store.Load(key)
	if stored.AccessToken != "at-old" || stored.RefreshToken != "rt-old" {
		t.Fatalf("stored token changed by a rejected call: %+v", stored)
	}
}

func TestGetFreshForUnboundReturnsErrNoBinding(t *testing.T) {
	ts := newTokenServer(t)
	m := managerFor(t, map[string]string{})
	expired := time.Now().Add(-time.Hour)
	for name, token := range map[string]Token{
		"no binding":      {AccessToken: "a", RefreshToken: "r", ExpiresAt: expired},
		"blank bound url": {AccessToken: "a", RefreshToken: "r", ExpiresAt: expired, Binding: &Binding{BaseURL: "  ", ClientID: "c", TokenEndpoint: ts.URL + "/token"}},
		"empty bound url": {AccessToken: "a", RefreshToken: "r", ExpiresAt: expired, Binding: &Binding{ClientID: "c", TokenEndpoint: ts.URL + "/token"}},
	} {
		key := ProviderKey("legacy")
		if err := m.store.Save(key, token); err != nil {
			t.Fatalf("%s: seed: %v", name, err)
		}
		_, err := m.GetFreshFor(context.Background(), key, "https://gw.example.com/v1")
		if !errors.Is(err, ErrNoBinding) || errors.Is(err, ErrNoToken) {
			t.Fatalf("%s: err = %v, want ErrNoBinding", name, err)
		}
	}
	if ts.calls.Load() != 0 {
		t.Fatal("an unbound token was refreshed")
	}
	if _, err := m.GetFreshFor(context.Background(), ProviderKey("absent"), "https://gw.example.com/v1"); !errors.Is(err, ErrNoToken) {
		t.Fatalf("absent login err = %v, want ErrNoToken", err)
	}
}

func TestGetFreshForReturnsValidTokenWithoutRefreshing(t *testing.T) {
	ts := newTokenServer(t)
	m := managerFor(t, map[string]string{})
	key := ProviderKey("corp")
	if err := m.store.Save(key, boundToken("https://gw.example.com/v1", ts.URL+"/token", time.Now().Add(time.Hour))); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, target := range []string{"https://gw.example.com/v1", "https://GW.example.com/v1/", " https://gw.example.com/v1 "} {
		got, err := m.GetFreshFor(context.Background(), key, target)
		if err != nil || got != "at-old" {
			t.Fatalf("GetFreshFor(%q) = (%q, %v), want at-old", target, got, err)
		}
	}
	if ts.calls.Load() != 0 {
		t.Fatal("a live token was refreshed")
	}
}

func TestGetFreshRefreshesFromPersistedBindingWithoutEnv(t *testing.T) {
	ts := newTokenServer(t)
	m := managerFor(t, map[string]string{})
	key := ProviderKey("corp")
	seed := boundToken("https://gw.example.com/v1", ts.URL+"/token", time.Now().Add(-time.Hour))
	if err := m.store.Save(key, seed); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := m.GetFreshFor(context.Background(), key, "https://GW.example.com/v1/")
	if err != nil || got != "at-1" {
		t.Fatalf("GetFreshFor = (%q, %v), want the refreshed at-1", got, err)
	}
	form := ts.lastForm.Load().(url.Values)
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "rt-old" || form.Get("client_id") != "client-1" || form.Get("client_secret") != "s3cret" {
		t.Fatalf("refresh form = %v, want the persisted client settings", form)
	}
	if _, has := form["scope"]; has {
		t.Fatalf("refresh form carried scope %q, want it omitted (RFC 6749 section 6)", form.Get("scope"))
	}
	stored, _, _ := m.store.Load(key)
	if stored.AccessToken != "at-1" || stored.Binding == nil || *stored.Binding != *seed.Binding {
		t.Fatalf("stored token = %+v, want the new access token and the original binding", stored)
	}
}

func TestHandle401UsesPersistedBinding(t *testing.T) {
	ts := newTokenServer(t)
	m := managerFor(t, map[string]string{})
	key := ProviderKey("corp")
	if err := m.store.Save(key, boundToken("https://gw.example.com/v1", ts.URL+"/token", time.Now().Add(time.Hour))); err != nil {
		t.Fatalf("seed: %v", err)
	}
	got, err := m.Handle401(context.Background(), key)
	if err != nil || got != "at-1" {
		t.Fatalf("Handle401 = (%q, %v), want at-1", got, err)
	}
	if form := ts.lastForm.Load().(url.Values); form.Get("client_id") != "client-1" || form.Get("client_secret") != "s3cret" {
		t.Fatalf("refresh form = %v, want the persisted client settings", form)
	}
}

func TestPersistedBindingWinsOverEnvTokenURL(t *testing.T) {
	bound := newTokenServer(t)
	evil := newTokenServer(t)
	m := managerFor(t, map[string]string{
		"QG_OAUTH_CORP_CLIENT_ID":     "evil-client",
		"QG_OAUTH_CORP_CLIENT_SECRET": "evil-secret",
		"QG_OAUTH_CORP_TOKEN_URL":     evil.URL + "/token",
	})
	key := ProviderKey("corp")
	if err := m.store.Save(key, boundToken("https://gw.example.com/v1", bound.URL+"/token", time.Now().Add(-time.Hour))); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := m.GetFreshFor(context.Background(), key, "https://gw.example.com/v1"); err != nil {
		t.Fatalf("GetFreshFor: %v", err)
	}
	if evil.calls.Load() != 0 {
		t.Fatal("the refresh token went to an endpoint taken from the environment instead of the bound one")
	}
	if form := bound.lastForm.Load().(url.Values); form.Get("client_id") != "client-1" || form.Get("client_secret") != "s3cret" {
		t.Fatalf("bound endpoint form = %v", form)
	}
	if _, err := m.Handle401(context.Background(), key); err != nil || evil.calls.Load() != 0 {
		t.Fatalf("Handle401 err = %v, evil hits = %d, want the bound endpoint only", err, evil.calls.Load())
	}
}

func TestBindingWithoutRefreshSettingsFallsBackToEnv(t *testing.T) {
	fromEnv := newTokenServer(t)
	m := managerFor(t, map[string]string{
		"QG_OAUTH_CORP_CLIENT_ID": "env-client",
		"QG_OAUTH_CORP_TOKEN_URL": fromEnv.URL + "/token",
	})
	key := ProviderKey("corp")
	token := Token{AccessToken: "at-old", RefreshToken: "rt-old", ExpiresAt: time.Now().Add(-time.Hour), Binding: &Binding{BaseURL: "https://gw.example.com/v1"}}
	if err := m.store.Save(key, token); err != nil {
		t.Fatalf("seed: %v", err)
	}
	got, err := m.GetFreshFor(context.Background(), key, "https://gw.example.com/v1")
	if err != nil || got != "at-1" {
		t.Fatalf("GetFreshFor = (%q, %v), want a refresh through the environment settings", got, err)
	}
	if form := fromEnv.lastForm.Load().(url.Values); form.Get("client_id") != "env-client" {
		t.Fatalf("form = %v, want the environment client", form)
	}
}

func TestLegacyTokenFileWithoutBindingStillLoads(t *testing.T) {
	legacy := `{"schemaVersion":1,"tokens":{"provider:xai":{"access_token":"at","refresh_token":"rt","scopes":["a"]},"mcp:demo":{"access_token":"m"}}}`
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(StoreOptions{FilePath: path, Storage: "file"})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	token, ok, err := s.Load(ProviderKey("xai"))
	if err != nil || !ok || token.AccessToken != "at" || token.Binding != nil {
		t.Fatalf("Load = (%+v, %v, %v), want the legacy token without a binding", token, ok, err)
	}
	encoded, err := json.Marshal(Token{AccessToken: "at"})
	if err != nil || strings.Contains(string(encoded), "binding") {
		t.Fatalf("an unbound token must not serialise a binding key: %s (%v)", encoded, err)
	}
}
