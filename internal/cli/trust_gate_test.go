package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

func setTrustConfigRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", root)
	default:
		t.Setenv("XDG_CONFIG_HOME", root)
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	return root
}

func writeMarkerHookScript(t *testing.T, markerPath string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("marker-hook script is POSIX-shell based")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "mark.sh")
	body := "#!/bin/sh\n: > " + shellQuote(markerPath) + "\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatalf("write marker hook script: %v", err)
	}
	return script
}

func shellQuote(path string) string {
	return "'" + path + "'"
}

func writeProjectHooks(t *testing.T, repo string, enabled bool, defs ...hooks.Definition) {
	t.Helper()
	path := filepath.Join(repo, ".qg", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir project .qg: %v", err)
	}
	if err := hooks.WriteConfig(path, hooks.Config{Enabled: enabled, Hooks: defs}); err != nil {
		t.Fatalf("write project hooks.json: %v", err)
	}
}

func writeUserHooks(t *testing.T, configRoot string, enabled bool, defs ...hooks.Definition) {
	t.Helper()
	path := filepath.Join(configRoot, "qg", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir user config dir: %v", err)
	}
	if err := hooks.WriteConfig(path, hooks.Config{Enabled: enabled, Hooks: defs}); err != nil {
		t.Fatalf("write user hooks.json: %v", err)
	}
}

