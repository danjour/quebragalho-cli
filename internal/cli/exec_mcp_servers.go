package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// execMCPServersEnv carries per-run MCP servers for qg exec, in the same shape
// as --mcp-config. It lets a host (an IDE, a chat frontend) attach its own
// server to one run without rewriting the user's config directory.
const execMCPServersEnv = "QG_MCP_SERVERS"

// loadExecMCPServers reads the per-run MCP servers from QG_MCP_SERVERS and
// every --mcp-config value. Each source is inline JSON (starts with "{") or a
// path to a JSON file, shaped as {"mcpServers": {"<name>": {...}}}. Nothing is
// written anywhere: the servers live only in this process.
//
// A name repeated across sources is refused rather than merged, so it is
// always clear which definition ran.
func loadExecMCPServers(flagValues []string, envValue string, readFile func(string) ([]byte, error)) (map[string]config.MCPServerConfig, error) {
	type source struct {
		label string
		value string
	}
	var sources []source
	if strings.TrimSpace(envValue) != "" {
		sources = append(sources, source{label: execMCPServersEnv, value: envValue})
	}
	for _, value := range flagValues {
		sources = append(sources, source{label: "--mcp-config", value: value})
	}
	if len(sources) == 0 {
		return nil, nil
	}

	servers := map[string]config.MCPServerConfig{}
	for _, src := range sources {
		parsed, err := parseExecMCPServerSource(src.label, src.value, readFile)
		if err != nil {
			return nil, err
		}
		for _, name := range sortedMCPServerNames(parsed) {
			if _, dup := servers[name]; dup {
				return nil, fmt.Errorf("%s: o servidor MCP %q aparece mais de uma vez nesta execução", src.label, name)
			}
			servers[name] = parsed[name]
		}
	}
	for _, name := range sortedMCPServerNames(servers) {
		server := servers[name]
		// OAuth would open the shared token store: its legacy migration rewrites
		// files, and a token saved under this name for another target could be
		// sent here. Per-run servers carry their credential in a ${VAR} header.
		if strings.TrimSpace(server.Auth) != "" || server.OAuth != nil {
			return nil, fmt.Errorf("o servidor MCP %q desta execução usa \"auth\"/\"oauth\", que não é aceito em --mcp-config nem em %s; passe a credencial num cabeçalho, por exemplo \"headers\": {\"Authorization\": \"Bearer ${TOKEN}\"}", name, execMCPServersEnv)
		}
		server.RunScoped = true
		servers[name] = server
	}
	// Validate the whole set up front so a bad entry stops the run as a usage
	// error before any worktree, sandbox or server is touched.
	normalized, err := mcp.NormalizeConfig(config.MCPConfig{Servers: servers})
	if err != nil {
		return nil, fmt.Errorf("servidores MCP desta execução: %w", err)
	}
	for _, server := range normalized {
		if err := validateExpandedExecMCPURL(server); err != nil {
			return nil, err
		}
	}
	return servers, nil
}

// validateExpandedExecMCPURL checks a ${VAR} url once expanded: NormalizeConfig
// skips the http/https check while the reference is unexpanded. The expanded
// value is never echoed, since it may carry the secret.
func validateExpandedExecMCPURL(server mcp.Server) error {
	if server.Type != mcp.ServerTypeHTTP && server.Type != mcp.ServerTypeSSE {
		return nil
	}
	if !strings.Contains(server.URL, "${") {
		return nil
	}
	expanded, missing := server.WithExpandedEnv()
	parsed, err := url.Parse(expanded.URL)
	if err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") {
		return nil
	}
	if len(missing) > 0 {
		return fmt.Errorf("servidores MCP desta execução: %s", mcp.MissingEnvError(server.Name, missing))
	}
	return fmt.Errorf("servidores MCP desta execução: a url do servidor %q, depois de expandir ${VAR}, não é uma URL http ou https válida", server.Name)
}

