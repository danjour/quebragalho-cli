package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/specialist"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type serveOptions struct {
	mcp              bool
	cwd              string
	addDirs          []string
	allowUnsafeTools bool
	subagents        bool
	permissionMode   string
	depth            int
	callingSessionID string
}

type serveRootsScope []string

func (s serveRootsScope) Roots() []string {
	roots := make([]string, len(s))
	copy(roots, s)
	return roots
}

func runServe(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseServeArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeServeHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if options.subagents {
		if err := applySubagentEnv(os.Getenv("QG_SUBAGENT_ENV")); err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if !options.mcp {
		return writeExecUsageError(stderr, "serve requires --mcp. Use `qg serve --mcp`.")
	}
	switch strings.TrimSpace(options.permissionMode) {
	case "", "plan", "spec-draft", "auto", "member-auto", "ask", "unsafe":
	default:
		return writeExecUsageError(stderr, fmt.Sprintf("--permission-mode inválido %q. Use plan, spec-draft, auto, member-auto, ask ou unsafe.", options.permissionMode))
	}

	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	scope, err := buildServeScope(workspaceRoot, options.addDirs)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	serveCtx, stopSignals := signalContext()
	defer stopSignals()
	lifetimeCtx, cancelLifetime := context.WithCancel(serveCtx)
	defer cancelLifetime()
	registry := newServeRegistry(workspaceRoot, scope, options.allowUnsafeTools)
	var subagentTool *specialist.SubagentTool
	if options.subagents {
		registry, subagentTool, err = newSubagentRegistry(workspaceRoot, options, lifetimeCtx)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if options.allowUnsafeTools {
		if _, err := fmt.Fprintln(stderr, "[qg] Unsafe MCP server tools enabled because --allow-unsafe-tools was passed."); err != nil {
			return exitCrash
		}
	}

	err = mcp.Serve(serveCtx, deps.stdin, stdout, registry, mcp.ServeOptions{
		Name:              "qg",
		Version:           version,
		PermissionGranted: options.allowUnsafeTools || options.subagents,
		WorkspaceRoot:     workspaceRoot,
		Scope:             scope,
		OnLoopEnd:         cancelLifetime,
	})
	cancelLifetime()
	if subagentTool != nil {
		subagentTool.WaitForTrackedRuns(5 * time.Second)
	}
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	return exitSuccess
}

func applySubagentEnv(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if len(raw) > 64*1024 {
		return execUsageError{"QG_SUBAGENT_ENV excede o limite de 64 KiB"}
	}
	var values map[string]*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return execUsageError{fmt.Sprintf("QG_SUBAGENT_ENV inválido: %v", err)}
	}
	for key, value := range values {
		switch key {
		case "HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE":
		default:
			continue
		}
		if value == nil {
			_ = os.Unsetenv(key)
		} else if err := os.Setenv(key, *value); err != nil {
			return execUsageError{fmt.Sprintf("QG_SUBAGENT_ENV %s: %v", key, err)}
		}
	}
	return nil
}

func newSubagentRegistry(workspaceRoot string, options serveOptions, baseContext context.Context) (*tools.Registry, *specialist.SubagentTool, error) {
	if baseContext == nil {
		baseContext = context.Background()
	}
	paths, err := specialist.DefaultPaths(workspaceRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("subagents: resolver caminhos de especialistas: %w", err)
	}
	executor := specialist.Executor{Paths: paths}
	resolveOptions, err := config.DefaultResolveOptions(workspaceRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("subagents: resolver opções de configuração: %w", err)
	}
	excludeProject, _ := resolveTrust(workspaceRoot)
	resolveOptions.ProjectUntrusted = excludeProject
	resolved, err := config.Resolve(resolveOptions)
	if err != nil {
		return nil, nil, fmt.Errorf("subagents: resolver provedores configurados: %w", err)
	}
	providers := resolved.Providers
	executor.ConfiguredProviders = func() ([]config.ProviderProfile, error) {
		return providers, nil
	}
	registry := tools.NewRegistry()
	subagentTool := specialist.NewSubagentTool(executor, specialist.SubagentToolOptions{
		Cwd:              workspaceRoot,
		PermissionMode:   options.permissionMode,
		Depth:            options.depth,
		CallingSessionID: options.callingSessionID,
		TaskRoleModel:    resolved.Preferences.RoleModel(config.RoleTask),
		BaseContext:      baseContext,
	})
	registry.Register(subagentTool)
	registry.Register(specialist.NewSubagentWaitTool(subagentTool))
	return registry, subagentTool, nil
}

func newServeRegistry(workspaceRoot string, scope tools.PathScope, allowUnsafeTools bool) *tools.Registry {
	registry := tools.NewRegistry()
	toolset := tools.CoreReadOnlyToolsScoped(workspaceRoot, scope)
	if allowUnsafeTools {
		toolset = tools.CoreToolsScoped(workspaceRoot, scope)
	}
	for _, tool := range toolset {
		registry.Register(tool)
	}
	return registry
}

func buildServeScope(workspaceRoot string, addDirs []string) (tools.PathScope, error) {
	if len(addDirs) == 0 {
		return nil, nil
	}
	roots := make([]string, 0, 1+len(addDirs))
	workspaceRoot = filepath.Clean(workspaceRoot)
	if abs, err := filepath.Abs(workspaceRoot); err == nil {
		workspaceRoot = abs
	}

	workspaceResolved := workspaceRoot
	if resolved, err := filepath.EvalSymlinks(workspaceRoot); err == nil {
		workspaceResolved = resolved
	}
	roots = append(roots, workspaceRoot)

	seen := map[string]struct{}{workspaceResolved: {}}
	for _, dir := range addDirs {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			return nil, execUsageError{"--add-dir requires a path"}
		}
		absolute, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, execUsageError{fmt.Sprintf("--add-dir %q: %v", trimmed, err)}
		}
		info, err := os.Stat(absolute)
		if err != nil {
			return nil, execUsageError{fmt.Sprintf("--add-dir %q: %v", trimmed, err)}
		}
		if !info.IsDir() {
			return nil, execUsageError{fmt.Sprintf("--add-dir %q is not a directory", trimmed)}
		}

		resolved := absolute
		if r, err := filepath.EvalSymlinks(absolute); err == nil {
			resolved = r
		}
		if _, ok := seen[resolved]; ok {
			continue
		}
		seen[resolved] = struct{}{}
		roots = append(roots, absolute)
	}
	return serveRootsScope(roots), nil
}

