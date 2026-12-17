package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

type wiringEventLog struct {
	mu     sync.Mutex
	events []string
}

func (log *wiringEventLog) add(event string) {
	log.mu.Lock()
	defer log.mu.Unlock()
	log.events = append(log.events, event)
}

func (log *wiringEventLog) snapshot() []string {
	log.mu.Lock()
	defer log.mu.Unlock()
	return append([]string(nil), log.events...)
}

type wiringFakeTool struct {
	name string
}

func (tool wiringFakeTool) Name() string { return tool.name }

func (tool wiringFakeTool) Description() string { return tool.name }

func (tool wiringFakeTool) Parameters() tools.Schema {
	return tools.Schema{Type: "object"}
}

func (tool wiringFakeTool) Safety() tools.Safety {
	return tools.Safety{SideEffect: tools.SideEffectNetwork, Permission: tools.PermissionAllow, AdvertiseInAuto: true}
}

func (tool wiringFakeTool) Run(context.Context, map[string]any) tools.Result {
	return tools.Result{Status: tools.StatusOK, Output: "ok"}
}

type wiringMCPRuntime struct {
	close func() error
}

func (runtime wiringMCPRuntime) Close() error {
	if runtime.close == nil {
		return nil
	}
	return runtime.close()
}

func (runtime wiringMCPRuntime) Skipped() []mcp.SkippedServer { return nil }

func wiringBoolPtr(value bool) *bool { return &value }

func wiringConfigServer(url string) config.MCPServerConfig {
	return config.MCPServerConfig{Type: "http", URL: url}
}

func wiringMCPServers(names ...string) config.MCPConfig {
	servers := make(map[string]config.MCPServerConfig, len(names))
	for _, name := range names {
		servers[name] = wiringConfigServer("http://127.0.0.1/" + name)
	}
	return config.MCPConfig{Servers: servers}
}

func wiringSortedServerNames(cfg config.MCPConfig) string {
	names := make([]string, 0, len(cfg.Servers))
	for name := range cfg.Servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func wiringMCPRegistration(label string, events *wiringEventLog, captured **tools.Registry) func(context.Context, *tools.Registry, config.MCPConfig, mcp.RegisterOptions) (mcpToolRuntime, error) {
	return func(_ context.Context, target *tools.Registry, cfg config.MCPConfig, options mcp.RegisterOptions) (mcpToolRuntime, error) {
		*captured = target
		kind := label
		if _, ok := cfg.Servers["runserver"]; ok {
			kind = "run"
		}
		if _, ok := cfg.Servers["exa"]; ok {
			kind = "optional"
		}
		runnerState := "no-runner"
		if options.Execution != nil {
			runnerState = "runner"
		}
		events.add("register:" + kind + ":" + wiringSortedServerNames(cfg) + ":autonomy=" + string(options.Autonomy) + ":" + runnerState)
		for name := range cfg.Servers {
			target.Register(wiringFakeTool{name: "mcp_" + name + "_tool"})
		}
		return wiringMCPRuntime{close: func() error {
			events.add("close:" + kind + ":" + wiringSwarmState(target))
			return nil
		}}, nil
	}
}

func wiringSwarmState(registry *tools.Registry) string {
	if registry == nil {
		return "no-swarm"
	}
	if _, ok := registry.Get("swarm_spawn"); !ok {
		return "no-swarm"
	}
	if wiringSwarmClosed(registry) {
		return "closed"
	}
	return "open"
}

func wiringSwarmClosed(registry *tools.Registry) bool {
	if registry == nil {
		return false
	}
	tool, ok := registry.Get("swarm_spawn")
	if !ok {
		return false
	}
	result := tool.Run(context.Background(), map[string]any{"agent_type": "subagent", "task": "probe"})
	return strings.Contains(result.Output, "swarm: closed")
}

func wiringPlugin(command string, args []string, withTool bool) plugins.LoadedPlugin {
	plugin := plugins.LoadedPlugin{
		SchemaVersion: 1,
		ID:            "wiring-plugin",
		Name:          "wiring-plugin",
		Version:       "1.0.0",
		Enabled:       true,
		Source:        plugins.SourceUser,
		PluginDir:     filepath.Dir(command),
		Hooks: []plugins.HookExtension{{
			Name:    "wiring-hook",
			Event:   plugins.HookBeforeTool,
			Command: command,
			Args:    append([]string(nil), args...),
		}},
	}
	if withTool {
		plugin.Tools = []plugins.ToolExtension{{
			Name:        "wiring_plugin_tool",
			Command:     command,
			Args:        append([]string(nil), args...),
			InputSchema: map[string]any{"type": "object"},
			Permission:  plugins.PermissionAllow,
		}}
	}
	return plugin
}

func wiringHookCommand(marker string) (string, []string) {
	return os.Args[0], []string{"-test.run=^TestWiringHookHelperProcess$", "--", "--wiring-marker=" + marker}
}

func TestWiringHookHelperProcess(t *testing.T) {
	marker := ""
	for _, arg := range os.Args {
		if strings.HasPrefix(arg, "--wiring-marker=") {
			marker = strings.TrimPrefix(arg, "--wiring-marker=")
		}
	}
	if marker == "" {
		return
	}
	if err := os.WriteFile(marker, []byte("ran"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wiringWriteUserHook(t *testing.T, configRoot string, marker string) {
	t.Helper()
	command, args := wiringHookCommand(marker)
	writeUserHooks(t, configRoot, true, hooks.Definition{
		ID:      "wiring-user-hook",
		Event:   hooks.EventBeforeTool,
		Command: command,
		Args:    args,
		Enabled: true,
	})
}

func wiringMediaServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-image-2.6","type":"image"},{"id":"veo-3","type":"video"}]}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func wiringRequireTools(t *testing.T, registry *tools.Registry, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected tool %q in final registry", name)
		}
	}
}

