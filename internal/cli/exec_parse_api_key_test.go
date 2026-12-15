package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

func isolateExecUserConfig(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
}

func TestParseExecArgsAPIKey(t *testing.T) {
	opts, _, err := parseExecArgs([]string{"--api-key", "sk-flag", "hello"})
	if err != nil {
		t.Fatalf("parse --api-key: %v", err)
	}
	if opts.apiKey != "sk-flag" {
		t.Fatalf("apiKey = %q, want sk-flag", opts.apiKey)
	}

	opts, _, err = parseExecArgs([]string{"--api-key=sk-inline", "hello"})
	if err != nil {
		t.Fatalf("parse --api-key=: %v", err)
	}
	if opts.apiKey != "sk-inline" {
		t.Fatalf("apiKey = %q, want sk-inline", opts.apiKey)
	}

	if _, _, err := parseExecArgs([]string{"hello", "--api-key"}); err == nil || !strings.Contains(err.Error(), "--api-key requires a value") {
		t.Fatalf("missing --api-key value error = %v, want requires-a-value", err)
	}
}

func TestWriteExecHelpMentionsAPIKey(t *testing.T) {
	var help bytes.Buffer
	if err := writeExecHelp(&help); err != nil {
		t.Fatalf("writeExecHelp() error = %v", err)
	}
	if !strings.Contains(help.String(), "--api-key") {
		t.Fatalf("exec help must document --api-key, got:\n%s", help.String())
	}
}

func TestRunExecAPIKeyFlagBeatsConfigKey(t *testing.T) {
	clearProviderEnv(t)
	root := t.TempDir()
	configDir := filepath.Join(root, ".qg")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	writeConfig := `{
		"activeProvider": "local",
		"providers": [{
			"name": "local",
			"provider_kind": "openai-compatible",
			"base_url": "` + server.URL + `",
			"api_key": "sk-local",
			"model": "local-model"
		}]
	}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(writeConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	setTrustConfigRoot(t)
	if err := workspacetrust.Trust(root); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Run([]string{"exec", "--cwd", root, "--api-key", "sk-flag", "hello"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, want 0: %s", exitCode, stderr.String())
	}
	if gotAuth != "Bearer sk-flag" {
		t.Fatalf("Authorization = %q, want --api-key to outrank the config key", gotAuth)
	}
}

func TestRunExecAPIKeyFlagWithoutProfileReportsNoProvider(t *testing.T) {
	clearProviderEnv(t)
	isolateExecUserConfig(t, t.TempDir())
	root := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Run([]string{"exec", "--cwd", root, "--api-key", "sk-flag", "hello"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("exit = 0, want a provider error; stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	combined := stdout.String() + stderr.String()
	if !strings.Contains(combined, "Nenhum provedor configurado") {
		t.Fatalf("output = %q, want the no-provider guidance", combined)
	}
	if !strings.Contains(combined, "rode `qg login`") {
		t.Fatalf("output = %q, want the pt action", combined)
	}
	if strings.Contains(combined, "No provider configured") {
		t.Fatalf("output kept English guidance: %q", combined)
	}
	if strings.Contains(combined, "sk-flag") {
		t.Fatalf("output leaked the --api-key value: %q", combined)
	}
}

func TestExecAPIKeyFlagReachesResolvedProvider(t *testing.T) {
	clearProviderEnv(t)
	isolateExecUserConfig(t, t.TempDir())

	var jsonBody map[string]any
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&jsonBody)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	configHome := t.TempDir()
	isolateExecUserConfig(t, configHome)
	qgDir := filepath.Join(configHome, "qg")
	if err := os.MkdirAll(qgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	userConfig := `{
		"activeProvider": "local",
		"providers": [{
			"name": "local",
			"provider_kind": "openai-compatible",
			"base_url": "` + server.URL + `",
			"api_key_env": "OPENAI_API_KEY",
			"model": "local-model"
		}]
	}`
	if err := os.WriteFile(filepath.Join(qgDir, "config.json"), []byte(userConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Run([]string{"exec", "--cwd", t.TempDir(), "--api-key", "sk-flag-only", "hello"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, want 0: %s", exitCode, stderr.String())
	}
	if gotAuth != "Bearer sk-flag-only" {
		t.Fatalf("Authorization = %q, want flag key on the request", gotAuth)
	}
}

func TestRunExecModelFlagWithoutProviderReportsSetupGuidance(t *testing.T) {
	isolateCLIUserState(t)
	clearProviderEnv(t)
	t.Setenv("QG_API_KEY", "qg-sk-test")
	root := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := Run([]string{"exec", "--cwd", root, "--model", "muse-spark-1.3-contributor", "hello"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("exit = 0, want a provider error; stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	combined := stdout.String() + stderr.String()
	for _, want := range []string{"Nenhum provedor configurado", "rode `qg setup qg`", "QG_API_KEY"} {
		if !strings.Contains(combined, want) {
			t.Fatalf("output = %q, want it to contain %q", combined, want)
		}
	}
	for _, banned := range []string{"belongs to qg", "not openai"} {
		if strings.Contains(combined, banned) {
			t.Fatalf("output = %q, must not contain %q", combined, banned)
		}
	}
}