func parseExecMCPServerSource(label string, value string, readFile func(string) ([]byte, error)) (map[string]config.MCPServerConfig, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, fmt.Errorf("%s está vazio: passe um JSON {\"mcpServers\": {...}} ou o caminho de um arquivo com ele", label)
	}
	data := []byte(trimmed)
	where := label
	if !strings.HasPrefix(trimmed, "{") {
		content, err := readFile(trimmed)
		if err != nil {
			return nil, fmt.Errorf("%s: não foi possível ler %q: %w", label, trimmed, err)
		}
		data = content
		where = fmt.Sprintf("%s (%s)", label, trimmed)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("%s: JSON inválido: %w", where, err)
	}
	for key := range top {
		if key != "mcpServers" {
			return nil, fmt.Errorf("%s: chave %q não é aceita; use só {\"mcpServers\": {\"<nome>\": {...}}}", where, key)
		}
	}
	raw, ok := top["mcpServers"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("%s: falta a chave \"mcpServers\"", where)
	}
	var servers map[string]config.MCPServerConfig
	if err := json.Unmarshal(raw, &servers); err != nil {
		return nil, fmt.Errorf("%s: \"mcpServers\" inválido: %w", where, err)
	}
	return servers, nil
}

// checkExecMCPServerNames refuses a per-run name that already exists in the
// resolved config (user, project or a built-in default): merging would let the
// new entry inherit that server's headers, env or OAuth while pointing at a
// different target. It runs before any MCP server connects.
func checkExecMCPServerNames(cfg config.MCPConfig, run map[string]config.MCPServerConfig) error {
	for _, name := range sortedMCPServerNames(run) {
		if _, exists := cfg.Servers[name]; exists {
			return fmt.Errorf("o servidor MCP %q desta execução já existe na configuração; use outro nome", name)
		}
	}
	return nil
}

// checkExecMCPServerNamesForWorkspace resolves the MCP config the run will use
// and checks the per-run names against it.
func checkExecMCPServerNamesForWorkspace(workspaceRoot string, trustRoot string, deps appDeps, run map[string]config.MCPServerConfig) error {
	if len(run) == 0 {
		return nil
	}
	excludeProject, _ := resolveTrust(trustRoot)
	cfg, err := deps.resolveMCPConfig(workspaceRoot, excludeProject)
	if err != nil {
		return err
	}
	return checkExecMCPServerNames(cfg, run)
}

// execMCPToolsAdvertised reports whether permissionMode would show an MCP tool
// that has no persistent approval: the gate every per-run tool faces.
func execMCPToolsAdvertised(permissionMode agent.PermissionMode) bool {
	return agent.ToolAdvertised(execMCPToolProbe{}, permissionMode)
}

type execMCPToolProbe struct{}

func (execMCPToolProbe) Name() string             { return "mcp_probe_tool" }
func (execMCPToolProbe) Description() string      { return "" }
func (execMCPToolProbe) Parameters() tools.Schema { return tools.Schema{} }
func (execMCPToolProbe) Safety() tools.Safety {
	return tools.Safety{SideEffect: tools.SideEffectNetwork, Permission: tools.PermissionPrompt}
}
func (execMCPToolProbe) Run(context.Context, map[string]any) tools.Result { return tools.Result{} }

// registerExecMCPServers connects the per-run servers. qg exec calls it after
// every check that does not need them (tool filters, session preflight,
// prompt), so a run that fails validation never starts a stdio command or
// contacts a URL. In a mode that would hide their tools it connects nothing. A
// server that fails to connect is reported on stderr and the run goes on.
func registerExecMCPServers(ctx context.Context, registry *tools.Registry, deps appDeps, stderr io.Writer, permissionMode agent.PermissionMode, autonomy mcp.PermissionAutonomy, workspaceRoot string, runner *execution.Runner, run map[string]config.MCPServerConfig, enabledTools []string) (mcpToolRuntime, map[string]config.MCPServerConfig, error) {
	if len(run) == 0 {
		return noopMCPRuntime{}, nil, nil
	}
	names := sortedMCPServerNames(run)
	if !execMCPToolsAdvertised(permissionMode) {
		_, _ = fmt.Fprintf(stderr, "[qg] servidores MCP desta execução não conectados (%s): no modo %s as ferramentas MCP sem aprovação ficam ocultas; use --permission-mode unsafe ou --auto high para usá-las\n", strings.Join(names, ", "), permissionMode)
		return noopMCPRuntime{}, run, nil
	}
	run, unused := splitExecMCPServersByEnabledTools(run, enabledTools)
	if len(unused) > 0 {
		_, _ = fmt.Fprintf(stderr, "[qg] servidores MCP desta execução não conectados (%s): --enabled-tools não inclui nenhuma ferramenta deles\n", strings.Join(sortedMCPServerNames(unused), ", "))
	}
	if len(run) == 0 {
		return noopMCPRuntime{}, unused, nil
	}
	store, err := deps.newMCPStore()
	if err != nil {
		return nil, unused, err
	}
	runtime, err := deps.registerMCPTools(ctx, registry, config.MCPConfig{Servers: run}, mcp.RegisterOptions{
		PermissionStore: store,
		Autonomy:        autonomy,
		Execution:       runner,
		WorkspaceRoot:   workspaceRoot,
	})
	if err != nil {
		return runtime, unused, err
	}
	for _, skipped := range runtime.Skipped() {
		if _, ok := run[skipped.Name]; !ok || skipped.Err == nil {
			continue
		}
		_, _ = fmt.Fprintf(stderr, "[qg] aviso: o servidor MCP %q desta execução não conectou: %s; a execução segue sem as ferramentas dele\n", skipped.Name, redaction.ErrorMessage(skipped.Err, redaction.Options{}))
	}
	return runtime, unused, nil
}

