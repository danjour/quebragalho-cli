package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func TestModelRefResolvesOnce(t *testing.T) {
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ raw, provider, model string }{
		{"WORK/gpt-5", "work", "gpt-5"},
		{"work/openai/gpt-5.6-sol", "work", "openai/gpt-5.6-sol"},
		{"openai/gpt-5.6-sol", "gateway", "openai/gpt-5.6-sol"},
		{"work/", "gateway", "work/"},
		{"/gpt-5", "gateway", "/gpt-5"},
		{"gpt-5", "gateway", "gpt-5"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			calls := 0
			deps := configDeps{resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
				calls++
				overrides.ActiveProvider = "gateway"
				overrides.Providers = []config.ProviderProfile{
					{Name: "gateway", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://gateway.example/v1", Model: "default"},
					{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "https://work.example/v1"},
				}
				return config.Resolve(config.ResolveOptions{Overrides: overrides, Env: map[string]string{}})
			}}
			got, _, err := resolveConfigWithModel(deps, "", config.Overrides{}, tc.raw, registry)
			if err != nil || calls != 1 || got.ActiveProvider != tc.provider || got.Provider.Name != tc.provider || got.Provider.Model != tc.model {
				t.Fatalf("calls=%d, provider=%s/%s model=%s err=%v", calls, got.ActiveProvider, got.Provider.Name, got.Provider.Model, err)
			}
		})
	}
}

func TestHandoffChecksTheSuccessorNotTheParent(t *testing.T) {
	isolateCLIUserState(t)
	clearProviderEnv(t)
	t.Setenv(config.ActiveProviderEnv, "parent")
	dir := t.TempDir()
	path, err := config.DefaultUserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const data = `{"activeProvider":"worker","providers":[
		{"name":"parent","provider":"openai-compatible","model":"parent-model","baseURL":"http://localhost:11434/v1"},
		{"name":"worker","provider":"openai-compatible","model":"default","baseURL":"http://localhost:11434/v1"},
		{"name":"disconnected","provider":"openai","model":"default"}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	buildErr := errors.New("cannot build runtime")
	var selected string
	deps := fillAppDeps(appDeps{newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		selected = profile.Name + "/" + profile.Model
		if profile.Model == "incompatible" {
			return nil, buildErr
		}
		return echoExecProvider{}, nil
	}})
	if err := deps.validateHandoffModel(dir, "bare"); err != nil || selected != "worker/bare" {
		t.Fatalf("inherited parent override: selected = %q, err = %v", selected, err)
	}
	if err := deps.validateHandoffModel(dir, "parent/incompatible"); !errors.Is(err, buildErr) {
		t.Fatalf("expected provider construction failure, got %v", err)
	}
	if err := deps.validateHandoffModel(dir, "disconnected/model"); err == nil || !strings.Contains(err.Error(), "disconnected") {
		t.Fatalf("accepted disconnected role provider: %v", err)
	}
	if got := os.Getenv(config.ActiveProviderEnv); got != "parent" {
		t.Fatalf("changed parent provider to %q", got)
	}
}

func TestModelRefNeverRetriesFailedConfig(t *testing.T) {
	calls := 0
	failure := errors.New("provider command failed")
	deps := configDeps{resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
		calls++
		return config.ResolvedConfig{}, failure
	}}
	_, _, err := resolveConfigWithModel(deps, "", config.Overrides{}, "work/gpt-5", modelregistry.Registry{})
	if calls != 1 || !errors.Is(err, failure) {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestModelRefRunsProviderCommandOnce(t *testing.T) {
	isolateCLIUserState(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	const profile = `{"name":"gamma","provider":"openai","model":"default","apiKey":"fixture"}`
	command := `echo call >> "` + log + `"; echo '` + profile + `'`
	if runtime.GOOS == "windows" {
		command = filepath.Join(dir, "provider.cmd")
		script := "@echo off\r\necho call >> \"" + log + "\"\r\necho " + profile + "\r\n"
		if err := os.WriteFile(command, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("QG_PROVIDER_COMMAND", command)
	for _, args := range [][]string{{"exec", "--list-tools", "--auto", "medium", "--model", "gamma/gpt-5"}, {"-m", "gamma/gpt-5"}} {
		if err := os.WriteFile(log, nil, 0600); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		var launched tui.Options
		code := runWithDeps(args, &bytes.Buffer{}, &stderr, appDeps{
			getwd: func() (string, error) { return dir, nil },
			runTUI: func(_ context.Context, options tui.Options) int {
				launched = options
				return exitSuccess
			},
		})
		data, err := os.ReadFile(log)
		if code != exitSuccess || err != nil || strings.TrimSpace(string(data)) != "call" {
			t.Fatalf("%v: exit=%d log=%q err=%v stderr=%s", args, code, data, err, stderr.String())
		}
		if args[0] == "-m" && (launched.ProviderName != "gamma" || launched.ModelName != "gpt-5") {
			t.Fatalf("TUI launched on %s/%s", launched.ProviderName, launched.ModelName)
		}
	}
}
