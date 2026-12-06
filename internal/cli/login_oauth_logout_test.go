package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func TestQGLogoutLeavesCustomEndpointOAuthLogin(t *testing.T) {
	deps, configPath := logoutEnv(t)
	saveBoundLogin(t, deps, "corp", boundGW, "https://idp.example.com/token", time.Now().Add(time.Hour))
	if _, err := saveSetupProvider(deps, tui.SetupSelection{CatalogID: providercatalog.QGID, Name: "qg", APIKey: "sk-qg"}, setupSaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := credentialStore(t, configPath).Get("qg"); !ok {
		t.Fatal("precondition: the qg key must be in the vault")
	}

	result, err := logoutQG(deps, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.KeyRemoved || result.OAuthRemoved {
		t.Fatalf("result = %+v, want the qg key removed and no OAuth login touched", result)
	}
	if _, ok, _ := credentialStore(t, configPath).Get("qg"); ok {
		t.Error("the qg key is still in the vault")
	}
	token, ok := storedOAuthToken(t, "corp")
	if !ok || token.Binding == nil || token.Binding.BaseURL != boundGW || token.AccessToken != "at-live" {
		t.Fatalf("custom endpoint login = (%+v, %v), want it kept with its binding", token, ok)
	}
	if raw, _ := os.ReadFile(configPath); !strings.Contains(string(raw), `"corp"`) {
		t.Fatalf("the corp profile left the config: %s", raw)
	}
}

func TestAuthLogoutRemovesOAuthLoginAndBinding(t *testing.T) {
	deps, configPath := logoutEnv(t)
	manager, err := newAuthManager(deps)
	if err != nil {
		t.Fatal(err)
	}
	token := oauth.Token{AccessToken: "at-secret", RefreshToken: "rt-secret", ExpiresAt: time.Now().Add(time.Hour), Binding: &oauth.Binding{BaseURL: boundGW, ClientID: "client-id-secret", ClientSecret: "client-secret-value", TokenEndpoint: "https://idp.example.com/token"}}
	if err := manager.Save("corp", token); err != nil {
		t.Fatal(err)
	}
	if _, err := saveSetupProvider(deps, tui.SetupSelection{CatalogID: providercatalog.QGID, Name: "corp", BaseURL: boundGW, Model: "m1"}, setupSaveOptions{keyless: true}); err != nil {
		t.Fatal(err)
	}
	if !oauthLoggedInProviders()["corp"] {
		t.Fatal("precondition: the login must be visible")
	}

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"auth", "logout", "corp"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("auth logout exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Desconectado de corp") {
		t.Fatalf("stdout = %q, want the removal message", stdout.String())
	}
	if _, ok := storedOAuthToken(t, "corp"); ok {
		t.Fatal("the OAuth login survived auth logout")
	}
	if oauthLoggedInProviders()["corp"] {
		t.Fatal("oauthLoggedInProviders still lists corp")
	}
	raw, _ := os.ReadFile(os.Getenv("QG_OAUTH_TOKENS_PATH"))
	for _, leftover := range []string{"at-secret", "rt-secret", "client-id-secret", "client-secret-value", "idp.example.com"} {
		if bytes.Contains(raw, []byte(leftover)) {
			t.Fatalf("the token file still holds %q after auth logout: %s", leftover, raw)
		}
	}
	if cfg, _ := os.ReadFile(configPath); !strings.Contains(string(cfg), `"corp"`) || !strings.Contains(string(cfg), "gw.example.com") {
		t.Fatalf("the keyless profile should stay in the config: %s", cfg)
	}
}

func TestAuthResetClearsBoundLogins(t *testing.T) {
	deps, _ := logoutEnv(t)
	saveBoundLogin(t, deps, "corp", boundGW, "https://idp.example.com/token", time.Now().Add(time.Hour))
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"auth", "reset", "--confirm"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("auth reset exit = %d: %s", code, stderr.String())
	}
	if _, ok := storedOAuthToken(t, "corp"); ok || oauthLoggedInProviders()["corp"] {
		t.Fatal("auth reset left the bound login behind")
	}
}

func TestLoginRejectsGatewayAliasNames(t *testing.T) {
	for _, args := range [][]string{
		{"--oauth", "quebragalho", "--base-url", boundGW},
		{"--oauth", "quebra_galho", "--base-url", boundGW},
		{"--oauth", "Quebra-Galho", "--base-url", boundGW},
		{"--oauth", "QG", "--base-url", boundGW},
		{"--name", "quebragalho", "--base-url", boundGW},
		{"--name", "quebra_galho", "--base-url", boundGW},
		{"--name", "qg", "--base-url", boundGW},
	} {
		if _, err := parseLoginArgs(args); err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("parseLoginArgs(%v) err = %v, want a reserved-name error", args, err)
		}
	}
	if _, err := parseLoginArgs([]string{"--oauth", "corp-qg", "--base-url", boundGW}); err != nil {
		t.Errorf("a name merely containing qg was rejected: %v", err)
	}
}

