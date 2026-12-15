package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

func isolateAPIKeyUserEnv(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, item := range []struct{ key, value string }{
		{"HOME", filepath.Join(root, "home")},
		{"USERPROFILE", filepath.Join(root, "home")},
		{"XDG_CONFIG_HOME", filepath.Join(root, "xdg-config")},
		{"XDG_DATA_HOME", filepath.Join(root, "xdg-data")},
		{"XDG_STATE_HOME", filepath.Join(root, "xdg-state")},
		{"XDG_CACHE_HOME", filepath.Join(root, "xdg-cache")},
		{"APPDATA", filepath.Join(root, "appdata")},
		{"LOCALAPPDATA", filepath.Join(root, "localappdata")},
	} {
		if err := os.MkdirAll(item.value, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(item.key, item.value)
	}
}

func requireAPIKeyDeprecationWarning(t *testing.T, output string) {
	t.Helper()
	for _, want := range []string{"--api-key", "histórico", "lista de processos", "QG_API_KEY", "--api-key-stdin"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, want deprecation warning containing %q", output, want)
		}
	}
}

func requireNoAPIKeyDeprecationWarning(t *testing.T, output string) {
	t.Helper()
	if strings.Contains(output, "histórico") || strings.Contains(output, "lista de processos") {
		t.Fatalf("output = %q, want no argv deprecation warning", output)
	}
}

func requireNoSecretInOutput(t *testing.T, secret string, outputs ...string) {
	t.Helper()
	for _, output := range outputs {
		if strings.Contains(output, secret) {
			t.Fatalf("output leaked the API key: %q", strings.ReplaceAll(output, secret, "[REDACTED]"))
		}
	}
}

func setupAPIKeyTestDeps(t *testing.T, stdin io.Reader) (appDeps, string) {
	t.Helper()
	isolateAPIKeyUserEnv(t)
	t.Setenv("QG_CRED_STORAGE", "encrypted-file")
	configPath := filepath.Join(t.TempDir(), "config.json")
	deps := appDeps{
		stdin:          stdin,
		userConfigPath: func() (string, error) { return configPath, nil },
		validateLoginKey: func(context.Context, string) error {
			return nil
		},
	}
	return deps, configPath
}

func TestLoginAPIKeyFlagWarnsAboutArgvExposure(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
	}{
		{"separate value", []string{"login", "--api-key", "sk-login-argv-secret"}},
		{"inline value", []string{"login", "--api-key=sk-login-argv-secret"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(""))
			secret := "sk-login-argv-secret"
			var stdout, stderr bytes.Buffer
			exitCode := runWithDeps(test.args, &stdout, &stderr, deps)
			if exitCode != exitSuccess {
				t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
			}
			requireAPIKeyDeprecationWarning(t, stderr.String())
			requireNoSecretInOutput(t, secret, stdout.String(), stderr.String())
		})
	}
}

func TestLoginAPIKeyStdin(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
	}{
		{"with newline", "sk-login-stdin-secret\n"},
		{"without newline", "sk-login-stdin-secret"},
		{"windows line ending", "sk-login-stdin-secret\r\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(test.input))
			validated := ""
			deps.validateLoginKey = func(_ context.Context, key string) error {
				validated = key
				return nil
			}
			var stdout, stderr bytes.Buffer
			exitCode := runWithDeps([]string{"login", "--api-key-stdin"}, &stdout, &stderr, deps)
			if exitCode != exitSuccess {
				t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
			}
			if validated != "sk-login-stdin-secret" {
				t.Fatalf("validator received %q, want stdin key", validated)
			}
			requireNoAPIKeyDeprecationWarning(t, stderr.String())
			requireNoSecretInOutput(t, "sk-login-stdin-secret", stdout.String(), stderr.String())
		})
	}
}

func TestLoginAPIKeyStdinEmptyIsClearUsageError(t *testing.T) {
	deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(" \r\n"))
	called := false
	deps.validateLoginKey = func(context.Context, string) error {
		called = true
		return nil
	}
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"login", "--api-key-stdin"}, &stdout, &stderr, deps)
	if exitCode != exitUsage {
		t.Fatalf("exit = %d, want usage: %s", exitCode, stderr.String())
	}
	if called {
		t.Fatal("validator called for an empty stdin key")
	}
	if !strings.Contains(stderr.String(), "entrada padrão vazia") {
		t.Fatalf("stderr = %q, want a clear empty-stdin message", stderr.String())
	}
}

func TestLoginAPIKeyStdinValidationErrorDoesNotLeakKey(t *testing.T) {
	secret := "sk-login-stdin-redacted"
	deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(secret+"\n"))
	deps.validateLoginKey = func(_ context.Context, key string) error {
		return errors.New("gateway rejected Bearer " + key)
	}
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"login", "--api-key-stdin"}, &stdout, &stderr, deps)
	if exitCode != exitProvider {
		t.Fatalf("exit = %d, want provider error: %s", exitCode, stderr.String())
	}
	requireNoSecretInOutput(t, secret, stdout.String(), stderr.String())
}