func parseServeArgs(args []string) (serveOptions, bool, error) {
	options := serveOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--mcp":
			options.mcp = true
		case arg == "--allow-unsafe-tools":
			options.allowUnsafeTools = true
		case arg == "--subagents":
			options.subagents = true
		case arg == "--permission-mode":
			index++
			if index >= len(args) {
				return options, false, execUsageError{"--permission-mode requires a value"}
			}
			options.permissionMode = args[index]
		case strings.HasPrefix(arg, "--permission-mode="):
			options.permissionMode = strings.TrimPrefix(arg, "--permission-mode=")
		case arg == "--depth":
			index++
			if index >= len(args) {
				return options, false, execUsageError{"--depth requires a number"}
			}
			depth, err := strconv.Atoi(strings.TrimSpace(args[index]))
			if err != nil || depth < 0 {
				return options, false, execUsageError{fmt.Sprintf("--depth inválido %q: use um inteiro >= 0", args[index])}
			}
			options.depth = depth
		case strings.HasPrefix(arg, "--depth="):
			value := strings.TrimPrefix(arg, "--depth=")
			depth, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || depth < 0 {
				return options, false, execUsageError{fmt.Sprintf("--depth inválido %q: use um inteiro >= 0", value)}
			}
			options.depth = depth
		case arg == "--calling-session-id":
			index++
			if index >= len(args) {
				return options, false, execUsageError{"--calling-session-id requires an id"}
			}
			options.callingSessionID = args[index]
		case strings.HasPrefix(arg, "--calling-session-id="):
			options.callingSessionID = strings.TrimPrefix(arg, "--calling-session-id=")
		case arg == "-C" || arg == "--cwd":
			index++
			if index >= len(args) {
				return options, false, execUsageError{arg + " requires a path"}
			}
			options.cwd = args[index]
		case strings.HasPrefix(arg, "--cwd="):
			options.cwd = strings.TrimPrefix(arg, "--cwd=")
		case arg == "--add-dir":
			index++
			if index >= len(args) {
				return options, false, execUsageError{"--add-dir requires a path"}
			}
			options.addDirs = append(options.addDirs, args[index])
		case strings.HasPrefix(arg, "--add-dir="):
			value := strings.TrimPrefix(arg, "--add-dir=")
			if strings.TrimSpace(value) == "" {
				return options, false, execUsageError{"--add-dir requires a path"}
			}
			options.addDirs = append(options.addDirs, value)
		default:
			return options, false, execUsageError{fmt.Sprintf("unknown serve flag %q", arg)}
		}
	}
	return options, false, nil
}

func writeServeHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg serve --mcp [flags]

Inicia o QG como servidor MCP stdio.

Opções:
      --mcp                   Executa o servidor MCP stdio
  -C, --cwd <path>            Define a pasta de trabalho
                               (recursos + ferramentas)
      --add-dir <path>        Raiz extra de recursos/ferramentas (repetível)
      --allow-unsafe-tools    Expõe ferramentas de escrita e shell ao host MCP
      --subagents             Expõe só as ferramentas subagent e
                               subagent_wait (subagente em outro
                               provedor/modelo configurado)
      --permission-mode <m>   Modo de permissão do subagente (com --subagents):
                               plan/spec-draft/auto/member-auto/ask/unsafe
      --depth <n>             Profundidade atual (com --subagents)
      --calling-session-id <id>
                              Sessão do qg que chamou (com --subagents)
  -h, --help                  Mostra esta ajuda
`)
	return err
}