func TestAuthStatusNeverPrintsBindingMaterial(t *testing.T) {
	deps, _ := logoutEnv(t)
	manager, err := newAuthManager(deps)
	if err != nil {
		t.Fatal(err)
	}
	bound := oauth.Token{AccessToken: "at-secret", RefreshToken: "rt-secret", ExpiresAt: time.Now().Add(time.Hour), Binding: &oauth.Binding{BaseURL: boundGW, ClientID: "client-id-secret", ClientSecret: "client-secret-value", TokenEndpoint: "https://idp.example.com/token"}}
	if err := manager.Save("corp", bound); err != nil {
		t.Fatal(err)
	}
	if err := manager.Save("legacy", oauth.Token{AccessToken: "at-legacy"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"auth", "status"}, {"auth", "status", "--json"}} {
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(args, &stdout, &stderr, deps); code != exitSuccess {
			t.Fatalf("%v exit = %d: %s", args, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "corp") || !strings.Contains(out, "legacy") {
			t.Fatalf("%v output lacks the logins: %s", args, out)
		}
		for _, hidden := range []string{"at-secret", "rt-secret", "client-id-secret", "client-secret-value", "idp.example.com", "gw.example.com", "binding"} {
			if strings.Contains(out, hidden) {
				t.Fatalf("%v output exposes %q: %s", args, hidden, out)
			}
		}
	}
}

func TestLoginOAuthOverExistingKeyProfileUsesTheToken(t *testing.T) {
	good := newAuthRecorder(t)
	newCountingIDP(t, "corp")
	deps, configPath := loginTestDeps(t, strings.NewReader(""))
	deps.validateEndpointKey = func(context.Context, string, string) error { return nil }
	var opened string
	deps.openBrowser = approvingBrowser(t, &opened)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"login", "--base-url", good.URL + "/v1", "--name", "corp", "--api-key", "old-key"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("key login exit = %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"login", "--oauth", "corp", "--base-url", good.URL + "/v1"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("oauth login exit = %d: %s", code, stderr.String())
	}

	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	wrapped, capture := captureDeps(deps)
	if _, err := wrapped.newProvider(resolved.Provider); err != nil {
		t.Fatalf("newProvider: %v", err)
	}
	if len(capture.built) != 1 || capture.built[0].APIKey != "at-1" {
		t.Fatalf("built profile key = %+v, want the OAuth token and not the earlier key", capture.built)
	}
}

func TestLoginHelpDescribesBindingAndRenewal(t *testing.T) {
	var login bytes.Buffer
	if err := writeLoginHelp(&login); err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(login.String()), " ")
	for _, want := range []string{"sem precisar das variáveis QG_OAUTH_*", "só é usado na URL passada em --base-url", "`qg auth logout <perfil>` remove o login"} {
		if !strings.Contains(flat, want) {
			t.Errorf("login help lacks %q", want)
		}
	}
}