func TestSetupAPIKeyFlagWarnsAboutArgvExposure(t *testing.T) {
	deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(""))
	secret := "sk-setup-argv-secret"
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"setup", "qg", "--api-key", secret}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
	}
	requireAPIKeyDeprecationWarning(t, stderr.String())
	requireNoSecretInOutput(t, secret, stdout.String(), stderr.String())
}

func TestSetupAPIKeyStdin(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
	}{
		{"with newline", "sk-setup-stdin-secret\n"},
		{"without newline", "sk-setup-stdin-secret"},
	} {
		t.Run(test.name, func(t *testing.T) {
			deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(test.input))
			validated := ""
			deps.validateLoginKey = func(_ context.Context, key string) error {
				validated = key
				return nil
			}
			var stdout, stderr bytes.Buffer
			exitCode := runWithDeps([]string{"setup", "qg", "--api-key-stdin"}, &stdout, &stderr, deps)
			if exitCode != exitSuccess {
				t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
			}
			if validated != "sk-setup-stdin-secret" {
				t.Fatalf("validator received %q, want stdin key", validated)
			}
			requireNoAPIKeyDeprecationWarning(t, stderr.String())
			requireNoSecretInOutput(t, "sk-setup-stdin-secret", stdout.String(), stderr.String())
		})
	}
}

func TestSetupAPIKeyStdinEmptyIsClearUsageError(t *testing.T) {
	deps, configPath := setupAPIKeyTestDeps(t, strings.NewReader(""))
	called := false
	deps.validateLoginKey = func(context.Context, string) error {
		called = true
		return nil
	}
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"setup", "qg", "--api-key-stdin"}, &stdout, &stderr, deps)
	if exitCode != exitUsage {
		t.Fatalf("exit = %d, want usage: %s", exitCode, stderr.String())
	}
	if called {
		t.Fatal("validator called for an empty stdin key")
	}
	if !strings.Contains(stderr.String(), "entrada padrão vazia") {
		t.Fatalf("stderr = %q, want a clear empty-stdin message", stderr.String())
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("config must not be written for empty stdin: %v", err)
	}
}

func TestSetupAPIKeyEnvDoesNotWarn(t *testing.T) {
	deps, _ := setupAPIKeyTestDeps(t, strings.NewReader(""))
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"setup", "qg", "--api-key-env", "QG_API_KEY"}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
	}
	requireNoAPIKeyDeprecationWarning(t, stderr.String())
}

type execAPIKeyAuthCapture struct {
	mu    sync.Mutex
	value string
}

func (c *execAPIKeyAuthCapture) set(value string) {
	c.mu.Lock()
	c.value = value
	c.mu.Unlock()
}

func (c *execAPIKeyAuthCapture) get() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

