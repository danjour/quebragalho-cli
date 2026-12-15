package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

func agentConnectDeps(t *testing.T, probe func(acpagent.Options, string) (acpagent.ProbeResult, error)) (appDeps, *connectValidation) {
	t.Helper()
	deps, validation := connectTestDeps(t, "")
	deps.agentLookPath = func(string) (string, error) { return "/usr/bin/gemini", nil }
	deps.probeAgent = func(_ context.Context, options acpagent.Options, method string) (acpagent.ProbeResult, error) {
		return probe(options, method)
	}
	return deps, validation
}

func readProviders(t *testing.T) []config.ProviderProfile {
	t.Helper()
	path, err := config.DefaultUserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cfg config.FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("config is not valid JSON: %v", err)
	}
	return cfg.Providers
}

func TestProvidersConnectAnOfficialClientNeedsNoKeyAndStoresNone(t *testing.T) {
	var probed acpagent.Options
	deps, validation := agentConnectDeps(t, func(options acpagent.Options, _ string) (acpagent.ProbeResult, error) {
		probed = options
		return acpagent.ProbeResult{AgentName: "gemini-cli"}, nil
	})
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"providers", "connect", "gemini-agent"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Cliente oficial verificado", "gemini-agent", "cliente oficial", "fora do isolamento do qg"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q: %s", want, out)
		}
	}
	if probed.Command != "gemini" || strings.Join(probed.Args, " ") != "--acp" {
		t.Fatalf("started %s %v, want the catalog launch gemini --acp", probed.Command, probed.Args)
	}
	if len(validation.profiles) != 0 {
		t.Fatalf("an API key validation ran for an official client: %+v", validation.profiles)
	}
	profiles := readProviders(t)
	if len(profiles) != 1 || profiles[0].CatalogID != "gemini-agent" || profiles[0].AuthMethod != config.AuthMethodAgent || profiles[0].APIKey != "" || profiles[0].APIKeyStored {
		t.Fatalf("saved profiles = %+v", profiles)
	}

	stdout.Reset()
	if code := runWithDeps([]string{"providers", "list"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("list exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "conta (cliente oficial)") || !strings.Contains(stdout.String(), "instalado (sessão não verificada)") || !strings.Contains(stdout.String(), "not used (official client)") {
		t.Fatalf("list = %s", stdout.String())
	}

	stdout.Reset()
	if code := runWithDeps([]string{"providers", "disconnect", "gemini-agent"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("disconnect exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "removido") || !strings.Contains(stdout.String(), "não foi tocado") {
		t.Fatalf("disconnect output = %s", stdout.String())
	}
	if profiles := readProviders(t); len(profiles) != 0 {
		t.Fatalf("profiles after disconnect = %+v", profiles)
	}
}

func TestProvidersConnectAnOfficialClientRefusesKeyAndEndpointFlags(t *testing.T) {
	deps, _ := agentConnectDeps(t, func(acpagent.Options, string) (acpagent.ProbeResult, error) {
		t.Error("the client was started despite invalid flags")
		return acpagent.ProbeResult{}, nil
	})
	for _, args := range [][]string{
		{"providers", "connect", "gemini-agent", "--api-key-stdin"},
		{"providers", "connect", "gemini-agent", "--api-key", "sk-x"},
		{"providers", "connect", "gemini-agent", "--base-url", "https://x.example/v1"},
		{"providers", "connect", "gemini-agent", "--model", "gemini-2.5-pro"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(args, &stdout, &stderr, deps); code != exitUsage {
			t.Errorf("%v exit = %d, want a usage error (stderr %s)", args, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"providers", "connect", "openai", "--auth-method", "x"}, &stdout, &stderr, deps); code != exitUsage {
		t.Errorf("--auth-method on an API provider exit = %d, want a usage error", code)
	}
}

func TestProvidersConnectAnOfficialClientThatNeedsALoginSaysHow(t *testing.T) {
	deps, _ := agentConnectDeps(t, func(acpagent.Options, string) (acpagent.ProbeResult, error) {
		return acpagent.ProbeResult{}, &acpagent.LoginRequiredError{Spec: acpagent.Spec{Name: "Gemini CLI (cliente oficial)", LoginHint: "rode `gemini` uma vez e entre na sua conta"}}
	})
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"providers", "connect", "gemini-agent"}, &stdout, &stderr, deps); code != exitProvider {
		t.Fatalf("exit = %d, want %d: %s", code, exitProvider, stderr.String())
	}
	if !strings.Contains(stderr.String(), "pede login") || !strings.Contains(stderr.String(), "rode `gemini` uma vez") {
		t.Fatalf("stderr = %s", stderr.String())
	}
	if profiles := readProviders(t); len(profiles) != 0 {
		t.Fatalf("a failed connect saved %+v", profiles)
	}
}

func TestProvidersConnectPassesTheChosenLoginMethodToTheClient(t *testing.T) {
	var got string
	deps, _ := agentConnectDeps(t, func(_ acpagent.Options, method string) (acpagent.ProbeResult, error) {
		got = method
		return acpagent.ProbeResult{AuthMethod: method}, nil
	})
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"providers", "connect", "gemini-agent", "--auth-method", "oauth-personal"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	if got != "oauth-personal" {
		t.Fatalf("probe method = %q", got)
	}
	if profiles := readProviders(t); len(profiles) != 1 || profiles[0].AgentAuthMethod != "oauth-personal" {
		t.Fatalf("saved profiles = %+v", profiles)
	}
}