func wiringRejectTools(t *testing.T, registry *tools.Registry, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, ok := registry.Get(name); ok {
			t.Fatalf("unexpected tool %q in final registry", name)
		}
	}
}

func wiringCanonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func wiringRequireSandboxRoot(t *testing.T, engine *sandbox.Engine, workspaceRoot string) {
	t.Helper()
	if engine == nil || engine.Scope() == nil {
		t.Fatal("sandbox engine scope missing")
	}
	want := wiringCanonicalPath(workspaceRoot)
	for _, root := range engine.Scope().Roots() {
		if wiringCanonicalPath(root) == want {
			return
		}
	}
	t.Fatalf("sandbox scope roots = %#v, want workspace %q", engine.Scope().Roots(), want)
}

func wiringEqualStrings(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("events = %#v, want %#v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("events = %#v, want %#v", got, want)
		}
	}
}

func wiringCredentialStore(t *testing.T, userConfigPath string, provider string, key string) {
	t.Helper()
	store, err := config.ProviderKeyStoreAt(filepath.Dir(userConfigPath))
	if err != nil {
		t.Fatalf("ProviderKeyStoreAt: %v", err)
	}
	if err := store.Set(provider, key); err != nil {
		t.Fatalf("store provider key: %v", err)
	}
}

func TestExecWiringCharacterizationListTools(t *testing.T) {
	isolateCLIUserState(t)
	workspaceRoot := t.TempDir()
	worktreeRoot := t.TempDir()
	if err := workspacetrust.Trust(workspaceRoot); err != nil {
		t.Fatalf("trust workspace: %v", err)
	}
	events := &wiringEventLog{}
	pluginDir := t.TempDir()
	pluginCommand := filepath.Join(pluginDir, "plugin-command")
	var registry *tools.Registry
	sessionStoreCalls := 0
	sandboxStoreCalls := 0
	backendCalls := 0
	loadPluginCalls := 0
	mcpStoreCalls := 0
	var resolveExcludes []bool

	deps := appDeps{
		getwd: func() (string, error) { return workspaceRoot, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		resolveMCPConfig: func(root string, excludeProject bool) (config.MCPConfig, error) {
			if root != worktreeRoot {
				t.Errorf("resolveMCPConfig root = %q, want %q", root, worktreeRoot)
			}
			resolveExcludes = append(resolveExcludes, excludeProject)
			return wiringMCPServers("projectdocs", "userdocs"), nil
		},
		newMCPStore: func() (*mcp.PermissionStore, error) {
			mcpStoreCalls++
			return nil, nil
		},
		newSandboxStore: func() (*sandbox.GrantStore, error) {
			sandboxStoreCalls++
			return nil, nil
		},
		selectSandboxBackend: func(options sandbox.BackendOptions) sandbox.Backend {
			backendCalls++
			return availableSandboxBackendStub(options)
		},
		registerMCPTools: wiringMCPRegistration("configured", events, &registry),
		loadPlugins: func(options plugins.LoadOptions) (plugins.LoadResult, error) {
			loadPluginCalls++
			if options.Cwd != worktreeRoot {
				t.Errorf("loadPlugins cwd = %q, want %q", options.Cwd, worktreeRoot)
			}
			if options.ExcludeProject {
				t.Error("loadPlugins excluded the project config in a trusted workspace")
			}
			return plugins.LoadResult{Plugins: []plugins.LoadedPlugin{wiringPlugin(pluginCommand, nil, true)}}, nil
		},
		newSessionStore: func() *sessions.Store {
			sessionStoreCalls++
			return sessions.NewStore(sessions.StoreOptions{RootDir: filepath.Join(t.TempDir(), "sessions")})
		},
		prepareWorktree: func(_ context.Context, options worktrees.Options) (worktrees.Result, error) {
			if wiringCanonicalPath(options.Cwd) != wiringCanonicalPath(workspaceRoot) {
				t.Errorf("prepareWorktree cwd = %q, want %q", options.Cwd, workspaceRoot)
			}
			return worktrees.Result{Path: worktreeRoot, LockAcquired: true}, nil
		},
		releaseWorktree: func(_ context.Context, options worktrees.Options, path string) error {
			if wiringCanonicalPath(options.Cwd) != wiringCanonicalPath(workspaceRoot) {
				t.Errorf("releaseWorktree cwd = %q, want %q", options.Cwd, workspaceRoot)
			}
			if wiringCanonicalPath(path) != wiringCanonicalPath(worktreeRoot) {
				t.Errorf("releaseWorktree path = %q, want %q", path, worktreeRoot)
			}
			events.add("release-worktree:" + wiringSwarmState(registry))
			return nil
		},
	}

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{
		"exec",
		"--skip-permissions-unsafe",
		"--worktree",
		"--list-tools",
		"--mcp-config", `{"mcpServers":{"runserver":{"type":"http","url":"http://127.0.0.1/runserver"}}}`,
	}, &stdout, &stderr, deps)

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if registry == nil {
		t.Fatal("MCP registration was not called")
	}
	output := stdout.String()
	for _, name := range []string{
		"read_file", "write_file", "exec_command", "bash", "web_fetch",
		"browser_open", "terminal_session",
		"Task", "TaskOutput", "swarm_spawn",
		"wiring_plugin_tool",
		"mcp_projectdocs_tool", "mcp_userdocs_tool", "mcp_runserver_tool",
		"skill",
	} {
		if !strings.Contains(output, name) {
			t.Fatalf("--list-tools output missing %q:\n%s", name, output)
		}
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("final registry missing %q", name)
		}
	}
	wiringRejectTools(t, registry, tools.GenerateImageToolName, tools.GenerateVideoToolName)
	if loadPluginCalls != 1 {
		t.Fatalf("loadPlugins calls = %d, want 1", loadPluginCalls)
	}
	if sessionStoreCalls != 1 {
		t.Fatalf("newSessionStore calls = %d, want 1", sessionStoreCalls)
	}
	if sandboxStoreCalls != 1 {
		t.Fatalf("newSandboxStore calls = %d, want 1", sandboxStoreCalls)
	}
	if backendCalls != 1 {
		t.Fatalf("selectSandboxBackend calls = %d, want 1", backendCalls)
	}
	if mcpStoreCalls != 2 {
		t.Fatalf("newMCPStore calls = %d, want configured+run 2", mcpStoreCalls)
	}
	for index, exclude := range resolveExcludes {
		if exclude {
			t.Fatalf("resolveMCPConfig call %d excluded project config in a trusted workspace", index)
		}
	}
	var filtered []string
	for _, event := range events.snapshot() {
		if strings.HasPrefix(event, "register:") || strings.HasPrefix(event, "close:") || strings.HasPrefix(event, "release-worktree:") {
			filtered = append(filtered, event)
		}
	}
	wiringEqualStrings(t, filtered, []string{
		"register:configured:projectdocs,userdocs:autonomy=high:runner",
		"register:run:runserver:autonomy=high:runner",
		"close:run:open",
		"close:configured:open",
		"release-worktree:closed",
	})
	if !wiringSwarmClosed(registry) {
		t.Fatal("swarm runtime still open after exec returned")
	}
}

