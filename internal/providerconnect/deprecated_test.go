package providerconnect

import (
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
)

func TestStatusReportsDeprecatedLoginAsDisconnectedWithReconnectHint(t *testing.T) {
	h := newConnectHarness(t)
	seed := accountLoginToken(h.clock.Add(time.Hour), "rt-legacy")
	seed.Binding.TokenEndpoint = "https://auth.openai.com/oauth/token"
	seed.Binding.BaseURL = "https://api.openai.com/v1"
	h.seedAccountLogin("chatgpt", seed)
	if _, err := config.ReplaceProvider(h.configPath, config.ProviderProfile{Name: "chatgpt", CatalogID: "qg", BaseURL: "https://api.openai.com/v1", Model: "gpt-5-codex"}, false); err != nil {
		t.Fatal(err)
	}

	statuses, err := h.service().Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	var row *ProviderStatus
	for i := range statuses {
		if statuses[i].Name == "chatgpt" {
			row = &statuses[i]
		}
	}
	if row == nil {
		t.Fatal("chatgpt status row missing")
	}
	if row.Method != MethodOAuth || row.State != StateMissing {
		t.Fatalf("status = %+v, want oauth/missing", row)
	}
	if !strings.Contains(row.Detail, "qg providers connect openai") {
		t.Fatalf("detail = %q, want a reconnect hint for openai", row.Detail)
	}
	if profiles, err := h.service().Profiles(); err != nil || len(profiles) != 0 {
		t.Fatalf("Profiles = (%+v, %v), want the legacy login unusable", profiles, err)
	}
	if cmd := ReconnectCommand(config.ProviderProfile{Name: "chatgpt", CatalogID: "chatgpt"}); cmd != "qg providers connect openai --name chatgpt" {
		t.Fatalf("ReconnectCommand(chatgpt) = %q", cmd)
	}
	if cmd := ReconnectCommand(config.ProviderProfile{Name: "xai", CatalogID: "qg"}); cmd != "qg providers connect xai" {
		t.Fatalf("ReconnectCommand(xai) = %q", cmd)
	}
	if cmd := ReconnectCommand(config.ProviderProfile{Name: "meu-gw", CatalogID: "custom", BaseURL: "https://gw.example.com/v1"}); cmd != "qg providers connect custom --base-url <url> --name meu-gw" {
		t.Fatalf("ReconnectCommand(custom) = %q", cmd)
	}
}

func TestDisconnectHintsCustomReconnectForUnknownCatalog(t *testing.T) {
	h := newConnectHarness(t)
	profile := config.ProviderProfile{Name: "legado", CatalogID: "qg", BaseURL: "http://127.0.0.1:11434/v1", Model: "m1"}
	if _, err := config.ReplaceProvider(h.configPath, profile, false); err != nil {
		t.Fatal(err)
	}
	// Um perfil local sem credencial não tem o que apagar; semeie um login
	// legado para o disconnect ter efeito e mostrar a dica.
	store, err := h.tokenStore()
	if err != nil {
		t.Fatal(err)
	}
	legacy := accountLoginToken(h.clock.Add(time.Hour), "rt-legacy")
	legacy.Binding.TokenEndpoint = "https://auth.openai.com/oauth/token"
	if err := store.Save(oauth.ProviderKey("legado"), legacy); err != nil {
		t.Fatalf("seed login: %v", err)
	}

	result, err := h.service().Disconnect("legado")
	if err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if cmd := ReconnectCommand(config.ProviderProfile{Name: result.Name, CatalogID: result.CatalogID}); cmd != "qg providers connect custom --base-url <url> --name legado" {
		t.Fatalf("reconnect command = %q", cmd)
	}
	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: h.configPath, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := h.service().ProfileStatuses(resolved.Providers, resolved.ActiveProvider)
	if err != nil || len(rows) != 1 || rows[0].Method != MethodOAuth || rows[0].State != StateMissing {
		t.Fatalf("loopback after disconnect = %+v, %v", rows, err)
	}
}
