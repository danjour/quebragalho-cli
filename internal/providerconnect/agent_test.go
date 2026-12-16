package providerconnect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

type agentHarness struct {
	configPath string
	probe      func(acpagent.Options, string) (acpagent.ProbeResult, error)
	probed     []acpagent.Options
	installed  bool
}

func newAgentHarness(t *testing.T) *agentHarness {
	t.Helper()
	return &agentHarness{
		configPath: filepath.Join(t.TempDir(), "config.json"),
		installed:  true,
		probe: func(acpagent.Options, string) (acpagent.ProbeResult, error) {
			return acpagent.ProbeResult{AgentName: "gemini-cli"}, nil
		},
	}
}

func (h *agentHarness) service() *Service {
	return New(Options{
		ConfigPath: func() (string, error) { return h.configPath, nil },
		KeyStore: func(string) (KeyStore, error) {
			panic("connecting an official client must not open the credential store")
		},
		OAuthStore: nil,
		ProbeAgent: func(_ context.Context, options acpagent.Options, method string) (acpagent.ProbeResult, error) {
			h.probed = append(h.probed, options)
			return h.probe(options, method)
		},
		LookPath: func(string) (string, error) {
			if h.installed {
				return "/usr/bin/gemini", nil
			}
			return "", errors.New("not found")
		},
		Getenv: func(string) string { return "" },
	})
}

func (h *agentHarness) profiles(t *testing.T) []config.ProviderProfile {
	t.Helper()
	cfg, err := readUserConfig(h.configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	return cfg.Providers
}

func TestConnectingAnOfficialClientSavesAProfileAndNoCredential(t *testing.T) {
	h := newAgentHarness(t)
	result, err := h.service().ConnectAgent(context.Background(), AgentRequest{CatalogID: "gemini-agent", Activate: true})
	if err != nil {
		t.Fatalf("ConnectAgent: %v", err)
	}
	if result.Name != "gemini-agent" || result.Method != MethodAgent || !result.Active || result.Model != "default" {
		t.Fatalf("result = %+v", result)
	}
	if len(h.probed) != 1 || h.probed[0].Command != "gemini" || strings.Join(h.probed[0].Args, " ") != "--acp" {
		t.Fatalf("probed %+v, want the catalog's fixed launch: gemini --acp", h.probed)
	}
	profiles := h.profiles(t)
	if len(profiles) != 1 {
		t.Fatalf("profiles = %+v", profiles)
	}
	saved := profiles[0]
	if saved.CatalogID != "gemini-agent" || saved.AuthMethod != config.AuthMethodAgent {
		t.Fatalf("saved = %+v", saved)
	}
	if saved.APIKey != "" || saved.APIKeyStored || saved.BaseURL != "" || saved.AuthHeaderValue != "" {
		t.Fatalf("an official client profile holds a credential or endpoint: %+v", saved)
	}
	data, err := os.ReadFile(h.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "apiKey") || strings.Contains(string(data), "baseURL") {
		t.Fatalf("config mentions a key or endpoint: %s", data)
	}
}

func TestTheLoginMethodTheClientNeededIsRemembered(t *testing.T) {
	h := newAgentHarness(t)
	h.probe = func(_ acpagent.Options, method string) (acpagent.ProbeResult, error) {
		if method != "oauth" {
			t.Errorf("probe asked with method %q, want the one requested", method)
		}
		return acpagent.ProbeResult{AuthMethod: "oauth"}, nil
	}
	if _, err := h.service().ConnectAgent(context.Background(), AgentRequest{CatalogID: "gemini-agent", AuthMethod: "oauth"}); err != nil {
		t.Fatalf("ConnectAgent: %v", err)
	}
	if got := h.profiles(t)[0].AgentAuthMethod; got != "oauth" {
		t.Fatalf("AgentAuthMethod = %q, want oauth", got)
	}
}

func TestAClientThatCannotBeVerifiedLeavesTheConfigUntouched(t *testing.T) {
	for name, probeErr := range map[string]error{
		"not installed": &acpagent.NotInstalledError{Spec: acpagent.Spec{Name: "Gemini", Command: "gemini"}},
		"not signed in": &acpagent.LoginRequiredError{Spec: acpagent.Spec{Name: "Gemini", LoginHint: "sign in"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAgentHarness(t)
			h.probe = func(acpagent.Options, string) (acpagent.ProbeResult, error) { return acpagent.ProbeResult{}, probeErr }
			_, err := h.service().ConnectAgent(context.Background(), AgentRequest{CatalogID: "gemini-agent", Activate: true})
			if !errors.Is(err, probeErr) {
				t.Fatalf("error = %v, want the probe's error", err)
			}
			if _, statErr := os.Stat(h.configPath); !os.IsNotExist(statErr) {
				t.Fatalf("a failed connect wrote the config (stat error %v)", statErr)
			}
		})
	}
}

func TestOnlyOfficialClientsConnectThisWay(t *testing.T) {
	h := newAgentHarness(t)
	if _, err := h.service().ConnectAgent(context.Background(), AgentRequest{CatalogID: "openai"}); !errors.Is(err, ErrNotAnOfficialClient) {
		t.Fatalf("openai error = %v, want ErrNotAnOfficialClient", err)
	}
	if _, err := h.service().ConnectAgent(context.Background(), AgentRequest{CatalogID: "nope"}); !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("unknown error = %v, want ErrUnknownProvider", err)
	}
	if len(h.probed) != 0 {
		t.Fatalf("a client was started for a provider that is not one: %+v", h.probed)
	}
}

func TestOfficialClientsAreOfferedWithoutAKeyPrompt(t *testing.T) {
	var found []string
	for _, option := range newAgentHarness(t).service().Options() {
		if option.Agent {
			found = append(found, option.CatalogID)
			if option.APIKey || option.CustomBaseURL {
				t.Errorf("%s asks for a key or an endpoint: %+v", option.CatalogID, option)
			}
		}
	}
	if strings.Join(found, ",") != "claude-agent,codex-agent,gemini-agent,grok-agent,antigravity-agent,devin-agent" {
		t.Fatalf("official client options = %v", found)
	}
}

func TestStatusSaysWhetherTheClientIsInstalled(t *testing.T) {
	h := newAgentHarness(t)
	service := h.service()
	if _, err := service.ConnectAgent(context.Background(), AgentRequest{CatalogID: "codex-agent", Activate: true}); err != nil {
		t.Fatal(err)
	}
	rows, err := service.Status()
	if err != nil || len(rows) != 1 {
		t.Fatalf("Status = %+v, %v", rows, err)
	}
	if rows[0].Method != MethodAgent || rows[0].State != StateConnected {
		t.Fatalf("installed client row = %+v", rows[0])
	}

	h.installed = false
	rows, _ = service.Status()
	if rows[0].State != StateMissing || !strings.Contains(rows[0].Detail, "npm install") {
		t.Fatalf("missing client row = %+v, want the install hint", rows[0])
	}
	profiles, err := service.Profiles()
	if err != nil || len(profiles) != 0 {
		t.Fatalf("Profiles = %+v, %v, want a client that is not installed left out of the picker", profiles, err)
	}
}

func TestDisconnectingAnOfficialClientForgetsTheProfileOnly(t *testing.T) {
	h := newAgentHarness(t)
	service := h.service()
	if _, err := service.ConnectAgent(context.Background(), AgentRequest{CatalogID: "claude-agent", Activate: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Disconnect("claude-agent"); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if profiles := h.profiles(t); len(profiles) != 0 {
		t.Fatalf("profiles after disconnect = %+v", profiles)
	}
}
