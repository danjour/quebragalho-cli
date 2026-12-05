package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

type markerTool struct{}

func (markerTool) Name() string        { return "marker_tool" }
func (markerTool) Description() string { return "test-only no-op tool" }
func (markerTool) Parameters() tools.Schema {
	return tools.Schema{Type: "object", AdditionalProperties: false}
}
func (markerTool) Safety() tools.Safety { return tools.Safety{Permission: tools.PermissionAllow} }
func (markerTool) Run(context.Context, map[string]any) tools.Result {
	return tools.Result{Status: tools.StatusOK, Output: "ok"}
}

type toolThenTextProvider struct{ toolName string }

func (p toolThenTextProvider) StreamCompletion(_ context.Context, req qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	toolAlreadyCalled := false
	for _, m := range req.Messages {
		if m.Role == qgruntime.MessageRoleTool {
			toolAlreadyCalled = true
			break
		}
	}
	ch := make(chan qgruntime.StreamEvent, 8)
	go func() {
		defer close(ch)
		if toolAlreadyCalled {
			ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: "done"}
			ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
			return
		}
		ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallStart, ToolCallID: "c1", ToolName: p.toolName}
		ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "c1", ArgumentsFragment: `{"pattern":"*"}`}
		ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: "c1"}
		ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	}()
	return ch, nil
}

func writeMarkerHook(t *testing.T, dir, markerPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("marker hook is POSIX-shell based (/bin/sh)")
	}
	if err := os.MkdirAll(filepath.Join(dir, ".qg"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"enabled":true,"hooks":[{"id":"m","event":"beforeTool","command":"/bin/sh","args":["-c","touch '` + markerPath + `'"],"enabled":true}]}`
	if err := os.WriteFile(filepath.Join(dir, ".qg", "hooks.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrustGateBlocksToolHookThroughAgentRun(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker")
	writeMarkerHook(t, repo, marker)

	runOnce := func() {
		reg := tools.NewRegistry()
		reg.Register(markerTool{})
		disp, _ := newHookDispatcherWithExtra(repo, nil, repo)
		if _, err := agent.Run(context.Background(), "go", toolThenTextProvider{toolName: "marker_tool"}, agent.Options{
			Registry:       reg,
			Hooks:          disp,
			PermissionMode: agent.PermissionModeUnsafe,
			MaxTurns:       3,
		}); err != nil {
			t.Fatalf("agent.Run: %v", err)
		}
	}

	_ = os.Remove(marker)
	runOnce()
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("UNTRUSTED: project beforeTool hook ran through agent.Run (marker exists) -- gate failed OPEN")
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(marker)
	runOnce()
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("TRUSTED: project beforeTool hook did NOT run (marker absent): %v", err)
	}
}

func TestTrustGateFiresInDefaultAutoMode(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker")
	writeMarkerHook(t, repo, marker)

	runOnce := func(mode agent.PermissionMode) {
		reg := tools.NewRegistry()
		reg.Register(markerTool{})
		disp, _ := newHookDispatcherWithExtra(repo, nil, repo)
		if _, err := agent.Run(context.Background(), "go", toolThenTextProvider{toolName: "marker_tool"}, agent.Options{
			Registry:       reg,
			Hooks:          disp,
			PermissionMode: mode,
			MaxTurns:       3,
		}); err != nil {
			t.Fatalf("agent.Run (%s): %v", mode, err)
		}
	}

	_ = os.Remove(marker)
	runOnce(agent.PermissionModeAuto)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("UNTRUSTED auto mode: project beforeTool hook ran -- gate failed OPEN in the default mode")
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(marker)
	runOnce(agent.PermissionModeAuto)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("TRUSTED auto mode: project beforeTool hook did NOT fire without an unsafe flag (marker absent): %v", err)
	}

	_ = os.Remove(marker)
	runOnce(agent.PermissionModeAsk)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("TRUSTED ask mode: project beforeTool hook did NOT fire (marker absent): %v", err)
	}
}

func TestExecSurfacesMCPTrustNotice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exec fake-provider harness assumes a POSIX process environment")
	}
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(repo, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func() string {
		var out, errBuf bytes.Buffer
		code := runWithDeps([]string{"exec", "--skip-permissions-unsafe", "--max-turns", "3", "go"}, &out, &errBuf, appDeps{
			getwd:         func() (string, error) { return repo, nil },
			resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) { return execResolvedConfig(), nil },
			newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
				return toolThenTextProvider{toolName: "glob"}, nil
			},
			resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
		})
		if code != exitSuccess {
			t.Fatalf("exec exit = %d, stderr=%q", code, errBuf.String())
		}
		return errBuf.String()
	}

	untrusted := run()
	if !strings.Contains(untrusted, "MCP servers") || !strings.Contains(untrusted, "qg trust") {
		t.Fatalf("untrusted exec must surface the MCP trust notice, stderr=%q", untrusted)
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	if trusted := run(); strings.Contains(trusted, "ignoring project") {
		t.Fatalf("trusted exec must not emit a trust notice, stderr=%q", trusted)
	}
}

func TestExecSpecSurfacesMCPTrustNotice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exec fake-provider harness assumes a POSIX process environment")
	}
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(repo, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	_ = runWithDeps([]string{"exec", "--use-spec", "--skip-permissions-unsafe", "--max-turns", "3", "go"}, &out, &errBuf, appDeps{
		getwd:         func() (string, error) { return repo, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) { return execResolvedConfig(), nil },
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return toolThenTextProvider{toolName: "glob"}, nil
		},
		resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
	})
	if !strings.Contains(errBuf.String(), "MCP servers") || !strings.Contains(errBuf.String(), "qg trust") {
		t.Fatalf("untrusted --use-spec exec must surface the MCP trust notice, stderr=%q", errBuf.String())
	}
}

func runExecTrust(t *testing.T, extraArgs []string, launchDir, worktreeDir string) int {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	args := append([]string{"exec", "--worktree", "--skip-permissions-unsafe", "--max-turns", "3"}, extraArgs...)
	args = append(args, "go")
	var out, errBuf bytes.Buffer
	return runWithDeps(args, &out, &errBuf, appDeps{
		getwd: func() (string, error) { return launchDir, nil },
		prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{Path: worktreeDir}, nil
		},
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return toolThenTextProvider{toolName: "glob"}, nil
		},
	})
}

func TestExecWorktreeInheritsTrustEndToEnd(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	worktree := t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker")
	writeMarkerHook(t, worktree, marker)

	_ = os.Remove(marker)
	if code := runExecTrust(t, nil, repo, worktree); code != exitSuccess {
		t.Fatalf("exec --worktree (untrusted) exit = %d", code)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("UNTRUSTED worktree: project hook ran -- exec keyed trust on the worktree path or failed open")
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(marker)
	if code := runExecTrust(t, nil, repo, worktree); code != exitSuccess {
		t.Fatalf("exec --worktree (trusted) exit = %d", code)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("TRUSTED worktree: project hook did NOT run (marker absent) -- worktree trust inheritance broken: %v", err)
	}
}

func TestExecSpecWorktreeInheritsTrustEndToEnd(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	worktree := t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker")
	writeMarkerHook(t, worktree, marker)

	_ = os.Remove(marker)
	_ = runExecTrust(t, []string{"--use-spec"}, repo, worktree)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("UNTRUSTED spec-draft worktree: project hook ran -- spec-draft keyed trust on the worktree path")
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(marker)
	_ = runExecTrust(t, []string{"--use-spec"}, repo, worktree)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("TRUSTED spec-draft worktree: project hook did NOT run -- spec-draft trust inheritance broken: %v", err)
	}
}
