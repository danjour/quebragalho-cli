package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/specmode"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

type runtimeBundle struct {
	deps           appDeps
	stderr         io.Writer
	workspaceRoot  string
	trustRoot      string
	worktreePath   string
	worktreeLock   bool
	registry       *tools.Registry
	runner         *execution.Runner
	specialist     *agentToolRuntime
	permissionMode agent.PermissionMode
	modelRegistry  modelregistry.Registry
	sessionStore   *sessions.Store
	resolved       config.ResolvedConfig
	scope          *sandbox.Scope
	engine         *sandbox.Engine
	configuredMCP  mcpToolRuntime
	configuredSkip trustSkip
	optionalMCPRun *optionalMCPStartup
	plugins        pluginActivation
	runMCP         mcpToolRuntime
	provider       qgruntime.Provider
}

func newRuntimeBundle(deps appDeps, stderr io.Writer) *runtimeBundle {
	return &runtimeBundle{
		deps:   deps,
		stderr: stderr,
	}
}

func newRuntimeScope(workspaceRoot string, additionalRoots []string, addDirs []string) (*sandbox.Scope, error) {
	return sandbox.NewScope(workspaceRoot, append(append([]string{}, additionalRoots...), addDirs...))
}

func (b *runtimeBundle) prepareWorkspace(options *execOptions) error {
	workspaceRoot, err := resolveWorkspaceRootWithView(options.cwd, b.deps.workspaceView())
	if err != nil {
		return err
	}
	b.workspaceRoot = workspaceRoot
	b.trustRoot = workspaceRoot
	if !options.worktree {
		return nil
	}
	worktree := b.deps.worktreeView()
	prepared, err := worktree.prepareWorktree(context.Background(), worktrees.Options{
		Cwd:      workspaceRoot,
		Name:     options.worktreeName,
		BaseDir:  options.worktreeDir,
		Now:      worktree.now,
		LeasePID: os.Getpid(),
	})
	if err != nil {
		return err
	}
	b.workspaceRoot = prepared.Path
	if prepared.LockAcquired {
		b.worktreePath = prepared.Path
		b.worktreeLock = true
	}
	return nil
}

func (b *runtimeBundle) buildRegistry(options *execOptions) {
	b.registry = newCoreRegistry(b.workspaceRoot)
	b.runner = execution.NewRunner(nil)
	if options.allowEscalation {
		b.registry.Register(tools.NewEscalateModelTool())
	}
}

func (b *runtimeBundle) resolvePermissionMode(options *execOptions) error {
	mode, err := resolveExecPermissionMode(*options)
	if err != nil {
		return err
	}
	if options.useSpec {
		mode = agent.PermissionModeSpecDraft
	}
	if options.plan {
		mode = agent.PermissionModePlan
	}
	b.permissionMode = mode
	if options.useSpec {
		specmode.RegisterDraftTools(b.registry, b.workspaceRoot, b.deps.worktreeView().now)
	}
	mr, _ := modelregistry.DefaultRegistry()
	b.modelRegistry = mr
	return nil
}

func execRoleModelFallback(options *execOptions, permissionMode agent.PermissionMode, preferences config.PreferencesConfig, model string) string {
	if strings.TrimSpace(model) != "" {
		return ""
	}
	if options.useSpec {
		if strings.TrimSpace(options.specModel) != "" {
			return ""
		}
		return preferences.RoleModel(config.RoleSpec)
	}
	if permissionMode == agent.PermissionModePlan {
		return preferences.RoleModel(config.RolePlan)
	}
	return ""
}

