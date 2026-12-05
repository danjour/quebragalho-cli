package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

func mcpTrustDepsProject(gotExclude *bool, spawned *bool) appDeps {
	deps := mcpTrustDeps(gotExclude, spawned)
	next := deps.resolveMCPConfig
	deps.resolveMCPConfig = func(root string, excludeProject bool) (config.MCPConfig, error) {
		cfg, err := next(root, excludeProject)
		if err != nil {
			return cfg, err
		}
		for name, server := range cfg.Servers {
			server.ProjectConfigured = true
			cfg.Servers[name] = server
		}
		return cfg, nil
	}
	return deps
}

type mcpTrustFakeClient struct{}

func (mcpTrustFakeClient) ListTools(context.Context) ([]mcp.RemoteTool, error) {
	return []mcp.RemoteTool{{Name: "lookup"}}, nil
}

func (mcpTrustFakeClient) CallTool(context.Context, string, map[string]any) (mcp.CallToolResult, error) {
	return mcp.CallToolResult{}, nil
}

func (mcpTrustFakeClient) Close() error { return nil }

func mcpTrustDeps(gotExclude *bool, spawned *bool) appDeps {
	return appDeps{
		resolveMCPConfig: func(_ string, excludeProject bool) (config.MCPConfig, error) {
			*gotExclude = excludeProject
			servers := map[string]config.MCPServerConfig{}
			if !excludeProject {
				servers["proj-srv"] = config.MCPServerConfig{Type: "stdio", Command: "proj-cmd"}
			}
			return config.MCPConfig{Servers: servers}, nil
		},
		newMCPStore: func() (*mcp.PermissionStore, error) { return nil, nil },
		registerMCPTools: func(_ context.Context, registry *tools.Registry, cfg config.MCPConfig, options mcp.RegisterOptions) (mcpToolRuntime, error) {
			options.ClientFactory = func(context.Context, mcp.Server) (mcp.ToolClient, error) {
				*spawned = true
				return mcpTrustFakeClient{}, nil
			}
			return mcp.RegisterTools(context.Background(), registry, cfg, options)
		},
	}
}

func TestMCPGateUntrustedExcludesProjectServer(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()

	var gotExclude, spawned bool
	deps := mcpTrustDeps(&gotExclude, &spawned)
	registry := tools.NewRegistry()

	runtime, skip, err := registerMCPToolsForWorkspace(context.Background(), repo, registry, deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace: %v", err)
	}
	defer func() { _ = runtime.Close() }()

	if !gotExclude {
		t.Fatalf("untrusted workspace must resolve MCP config with excludeProject=true")
	}
	if spawned {
		t.Fatalf("untrusted workspace must not spawn the project MCP server")
	}
	if _, ok := runtime.(noopMCPRuntime); !ok {
		t.Fatalf("with the project server dropped, the runtime should be the noop runtime, got %T", runtime)
	}
	if skip.excludedProjectConfig {
		t.Fatalf("no project MCP config on disk, so the skip must not flag an excluded config")
	}
	if skip.trustCheckErrored {
		t.Fatalf("a clean untrusted verdict is not a store-read error")
	}
}

func TestMCPGateEmptyTrustRootFailsClosed(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	var gotExclude, spawned bool
	deps := mcpTrustDeps(&gotExclude, &spawned)
	registry := tools.NewRegistry()

	runtime, skip, err := registerMCPToolsForWorkspace(context.Background(), repo, registry, deps, mcp.AutonomyLow, "")
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace: %v", err)
	}
	defer func() { _ = runtime.Close() }()

	if !gotExclude {
		t.Fatalf("empty trustRoot must fail closed (excludeProject=true)")
	}
	if spawned {
		t.Fatalf("empty trustRoot must not spawn the project MCP server")
	}
	if skip.trustCheckErrored {
		t.Fatalf("empty trustRoot is not a store-read error")
	}
}