// splitExecMCPServersByEnabledTools keeps the per-run servers that
// --enabled-tools can reach: a server none of whose tools is enabled would
// only cost a process start or a request.
func splitExecMCPServersByEnabledTools(run map[string]config.MCPServerConfig, enabledTools []string) (map[string]config.MCPServerConfig, map[string]config.MCPServerConfig) {
	if len(enabledTools) == 0 {
		return run, nil
	}
	used := map[string]config.MCPServerConfig{}
	unused := map[string]config.MCPServerConfig{}
	for name, server := range run {
		prefix := mcp.RegistryToolPrefix(name)
		reached := false
		for _, tool := range enabledTools {
			if strings.HasPrefix(tool, prefix) {
				reached = true
				break
			}
		}
		if reached {
			used[name] = server
		} else {
			unused[name] = server
		}
	}
	return used, unused
}

// execMCPRuntimes joins the configured and the per-run MCP runtimes of one
// qg exec run behind the single runtime the agent loop expects.
type execMCPRuntimes []mcpToolRuntime

func (runtimes execMCPRuntimes) Close() error {
	var first error
	for _, runtime := range runtimes {
		if runtime == nil {
			continue
		}
		if err := runtime.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (runtimes execMCPRuntimes) Skipped() []mcp.SkippedServer {
	var skipped []mcp.SkippedServer
	for _, runtime := range runtimes {
		if runtime != nil {
			skipped = append(skipped, runtime.Skipped()...)
		}
	}
	return skipped
}

func (runtimes execMCPRuntimes) RefreshPendingTools(ctx context.Context) (bool, error) {
	changed := false
	var first error
	for _, runtime := range runtimes {
		refresher, ok := runtime.(interface {
			RefreshPendingTools(context.Context) (bool, error)
		})
		if !ok || refresher == nil {
			continue
		}
		did, err := refresher.RefreshPendingTools(ctx)
		changed = changed || did
		if err != nil && first == nil {
			first = err
		}
	}
	return changed, first
}

// execMCPRunToolPrefixes are the registry prefix of a per-run server's tools, so
// --enabled-tools/--disabled-tools names that point at them can wait until the
// server is connected.
func execMCPRunToolPrefixes(run map[string]config.MCPServerConfig) []string {
	prefixes := make([]string, 0, len(run))
	for _, name := range sortedMCPServerNames(run) {
		prefixes = append(prefixes, mcp.RegistryToolPrefix(name))
	}
	return prefixes
}

// withoutExecMCPToolNames drops filter names that belong to the given per-run
// servers: before connection all of them, afterwards the ones not connected.
func withoutExecMCPToolNames(options execOptions, servers map[string]config.MCPServerConfig) execOptions {
	prefixes := execMCPRunToolPrefixes(servers)
	if len(prefixes) == 0 {
		return options
	}
	keep := func(names []string) []string {
		var kept []string
		for _, name := range names {
			pending := false
			for _, prefix := range prefixes {
				if strings.HasPrefix(name, prefix) && toolNamePattern.MatchString(name) {
					pending = true
					break
				}
			}
			if !pending {
				kept = append(kept, name)
			}
		}
		return kept
	}
	options.enabledTools = keep(options.enabledTools)
	options.disabledTools = keep(options.disabledTools)
	return options
}

func sortedMCPServerNames(servers map[string]config.MCPServerConfig) []string {
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func execGetenv(deps appDeps) func(string) string {
	if deps.getenv != nil {
		return deps.getenv
	}
	return os.Getenv
}