func (b *runtimeBundle) loadConfig(options *execOptions, overrides config.Overrides) error {
	b.sessionStore = execSessionStoreWithView(b.deps.sessionView())
	overrides.ProjectTrustRoot = b.trustRoot
	model := options.model
	if options.useSpec && strings.TrimSpace(options.specModel) != "" {
		model = options.specModel
	}
	resolved, notice, err := resolveConfigWithModel(b.deps.configView(), b.workspaceRoot, overrides, model, b.modelRegistry)
	if err == nil {
		if roleModel := execRoleModelFallback(options, b.permissionMode, resolved.Preferences, model); strings.TrimSpace(roleModel) != "" {
			resolved, notice, err = resolveConfigWithModel(b.deps.configView(), b.workspaceRoot, overrides, roleModel, b.modelRegistry)
		}
	}
	emitProjectProviderNotice(b.stderr, resolved.IgnoredProjectProviders)
	if notice != "" {
		if _, writeErr := fmt.Fprintln(b.stderr, notice); writeErr != nil {
			return writeErr
		}
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(model) == "" && !options.useSpec && !options.listTools && strings.TrimSpace(options.resume) == "" && !options.resumeLatest && strings.TrimSpace(options.fork) == "" && strings.TrimSpace(options.initSessionID) == "" && strings.TrimSpace(options.callingSessionID) == "" {
		applyOpenLastModel(&resolved)
	}
	if key := strings.TrimSpace(options.apiKey); key != "" && config.HasProviderProfile(resolved.Provider) {
		resolved.Provider.APIKey = key
	}
	resolved.MaxTurns = execTurnBudget(resolved)
	b.resolved = resolved
	return nil
}

func (b *runtimeBundle) buildSandbox(options *execOptions) error {
	scope, err := newRuntimeScope(b.workspaceRoot, b.resolved.Sandbox.AdditionalWriteRoots, options.addDirs)
	if err != nil {
		return err
	}
	b.scope = scope
	for _, tool := range tools.CoreToolsScoped(b.workspaceRoot, scope) {
		b.registry.Register(tool)
	}
	engine, err := buildExecSandboxEngineWithView(b.workspaceRoot, b.resolved, b.deps.sandboxView(), scope)
	if err != nil {
		return err
	}
	b.engine = engine
	emitSandboxUnavailableWarning(b.stderr, b.resolved.Sandbox.Enabled == nil || *b.resolved.Sandbox.Enabled, engine.Backend())
	emitSandboxSetupPendingWarning(b.stderr, b.resolved.Sandbox.Enabled == nil || *b.resolved.Sandbox.Enabled, engine.Backend(), runtime.GOOS)
	notice, err := engine.ConsumeGrantMigrationNotice()
	if err != nil {
		return fmt.Errorf("migrate sandbox grants: %s", err.Error())
	}
	if notice != "" {
		_, _ = fmt.Fprintln(b.stderr, "[qg] "+notice)
	}
	b.runner.SetPreparer(engine)
	return nil
}

func (b *runtimeBundle) applyPlanMode(options *execOptions) {
	if b.permissionMode == agent.PermissionModePlan {
		options.mcpServers = nil
	}
}

func (b *runtimeBundle) checkRunServerNames(options *execOptions) error {
	return checkExecMCPServerNamesForWorkspaceWithView(b.workspaceRoot, b.trustRoot, b.deps.mcpView(), options.mcpServers)
}

func (b *runtimeBundle) registerConfiguredMCP(options *execOptions) error {
	if b.permissionMode == agent.PermissionModePlan {
		return nil
	}
	reg, err := registerSplitMCPToolsForWorkspaceWithOptionsView(
		context.Background(),
		b.workspaceRoot,
		b.registry,
		b.deps.mcpView(),
		execMCPAutonomy(*options),
		b.trustRoot,
		mcp.RegisterOptions{Execution: b.runner},
		b.deps.mcpView().registerMCPTools,
		func() {
			registerToolSearchIfEligible(b.registry, b.resolved.Tools.DeferThreshold, b.permissionMode, nil, nil)
		},
		true,
	)
	if err != nil {
		closeMCPRuntime(b.stderr, reg.Critical)
		if reg.Optional != nil {
			closeMCPRuntime(b.stderr, reg.Optional)
		}
		return err
	}
	b.configuredMCP = reg.Critical
	b.configuredSkip = reg.Skip
	b.optionalMCPRun = reg.Optional
	return nil
}

func (b *runtimeBundle) activateExtensions(options *execOptions) {
	b.plugins = activatePluginsWithView(b.workspaceRoot, b.registry, b.deps.pluginView(), b.stderr, options.outputFormat, b.trustRoot, b.runner)
	registerLocalControlTools(b.registry, b.workspaceRoot, b.resolved.LocalControl)
}

func (b *runtimeBundle) validateFilters(options *execOptions) error {
	if err := validateExecToolFilterConflicts(*options); err != nil {
		return err
	}
	return validateExecToolFilters(withoutExecMCPToolNames(*options, options.mcpServers), b.registry)
}

func (b *runtimeBundle) connectRunServers(options *execOptions, stdout io.Writer, stderr io.Writer) int {
	if len(options.mcpServers) == 0 {
		return exitSuccess
	}
	var notConnected map[string]config.MCPServerConfig
	var err error
	b.runMCP, notConnected, err = registerExecMCPServersWithView(context.Background(), b.registry, b.deps.mcpView(), stderr, b.permissionMode, execMCPAutonomy(*options), b.workspaceRoot, b.runner, options.mcpServers, options.enabledTools)
	if err != nil {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "mcp_error", err.Error())
	}
	if err := validateExecToolFilters(withoutExecMCPToolNames(*options, notConnected), b.registry); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	return exitSuccess
}

func (b *runtimeBundle) combinedMCP() mcpToolRuntime {
	runtimes := []mcpToolRuntime{b.configuredMCP}
	if b.optionalMCPRun != nil {
		runtimes = append(runtimes, b.optionalMCPRun)
	}
	if b.runMCP != nil {
		runtimes = append(runtimes, b.runMCP)
	}
	if len(runtimes) == 1 {
		return runtimes[0]
	}
	return execMCPRuntimes(runtimes)
}

func (b *runtimeBundle) buildProvider() error {
	provider, err := buildProviderWithView(b.resolved, b.deps.providerView())
	if err != nil {
		return err
	}
	b.provider = provider
	return nil
}

func (b *runtimeBundle) shutdown() {
	if b == nil {
		return
	}
	if b.runMCP != nil {
		closeMCPRuntime(b.stderr, b.runMCP)
	}
	if b.configuredMCP != nil {
		closeMCPRuntime(b.stderr, b.configuredMCP)
	}
	if b.optionalMCPRun != nil {
		closeMCPRuntime(b.stderr, b.optionalMCPRun)
	}
	if b.specialist != nil {
		closeSpecialistRuntime(b.stderr, b.specialist)
	}
	if b.provider != nil {
		closeProvider(b.stderr, b.provider)
	}
	if b.worktreeLock {
		worktree := b.deps.worktreeView()
		if releaseErr := worktree.releaseWorktree(context.Background(), worktrees.Options{Cwd: b.trustRoot}, b.worktreePath); releaseErr != nil {
			_, _ = fmt.Fprintf(b.stderr, "qg: failed to release worktree lock on %s: %s\n", redactCLIString(b.worktreePath), redactCLIString(releaseErr.Error()))
		}
	}
}
