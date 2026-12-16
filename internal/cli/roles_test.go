package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestRolesCLISetListAndUnset(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	deps := defaultAppDeps()
	deps.userConfigPath = func() (string, error) { return configPath, nil }
	deps.getwd = func() (string, error) { return t.TempDir(), nil }
	deps.resolveConfig = func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
		return config.Resolve(config.ResolveOptions{
			UserConfigPath: configPath,
			Overrides:      overrides,
			Env:            map[string]string{},
		})
	}

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"roles", "set", "task", "beta/gpt-5-mini"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("roles set exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "beta/gpt-5-mini") {
		t.Fatalf("roles set stdout = %q, want model ref", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"roles", "list", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("roles list --json exit = %d, stderr = %s", code, stderr.String())
	}
	var payload struct {
		Roles []roleSummary `json:"roles"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal roles list json: %v\n%s", err, stdout.String())
	}
	if len(payload.Roles) != 1 || payload.Roles[0].Name != "task" || payload.Roles[0].Model != "beta/gpt-5-mini" || !payload.Roles[0].Active {
		t.Fatalf("unexpected roles payload: %+v", payload.Roles)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"roles", "unset", "task"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("roles unset exit = %d, stderr = %s", code, stderr.String())
	}

	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve after unset: %v", err)
	}
	if got := resolved.Preferences.RoleModel(config.RoleTask); got != "" {
		t.Fatalf("RoleModel(task) after unset = %q, want empty", got)
	}
}

func TestRoleCompletionsIncludeAliases(t *testing.T) {
	contexts := completionContexts(completionRoot)
	for _, path := range []string{"role", "roles"} {
		i := slices.IndexFunc(contexts, func(c completionContext) bool { return c.path == path })
		if i < 0 {
			t.Fatalf("missing completion context for %q", path)
		}
		for _, alias := range []string{"ls", "rm", "remove", "reset"} {
			if !slices.Contains(contexts[i].candidates, alias) {
				t.Errorf("qg %s does not suggest %q", path, alias)
			}
		}
	}
}

func TestRolesCLIRejectsUnknownRoleAndBadPrefix(t *testing.T) {
	deps := defaultAppDeps()
	deps.userConfigPath = func() (string, error) { return filepath.Join(t.TempDir(), "config.json"), nil }
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"roles", "set", "unknown", "gpt-5"}, &stdout, &stderr, deps); code != exitUsage {
		t.Fatalf("unknown role exit = %d, want %d (stderr=%s)", code, exitUsage, stderr.String())
	}
	stderr.Reset()
	if code := runWithDeps([]string{"roles", "set", "task", "bad provider/gpt-5"}, &stdout, &stderr, deps); code != exitUsage {
		t.Fatalf("bad prefix exit = %d, want %d (stderr=%s)", code, exitUsage, stderr.String())
	}
}