func TestExecWiringCharacterizationRunHooksProviderAndSession(t *testing.T) {
	isolateCLIUserState(t)
	workspaceRoot := t.TempDir()
	if err := workspacetrust.Trust(workspaceRoot); err != nil {
		t.Fatalf("trust workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspaceRoot, "note.txt"), []byte("note"), 0o600); err != nil {
		t.Fatalf("write note: %v", err)
	}
	userConfigPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "qg", "config.json")
	wiringCredentialStore(t, userConfigPath, "echo", "sk-stored")
	userHookMarker := filepath.Join(t.TempDir(), "user-hook")
	pluginHookMarker := filepath.Join(t.TempDir(), "plugin-hook")
	wiringWriteUserHook(t, os.Getenv("XDG_CONFIG_HOME"), userHookMarker)
	pluginCommand, pluginArgs := wiringHookCommand(pluginHookMarker)
	var capturedProfile config.ProviderProfile
	providerCalls := 0
	sessionRoot := filepath.Join(t.TempDir(), "sessions")
	sessionStore := sessions.NewStore(sessions.StoreOptions{RootDir: sessionRoot})
	sessionStoreCalls := 0

	profile := config.ProviderProfile{
		Name:         "echo",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      "http://127.0.0.1/v1",
		APIKeyStored: true,
		Model:        "echo-model",
	}
	deps := appDeps{
		getwd: func() (string, error) { return workspaceRoot, nil },
		userConfigPath: func() (string, error) {
			return userConfigPath, nil
		},
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			resolved := execResolvedConfig()
			resolved.Provider = profile
			resolved.Sandbox.Enabled = wiringBoolPtr(false)
			return resolved, nil
		},
		resolveMCPConfig: func(string, bool) (config.MCPConfig, error) {
			return config.MCPConfig{}, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			providerCalls++
			capturedProfile = profile
			return toolCallingExecProvider{toolCallID: "call_1", toolName: "read_file", arguments: `{"path":"note.txt"}`, answer: "done"}, nil
		},
		newSandboxStore: func() (*sandbox.GrantStore, error) { return nil, nil },
		selectSandboxBackend: func(options sandbox.BackendOptions) sandbox.Backend {
			return availableSandboxBackendStub(options)
		},
		loadPlugins: func(plugins.LoadOptions) (plugins.LoadResult, error) {
			return plugins.LoadResult{Plugins: []plugins.LoadedPlugin{wiringPlugin(pluginCommand, pluginArgs, false)}}, nil
		},
		newSessionStore: func() *sessions.Store {
			sessionStoreCalls++
			return sessionStore
		},
	}

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--skip-permissions-unsafe", "--output-format", "stream-json", "read note"}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, stdout = %s stderr = %s", exitCode, stdout.String(), stderr.String())
	}
	if providerCalls != 1 {
		t.Fatalf("newProvider calls = %d, want 1", providerCalls)
	}
	if capturedProfile.APIKey != "sk-stored" {
		t.Fatalf("provider APIKey = %q, want stored key injection", capturedProfile.APIKey)
	}
	if sessionStoreCalls != 1 {
		t.Fatalf("newSessionStore calls = %d, want 1", sessionStoreCalls)
	}
	for _, marker := range []string{userHookMarker, pluginHookMarker} {
		if content, err := os.ReadFile(marker); err != nil || string(content) != "ran" {
			t.Fatalf("hook marker %s content = %q, err = %v", marker, content, err)
		}
	}
	metadata, err := sessionStore.List()
	if err != nil {
		t.Fatalf("list injected session store: %v", err)
	}
	if len(metadata) != 1 {
		t.Fatalf("injected session store has %d sessions, want 1", len(metadata))
	}
	events, err := sessionStore.ReadEvents(metadata[0].SessionID)
	if err != nil {
		t.Fatalf("ReadEvents from injected store: %v", err)
	}
	var sawMessage, sawToolCall bool
	for _, event := range events {
		if event.Type == sessions.EventMessage {
			sawMessage = true
		}
		if event.Type == sessions.EventToolCall {
			sawToolCall = true
		}
	}
	if !sawMessage || !sawToolCall {
		t.Fatalf("injected session store events missing message/tool call: %#v", events)
	}
}