func startExecAPIKeyServer(t *testing.T) (string, *execAPIKeyAuthCapture) {
	t.Helper()
	gotAuth := &execAPIKeyAuthCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.set(r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return server.URL, gotAuth
}

func writeExecAPIKeyProjectConfig(t *testing.T, root, baseURL string) {
	t.Helper()
	configDir := filepath.Join(root, ".qg")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := `{
		"activeProvider": "local",
		"providers": [{
			"name": "local",
			"provider_kind": "openai-compatible",
			"base_url": "` + baseURL + `",
			"api_key": "sk-config-secret",
			"model": "local-model"
		}]
	}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func prepareExecAPIKeyTest(t *testing.T) (string, *execAPIKeyAuthCapture) {
	t.Helper()
	isolateAPIKeyUserEnv(t)
	clearProviderEnv(t)
	baseURL, gotAuth := startExecAPIKeyServer(t)
	root := t.TempDir()
	writeExecAPIKeyProjectConfig(t, root, baseURL)
	setTrustConfigRoot(t)
	if err := workspacetrust.Trust(root); err != nil {
		t.Fatal(err)
	}
	return root, gotAuth
}

func TestExecAPIKeyFlagWarnsAboutArgvExposure(t *testing.T) {
	root, _ := prepareExecAPIKeyTest(t)
	secret := "sk-exec-argv-secret"
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--cwd", root, "--api-key", secret, "hello"}, &stdout, &stderr, appDeps{stdin: strings.NewReader("")})
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
	}
	requireAPIKeyDeprecationWarning(t, stderr.String())
	requireNoSecretInOutput(t, secret, stdout.String(), stderr.String())
}

func TestExecAPIKeyStdin(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
	}{
		{"with newline", "sk-exec-stdin-secret\n"},
		{"without newline", "sk-exec-stdin-secret"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, gotAuth := prepareExecAPIKeyTest(t)
			var stdout, stderr bytes.Buffer
			deps := appDeps{stdin: strings.NewReader(test.input)}
			exitCode := runWithDeps([]string{"exec", "--cwd", root, "--api-key-stdin", "hello"}, &stdout, &stderr, deps)
			if exitCode != exitSuccess {
				t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
			}
			if gotAuth.get() != "Bearer sk-exec-stdin-secret" {
				t.Fatalf("Authorization = %q, want stdin key", gotAuth.get())
			}
			requireNoAPIKeyDeprecationWarning(t, stderr.String())
			requireNoSecretInOutput(t, "sk-exec-stdin-secret", stdout.String(), stderr.String())
		})
	}
}

func TestExecAPIKeyStdinEmptyIsClearUsageError(t *testing.T) {
	isolateAPIKeyUserEnv(t)
	clearProviderEnv(t)
	var stdout, stderr bytes.Buffer
	deps := appDeps{stdin: strings.NewReader(" \n")}
	exitCode := runWithDeps([]string{"exec", "--api-key-stdin", "hello"}, &stdout, &stderr, deps)
	if exitCode != exitUsage {
		t.Fatalf("exit = %d, want usage: %s", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "entrada padrão vazia") {
		t.Fatalf("stderr = %q, want a clear empty-stdin message", stderr.String())
	}
}

func TestExecAPIKeyFromEnvironmentDoesNotWarn(t *testing.T) {
	isolateAPIKeyUserEnv(t)
	clearProviderEnv(t)
	baseURL, gotAuth := startExecAPIKeyServer(t)
	userConfigDir, err := config.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	qgDir := filepath.Join(userConfigDir, "qg")
	if err := os.MkdirAll(qgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	userConfig := `{
		"activeProvider": "local",
		"providers": [{
			"name": "local",
			"provider_kind": "openai-compatible",
			"base_url": "` + baseURL + `",
			"api_key_env": "QG_API_KEY",
			"model": "local-model"
		}]
	}`
	if err := os.WriteFile(filepath.Join(qgDir, "config.json"), []byte(userConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("QG_API_KEY", "sk-exec-env-secret")
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--cwd", root, "hello"}, &stdout, &stderr, appDeps{stdin: strings.NewReader("")})
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want success: %s", exitCode, stderr.String())
	}
	if gotAuth.get() != "Bearer sk-exec-env-secret" {
		t.Fatalf("Authorization = %q, want QG_API_KEY", gotAuth.get())
	}
	requireNoAPIKeyDeprecationWarning(t, stderr.String())
	requireNoSecretInOutput(t, "sk-exec-env-secret", stdout.String(), stderr.String())
}

func TestAPIKeyStdinRejectsConflictingFlags(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
	}{
		{"login argv key", []string{"login", "--api-key", "sk-login-argv-secret", "--api-key-stdin"}},
		{"login device", []string{"login", "--device", "--api-key-stdin"}},
		{"login oauth", []string{"login", "--oauth", "custom", "--base-url", "https://provider.example/v1", "--api-key-stdin"}},
		{"setup argv key", []string{"setup", "qg", "--api-key", "sk-setup-argv-secret", "--api-key-stdin"}},
		{"exec argv key", []string{"exec", "--api-key", "sk-exec-argv-secret", "--api-key-stdin", "hello"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			isolateAPIKeyUserEnv(t)
			clearProviderEnv(t)
			var stdout, stderr bytes.Buffer
			exitCode := runWithDeps(test.args, &stdout, &stderr, appDeps{stdin: strings.NewReader("sk-stdin-secret\n")})
			if exitCode != exitUsage {
				t.Fatalf("exit = %d, want usage: %s", exitCode, stderr.String())
			}
			if !strings.Contains(stderr.String(), "mutually exclusive") && !strings.Contains(stderr.String(), "not both") {
				t.Fatalf("stderr = %q, want a conflict message", stderr.String())
			}
		})
	}
}

func TestAPIKeyHelpPrefersEnvironmentAndStdin(t *testing.T) {
	for _, args := range [][]string{
		{"login", "--help"},
		{"setup", "--help"},
		{"exec", "--help"},
	} {
		var stdout, stderr bytes.Buffer
		exitCode := runWithDeps(args, &stdout, &stderr, appDeps{stdin: strings.NewReader("")})
		if exitCode != exitSuccess {
			t.Fatalf("%v exit = %d, want success: %s", args, exitCode, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{"QG_API_KEY", "--api-key-stdin"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%v help missing %q:\n%s", args, want, out)
			}
		}
		if strings.Contains(out, "qg login [--api-key <key>]") || strings.Contains(out, "qg setup qg --api-key sk-...") {
			t.Fatalf("%v help still recommends an inline API key:\n%s", args, out)
		}
	}
}