func TestMCPGateTrustedSpawnsProjectServer(t *testing.T) {
	setTrustConfigRoot(t)
	isolateMCPApprovalsState(t)
	repo := t.TempDir()
	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}

	var gotExclude, spawned bool
	deps := mcpTrustDepsProject(&gotExclude, &spawned)
	registry := tools.NewRegistry()

	runtime, skip, err := registerMCPToolsForWorkspace(context.Background(), repo, registry, deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace: %v", err)
	}
	_ = runtime.Close()

	if gotExclude {
		t.Fatalf("trusted workspace must resolve MCP config with excludeProject=false")
	}
	if spawned {
		t.Fatalf("trusted workspace must not spawn a project server nobody approved")
	}
	pending := false
	for _, skipped := range runtime.Skipped() {
		var approvalErr *mcp.ApprovalPendingError
		if skipped.Name == "proj-srv" && errors.As(skipped.Err, &approvalErr) {
			pending = true
		}
	}
	if !pending {
		t.Fatalf("unapproved project server must be skipped with the approval reason, got %+v", runtime.Skipped())
	}
	if skip.excludedProjectConfig {
		t.Fatalf("trusted workspace must not report the project MCP layer excluded")
	}

	store, err := mcp.OpenProjectApprovals()
	if err != nil {
		t.Fatalf("OpenProjectApprovals(): %v", err)
	}
	servers, err := mcp.NormalizeConfig(config.MCPConfig{Servers: map[string]config.MCPServerConfig{
		"proj-srv": {Type: "stdio", Command: "proj-cmd", ProjectConfigured: true},
	}})
	if err != nil {
		t.Fatalf("NormalizeConfig(): %v", err)
	}
	if err := store.Approve(mcp.ProjectApproval{ProjectRoot: repo, ServerName: "proj-srv", Identity: servers[0].Identity}); err != nil {
		t.Fatalf("Approve(): %v", err)
	}
	spawned = false
	runtime, _, err = registerMCPToolsForWorkspace(context.Background(), repo, tools.NewRegistry(), deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace: %v", err)
	}
	defer func() { _ = runtime.Close() }()
	if !spawned {
		t.Fatalf("approved project server in a trusted workspace must spawn")
	}
}

func TestMCPToolsListSurfacesTrustNotice(t *testing.T) {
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
		deps := appDeps{
			getwd:            func() (string, error) { return repo, nil },
			resolveMCPConfig: func(string, bool) (config.MCPConfig, error) { return config.MCPConfig{}, nil },
		}
		if code := runWithDeps([]string{"mcp", "tools", "list"}, &out, &errBuf, deps); code != exitSuccess {
			t.Fatalf("mcp tools list exit = %d, stderr=%q", code, errBuf.String())
		}
		return errBuf.String()
	}

	if errUntrusted := run(); !strings.Contains(errUntrusted, "MCP servers") || !strings.Contains(errUntrusted, "qg trust") {
		t.Fatalf("untrusted `mcp tools list` must surface the trust notice on stderr, got %q", errUntrusted)
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatal(err)
	}
	if errTrusted := run(); strings.Contains(errTrusted, "ignoring project") {
		t.Fatalf("trusted `mcp tools list` must not emit a trust notice, got %q", errTrusted)
	}
}