func TestTUIWiringCharacterization(t *testing.T) {
	isolateCLIUserState(t)
	workspaceRoot := t.TempDir()
	if err := workspacetrust.Trust(workspaceRoot); err != nil {
		t.Fatalf("trust workspace: %v", err)
	}
	mediaServer := wiringMediaServer(t)
	userConfigPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "qg", "config.json")
	wiringCredentialStore(t, userConfigPath, "qg", "sk-media")
	userHookMarker := filepath.Join(t.TempDir(), "user-hook")
	pluginHookMarker := filepath.Join(t.TempDir(), "plugin-hook")
	wiringWriteUserHook(t, os.Getenv("XDG_CONFIG_HOME"), userHookMarker)
	pluginCommand, pluginArgs := wiringHookCommand(pluginHookMarker)
	events := &wiringEventLog{}
	var registry *tools.Registry
	grantStore, err := sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "sandbox-grants", "grants.json")})
	if err != nil {
		t.Fatalf("NewGrantStore: %v", err)
	}
	sessionStore := sessions.NewStore(sessions.StoreOptions{RootDir: filepath.Join(t.TempDir(), "sessions")})
	var captured tui.Options
	var capturedProfile config.ProviderProfile
	providerCalls := 0
	sessionStoreCalls := 0
	sandboxStoreCalls := 0
	backendCalls := 0
	loadPluginCalls := 0
	activeProfile := config.ProviderProfile{
		Name:         "qg",
		CatalogID:    "qg",
		BaseURL:      mediaServer.URL,
		APIKeyStored: true,
		Model:        "qg-model",
	}
	officialProfile := config.ProviderProfile{
		Name:         "qg",
		CatalogID:    "qg",
		APIKeyStored: true,
		Model:        "jev-1.14",
	}

	deps := appDeps{
		getwd: func() (string, error) { return workspaceRoot, nil },
		userConfigPath: func() (string, error) {
			return userConfigPath, nil
		},
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{
				ActiveProvider: "qg",
				Provider:       activeProfile,
				Providers:      []config.ProviderProfile{activeProfile, officialProfile},
				Sandbox: config.SandboxConfig{
					Enabled:       wiringBoolPtr(false),
					DecisionModel: "jev-1.14",
				},
				Tools: config.ToolsConfig{DeferThreshold: 2},
			}, nil
		},
		resolveMCPConfig: func(root string, excludeProject bool) (config.MCPConfig, error) {
			if excludeProject {
				t.Error("resolveMCPConfig excluded the project in a trusted workspace")
			}
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"userdocs":    wiringConfigServer("http://127.0.0.1/userdocs"),
				"projectdocs": wiringConfigServer("http://127.0.0.1/projectdocs"),
				"exa":         config.DefaultMCPServers()["exa"],
			}}, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			providerCalls++
			capturedProfile = profile
			return echoExecProvider{}, nil
		},
		newMCPStore:      func() (*mcp.PermissionStore, error) { return nil, nil },
		newMCPTokenStore: func() (*mcp.TokenStore, error) { return nil, nil },
		newSandboxStore: func() (*sandbox.GrantStore, error) {
			sandboxStoreCalls++
			return grantStore, nil
		},
		selectSandboxBackend: func(options sandbox.BackendOptions) sandbox.Backend {
			backendCalls++
			return availableSandboxBackendStub(options)
		},
		registerMCPTools: wiringMCPRegistration("critical", events, &registry),
		loadPlugins: func(options plugins.LoadOptions) (plugins.LoadResult, error) {
			loadPluginCalls++
			if options.ExcludeProject {
				t.Error("loadPlugins excluded the project config in a trusted workspace")
			}
			return plugins.LoadResult{Plugins: []plugins.LoadedPlugin{wiringPlugin(pluginCommand, pluginArgs, true)}}, nil
		},
		newSessionStore: func() *sessions.Store {
			sessionStoreCalls++
			return sessionStore
		},
		runTUI: func(ctx context.Context, options tui.Options) int {
			if options.AwaitToolReadiness != nil {
				options.AwaitToolReadiness(ctx)
			}
			if options.MediaCatalog != nil {
				waitMediaCatalogPublished(t, options.MediaCatalog, 10*time.Second)
			}
			if options.AgentOptions.Hooks == nil {
				t.Fatal("TUI AgentOptions.Hooks missing")
			}
			if outcome := dispatchBeforeTool(options.AgentOptions.Hooks); outcome.Blocked {
				t.Fatalf("wiring hook unexpectedly blocked dispatch: %#v", outcome)
			}
			captured = options
			return exitSuccess
		},
	}

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps(nil, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, stdout = %s stderr = %s", exitCode, stdout.String(), stderr.String())
	}
	if providerCalls != 1 {
		t.Fatalf("newProvider calls = %d, want 1", providerCalls)
	}
	if capturedProfile.APIKey != "sk-media" {
		t.Fatalf("provider APIKey = %q, want stored key injection", capturedProfile.APIKey)
	}
	if captured.Registry == nil || captured.AgentOptions.Registry != captured.Registry {
		t.Fatal("TUI did not receive the same final registry in Options and AgentOptions")
	}
	wiringRequireTools(t, captured.Registry,
		"read_file", "write_file", "exec_command", "bash", "web_fetch",
		"browser_open", "terminal_session",
		"Task", "TaskOutput", "swarm_spawn",
		"wiring_plugin_tool", "skill", "tool_search",
		"mcp_userdocs_tool", "mcp_projectdocs_tool", "mcp_exa_tool",
		tools.GenerateImageToolName, tools.GenerateVideoToolName,
	)
	if captured.MediaCatalog == nil || len(captured.MediaCatalog.Models()) != 2 {
		t.Fatalf("media catalog = %#v, want image+video models", captured.MediaCatalog)
	}
	if captured.VideoJobs == nil {
		t.Fatal("TUI video job tracker missing")
	}
	if captured.AgentOptions.Hooks == nil {
		t.Fatal("TUI AgentOptions.Hooks missing")
	}
	if captured.AgentOptions.Sandbox == nil {
		t.Fatal("TUI AgentOptions.Sandbox missing")
	}
	wiringRequireSandboxRoot(t, captured.AgentOptions.Sandbox, workspaceRoot)
	if captured.AgentOptions.PermissionJudge == nil {
		t.Fatal("TUI permission judge missing for QG profile")
	}
	if captured.NewPermissionJudge == nil || captured.NewPermissionJudge("jev-1.14") == nil {
		t.Fatal("TUI NewPermissionJudge missing or returned nil")
	}
	if len(captured.AgentOptions.Specialists) == 0 {
		t.Fatal("TUI specialist definitions missing")
	}
	if captured.SessionStore != sessionStore {
		t.Fatal("TUI did not receive the injected session store")
	}
	if captured.SandboxStore != grantStore {
		t.Fatal("TUI did not receive the injected sandbox grant store")
	}
	if captured.PeerService == nil {
		t.Fatal("TUI peer service missing")
	}
	if sessionStoreCalls != 1 {
		t.Fatalf("newSessionStore calls = %d, want 1", sessionStoreCalls)
	}
	if sandboxStoreCalls != 1 {
		t.Fatalf("newSandboxStore calls = %d, want 1", sandboxStoreCalls)
	}
	if backendCalls != 1 {
		t.Fatalf("selectSandboxBackend calls = %d, want 1", backendCalls)
	}
	if loadPluginCalls != 1 {
		t.Fatalf("loadPlugins calls = %d, want 1", loadPluginCalls)
	}
	for _, marker := range []string{userHookMarker, pluginHookMarker} {
		if content, err := os.ReadFile(marker); err != nil || string(content) != "ran" {
			t.Fatalf("hook marker %s content = %q, err = %v", marker, content, err)
		}
	}
	var filtered []string
	for _, event := range events.snapshot() {
		if strings.HasPrefix(event, "register:") || strings.HasPrefix(event, "close:") {
			filtered = append(filtered, event)
		}
	}
	wiringEqualStrings(t, filtered, []string{
		"register:critical:projectdocs,userdocs:autonomy=low:runner",
		"register:optional:exa:autonomy=low:runner",
		"close:optional:open",
		"close:critical:open",
	})
	if !wiringSwarmClosed(captured.Registry) {
		t.Fatal("swarm runtime still open after TUI returned")
	}
}

