package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func writeRoleExecConfig(t *testing.T, roles string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{
		"activeProvider": "main",
		"providers": [
			{"name": "main", "provider_kind": "openai-compatible", "base_url": "http://127.0.0.1/v1", "apiKey": "sk-main", "model": "main-model"},
			{"name": "fast", "provider_kind": "openai-compatible", "base_url": "http://127.0.0.1/v1", "apiKey": "sk-fast", "model": "fast-model"}
		],
		"preferences": {"roles": ` + roles + `}
	}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func roleExecDeps(t *testing.T, configPath string, provider qgruntime.Provider, built *[]config.ProviderProfile, activeModels *[]string) appDeps {
	t.Helper()
	workspaceRoot := t.TempDir()
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLISpecTime})
	return appDeps{
		getwd: func() (string, error) {
			return workspaceRoot, nil
		},
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			*activeModels = append(*activeModels, overrides.ActiveProviderModel)
			return config.Resolve(config.ResolveOptions{
				UserConfigPath: configPath,
				Overrides:      overrides,
				Env:            map[string]string{},
			})
		},
		resolveMCPConfig: func(string, bool) (config.MCPConfig, error) {
			return config.MCPConfig{}, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			*built = append(*built, profile)
			return provider, nil
		},
		newSessionStore: func() *sessions.Store {
			return store
		},
		newSandboxStore: func() (*sandbox.GrantStore, error) {
			return sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "grants.json")})
		},
		now: fixedCLISpecTime,
	}
}

func TestExecPlanFallsBackToRolePlan(t *testing.T) {
	clearProviderEnv(t)
	configPath := writeRoleExecConfig(t, `{"plan": "fast/plan-model"}`)
	var built []config.ProviderProfile
	var activeModels []string
	var stdout, stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec", "--cwd", t.TempDir(), "--plan", "-o", "json", "outline the migration",
	}, &stdout, &stderr, roleExecDeps(t, configPath, echoExecProvider{}, &built, &activeModels))

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	if len(activeModels) != 2 || activeModels[0] != "" || activeModels[1] != "fast/plan-model" {
		t.Fatalf("resolveConfig ActiveProviderModel calls = %v, want [\"\" \"fast/plan-model\"]", activeModels)
	}
	if len(built) != 1 || built[0].Name != "fast" || built[0].Model != "plan-model" {
		t.Fatalf("built provider profiles = %+v, want fast/plan-model", built)
	}
}

func TestExecPlanExplicitModelWinsOverRole(t *testing.T) {
	clearProviderEnv(t)
	configPath := writeRoleExecConfig(t, `{"plan": "fast/plan-model"}`)
	var built []config.ProviderProfile
	var activeModels []string
	var stdout, stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec", "--cwd", t.TempDir(), "--plan", "-m", "explicit-model", "-o", "json", "outline the migration",
	}, &stdout, &stderr, roleExecDeps(t, configPath, echoExecProvider{}, &built, &activeModels))

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	if len(activeModels) != 1 || activeModels[0] != "explicit-model" {
		t.Fatalf("resolveConfig ActiveProviderModel calls = %v, want single explicit-model pass", activeModels)
	}
	if len(built) != 1 || built[0].Name != "main" || built[0].Model != "explicit-model" {
		t.Fatalf("built provider profiles = %+v, want main/explicit-model", built)
	}
}

func TestExecPlanWithoutRoleKeepsSessionModel(t *testing.T) {
	clearProviderEnv(t)
	configPath := writeRoleExecConfig(t, `{}`)
	var built []config.ProviderProfile
	var activeModels []string
	var stdout, stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec", "--cwd", t.TempDir(), "--plan", "-o", "json", "outline the migration",
	}, &stdout, &stderr, roleExecDeps(t, configPath, echoExecProvider{}, &built, &activeModels))

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	if len(activeModels) != 1 || activeModels[0] != "" {
		t.Fatalf("resolveConfig ActiveProviderModel calls = %v, want single empty pass", activeModels)
	}
	if len(built) != 1 || built[0].Name != "main" || built[0].Model != "main-model" {
		t.Fatalf("built provider profiles = %+v, want main/main-model", built)
	}
}

func TestExecUseSpecFallsBackToRoleSpec(t *testing.T) {
	clearProviderEnv(t)
	configPath := writeRoleExecConfig(t, `{"spec": "fast/spec-model"}`)
	var built []config.ProviderProfile
	var activeModels []string
	provider := &submitSpecExecProvider{}
	var stdout, stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec", "--cwd", t.TempDir(), "--use-spec", "-o", "json", "plan the review flow",
	}, &stdout, &stderr, roleExecDeps(t, configPath, provider, &built, &activeModels))

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	if len(activeModels) != 2 || activeModels[1] != "fast/spec-model" {
		t.Fatalf("resolveConfig ActiveProviderModel calls = %v, want role spec fallback", activeModels)
	}
	if len(built) != 1 || built[0].Name != "fast" || built[0].Model != "spec-model" {
		t.Fatalf("built provider profiles = %+v, want fast/spec-model", built)
	}
}

func TestExecUseSpecExplicitFlagsWinOverRole(t *testing.T) {
	clearProviderEnv(t)
	configPath := writeRoleExecConfig(t, `{"spec": "fast/spec-model"}`)
	var built []config.ProviderProfile
	var activeModels []string
	provider := &submitSpecExecProvider{}
	var stdout, stderr bytes.Buffer

	exitCode := runWithDeps([]string{
		"exec", "--cwd", t.TempDir(), "--use-spec", "--spec-model", "draft-model", "-o", "json", "plan the review flow",
	}, &stdout, &stderr, roleExecDeps(t, configPath, provider, &built, &activeModels))

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	if len(activeModels) != 1 || activeModels[0] != "draft-model" {
		t.Fatalf("resolveConfig ActiveProviderModel calls = %v, want single --spec-model pass", activeModels)
	}
	if len(built) != 1 || built[0].Name != "main" || built[0].Model != "draft-model" {
		t.Fatalf("built provider profiles = %+v, want main/draft-model", built)
	}
}
