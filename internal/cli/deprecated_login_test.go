package cli

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
)

func TestResolveProviderOAuthRejectsDeprecatedLogin(t *testing.T) {
	deps, _ := loginTestDeps(t, strings.NewReader(""))
	t.Setenv("QG_OAUTH_STORAGE", "file")
	t.Setenv("QG_OAUTH_TOKENS_PATH", filepath.Join(t.TempDir(), "oauth-tokens.json"))
	store, err := newAuthStore(deps)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	legacy := oauth.Token{
		AccessToken:  "at-legacy",
		RefreshToken: "rt-legacy",
		ExpiresAt:    time.Now().Add(time.Hour),
		Binding:      &oauth.Binding{BaseURL: "https://api.openai.com/v1", ClientID: "legacy-client", TokenEndpoint: "https://auth.openai.com/oauth/token"},
	}
	if err := store.Save(oauth.ProviderKey("chatgpt"), legacy); err != nil {
		t.Fatalf("seed: %v", err)
	}
	profile := config.ProviderProfile{Name: "chatgpt", CatalogID: "chatgpt", BaseURL: "https://api.openai.com/v1", Model: "gpt-5-codex"}
	token, err := oauthCredential(t, profile, deps)
	if err == nil || token != "" {
		t.Fatalf("credential = (%q, %v), want no token for a deprecated login", token, err)
	}
	if !strings.Contains(err.Error(), "não é mais aceito") || !strings.Contains(err.Error(), "qg providers connect openai") {
		t.Fatalf("err = %q, want a reconnect hint for openai", err)
	}
	if strings.Contains(err.Error(), "at-legacy") {
		t.Fatalf("err leaked the token: %q", err)
	}
}
