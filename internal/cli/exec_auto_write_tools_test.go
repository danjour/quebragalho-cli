package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestRunExecListToolsAutoMediumIncludesWorkspaceWritersForMuse(t *testing.T) {
	isolateCLIUserState(t)
	cwd := t.TempDir()
	resolved := execResolvedConfig()
	resolved.Provider.Model = "muse-spark-1.3-contributor"
	listTools := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		exitCode := runWithDeps(append([]string{"exec", "--list-tools"}, args...), &stdout, &stderr, appDeps{
			getwd: func() (string, error) { return cwd, nil },
			resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
				return resolved, nil
			},
			resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
			newMCPStore:      func() (*mcp.PermissionStore, error) { return nil, nil },
			registerMCPTools: func(context.Context, *tools.Registry, config.MCPConfig, mcp.RegisterOptions) (mcpToolRuntime, error) {
				return closeFunc(func() error { return nil }), nil
			},
			newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
				t.Fatal("provider should not be constructed for --list-tools")
				return nil, nil
			},
			selectSandboxBackend: availableSandboxBackendStub,
		})
		if exitCode != exitSuccess {
			t.Fatalf("exit = %d, want %d: %s", exitCode, exitSuccess, stderr.String())
		}
		return stdout.String()
	}

	medium := listTools("--auto", "medium")
	for _, name := range []string{"write_file", "edit_file", "apply_patch"} {
		if !strings.Contains(medium, "\n  "+name+" [") {
			t.Fatalf("auto medium tool list for muse missing %s:\n%s", name, medium)
		}
	}
	for _, args := range [][]string{{"--auto", "low"}, {}} {
		out := listTools(args...)
		for _, name := range []string{"write_file", "edit_file", "apply_patch"} {
			if strings.Contains(out, "\n  "+name+" [") {
				t.Fatalf("args %v unexpectedly exposed %s:\n%s", args, name, out)
			}
		}
	}
}