func TestACPWiringCharacterizationWorkspaceComposition(t *testing.T) {
	isolateCLIUserState(t)
	workspaceRoot := t.TempDir()
	if err := workspacetrust.Trust(workspaceRoot); err != nil {
		t.Fatalf("trust workspace: %v", err)
	}
	mediaServer := wiringMediaServer(t)
	userConfigPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "qg", "config.json")
	wiringCredentialStore(t, userConfigPath, "qg", "sk-media")
	events := &wiringEventLog{}
	var registry *tools.Registry
	grantStore, err := sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "grants.json")})
	if err != nil {
		t.Fatalf("NewGrantStore: %v", err)
	}
	loadPluginCalls := 0
	loadHookCalls := 0
	sessionStoreCalls := 0
	providerCalls := 0
	resolved := config.ResolvedConfig{
		ActiveProvider: "qg",
		Provider: config.ProviderProfile{
			Name:         "qg",
			CatalogID:    "qg",
			BaseURL:      mediaServer.URL,
			APIKeyStored: true,
			Model:        "qg-model",
		},
		Sandbox: config.SandboxConfig{Enabled: wiringBoolPtr(false)},
		Tools:   config.ToolsConfig{DeferThreshold: 2},
	}
	deps := fillAppDeps(appDeps{
		userConfigPath: func() (string, error) { return userConfigPath, nil },
		resolveMCPConfig: func(root string, excludeProject bool) (config.MCPConfig, error) {
			if root != workspaceRoot {
				t.Errorf("resolveMCPConfig root = %q, want %q", root, workspaceRoot)
			}
			if excludeProject {
				t.Error("resolveMCPConfig excluded the project in a trusted workspace")
			}
			return wiringMCPServers("projectdocs", "userdocs"), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			providerCalls++
			return echoExecProvider{}, nil
		},
		newMCPStore:     func() (*mcp.PermissionStore, error) { return nil, nil },
		newSandboxStore: func() (*sandbox.GrantStore, error) { return grantStore, nil },
		selectSandboxBackend: func(options sandbox.BackendOptions) sandbox.Backend {
			return availableSandboxBackendStub(options)
		},
		registerMCPTools: wiringMCPRegistration("configured", events, &registry),
		loadPlugins: func(plugins.LoadOptions) (plugins.LoadResult, error) {
			loadPluginCalls++
			return plugins.LoadResult{Plugins: []plugins.LoadedPlugin{wiringPlugin(os.Args[0], nil, true)}}, nil
		},
		loadHooks: func(hooks.LoadOptions) (hooks.LoadResult, error) {
			loadHookCalls++
			return hooks.LoadResult{}, nil
		},
		newSessionStore: func() *sessions.Store {
			sessionStoreCalls++
			return sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
		},
	})

	workspace, err := buildACPWorkspace(context.Background(), workspaceRoot, resolved, agent.PermissionModeAuto, deps)
	if err != nil {
		t.Fatalf("buildACPWorkspace: %v", err)
	}
	if workspace == nil || workspace.Registry == nil {
		t.Fatal("buildACPWorkspace returned no registry")
	}
	if workspace.Registry != registry {
		t.Fatal("ACP workspace registry is not the registry passed to MCP composition")
	}
	waitMediaCatalogPublished(t, workspace.MediaCatalog, 10*time.Second)
	wiringRequireTools(t, workspace.Registry,
		"read_file", "write_file", "exec_command", "bash", "web_fetch",
		"browser_open", "terminal_session",
		"mcp_userdocs_tool", "mcp_projectdocs_tool", "skill", "tool_search",
		tools.GenerateImageToolName, tools.GenerateVideoToolName,
	)
	wiringRejectTools(t, workspace.Registry, "Task", "TaskOutput", "swarm_spawn", "wiring_plugin_tool")
	if workspace.Sandbox == nil {
		t.Fatal("ACP sandbox engine missing")
	}
	wiringRequireSandboxRoot(t, workspace.Sandbox, workspaceRoot)
	if workspace.MediaCatalog == nil || len(workspace.MediaCatalog.Models()) != 2 {
		t.Fatalf("ACP media catalog = %#v, want image+video models", workspace.MediaCatalog)
	}
	if workspace.RefreshMCP == nil {
		t.Fatal("ACP MCP refresh hook missing")
	}
	if workspace.Cleanup == nil {
		t.Fatal("ACP MCP cleanup missing")
	}
	if workspace.DeferThreshold != 2 {
		t.Fatalf("ACP defer threshold = %d, want 2", workspace.DeferThreshold)
	}
	if loadPluginCalls != 0 {
		t.Fatalf("loadPlugins calls = %d, want 0 for ACP", loadPluginCalls)
	}
	if loadHookCalls != 0 {
		t.Fatalf("loadHooks calls = %d, want 0 for ACP", loadHookCalls)
	}
	if sessionStoreCalls != 0 {
		t.Fatalf("newSessionStore calls = %d, want 0 while building an ACP workspace", sessionStoreCalls)
	}
	if providerCalls != 0 {
		t.Fatalf("newProvider calls = %d, want 0 while building an ACP workspace", providerCalls)
	}
	if err := workspace.Close(); err != nil {
		t.Fatalf("workspace close: %v", err)
	}
	wiringEqualStrings(t, events.snapshot(), []string{
		"register:configured:projectdocs,userdocs:autonomy=low:runner",
		"close:configured:no-swarm",
	})
}