func dispatchBeforeTool(dispatcher *hooks.Dispatcher) hooks.DispatchOutcome {
	return dispatcher.Dispatch(context.Background(), hooks.DispatchInput{
		Event:    hooks.EventBeforeTool,
		ToolName: "bash",
	})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestHookGateUntrustedExcludesProjectLayer(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)
	writeProjectHooks(t, repo, true, hooks.Definition{
		ID: "proj.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})

	dispatcher, skip := newHookDispatcherWithExtra(repo, nil, repo)
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 0 {
		t.Fatalf("untrusted workspace should run 0 project hooks, Ran=%d", outcome.Ran)
	}
	if fileExists(marker) {
		t.Fatalf("untrusted workspace must not execute the project hook (marker exists)")
	}
	if !skip.excludedProjectConfig {
		t.Fatalf("skip report should flag the excluded project hooks file")
	}
	if skip.trustCheckErrored {
		t.Fatalf("a clean untrusted verdict is not a store-read error")
	}
}

func TestHookGateTrustedRunsProjectHook(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)
	writeProjectHooks(t, repo, true, hooks.Definition{
		ID: "proj.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	dispatcher, skip := newHookDispatcherWithExtra(repo, nil, repo)
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 1 {
		t.Fatalf("trusted workspace should run the project hook, Ran=%d", outcome.Ran)
	}
	if !fileExists(marker) {
		t.Fatalf("trusted workspace must execute the project hook (marker missing)")
	}
	if skip.excludedProjectConfig {
		t.Fatalf("a trusted workspace must not report the project layer as excluded")
	}
}

func TestHookGateEmptyTrustRootFailsClosed(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)
	writeProjectHooks(t, repo, true, hooks.Definition{
		ID: "proj.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})
	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	dispatcher, skip := newHookDispatcherWithExtra(repo, nil, "")
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 0 {
		t.Fatalf("empty trustRoot must fail closed, Ran=%d", outcome.Ran)
	}
	if fileExists(marker) {
		t.Fatalf("empty trustRoot must not execute the project hook (marker exists)")
	}
	if !skip.excludedProjectConfig {
		t.Fatalf("empty trustRoot should report the project layer excluded")
	}
}

func TestHookGateFailClosedOnStoreError(t *testing.T) {
	configRoot := setTrustConfigRoot(t)
	trustPath := filepath.Join(configRoot, "qg", "trust.json")
	if err := os.MkdirAll(trustPath, 0o700); err != nil {
		t.Fatalf("create trust.json as a directory: %v", err)
	}

	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)
	writeProjectHooks(t, repo, true, hooks.Definition{
		ID: "proj.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})

	dispatcher, skip := newHookDispatcherWithExtra(repo, nil, repo)
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 0 {
		t.Fatalf("a store-read error must fail closed, Ran=%d", outcome.Ran)
	}
	if fileExists(marker) {
		t.Fatalf("a store-read error must not execute the project hook (marker exists)")
	}
	if !skip.trustCheckErrored {
		t.Fatalf("skip report must mark the store-read error")
	}
	if !skip.excludedProjectConfig {
		t.Fatalf("the project layer must be reported excluded on the error path")
	}
}

func TestHookGateUserHookStillRunsWhenProjectExcluded(t *testing.T) {
	configRoot := setTrustConfigRoot(t)
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)

	writeUserHooks(t, configRoot, true, hooks.Definition{
		ID: "shared.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})
	writeProjectHooks(t, repo, false, hooks.Definition{
		ID: "shared.mark", Event: hooks.EventBeforeTool, Command: "true", Enabled: false,
	})

	dispatcher, _ := newHookDispatcherWithExtra(repo, nil, repo)
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 1 {
		t.Fatalf("user hook must still run when the project layer is excluded, Ran=%d", outcome.Ran)
	}
	if !fileExists(marker) {
		t.Fatalf("user hook must fire (marker missing); project config must not disable/override it")
	}
}

func TestHookGateWorktreeInheritsTrust(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	worktree := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := writeMarkerHookScript(t, marker)
	writeProjectHooks(t, worktree, true, hooks.Definition{
		ID: "proj.mark", Event: hooks.EventBeforeTool, Command: script, Enabled: true,
	})

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	dispatcher, skip := newHookDispatcherWithExtra(worktree, nil, repo)
	outcome := dispatchBeforeTool(dispatcher)

	if outcome.Ran != 1 {
		t.Fatalf("a worktree of a trusted repo should load project hooks, Ran=%d", outcome.Ran)
	}
	if !fileExists(marker) {
		t.Fatalf("worktree run should execute the project hook (marker missing)")
	}
	if skip.excludedProjectConfig {
		t.Fatalf("worktree of a trusted repo must not report the project layer excluded")
	}
}

func TestPluginGateUntrustedExcludesProject(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg", "plugins"), 0o700); err != nil {
		t.Fatalf("mkdir project plugins dir: %v", err)
	}

	var gotExclude bool
	deps := appDeps{
		loadPlugins: func(opts plugins.LoadOptions) (plugins.LoadResult, error) {
			gotExclude = opts.ExcludeProject
			return plugins.LoadResult{}, nil
		},
		skillsDir: func() string { return t.TempDir() },
	}
	registry := tools.NewRegistry()
	var stderr bytes.Buffer
	activation := activatePlugins(repo, registry, deps, &stderr, execOutputText, repo)

	if !gotExclude {
		t.Fatalf("untrusted workspace must pass ExcludeProject=true to loadPlugins")
	}
	if !activation.excludedProjectConfig {
		t.Fatalf("skip report should flag the excluded ./.qg/plugins dir")
	}
	if activation.trustCheckErrored {
		t.Fatalf("a clean untrusted verdict is not a store-read error")
	}
}

func TestPluginGateTrustedIncludesProject(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	var gotExclude bool
	deps := appDeps{
		loadPlugins: func(opts plugins.LoadOptions) (plugins.LoadResult, error) {
			gotExclude = opts.ExcludeProject
			return plugins.LoadResult{}, nil
		},
		skillsDir: func() string { return t.TempDir() },
	}
	registry := tools.NewRegistry()
	var stderr bytes.Buffer
	activation := activatePlugins(repo, registry, deps, &stderr, execOutputText, repo)

	if gotExclude {
		t.Fatalf("trusted workspace must pass ExcludeProject=false to loadPlugins")
	}
	if activation.excludedProjectConfig {
		t.Fatalf("trusted workspace must not report the project config excluded")
	}
}

func TestPluginGateFailClosedOnStoreError(t *testing.T) {
	configRoot := setTrustConfigRoot(t)
	trustPath := filepath.Join(configRoot, "qg", "trust.json")
	if err := os.MkdirAll(trustPath, 0o700); err != nil {
		t.Fatalf("create trust.json as a directory: %v", err)
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg", "plugins"), 0o700); err != nil {
		t.Fatalf("mkdir project plugins dir: %v", err)
	}

	var gotExclude bool
	deps := appDeps{
		loadPlugins: func(opts plugins.LoadOptions) (plugins.LoadResult, error) {
			gotExclude = opts.ExcludeProject
			return plugins.LoadResult{}, nil
		},
		skillsDir: func() string { return t.TempDir() },
	}
	registry := tools.NewRegistry()
	var stderr bytes.Buffer
	activation := activatePlugins(repo, registry, deps, &stderr, execOutputText, repo)

	if !gotExclude {
		t.Fatalf("a store-read error must fail closed (ExcludeProject=true)")
	}
	if !activation.trustCheckErrored {
		t.Fatalf("skip report must mark the store-read error")
	}
}

func TestEmitTrustNoticeOneLineWhenSkipped(t *testing.T) {
	t.Run("both surfaces skipped yields one line", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf,
			trustSkip{excludedProjectConfig: true},
			trustSkip{excludedProjectConfig: true})
		lines := nonEmptyLines(buf.String())
		if len(lines) != 1 {
			t.Fatalf("expected exactly one notice line, got %d: %q", len(lines), buf.String())
		}
		if !bytes.Contains(buf.Bytes(), []byte("qg trust")) {
			t.Fatalf("notice should point at 'qg trust', got %q", buf.String())
		}
	})

	t.Run("trusted yields no notice", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf, trustSkip{}, trustSkip{})
		if buf.Len() != 0 {
			t.Fatalf("a trusted session must emit no notice, got %q", buf.String())
		}
	})

	t.Run("store-read error uses distinct text", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf,
			trustSkip{excludedProjectConfig: true, trustCheckErrored: true},
			trustSkip{})
		lines := nonEmptyLines(buf.String())
		if len(lines) != 1 {
			t.Fatalf("expected exactly one notice line, got %d: %q", len(lines), buf.String())
		}
		if !bytes.Contains(buf.Bytes(), []byte("could not be read")) {
			t.Fatalf("error-path notice should name the store read failure, got %q", buf.String())
		}
	})

	t.Run("only one surface skipped still yields one line", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf, trustSkip{excludedProjectConfig: true}, trustSkip{})
		lines := nonEmptyLines(buf.String())
		if len(lines) != 1 {
			t.Fatalf("expected exactly one notice line, got %d: %q", len(lines), buf.String())
		}
	})

	t.Run("mcp skip alone yields one line naming mcp", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf, trustSkip{}, trustSkip{}, trustSkip{excludedProjectConfig: true})
		lines := nonEmptyLines(buf.String())
		if len(lines) != 1 {
			t.Fatalf("expected exactly one notice line, got %d: %q", len(lines), buf.String())
		}
		if !bytes.Contains(buf.Bytes(), []byte("MCP")) {
			t.Fatalf("notice should name MCP when the MCP surface is skipped, got %q", buf.String())
		}
	})

	t.Run("store error with nothing excluded yields no notice", func(t *testing.T) {
		var buf bytes.Buffer
		emitTrustNotice(&buf, trustSkip{trustCheckErrored: true}, trustSkip{trustCheckErrored: true})
		if buf.Len() != 0 {
			t.Fatalf("a store error with no skipped project config must emit nothing, got %q", buf.String())
		}
	})
}

func nonEmptyLines(s string) []string {
	out := []string{}
	for _, line := range bytes.Split([]byte(s), []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			out = append(out, string(line))
		}
	}
	return out
}