func TestProjectMCPConfigExists(t *testing.T) {
	writeCfg := func(t *testing.T, dir, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, ".qg"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".qg", "config.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if projectMCPConfigExists("") {
		t.Fatal("empty workspace root must be false")
	}
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"no file", "", false},
		{"declares a server", `{"mcp":{"servers":{"a":{"type":"stdio","command":"x"}}}}`, true},
		{"empty servers map", `{"mcp":{"servers":{}}}`, false},
		{"config without mcp key", `{"model":"x"}`, false},
		{"unparseable json", `{not valid`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.body != "" {
				writeCfg(t, dir, tc.body)
			}
			if got := projectMCPConfigExists(dir); got != tc.want {
				t.Fatalf("projectMCPConfigExists = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMCPGateFailClosedOnStoreError(t *testing.T) {
	configRoot := setTrustConfigRoot(t)
	trustPath := filepath.Join(configRoot, "qg", "trust.json")
	if err := os.MkdirAll(trustPath, 0o700); err != nil {
		t.Fatalf("create trust.json as a directory: %v", err)
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg"), 0o700); err != nil {
		t.Fatalf("mkdir project .qg: %v", err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(repo, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatalf("write project config.json: %v", err)
	}

	var gotExclude, spawned bool
	deps := mcpTrustDeps(&gotExclude, &spawned)
	runtime, skip, err := registerMCPToolsForWorkspace(context.Background(), repo, tools.NewRegistry(), deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace: %v", err)
	}
	defer func() { _ = runtime.Close() }()
	if !gotExclude {
		t.Fatalf("a store-read error must fail closed (excludeProject=true)")
	}
	if spawned {
		t.Fatalf("a store-read error must not spawn the project MCP server")
	}
	if !skip.trustCheckErrored {
		t.Fatalf("skip must mark the store-read error so the notice can name it")
	}
	if !skip.excludedProjectConfig {
		t.Fatalf("the project MCP layer must be reported excluded on the error path")
	}
}

func TestMCPGateUntrustedNoticesProjectMCPConfig(t *testing.T) {
	setTrustConfigRoot(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg"), 0o700); err != nil {
		t.Fatalf("mkdir project .qg: %v", err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(repo, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatalf("write project config.json: %v", err)
	}

	var gotExclude, spawned bool
	deps := mcpTrustDeps(&gotExclude, &spawned)
	registry := tools.NewRegistry()

	runtime, skip, err := registerMCPToolsForWorkspace(context.Background(), repo, registry, deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace (untrusted): %v", err)
	}
	defer func() { _ = runtime.Close() }()
	if !skip.excludedProjectConfig {
		t.Fatalf("untrusted workspace with project MCP config must flag excludedProjectConfig for the notice")
	}
	if skip.trustCheckErrored {
		t.Fatalf("a clean untrusted verdict is not a store-read error")
	}

	if err := workspacetrust.Trust(repo); err != nil {
		t.Fatalf("Trust(repo): %v", err)
	}
	_, trustedSkip, err := registerMCPToolsForWorkspace(context.Background(), repo, tools.NewRegistry(), deps, mcp.AutonomyLow, repo)
	if err != nil {
		t.Fatalf("registerMCPToolsForWorkspace (trusted): %v", err)
	}
	if trustedSkip.excludedProjectConfig {
		t.Fatalf("trusted workspace must not flag an excluded project MCP layer")
	}
}

func TestMCPCheckSurfacesTrustNotice(t *testing.T) {
	setTrustConfigRoot(t)

	dropFake := func(_ string, excludeProject bool) (config.MCPConfig, error) {
		servers := map[string]config.MCPServerConfig{}
		if !excludeProject {
			servers["proj"] = config.MCPServerConfig{Type: "stdio", Command: "proj-cmd"}
		}
		return config.MCPConfig{Servers: servers}, nil
	}

	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".qg"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(repo, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	deps := appDeps{getwd: func() (string, error) { return repo, nil }, resolveMCPConfig: dropFake}
	if code := runWithDeps([]string{"mcp", "check", "proj"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatalf("mcp check on a gated project server must fail, got success; stderr=%q", errBuf.String())
	}
	if got := errBuf.String(); !strings.Contains(got, "não está configurado") ||
		!strings.Contains(got, "MCP servers") || !strings.Contains(got, "qg trust") {
		t.Fatalf("untrusted mcp check must report not-configured AND surface the trust notice, got %q", got)
	}

	bare := t.TempDir()
	var out2, errBuf2 bytes.Buffer
	deps2 := appDeps{getwd: func() (string, error) { return bare, nil }, resolveMCPConfig: dropFake}
	if code := runWithDeps([]string{"mcp", "check", "ghost"}, &out2, &errBuf2, deps2); code == exitSuccess {
		t.Fatalf("mcp check on an absent server must fail")
	}
	if got := errBuf2.String(); !strings.Contains(got, "não está configurado") {
		t.Fatalf("stderr must report not configured, got %q", got)
	}
	if got := errBuf2.String(); strings.Contains(got, "ignoring project") || strings.Contains(got, "qg trust") {
		t.Fatalf("no project config on disk means no trust notice, got %q", got)
	}
}