func TestACPWiringCharacterizationEndToEnd(t *testing.T) {
	isolateCLIUserState(t)
	cancelSignal := installACPTestContext(t)
	workspaceRoot := t.TempDir()
	if err := workspacetrust.Trust(workspaceRoot); err != nil {
		t.Fatalf("trust workspace: %v", err)
	}
	userConfigPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "qg", "config.json")
	wiringCredentialStore(t, userConfigPath, "acp-echo", "sk-acp")
	events := &wiringEventLog{}
	var registry *tools.Registry
	sessionStore := sessions.NewStore(sessions.StoreOptions{RootDir: filepath.Join(t.TempDir(), "sessions")})
	sessionStoreCalls := 0
	providerCalls := 0
	loadPluginCalls := 0
	var capturedProfile config.ProviderProfile
	agentInputReader, agentInputWriter := io.Pipe()
	agentOutputReader, agentOutputWriter := io.Pipe()
	discoveryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(discoveryServer.Close)
	profile := config.ProviderProfile{
		Name:         "acp-echo",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      discoveryServer.URL,
		APIKeyStored: true,
		Model:        "echo-model",
	}
	deps := appDeps{
		stdin:          agentInputReader,
		userConfigPath: func() (string, error) { return userConfigPath, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{
				ActiveProvider: "acp-echo",
				Provider:       profile,
				Sandbox:        config.SandboxConfig{Enabled: wiringBoolPtr(false)},
				Tools:          config.ToolsConfig{DeferThreshold: 2},
			}, nil
		},
		resolveMCPConfig: func(root string, excludeProject bool) (config.MCPConfig, error) {
			if excludeProject {
				t.Error("resolveMCPConfig excluded the project in a trusted workspace")
			}
			return wiringMCPServers("userdocs"), nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			providerCalls++
			capturedProfile = profile
			return echoExecProvider{}, nil
		},
		newMCPStore:     func() (*mcp.PermissionStore, error) { return nil, nil },
		newSandboxStore: func() (*sandbox.GrantStore, error) { return nil, nil },
		selectSandboxBackend: func(options sandbox.BackendOptions) sandbox.Backend {
			return availableSandboxBackendStub(options)
		},
		registerMCPTools: wiringMCPRegistration("configured", events, &registry),
		loadPlugins: func(plugins.LoadOptions) (plugins.LoadResult, error) {
			loadPluginCalls++
			return plugins.LoadResult{Plugins: []plugins.LoadedPlugin{wiringPlugin(os.Args[0], nil, true)}}, nil
		},
		newSessionStore: func() *sessions.Store {
			sessionStoreCalls++
			return sessionStore
		},
	}
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- runACP(nil, agentOutputWriter, &stderr, fillAppDeps(deps))
	}()
	client := acp.NewConn(agentOutputReader, agentInputWriter)
	clientCtx, stopClient := context.WithCancel(context.Background())
	clientDone := make(chan error, 1)
	go func() {
		clientDone <- client.Serve(clientCtx)
	}()
	cleanup := func() {
		cancelSignal()
		select {
		case code := <-done:
			if code != exitSuccess {
				t.Errorf("runACP exit = %d, want %d; stderr = %s", code, exitSuccess, stderr.String())
			}
		case <-time.After(5 * time.Second):
			t.Error("runACP did not exit after cancellation")
		}
		stopClient()
		_ = agentInputWriter.Close()
		_ = agentOutputReader.Close()
		select {
		case <-clientDone:
		case <-time.After(5 * time.Second):
			t.Error("ACP client did not stop")
		}
	}
	var cleanupOnce sync.Once
	closeConn := func() { cleanupOnce.Do(cleanup) }
	defer closeConn()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var initialize acp.InitializeResult
	if err := client.Call(ctx, acp.MethodInitialize, acp.InitializeParams{ProtocolVersion: acp.ProtocolVersion}, &initialize); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	var created acp.NewSessionResult
	if err := client.Call(ctx, acp.MethodSessionNew, acp.NewSessionParams{Cwd: workspaceRoot, McpServers: []acp.McpServer{}}, &created); err != nil {
		t.Fatalf("session/new: %v", err)
	}
	if created.SessionID == "" {
		t.Fatal("session/new returned empty session id")
	}
	var prompt acp.PromptResult
	if err := client.Call(ctx, acp.MethodSessionPrompt, acp.PromptParams{SessionID: created.SessionID, Prompt: []acp.ContentBlock{acp.TextBlock("hello")}}, &prompt); err != nil {
		t.Fatalf("session/prompt: %v", err)
	}
	if prompt.StopReason != acp.StopEndTurn {
		t.Fatalf("stop reason = %q, want %q", prompt.StopReason, acp.StopEndTurn)
	}
	if providerCalls != 1 {
		t.Fatalf("newProvider calls = %d, want 1", providerCalls)
	}
	if capturedProfile.APIKey != "sk-acp" {
		t.Fatalf("provider APIKey = %q, want stored key injection", capturedProfile.APIKey)
	}
	if sessionStoreCalls != 1 {
		t.Fatalf("newSessionStore calls = %d, want 1", sessionStoreCalls)
	}
	if loadPluginCalls != 0 {
		t.Fatalf("loadPlugins calls = %d, want 0 for ACP", loadPluginCalls)
	}
	if registry == nil {
		t.Fatal("MCP registration was not called")
	}
	wiringRequireTools(t, registry,
		"read_file", "write_file", "exec_command", "bash", "web_fetch",
		"browser_open", "terminal_session",
		"mcp_userdocs_tool", "skill", "tool_search",
	)
	wiringRejectTools(t, registry,
		"Task", "TaskOutput", "swarm_spawn", "wiring_plugin_tool",
		tools.GenerateImageToolName, tools.GenerateVideoToolName,
	)
	wiringEqualStrings(t, events.snapshot(), []string{
		"register:configured:userdocs:autonomy=low:runner",
	})
	stored, err := sessionStore.ReadEvents(created.SessionID)
	if err != nil {
		t.Fatalf("ReadEvents from injected ACP store: %v", err)
	}
	messages := 0
	for _, event := range stored {
		if event.Type == sessions.EventMessage {
			messages++
		}
	}
	if messages < 2 {
		t.Fatalf("persisted ACP session has %d message events, want user+assistant", messages)
	}
	closeConn()
	wiringEqualStrings(t, events.snapshot(), []string{
		"register:configured:userdocs:autonomy=low:runner",
		"close:configured:no-swarm",
	})
}
