package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerhealth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func TestFormatSetupCompleteIncludesTryThisExample(t *testing.T) {
	out := formatSetupComplete(tui.SetupResult{
		ConfigPath: "/home/u/.config/qg/config.json",
		Provider: config.ProviderProfile{
			Name:         "openai",
			ProviderKind: config.ProviderKindOpenAI,
			APIKey:       "sk-x",
			Model:        "gpt-4.1",
		},
	})
	if !strings.Contains(out, "QG setup complete") {
		t.Fatalf("missing completion header: %q", out)
	}
	if !strings.Contains(out, `qg exec "`) || !strings.Contains(out, "--model gpt-4.1") {
		t.Fatalf("missing try-this exec example: %q", out)
	}
}

func TestSetupTryThisExampleOmitsUnsafeModel(t *testing.T) {
	example := setupTryThisExample(config.ProviderProfile{Model: "$(touch pwned)"})
	if strings.Contains(example, "$(touch pwned)") || strings.Contains(example, "--model") {
		t.Fatalf("unsafe model rendered in try-this example: %q", example)
	}
	if example != `qg exec "say hello in one short sentence"` {
		t.Fatalf("try-this fallback = %q, want the valueless exec example", example)
	}
}

func TestRunSetupVerifyReportsClassifiedProbeFailure(t *testing.T) {
	t.Setenv("QUEBRAGALHO_API_KEY", "sk-test")
	var stdout, stderr bytes.Buffer
	configPath := filepath.Join(t.TempDir(), "config.json")
	probed := false
	deps := appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
		probeProviderHealth: func(_ context.Context, options providerhealth.Options) providerhealth.Result {
			probed = true
			if !options.Connectivity {
				t.Fatalf("setup --verify must request a connectivity probe")
			}
			return providerhealth.Result{
				Status: providerhealth.StatusFail,
				Checks: []providerhealth.Check{
					{ID: "provider.connectivity", Status: providerhealth.StatusFail, Category: providerhealth.CategoryAuth, Message: "Provider endpoint returned 401: invalid api key"},
				},
			}
		},
	}

	exitCode := runWithDeps([]string{"setup", "qg", "--api-key-env", "QUEBRAGALHO_API_KEY", "--verify"}, &stdout, &stderr, deps)

	if !probed {
		t.Fatalf("expected setup --verify to run a probe")
	}
	if exitCode != exitProvider {
		t.Fatalf("exit code = %d, want %d (a failed probe is a provider error)", exitCode, exitProvider)
	}
	output := stderr.String()
	if !strings.Contains(strings.ToLower(output), "api key") {
		t.Fatalf("expected a fixable auth remedy on stderr, got %q", output)
	}
}

func TestRunSetupVerifySucceedsAndConfirmsWorking(t *testing.T) {
	t.Setenv("QUEBRAGALHO_API_KEY", "sk-test")
	var stdout, stderr bytes.Buffer
	configPath := filepath.Join(t.TempDir(), "config.json")
	deps := appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
		probeProviderHealth: func(context.Context, providerhealth.Options) providerhealth.Result {
			return providerhealth.Result{
				Status: providerhealth.StatusPass,
				Checks: []providerhealth.Check{
					{ID: "provider.connectivity", Status: providerhealth.StatusPass, Message: "reachable"},
				},
			}
		},
	}

	exitCode := runWithDeps([]string{"setup", "qg", "--api-key-env", "QUEBRAGALHO_API_KEY", "--verify"}, &stdout, &stderr, deps)

	if exitCode != exitSuccess {
		t.Fatalf("exit code = %d, want %d: %s", exitCode, exitSuccess, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "QG setup complete") {
		t.Fatalf("missing completion header: %q", out)
	}
	if !strings.Contains(strings.ToLower(out), "verified") && !strings.Contains(strings.ToLower(out), "reachable") {
		t.Fatalf("a passing probe should confirm the provider is verified/reachable, got %q", out)
	}
}

func TestVerifySetupProviderWithoutProbeIsNotVerified(t *testing.T) {
	verification, err := verifySetupProvider(appDeps{probeProviderHealth: nil}, config.ProviderProfile{Name: "openai"})
	if err != nil {
		t.Fatalf("verifySetupProvider returned error: %v", err)
	}
	if verification.Ran {
		t.Fatalf("a skipped probe must report Ran=false, got Ran=true")
	}
	if verification.OK {
		t.Fatalf("a skipped probe must not report OK=true, got OK=true")
	}
}

func TestSetupJSONPayloadGatesVerifiedOnRan(t *testing.T) {
	payload := setupJSONPayload(tui.SetupResult{Provider: config.ProviderProfile{Name: "openai", Model: "gpt-4.1"}}, &setupVerification{Ran: false, OK: false, Summary: "probe unavailable; skipped"})
	if _, present := payload["verified"]; present {
		t.Fatalf("a probe that did not run must not emit a verified flag, got %#v", payload["verified"])
	}

	ranPayload := setupJSONPayload(tui.SetupResult{Provider: config.ProviderProfile{Name: "openai"}}, &setupVerification{Ran: true, OK: true, Summary: "reachable"})
	if got, present := ranPayload["verified"]; !present || got != true {
		t.Fatalf("a probe that ran and passed must emit verified=true, got present=%v value=%#v", present, got)
	}
}

func TestRunSetupWithoutVerifyDoesNotProbe(t *testing.T) {
	var stdout, stderr bytes.Buffer
	configPath := filepath.Join(t.TempDir(), "config.json")
	deps := appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
		probeProviderHealth: func(context.Context, providerhealth.Options) providerhealth.Result {
			t.Fatal("setup without --verify must not probe")
			return providerhealth.Result{}
		},
	}

	exitCode := runWithDeps([]string{"setup", "qg"}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("exit code = %d, want %d: %s", exitCode, exitSuccess, stderr.String())
	}
}

func TestRunSetupVerifyUsesAPIKeyFromNamedEnv(t *testing.T) {
	isolateCLIUserState(t)
	const goodKey = "sk-good-setup-verify"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+goodKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	configPath := filepath.Join(t.TempDir(), "config.json")
	runSetup := func(key string) (int, string, string) {
		t.Setenv("QG_API_KEY", key)
		var stdout, stderr bytes.Buffer
		deps := appDeps{
			userConfigPath: func() (string, error) { return configPath, nil },
			probeProviderHealth: func(ctx context.Context, options providerhealth.Options) providerhealth.Result {
				options.HTTPClient = server.Client()
				return providerhealth.Probe(ctx, options)
			},
		}
		code := runWithDeps([]string{"setup", "qg", "--api-key-env", "QG_API_KEY", "--base-url", server.URL + "/v1", "--verify"}, &stdout, &stderr, deps)
		return code, stdout.String(), stderr.String()
	}

	code, stdout, stderr := runSetup(goodKey)
	if code != exitSuccess {
		t.Fatalf("valid key exit = %d, want %d; stdout=%q stderr=%q", code, exitSuccess, stdout, stderr)
	}
	if !strings.Contains(stdout, "verified:") {
		t.Fatalf("valid key should produce a verified setup result, got stdout=%q stderr=%q", stdout, stderr)
	}

	code, stdout, stderr = runSetup("sk-wrong-setup-verify")
	if code != exitProvider {
		t.Fatalf("invalid key exit = %d, want %d; stdout=%q stderr=%q", code, exitProvider, stdout, stderr)
	}
	if !strings.Contains(stderr, "The provider rejected the API key.") {
		t.Fatalf("invalid key must keep the auth rejection message, got stderr=%q", stderr)
	}
}
