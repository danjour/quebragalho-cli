package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/accountswitch"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/errhint"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/imageinput"
	"github.com/quebragalho-dev/quebragalho-cli/internal/jsonschema"
	"github.com/quebragalho-dev/quebragalho-cli/internal/lsp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/notify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
)

const (
	exitSuccess     = 0
	exitCrash       = 1
	exitUsage       = 2
	exitProvider    = 3
	exitIncomplete  = streamjson.IncompleteExitCode
	exitInterrupted = 130
)

const defaultExecMaxTurns = config.MaxTurnsCeiling

type execOutputFormat string
type execInputFormat string

const (
	execOutputText       execOutputFormat = "text"
	execOutputJSON       execOutputFormat = "json"
	execOutputStreamJSON execOutputFormat = "stream-json"
	execInputText        execInputFormat  = "text"
	execInputStreamJSON  execInputFormat  = "stream-json"
)

type execOptions struct {
	promptParts             []string
	file                    string
	imagePaths              []string
	mode                    string
	model                   string
	apiKey                  string
	apiKeyStdin             bool
	apiKeyFromArgv          bool
	modelProfile            string
	reasoningEffort         string
	useSpec                 bool
	specModel               string
	specReasoningEffort     string
	plan                    bool
	maxTurns                int
	timeout                 time.Duration
	maxBudgetUSD            float64
	maxBudgetBRL            float64
	cwd                     string
	inputFormat             execInputFormat
	outputFormat            execOutputFormat
	autonomy                string
	enabledTools            []string
	disabledTools           []string
	listTools               bool
	resume                  string
	resumeLatest            bool
	fork                    string
	callingSessionID        string
	callingToolUseID        string
	tag                     string
	depth                   int
	sessionTitle            string
	initSessionID           string
	worktree                bool
	worktreeName            string
	worktreeDir             string
	skipPermissionsUnsafe   bool
	permissionMode          string
	permissionJudge         bool
	subagentAutoApprove     bool
	allowEscalation         bool
	selfCorrect             bool
	megaBrain               bool
	notifyMode              string
	noNotify                bool
	noCompletionGate        bool
	addDirs                 []string
	mcpConfigs              []string
	mcpServers              map[string]config.MCPServerConfig
	tracePath               string
	jsonSchema              string
	jsonSchemaFile          string
	systemPrompt            string
	systemPromptFile        string
	appendSystemPrompts     []string
	appendSystemPromptFiles []string
}

type execUsageError struct {
	message string
}

func (err execUsageError) Error() string {
	return err.message
}

func acquireExecPresenceLock(options execOptions, store *sessions.Store) (*sessions.SessionLock, string, error) {
	if store == nil {
		store = sessions.NewStore(sessions.StoreOptions{})
	}
	var sessionID string
	switch {
	case options.resume != "":
		sessionID = strings.TrimSpace(options.resume)
	case options.resumeLatest:
		latest, err := store.LatestResumable()
		if err != nil {
			return nil, "", err
		}
		if latest == nil {
			return nil, "", nil
		}
		sessionID = latest.SessionID
	default:
		return nil, "", nil
	}
	if sessionID == "" {
		return nil, "", nil
	}
	lock, err := store.TryAcquireSessionLock(sessionID)
	return lock, sessionID, err
}

func runExec(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseExecArgs(args)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	if help {
		if err := writeExecHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if options.apiKeyFromArgv {
		warnAPIKeyArgv(stderr)
	}

	if err := applyExecMode(&options); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	if options.apiKeyStdin {
		key, readErr := readAPIKeyStdin(deps.stdin, stderr)
		if readErr != nil {
			return writeExecFormatUsageError(stdout, stderr, options.outputFormat, readErr.Error())
		}
		options.apiKey = key
	}
	// Per-run MCP servers are read before any worktree or sandbox exists, so a
	// malformed --mcp-config / QG_MCP_SERVERS stops the run with nothing created.
	mcpServersEnv := execGetenv(deps)(execMCPServersEnv)
	// The servers are now in memory; leaving the variable set would hand them
	// to every shell command, hook, stdio server and nested qg exec of the run.
	_ = os.Unsetenv(execMCPServersEnv)
	options.mcpServers, err = loadExecMCPServers(options.mcpConfigs, mcpServersEnv, os.ReadFile)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	outputSchema, err := resolveExecJSONSchema(options, deps)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	bundle := newRuntimeBundle(deps, stderr)
	defer bundle.shutdown()
	if err := bundle.prepareWorkspace(&options); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	workspaceRoot := bundle.workspaceRoot
	trustRoot := bundle.trustRoot
	systemPrompt, appendSystemPrompt, err := resolveExecSystemPrompts(options, workspaceRoot)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	bundle.buildRegistry(&options)
	if err := bundle.resolvePermissionMode(&options); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	permissionMode := bundle.permissionMode
	registry := bundle.registry
	executionRunner := bundle.runner
	modelRegistry := bundle.modelRegistry

	overrides := config.Overrides{}
	if options.maxTurns > 0 {
		overrides.MaxTurns = options.maxTurns
	}
	if err := bundle.loadConfig(&options, overrides); err != nil {
		sessionStore := bundle.sessionStore
		if !options.listTools {
			if preflightErr := preflightExecSessionWithStore(options, sessionStore); preflightErr != nil {
				return writeExecFormatUsageError(stdout, stderr, options.outputFormat, preflightErr.Error())
			}
			if _, _, promptErr := resolveExecPrompt(options, workspaceRoot, deps.stdin); promptErr != nil {
				return writeExecFormatUsageError(stdout, stderr, options.outputFormat, promptErr.Error())
			}
		}
		return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", err.Error())
	}
	resolved := bundle.resolved
	if shouldRegisterExecSpecialistTools(options) {
		bundle.specialist, err = registerSpecialistTools(registry, workspaceRoot, resolved.Swarm.MaxTeamSize, deps)
		if err != nil {
			return writeExecProviderError(stdout, stderr, options.outputFormat, "specialist_error", err.Error())
		}
	}
	specialistRuntime := bundle.specialist
	sessionStore := bundle.sessionStore
	if err := bundle.buildSandbox(&options); err != nil {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "sandbox_error", err.Error())
	}
	sandboxEngine := bundle.engine
	bundle.applyPlanMode(&options)
	if err := bundle.checkRunServerNames(&options); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	if err := bundle.registerConfiguredMCP(&options); err != nil {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "mcp_error", err.Error())
	}
	mcpRuntime := bundle.configuredMCP
	mcpSkip := bundle.configuredSkip
	bundle.activateExtensions(&options)
	pluginActivation := bundle.plugins
	if err := bundle.validateFilters(&options); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	connectRunMCPServers := func() int {
		if code := bundle.connectRunServers(&options, stdout, stderr); code != exitSuccess {
			mcpRuntime = bundle.combinedMCP()
			return code
		}
		mcpRuntime = bundle.combinedMCP()
		return exitSuccess
	}
	if options.listTools {
		if code := connectRunMCPServers(); code != exitSuccess {
			return code
		}
		if options.outputFormat == execOutputStreamJSON {
			return writeExecStreamJSONFinal(stdout, workspaceRoot, execRunMetadata{}, permissionMode, formatExecToolList(registry, options, permissionMode), exitSuccess)
		}
		if options.outputFormat == execOutputJSON {
			if err := writeExecToolListJSON(stdout, registry, options, permissionMode); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if err := writeExecToolList(stdout, registry, options, permissionMode); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if err := preflightExecSessionWithStore(options, sessionStore); err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	presenceLock, lockedSessionID, presenceErr := acquireExecPresenceLock(options, sessionStore)
	if presenceErr != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, presenceErr.Error())
	}
	if presenceLock != nil {
		defer presenceLock.Release()
		if options.resumeLatest && lockedSessionID != "" {
			options.resume = lockedSessionID
			options.resumeLatest = false
		}
	}
	applyExecSessionProviderAccount(options, sessionStore, &resolved.Provider)
	bundle.resolved.Provider.Account = resolved.Provider.Account

	prompt, streamImages, err := resolveExecPrompt(options, workspaceRoot, deps.stdin)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	sessionTitle := execSessionTitle(options, prompt)

	if !config.HasProviderProfile(resolved.Provider) || resolved.ProviderSynthesizedFromModelOverride {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", "No provider configured. Set "+providercatalog.KeyEnvHint+" in your environment or run `qg login`, then run `qg setup qg` (see `qg setup --help`), or add .qg/config.json.")
	}
	modelDiscovery := &execModelDiscovery{profile: resolved.Provider}
	images, err := resolveExecImages(options.imagePaths, workspaceRoot)
	if err != nil {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
	}
	images = append(images, streamImages...)
	if len(images) > 0 {
		vision := false
		if entry, known := modelRegistry.Resolve(resolved.Provider.Model); known {
			vision = entry.Supports(modelregistry.ModelCapabilityVision)
		} else {
			vision = providermodeldiscovery.SupportsVision(modelRegistry, resolved.Provider.Model, modelDiscovery.ensure(context.Background()))
		}
		if !vision {
			if _, err := fmt.Fprintf(stderr, "Model %s does not support image input; ignoring %d image(s).\n", resolved.Provider.Model, len(images)); err != nil {
				return exitCrash
			}
			images = nil
		}
	}
	runReasoningEffort := options.reasoningEffort
	if options.useSpec && options.specReasoningEffort != "" {
		runReasoningEffort = options.specReasoningEffort
	}
	forwardEffort, effortNotice := resolveExecReasoningEffort(context.Background(), modelRegistry, resolved.Provider, runReasoningEffort, modelDiscovery)
	if effortNotice != "" {
		if _, err := fmt.Fprintln(stderr, effortNotice); err != nil {
			return exitCrash
		}
	}
	if err := bundle.buildProvider(); err != nil {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", err.Error())
	}
	provider := bundle.provider

	autoThreshold := resolved.Preferences.AccountAutoSwitchThreshold()
	autoCatalogID := strings.TrimSpace(resolved.Provider.CatalogID)
	var autoProbe accountswitch.Probe
	autoTried := map[string]bool{}
	var precheckWarnings []string
	autoProbation := false
	autoProbationPreventive := false
	autoProbationFallbackDone := false
	autoProbationPrev := ""
	autoProbationPrevName := ""
	autoProbationCandidate := ""
	autoProbationCandidateName := ""
	autoProbationLimit := ""
	if autoThreshold != 0 && agentaccounts.Supported(autoCatalogID) && deps.newProvider != nil {
		autoProbe = accountswitch.ProbeFor(autoCatalogID, resolved.Provider.AgentAuthMethod, resolved.Provider.Model)
		hit, reached, probeErr := accountswitch.CurrentReached(context.Background(), autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe)
		if probeErr != nil {
			precheckWarnings = append(precheckWarnings, fmt.Sprintf("pré-checagem de conta falhou: %v", probeErr))
		} else if reached {
			chosen, found, earliest := accountswitch.NextExcluding(context.Background(), autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(nil, resolved.Provider.Account))
			if !found && accountswitch.PreventiveHit(hit, autoThreshold) {
				precheckWarnings = append(precheckWarnings, execPreventiveNoAccountText(autoCatalogID, resolved.Provider.Account))
			}
			if !found && !accountswitch.PreventiveHit(hit, autoThreshold) {
				reset := hit.ResetsAt
				if !earliest.IsZero() && (reset.IsZero() || earliest.Before(reset)) {
					reset = earliest
				}
				return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", execAutoNoAccountText(accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account), reset))
			}
			if found {
				prevAccount := resolved.Provider.Account
				switched := resolved.Provider
				if agentaccounts.IsSistema(chosen.ID) {
					switched.Account = ""
				} else {
					switched.Account = chosen.ID
				}
				oldName := accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account)
				chosenName := strings.TrimSpace(chosen.Name)
				if chosenName == "" {
					chosenName = chosen.ID
				}
				nextProvider, switchErr := deps.newProvider(switched)
				if switchErr != nil {
					return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", fmt.Sprintf("trocar de conta para %s: %v", chosenName, switchErr))
				}
				if nextProvider == nil {
					return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", fmt.Sprintf("trocar de conta para %s: provedor não retornado", chosenName))
				}
				oldProvider := provider
				resolved.Provider = switched
				provider = nextProvider
				bundle.provider = nextProvider
				autoTried = accountswitch.MarkTried(nil, chosen.ID, chosen.Name)
				autoProbation = true
				autoProbationPreventive = accountswitch.PreventiveHit(hit, autoThreshold)
				autoProbationPrev = prevAccount
				autoProbationPrevName = oldName
				autoProbationCandidate = chosen.ID
				autoProbationCandidateName = chosenName
				if !autoProbationPreventive {
					autoProbationLimit = execAutoNoAccountText(oldName, hit.ResetsAt)
				}
				closeProvider(stderr, oldProvider)
				precheckWarnings = append(precheckWarnings, fmt.Sprintf("conta trocada: %s → %s (limite atingido)", oldName, chosenName))
			}
		}
	}

	currentModel := resolved.Provider.Model
	turnSessions, _ := providers.OptimizedTurnSessions(resolved.Provider, provider, providers.Options{})
	var modelSwitcher func(context.Context, string) (agent.Provider, error)
	var modelSessionSwitcher func(context.Context, string) (qgruntime.TurnSessionProvider, error)
	if options.allowEscalation {
		modelSwitcher, modelSessionSwitcher = providers.EscalationSwitchers(
			resolved.Provider, provider, deps.newProvider,
			func(modelID string) { currentModel = modelID },
		)
	}

	runMetadata, err := resolveExecRunMetadata(resolved.Provider)
	if err != nil {
		return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", err.Error())
	}
	notifier := notify.New(stderr, notify.Config{
		Mode:      notify.Mode(strings.TrimSpace(execNotifyMode(options, resolved))),
		FocusMode: notify.FocusAlways,
	})
	notify.MaybeAddWebhookSink(notifier, os.Getenv, func(format string, args ...any) {
		fmt.Fprintf(stderr, "[notify] "+format+"\n", args...)
	})
	if options.useSpec && resolveTracePath(options) != "" {
		return writeExecFormatUsageError(stdout, stderr, options.outputFormat, "--trace / QG_TRACE are not supported for spec-draft runs")
	}
	if code := connectRunMCPServers(); code != exitSuccess {
		return code
	}
	effectiveDeferThreshold := resolved.Tools.DeferThreshold
	if toolListContains(options.disabledTools, tools.ToolSearchToolName) {
		effectiveDeferThreshold = 0
	}
	registerToolSearchIfEligible(registry, effectiveDeferThreshold, permissionMode, options.enabledTools, options.disabledTools)
	if options.useSpec {
		return runExecSpecDraft(execSpecDraftRun{
			options:            options,
			stdout:             stdout,
			stderr:             stderr,
			deps:               deps,
			workspaceRoot:      workspaceRoot,
			trustRoot:          trustRoot,
			mcpSkip:            mcpSkip,
			mcpRuntime:         mcpRuntime,
			registry:           registry,
			modelRegistry:      modelRegistry,
			modelDiscovery:     modelDiscovery,
			resolved:           resolved,
			runMetadata:        runMetadata,
			provider:           provider,
			sandboxEngine:      sandboxEngine,
			prompt:             prompt,
			systemPrompt:       systemPrompt,
			appendSystemPrompt: appendSystemPrompt,
			sessionTitle:       sessionTitle,
			images:             images,
			reasoningEffort:    forwardEffort,
			specPermissionMode: permissionMode,
			notifier:           notifier,
			precheckWarnings:   precheckWarnings,
		})
	}

	preparedSession := sessions.PreparedExec{}
	var resumeMessages []qgruntime.Message
	var resumeLoadedTools []string
	if shouldUseExecSession(options) {
		preparedSession, err = sessions.PrepareExec(sessions.PrepareExecOptions{
			Store:            sessionStore,
			SessionID:        options.initSessionID,
			Title:            sessionTitle,
			Cwd:              workspaceRoot,
			ModelID:          resolved.Provider.Model,
			Provider:         runMetadata.Provider,
			ProviderName:     resolved.Provider.Name,
			Tag:              options.tag,
			Depth:            options.depth,
			CallingSessionID: options.callingSessionID,
			CallingToolUseID: options.callingToolUseID,
			AgentName:        specialistAgentName(options.sessionTitle),
			TaskID:           options.initSessionID,
			Resume:           options.resume,
			ResumeLatest:     options.resumeLatest,
			Fork:             options.fork,
		})
		if err != nil {
			return writeExecFormatUsageError(stdout, stderr, options.outputFormat, err.Error())
		}
		if preparedSession.Mode == sessions.ModeResume {
			var exactResume bool
			resumeMessages, resumeLoadedTools, exactResume = sessions.LoadResumeContinuation(
				preparedSession,
				resolved.Provider.Model,
				resolved.Provider.Name,
				"",
			)
			if exactResume && len(resumeMessages) > 0 && preparedSession.Store != nil {
				if added, backfillErr := preparedSession.Store.BackfillOrphanResults(preparedSession.Session.SessionID, &sessions.ContinuationSnapshot{
					SessionID: preparedSession.Session.SessionID,
					ModelID:   resolved.Provider.Model,
					Messages:  resumeMessages,
				}); backfillErr == nil && added > 0 {
					if refreshed, getErr := preparedSession.Store.Get(preparedSession.Session.SessionID); getErr == nil && refreshed != nil {
						preparedSession.Session = *refreshed
					}
					if rehydrated, readErr := preparedSession.Store.ReadRehydratedEvents(preparedSession.Session.SessionID); readErr == nil {
						preparedSession.ContextEvents = rehydrated
					}
				}
			}
		}
	}
	runID, err := streamjson.CreateRunID(time.Now())
	if err != nil {
		return writeAppError(stderr, "failed to create run id: "+err.Error(), exitCrash)
	}
	tracePath := resolveTracePath(options)
	var traceRecorder *trace.Recorder
	var traceSnapshot *trace.TurnTrace
	if tracePath != "" {
		traceRecorder = trace.NewRecorder(preparedSession.Session.SessionID, runID, "")
		defer func() {
			if err := writeTraceSnapshot(traceSnapshot, tracePath, stderr); err != nil {
				fmt.Fprintf(stderr, "[qg] failed to write trace: %s\n", err)
			}
		}()
	}
	writer := execEventWriter{
		stdout:       stdout,
		stderr:       stderr,
		format:       options.outputFormat,
		runID:        runID,
		sessionID:    preparedSession.Session.SessionID,
		streamedText: &strings.Builder{},
		model:        currentModel,
	}
	if options.outputFormat == execOutputStreamJSON {
		writer.pricing = startExecPricing(context.Background(), resolved.Provider, modelDiscovery)
	}
	writer.runStart(workspaceRoot, runMetadata, permissionMode)
	if writer.err != nil {
		return exitCrash
	}
	if permissionMode == agent.PermissionModeUnsafe {
		reason := "--auto high"
		switch {
		case options.skipPermissionsUnsafe:
			reason = "--dangerously-skip-permissions"
		case strings.EqualFold(strings.TrimSpace(options.permissionMode), "unsafe"),
			strings.EqualFold(strings.TrimSpace(options.permissionMode), "high"):
			reason = "--permission-mode unsafe"
		}
		writer.warning(fmt.Sprintf("Unsafe permissions are active for this run because %s was passed.", reason))
		if writer.err != nil {
			return exitCrash
		}
	}

	for _, warning := range precheckWarnings {
		writer.warning(warning)
	}
	if writer.err != nil {
		return exitCrash
	}

	sessionRecorder := newExecSessionRecorder(preparedSession)
	defer sessionRecorder.warnIfRecordingFailed(stderr, options.outputFormat)
	sessionRecorder.append(sessions.EventMessage, map[string]any{
		"role":    "user",
		"content": prompt,
	})

	runCtx, stopSignals := signalContext()
	defer stopSignals()
	timeoutCtx := runCtx
	if options.timeout > 0 {
		var cancelTimeout context.CancelFunc
		timeoutCtx, cancelTimeout = context.WithTimeout(runCtx, options.timeout)
		defer cancelTimeout()
	}
	execCtx := timeoutCtx
	var cancelBudget context.CancelCauseFunc
	var budgetTracker *execBudgetTracker
	if options.maxBudgetUSD > 0 || options.maxBudgetBRL > 0 {
		execCtx, cancelBudget = context.WithCancelCause(timeoutCtx)
		defer cancelBudget(nil)
		budgetPricing := startExecBudgetPricing(timeoutCtx, resolved.Provider, modelDiscovery)
		budgetTracker = newExecBudgetTracker(options.maxBudgetUSD, options.maxBudgetBRL, budgetPricing)
	}
	selfCorrector, fileDiagnostics, fileKnownClean, lspShutdown := newExecSelfCorrector(options, workspaceRoot)
	defer lspShutdown()
	fileTracker := tools.NewFileTracker()
	scratchBaseline := scratchFileSnapshot(workspaceRoot)
	emitScratchWarning := func() {
		if notice := scratchFileWarning(workspaceRoot, scratchBaseline); notice != "" {
			writer.warning(notice)
		}
	}
	hookDispatcher, hookSkip := newHookDispatcherWithExtra(workspaceRoot, pluginActivation.hooks, trustRoot, executionRunner)
	emitTrustNotice(stderr, hookSkip, pluginActivation.trustSkip, mcpSkip)
	var autoAttemptText strings.Builder
	var autoAttemptTextCurrent strings.Builder
	var autoAttemptToolText strings.Builder
	autoAttemptTools := 0
	autoClientTools := 0
	agentOptions := agent.Options{
		MaxTurns:             resolved.MaxTurns,
		BetweenTurns:         mcpBetweenTurns(mcpRuntime),
		ContextWindow:        resolveAgentContextWindow(execCtx, modelRegistry, resolved.Provider, modelDiscovery),
		AutoCompactLimit:     resolved.Preferences.AutoCompactLimit,
		DeferThreshold:       effectiveDeferThreshold,
		Specialists:          specialistRuntime.specialistInfos(),
		Skills:               pluginActivation.skillInfos(deps.skillsDir()),
		SessionID:            preparedSession.Session.SessionID,
		CallingSessionID:     options.callingSessionID,
		CallingToolUseID:     options.callingToolUseID,
		Tag:                  options.tag,
		Depth:                options.depth,
		SessionTitle:         sessionTitle,
		ProviderName:         resolved.Provider.Name,
		Model:                resolved.Provider.Model,
		ModelRoles:           config.CloneModelRoles(resolved.Preferences.Roles),
		ModelSwitcher:        modelSwitcher,
		TurnSessionProvider:  turnSessions,
		ModelSessionSwitcher: modelSessionSwitcher,
		Summarizer:           summarizerFactory(resolved, deps.newProvider),
		ContextWindowFor: func(modelID string) int {
			return modelregistry.AgentContextWindow(modelContextWindow(modelRegistry, modelID))
		},
		ReasoningEffort:         forwardEffort,
		Trace:                   traceRecorder,
		Cwd:                     workspaceRoot,
		SystemPrompt:            systemPrompt,
		AppendSystemPrompt:      appendSystemPrompt,
		Images:                  images,
		Registry:                registry,
		PermissionMode:          permissionMode,
		Autonomy:                options.autonomy,
		SelfCorrect:             selfCorrector,
		FileDiagnostics:         fileDiagnostics,
		FileKnownClean:          fileKnownClean,
		RequireCompletionSignal: !options.noCompletionGate,
		OutputSchema:            outputSchema,
		Sandbox:                 sandboxEngine,
		PermissionJudge:         execPermissionJudge(options, resolved),
		FileTracker:             fileTracker,
		Hooks:                   hookDispatcher,
		EnabledTools:            options.enabledTools,
		DisabledTools:           options.disabledTools,
		OnText: func(delta string) {
			autoAttemptText.WriteString(delta)
			autoAttemptTextCurrent.WriteString(delta)
			if outputSchema == "" || options.outputFormat != execOutputText {
				writer.text(delta)
			}
		},
		OnReasoning: func(delta string) {
			if strings.HasPrefix(delta, "→") {
				autoAttemptToolText.WriteString(delta)
			}
			writer.reasoning(delta)
		},
		OnToolCall: func(call agent.ToolCall) {
			autoAttemptTools++
			autoAttemptToolText.WriteString(call.Name + "\n")
			writer.toolCall(call, registry)
			sessionRecorder.append(sessions.EventToolCall, sessions.ToolCallPayload(call.ID, call.Name, call.Arguments))
			if checkpoint, ok := sessionRecorder.captureCheckpoint(workspaceRoot, call); ok {
				writer.checkpoint(checkpoint)
			}
		},
		OnPermission: func(event agent.PermissionEvent) {
			writer.permission(event)
			sessionRecorder.append(sessions.PermissionEventType(string(event.Action)), sessions.PermissionPayload(event.SessionPayloadInput()))
		},
		OnToolResult: func(result agent.ToolResult) {
			writer.toolResult(result)
			sessionRecorder.append(sessions.EventToolResult, sessions.ToolResultPayload(sessions.ToolResultPayloadInput{
				ToolCallID:      result.ToolCallID,
				Name:            result.Name,
				Status:          string(result.Status),
				Output:          result.Output,
				Meta:            result.Meta,
				Truncated:       result.Truncated,
				RecordTruncated: true,
				Redacted:        result.Redacted,
				ChangedFiles:    result.ChangedFiles,
			}))
		},
		OnUsage: func(u agent.Usage) {
			writer.model = currentModel
			writer.usage(u)
			payload := sessions.UsagePayload(u)
			modelForUsage := currentModel
			if u.PermissionJudge && u.ModelID != "" {
				payload["model"] = u.ModelID
				modelForUsage = u.ModelID
			} else if options.allowEscalation {
				payload["model"] = currentModel
			}
			sessionRecorder.append(sessions.EventUsage, payload)
			if budgetErr := budgetTracker.record(modelForUsage, u); budgetErr != nil && cancelBudget != nil {
				cancelBudget(budgetErr)
			}
		},
	}
	if options.subagentAutoApprove && resolved.Sandbox.Enabled != nil && !*resolved.Sandbox.Enabled {
		agentOptions.OnPermissionRequest = func(ctx context.Context, request agent.PermissionRequest) (agent.PermissionDecision, error) {
			return subagentAutoApproveRequestInWorkspace(ctx, request, workspaceRoot)
		}
	}
	agentPrompt := prompt
	persistContinuation := preparedSession.Store != nil &&
		preparedSession.Session.SessionID != "" &&
		preparedSession.Session.CanResumeExec(options.tag, options.callingSessionID)
	switch preparedSession.Mode {
	case sessions.ModeFork:
		agentPrompt = sessions.FormatExecPrompt(prompt, preparedSession)
		persistContinuation = false
	case sessions.ModeResume:
		if len(resumeMessages) > 0 {
			candidate := agentOptions
			candidate.Continuation = resumeMessages
			candidate.LoadedDeferredTools = resumeLoadedTools
			if agent.ContinuationFitsContext(prompt, candidate) {
				agentOptions.Continuation = resumeMessages
				agentOptions.LoadedDeferredTools = resumeLoadedTools
			} else {
				agentPrompt = sessions.FormatExecPrompt(prompt, preparedSession)
				persistContinuation = false
			}
		} else {
			agentPrompt = sessions.FormatExecPrompt(prompt, preparedSession)
			persistContinuation = agentPrompt == prompt && persistContinuation
		}
	}
	if persistContinuation {
		agentOptions.OnStepMessages = func(messages []qgruntime.Message, loaded []string) {
			sessionRecorder.saveContinuation(currentModel, resolved.Provider.Name, forwardEffort, messages, loaded)
		}
	}
	if autoProbe != nil {
		previousOnStepMessages := agentOptions.OnStepMessages
		agentOptions.OnStepMessages = func(messages []qgruntime.Message, loaded []string) {
			if previousOnStepMessages != nil {
				previousOnStepMessages(messages, loaded)
			}
			autoAttemptTextCurrent.Reset()
			autoAttemptToolText.Reset()
		}
	}
	var result agent.Result
	autoMergedPartial := ""
	autoHadProgress := false
	var autoContinuation []qgruntime.Message
	var autoContinuationLoaded []string
	attemptPrompt := agentPrompt
	attemptOptions := agentOptions
	for {
		autoAttemptText.Reset()
		autoAttemptTextCurrent.Reset()
		autoAttemptToolText.Reset()
		autoAttemptTools = 0
		autoClientTools = 0
		clientToolsBefore := execClientToolEvents(provider)
		result, err = agent.Run(execCtx, attemptPrompt, provider, attemptOptions)
		clientToolsDelta := execClientToolEvents(provider) - clientToolsBefore
		if clientToolsDelta < 0 {
			clientToolsDelta = 0
		}
		if err == nil {
			// With a schema the answer is already a complete validated document.
			if autoMergedPartial != "" && outputSchema == "" {
				result.FinalAnswer = accountswitch.ConcatVisible(autoMergedPartial, result.FinalAnswer)
			}
			break
		}
		partialTotal := strings.TrimRight(autoAttemptText.String(), "\n")
		partial := strings.TrimRight(autoAttemptTextCurrent.String(), "\n")
		clientTools := autoClientTools
		if clientToolsDelta > clientTools {
			clientTools = clientToolsDelta
		}
		attemptTools := autoAttemptTools + clientTools
		attemptToolText := strings.TrimSpace(autoAttemptToolText.String())
		if autoProbation && !autoProbationFallbackDone && autoThreshold != 0 && autoProbe != nil && execCtx.Err() == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && !acpagent.IsUsageLimitText(err.Error()) && partialTotal == "" && attemptTools == 0 && attemptToolText == "" {
			autoProbation = false
			autoProbationFallbackDone = true
			autoTried = accountswitch.MarkTried(autoTried, autoProbationCandidate, autoProbationCandidateName)
			if autoProbationPreventive {
				prevProfile := resolved.Provider
				if agentaccounts.IsSistema(autoProbationPrev) || strings.TrimSpace(autoProbationPrev) == "" {
					prevProfile.Account = ""
				} else {
					prevProfile.Account = autoProbationPrev
				}
				nextProvider, switchErr := deps.newProvider(prevProfile)
				if switchErr != nil || nextProvider == nil {
					if switchErr != nil {
						err = fmt.Errorf("trocar de conta para %s: %w", autoProbationPrevName, switchErr)
					} else {
						err = fmt.Errorf("trocar de conta para %s: provedor não retornado", autoProbationPrevName)
					}
					break
				}
				oldProvider := provider
				resolved.Provider = prevProfile
				provider = nextProvider
				bundle.provider = nextProvider
				if options.allowEscalation {
					modelSwitcher, modelSessionSwitcher = providers.EscalationSwitchers(resolved.Provider, provider, deps.newProvider, func(modelID string) { currentModel = modelID })
					agentOptions.ModelSwitcher = modelSwitcher
					agentOptions.ModelSessionSwitcher = modelSessionSwitcher
					attemptOptions.ModelSwitcher = modelSwitcher
					attemptOptions.ModelSessionSwitcher = modelSessionSwitcher
				}
				agentOptions.Summarizer = summarizerFactory(resolved, deps.newProvider)
				attemptOptions.Summarizer = agentOptions.Summarizer
				closeProvider(stderr, oldProvider)
				writer.warning(i18n.T(i18n.FinalAccountCandidateFailedBack, autoProbationCandidateName, autoProbationPrevName))
				if writer.err != nil {
					break
				}
				continue
			}
			chosen, found, _ := accountswitch.NextExcluding(runCtx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(autoTried, resolved.Provider.Account, autoProbationPrev))
			if !found {
				writer.warning(i18n.T(i18n.FinalAccountCandidateFailed, autoProbationCandidateName))
				if autoProbationLimit != "" {
					err = fmt.Errorf("%s", autoProbationLimit)
				}
				break
			}
			switched := resolved.Provider
			if agentaccounts.IsSistema(chosen.ID) {
				switched.Account = ""
			} else {
				switched.Account = chosen.ID
			}
			chosenName := strings.TrimSpace(chosen.Name)
			if chosenName == "" {
				chosenName = chosen.ID
			}
			nextProvider, switchErr := deps.newProvider(switched)
			if switchErr != nil || nextProvider == nil {
				if switchErr != nil {
					err = fmt.Errorf("trocar de conta para %s: %w", chosenName, switchErr)
				} else {
					err = fmt.Errorf("trocar de conta para %s: provedor não retornado", chosenName)
				}
				break
			}
			oldProvider := provider
			resolved.Provider = switched
			provider = nextProvider
			bundle.provider = nextProvider
			autoTried = accountswitch.MarkTried(autoTried, chosen.ID, chosen.Name)
			if options.allowEscalation {
				modelSwitcher, modelSessionSwitcher = providers.EscalationSwitchers(resolved.Provider, provider, deps.newProvider, func(modelID string) { currentModel = modelID })
				agentOptions.ModelSwitcher = modelSwitcher
				agentOptions.ModelSessionSwitcher = modelSessionSwitcher
				attemptOptions.ModelSwitcher = modelSwitcher
				attemptOptions.ModelSessionSwitcher = modelSessionSwitcher
			}
			agentOptions.Summarizer = summarizerFactory(resolved, deps.newProvider)
			attemptOptions.Summarizer = agentOptions.Summarizer
			closeProvider(stderr, oldProvider)
			writer.warning(i18n.T(i18n.FinalAccountCandidateSkipped, autoProbationCandidateName, chosenName))
			if writer.err != nil {
				break
			}
			continue
		}
		if autoThreshold == 0 || autoProbe == nil || execCtx.Err() != nil || !acpagent.IsUsageLimitText(err.Error()) {
			break
		}
		chosen, found, earliest := accountswitch.NextExcluding(runCtx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(autoTried, resolved.Provider.Account))
		if !found {
			reset := earliest
			hit, reached, probeErr := accountswitch.CurrentReached(runCtx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe)
			if probeErr != nil {
				writer.warning(fmt.Sprintf("pré-checagem de conta falhou: %v", probeErr))
			} else if reached && !hit.ResetsAt.IsZero() && (reset.IsZero() || hit.ResetsAt.Before(reset)) {
				reset = hit.ResetsAt
			}
			writer.warning(execAutoNoAccountText(accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account), reset))
			break
		}
		prevAccount := resolved.Provider.Account
		switched := resolved.Provider
		if agentaccounts.IsSistema(chosen.ID) {
			switched.Account = ""
		} else {
			switched.Account = chosen.ID
		}
		oldName := accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account)
		chosenName := strings.TrimSpace(chosen.Name)
		if chosenName == "" {
			chosenName = chosen.ID
		}
		nextProvider, switchErr := deps.newProvider(switched)
		if switchErr != nil {
			err = fmt.Errorf("trocar de conta para %s: %w", chosenName, switchErr)
			break
		}
		if nextProvider == nil {
			err = fmt.Errorf("trocar de conta para %s: provedor não retornado", chosenName)
			break
		}
		oldProvider := provider
		resolved.Provider = switched
		provider = nextProvider
		bundle.provider = nextProvider
		autoTried = accountswitch.MarkTried(autoTried, chosen.ID, chosen.Name)
		autoProbation = true
		autoProbationPreventive = false
		autoProbationPrev = prevAccount
		autoProbationPrevName = oldName
		autoProbationCandidate = chosen.ID
		autoProbationCandidateName = chosenName
		autoProbationLimit = err.Error()
		if options.allowEscalation {
			modelSwitcher, modelSessionSwitcher = providers.EscalationSwitchers(resolved.Provider, provider, deps.newProvider, func(modelID string) { currentModel = modelID })
			agentOptions.ModelSwitcher = modelSwitcher
			agentOptions.ModelSessionSwitcher = modelSessionSwitcher
		}
		agentOptions.Summarizer = summarizerFactory(resolved, deps.newProvider)
		closeProvider(stderr, oldProvider)
		writer.warning(fmt.Sprintf("conta trocada: %s → %s (limite atingido)", oldName, chosenName))
		if writer.err != nil {
			break
		}
		if partialTotal != "" {
			autoMergedPartial = accountswitch.ConcatVisible(autoMergedPartial, partialTotal)
		}
		if partialTotal != "" || attemptTools > 0 {
			autoHadProgress = true
			continuation := append([]qgruntime.Message(nil), result.Messages...)
			if len(continuation) == 0 {
				continuation = append(continuation, autoContinuation...)
				if len(autoContinuation) == 0 {
					continuation = append(continuation, agentOptions.Continuation...)
					continuation = append(continuation, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: agentPrompt})
				}
				fallbackText := partial
				if fallbackText == "" {
					fallbackText = partialTotal
				}
				if fallbackText != "" {
					continuation = append(continuation, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: fallbackText})
				}
			} else if partial != "" {
				continuation = append(continuation, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: partial})
			}
			if toolText := strings.TrimSpace(autoAttemptToolText.String()); toolText != "" {
				continuation = append(continuation, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: toolText})
			}
			autoContinuation = continuation
			autoContinuationLoaded = append([]string(nil), result.LoadedDeferredTools...)
		}
		if !autoHadProgress {
			attemptPrompt = agentPrompt
			attemptOptions = agentOptions
			continue
		}
		attemptOptions = agentOptions
		attemptOptions.Continuation = autoContinuation
		attemptOptions.LoadedDeferredTools = autoContinuationLoaded
		attemptPrompt = accountswitch.ContinueInstruction
	}
	finalizeContinuation := func() {
		if persistContinuation {
			sessionRecorder.saveContinuationFinal(currentModel, resolved.Provider.Name, forwardEffort, result.Messages, result.LoadedDeferredTools)
		} else {
			sessionRecorder.invalidateContinuation()
		}
	}
	if traceRecorder != nil {
		traceSnapshot = traceRecorder.Finish()
	}
	notifier.Notify(notify.Completion, notify.DefaultMessage(notify.Completion))
	if writer.err != nil {
		return exitCrash
	}
	var budgetErr budgetExceededError
	if errors.As(context.Cause(execCtx), &budgetErr) {
		emitScratchWarning()
		reason := budgetErr.Error()
		sessionRecorder.append(sessions.EventError, map[string]any{"message": reason})
		finalizeContinuation()
		return writeExecIncompleteError(stdout, stderr, &writer, options.outputFormat, "budget_exceeded", reason)
	}
	if options.timeout > 0 && errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) && runCtx.Err() == nil {
		emitScratchWarning()
		reason := fmt.Sprintf("Execution timed out after %s", options.timeout)
		sessionRecorder.append(sessions.EventError, map[string]any{"message": reason})
		finalizeContinuation()
		return writeExecIncompleteError(stdout, stderr, &writer, options.outputFormat, "timeout", reason)
	}
	if err != nil {
		emitScratchWarning()
		if errors.Is(err, context.Canceled) || runCtx.Err() != nil {
			sessionRecorder.append(sessions.EventError, map[string]any{"message": "interrupted"})
			finalizeContinuation()
			switch options.outputFormat {
			case execOutputStreamJSON:
				writer.errorEvent("interrupted", "run cancelled by signal", false)
				writer.runEnd("interrupted", exitInterrupted)
				if writer.err != nil {
					return exitCrash
				}
			case execOutputJSON:
				if writeErr := writeJSONLine(stdout, map[string]any{
					"type":    "error",
					"code":    "interrupted",
					"message": "run cancelled by signal",
				}); writeErr != nil {
					return exitCrash
				}
				if writeErr := writeJSONLine(stdout, map[string]any{
					"type":      "done",
					"exit_code": exitInterrupted,
				}); writeErr != nil {
					return exitCrash
				}
			default:
				fmt.Fprintln(stderr, helpText(i18n.FinalExecInterrupted))
			}
			return exitInterrupted
		}
		sessionRecorder.append(sessions.EventError, map[string]any{"message": err.Error()})
		finalizeContinuation()
		if options.outputFormat == execOutputStreamJSON {
			writer.errorEvent("provider_error", err.Error(), false)
			writer.runEnd("error", exitProvider)
			if writer.err != nil {
				return exitCrash
			}
			return exitProvider
		}
		return writeExecProviderError(stdout, stderr, options.outputFormat, "provider_error", err.Error())
	}
	assistantPayload := map[string]any{
		"role":    "assistant",
		"content": result.FinalAnswer,
	}
	if tools := qgruntime.NormalizeClientToolUses(result.ClientTools); len(tools) > 0 {
		assistantPayload["clientTools"] = tools
	}
	sessionRecorder.append(sessions.EventMessage, assistantPayload)

	if notice := result.TruncationNotice(); notice != "" {
		writer.warning(notice)
	}
	emitScratchWarning()
	if result.Incomplete {
		reason := result.IncompleteReason
		if reason == "" {
			reason = "run stopped with work unfinished"
		}
		sessionRecorder.append(sessions.EventError, map[string]any{"message": "incomplete: " + reason})
		finalizeContinuation()
		switch options.outputFormat {
		case execOutputStreamJSON:
			writer.final(result.FinalAnswer)
			writer.errorEvent("incomplete", reason, false)
			writer.runEnd("incomplete", exitIncomplete)
			if writer.err != nil {
				return exitCrash
			}
		case execOutputJSON:
			if writeErr := writeJSONLine(stdout, map[string]any{"type": "final", "text": result.FinalAnswer}); writeErr != nil {
				return exitCrash
			}
			if writeErr := writeJSONLine(stdout, map[string]any{"type": "error", "code": "incomplete", "message": reason}); writeErr != nil {
				return exitCrash
			}
			if writeErr := writeJSONLine(stdout, map[string]any{"type": "done", "exit_code": exitIncomplete}); writeErr != nil {
				return exitCrash
			}
		default:
			// A schema consumer parses stdout: never hand it a rejected answer.
			if outputSchema == "" {
				writer.final(result.FinalAnswer)
			}
			fmt.Fprintln(stderr, "Run incomplete (not reported as success): "+reason)
		}
		return exitIncomplete
	}
	finalizeContinuation()
	writer.final(result.FinalAnswer)
	writer.runEnd("success", exitSuccess)
	if writer.err != nil {
		return exitCrash
	}
	return exitSuccess
}

func writeExecIncompleteError(stdout io.Writer, stderr io.Writer, writer *execEventWriter, format execOutputFormat, code string, message string) int {
	switch format {
	case execOutputStreamJSON:
		writer.errorEvent(code, message, false)
		writer.runEnd("incomplete", exitIncomplete)
		if writer.err != nil {
			return exitCrash
		}
	case execOutputJSON:
		if writeErr := writeJSONLine(stdout, map[string]any{
			"type":    "error",
			"code":    code,
			"message": message,
		}); writeErr != nil {
			return exitCrash
		}
		if writeErr := writeJSONLine(stdout, map[string]any{
			"type":      "done",
			"exit_code": exitIncomplete,
		}); writeErr != nil {
			return exitCrash
		}
	default:
		if writer != nil && writer.streamedText != nil && writer.streamedText.Len() > 0 && !strings.HasSuffix(writer.streamedText.String(), "\n") {
			_, _ = io.WriteString(stdout, "\n")
		}
		fmt.Fprintln(stderr, message)
	}
	return exitIncomplete
}

func newExecSelfCorrector(options execOptions, workspaceRoot string) (*agent.SelfCorrector, func(context.Context, string) string, func(string) bool, func()) {
	manager := lsp.NewManager(workspaceRoot)
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = manager.Shutdown(ctx)
	}
	fileDiagnostics := agent.NewFileDiagnostics(manager, workspaceRoot)
	if !options.selfCorrect {
		return nil, fileDiagnostics, manager.KnownClean, cleanup
	}
	corrector := agent.NewSelfCorrector(agent.NewProjectVerifier(workspaceRoot), agent.SelfCorrectConfig{
		Enabled:           true,
		IncludeTests:      true,
		ReusePassedChecks: options.megaBrain,
		Autonomy:          options.autonomy,
	})
	return corrector, fileDiagnostics, manager.KnownClean, cleanup
}

func deferredEligibleCount(registry *tools.Registry, permissionMode agent.PermissionMode, enabledTools []string, disabledTools []string) int {
	count := 0
	for _, tool := range registry.All() {
		if !tools.IsDeferralEligible(tool) {
			continue
		}
		if !agent.ToolVisible(tool, permissionMode, enabledTools, disabledTools) {
			continue
		}
		count++
	}
	return count
}

func registerToolSearchIfEligible(registry *tools.Registry, deferThreshold int, permissionMode agent.PermissionMode, enabledTools []string, disabledTools []string) {
	if deferThreshold <= 0 {
		return
	}
	if _, registered := registry.Get(tools.ToolSearchToolName); registered {
		return
	}
	if deferredEligibleCount(registry, permissionMode, enabledTools, disabledTools) < deferThreshold {
		return
	}
	registry.Register(tools.NewToolSearchTool(registry))
}

func providerSensitiveEnvKeys(resolved config.ResolvedConfig) []string {
	keys := make([]string, 0, len(resolved.Providers)+1)
	for _, profile := range resolved.Providers {
		if key := strings.TrimSpace(profile.APIKeyEnv); key != "" {
			keys = append(keys, key)
		}
	}
	if key := strings.TrimSpace(resolved.Provider.APIKeyEnv); key != "" {
		keys = append(keys, key)
	}
	return keys
}

func applyConfiguredSandboxPolicy(policy sandbox.Policy, cfg config.SandboxConfig) sandbox.Policy {
	if cfg.Enabled != nil && !*cfg.Enabled {
		policy.Mode = sandbox.ModeDisabled
	}
	if network := strings.TrimSpace(cfg.Network); network != "" {
		switch sandbox.NetworkMode(network) {
		case sandbox.NetworkAllow, sandbox.NetworkDeny:
			policy.Network = sandbox.NetworkMode(network)
		}
	}
	if cfg.BlockUnixSockets {
		policy.BlockUnixSockets = true
	}
	if cfg.MonitorDenials {
		policy.MonitorDenials = true
	}
	return policy
}

const execStreamJSONIdleStart = 500 * time.Millisecond

func readExecStreamJSONInput(stdin io.Reader) ([]byte, error) {
	type chunk struct {
		data []byte
		err  error
	}
	chunks := make(chan chunk)
	go func() {
		for {
			buf := make([]byte, 64*1024)
			n, err := stdin.Read(buf)
			chunks <- chunk{data: buf[:n], err: err}
			if err != nil {
				return
			}
		}
	}()
	var data []byte
	for {
		select {
		case read := <-chunks:
			data = append(data, read.data...)
			if errors.Is(read.err, io.EOF) {
				return data, nil
			}
			if read.err != nil {
				return nil, read.err
			}
		case <-time.After(execStreamJSONIdleStart):
			if completeLineReady(data) {
				return data, nil
			}
		}
	}
}

func completeLineReady(data []byte) bool {
	return len(data) > 0 && data[len(data)-1] == '\n' && len(bytes.TrimSpace(data)) > 0
}

func resolveWorkspaceRoot(cwd string, deps appDeps) (string, error) {
	return resolveWorkspaceRootWithView(cwd, deps.workspaceView())
}

func resolveExecJSONSchema(options execOptions, deps appDeps) (string, error) {
	if options.jsonSchema != "" {
		if _, err := jsonschema.Compile([]byte(options.jsonSchema)); err != nil {
			return "", execUsageError{fmt.Sprintf("invalid --json-schema: %v", err)}
		}
		return options.jsonSchema, nil
	}
	if options.jsonSchemaFile == "" {
		return "", nil
	}
	schemaPath := options.jsonSchemaFile
	if !filepath.IsAbs(schemaPath) {
		baseDir, err := resolveWorkspaceRoot(options.cwd, deps)
		if err != nil {
			return "", execUsageError{err.Error()}
		}
		schemaPath = filepath.Join(baseDir, schemaPath)
	}
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", execUsageError{fmt.Sprintf("json schema file not found: %s", schemaPath)}
		}
		return "", execUsageError{fmt.Sprintf("failed to read json schema file %s: %v", schemaPath, err)}
	}
	if _, err := jsonschema.Compile(data); err != nil {
		return "", execUsageError{fmt.Sprintf("invalid --json-schema-file %s: %v", schemaPath, err)}
	}
	return strings.TrimSpace(string(data)), nil
}

func resolveExecPrompt(options execOptions, workspaceRoot string, stdin io.Reader) (string, []qgruntime.ImageBlock, error) {
	if options.inputFormat == execInputStreamJSON {
		input := ""
		if options.file != "" {
			promptPath := options.file
			if !filepath.IsAbs(promptPath) {
				promptPath = filepath.Join(workspaceRoot, promptPath)
			}
			data, err := os.ReadFile(promptPath)
			if err != nil {
				return "", nil, execUsageError{fmt.Sprintf("prompt file not found: %s", promptPath)}
			}
			input = string(data)
		} else {
			data, err := readExecStreamJSONInput(stdin)
			if err != nil {
				return "", nil, execUsageError{fmt.Sprintf("failed to read stream-json input: %v", err)}
			}
			input = string(data)
		}
		events, err := streamjson.ParseInput(input)
		if err != nil {
			return "", nil, execUsageError{err.Error()}
		}
		streamImages, err := streamjson.ResolveImages(events)
		if err != nil {
			return "", nil, execUsageError{err.Error()}
		}
		prompt, perr := streamjson.ResolvePrompt(events)
		if perr != nil {
			if len(streamImages) == 0 {
				return "", nil, execUsageError{perr.Error()}
			}
			prompt = ""
		}
		return prompt, streamImages, nil
	}

	parts := []string{}
	inlinePrompt := strings.TrimSpace(strings.Join(options.promptParts, " "))
	if inlinePrompt != "" {
		parts = append(parts, inlinePrompt)
	}

	if options.file != "" {
		promptPath := options.file
		if !filepath.IsAbs(promptPath) {
			promptPath = filepath.Join(workspaceRoot, promptPath)
		}
		data, err := os.ReadFile(promptPath)
		if err != nil {
			return "", nil, execUsageError{fmt.Sprintf("prompt file not found: %s", promptPath)}
		}
		filePrompt := strings.TrimSpace(string(data))
		if filePrompt == "" {
			return "", nil, execUsageError{fmt.Sprintf("prompt file is empty: %s", promptPath)}
		}
		parts = append(parts, filePrompt)
	}

	prompt := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if prompt == "" {
		return "", nil, execUsageError{"Prompt required. Use `qg exec \"prompt\"` or `qg exec --file prompt.txt`."}
	}
	return prompt, nil, nil
}

const maxExecSystemPromptFileBytes = 256 << 10

func resolveExecSystemPrompts(options execOptions, workspaceRoot string) (string, string, error) {
	if strings.TrimSpace(options.systemPrompt) != "" && strings.TrimSpace(options.systemPromptFile) != "" {
		return "", "", execUsageError{"Use either --system-prompt or --system-prompt-file, not both."}
	}

	systemPrompt := ""
	if options.systemPrompt != "" {
		systemPrompt = strings.TrimSpace(options.systemPrompt)
		if systemPrompt == "" {
			return "", "", execUsageError{"--system-prompt requires a value"}
		}
	} else if options.systemPromptFile != "" {
		content, err := readExecSystemPromptFile("--system-prompt-file", options.systemPromptFile, workspaceRoot)
		if err != nil {
			return "", "", err
		}
		systemPrompt = content
	}

	appendParts := make([]string, 0, len(options.appendSystemPrompts)+len(options.appendSystemPromptFiles))
	for _, raw := range options.appendSystemPrompts {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return "", "", execUsageError{"--append-system-prompt requires a value"}
		}
		appendParts = append(appendParts, trimmed)
	}
	for _, rawPath := range options.appendSystemPromptFiles {
		content, err := readExecSystemPromptFile("--append-system-prompt-file", rawPath, workspaceRoot)
		if err != nil {
			return "", "", err
		}
		appendParts = append(appendParts, content)
	}

	return systemPrompt, strings.Join(appendParts, "\n\n"), nil
}

func readExecSystemPromptFile(flag string, rawPath string, workspaceRoot string) (string, error) {
	promptPath := strings.TrimSpace(rawPath)
	if promptPath == "" {
		return "", execUsageError{fmt.Sprintf("%s requires a value", flag)}
	}
	if !filepath.IsAbs(promptPath) {
		promptPath = filepath.Join(workspaceRoot, promptPath)
	}
	info, err := os.Stat(promptPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", execUsageError{fmt.Sprintf("%s file not found: %s", flag, promptPath)}
		}
		return "", execUsageError{fmt.Sprintf("failed to read %s file %s: %v", flag, promptPath, err)}
	}
	if info.IsDir() {
		return "", execUsageError{fmt.Sprintf("%s path is a directory: %s", flag, promptPath)}
	}
	if info.Size() > maxExecSystemPromptFileBytes {
		return "", execUsageError{fmt.Sprintf("%s file exceeds %d KiB limit: %s", flag, maxExecSystemPromptFileBytes>>10, promptPath)}
	}
	data, err := os.ReadFile(promptPath)
	if err != nil {
		return "", execUsageError{fmt.Sprintf("failed to read %s file %s: %v", flag, promptPath, err)}
	}
	if len(data) > maxExecSystemPromptFileBytes {
		return "", execUsageError{fmt.Sprintf("%s file exceeds %d KiB limit: %s", flag, maxExecSystemPromptFileBytes>>10, promptPath)}
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return "", execUsageError{fmt.Sprintf("%s file is empty: %s", flag, promptPath)}
	}
	return content, nil
}

func resolveExecImages(paths []string, workspaceRoot string) ([]qgruntime.ImageBlock, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	images := make([]qgruntime.ImageBlock, 0, len(paths))
	for _, path := range paths {
		image, err := imageinput.LoadFile(path, workspaceRoot)
		if err != nil {
			return nil, execUsageError{err.Error()}
		}
		images = append(images, image)
	}
	return images, nil
}

func writeExecUsageError(stderr io.Writer, message string) int {
	if _, err := fmt.Fprintf(stderr, "[qg] %s\n", humanExecMessage(message)); err != nil {
		return exitCrash
	}
	return exitUsage
}

func writeExecFormatUsageError(stdout io.Writer, stderr io.Writer, format execOutputFormat, message string) int {
	if format == execOutputStreamJSON {
		return writeStreamJSONError(stdout, "usage_error", message, false, exitUsage)
	}
	return writeExecUsageError(stderr, message)
}

func writeExecProviderError(stdout io.Writer, stderr io.Writer, format execOutputFormat, code string, message string) int {
	if format == execOutputStreamJSON {
		return writeStreamJSONError(stdout, code, message, false, exitProvider)
	}
	if format == execOutputJSON {
		if err := writeJSONLine(stdout, map[string]any{
			"type":    "error",
			"code":    code,
			"message": message,
		}); err != nil {
			return exitCrash
		}
		if err := writeJSONLine(stdout, map[string]any{
			"type":      "done",
			"exit_code": exitProvider,
		}); err != nil {
			return exitCrash
		}
		return exitProvider
	}
	if _, err := fmt.Fprintf(stderr, "[qg] %s\n", humanExecMessage(message)); err != nil {
		return exitCrash
	}
	if hint := errhint.CLIHint(errors.New(message)); hint != "" {
		if _, err := fmt.Fprintf(stderr, "[qg] %s\n", hint); err != nil {
			return exitCrash
		}
	}
	return exitProvider
}

func applyExecMode(options *execOptions) error {
	name := strings.TrimSpace(options.mode)
	if name == "" {
		return nil
	}
	mode, ok := modelregistry.LookupMode(name)
	if !ok {
		return execUsageError{fmt.Sprintf("unknown mode %q. Valid modes: %s.", options.mode, strings.Join(modelregistry.ModeNames(), ", "))}
	}
	if mode.Name == modelregistry.MegaBrainMode {
		if options.useSpec {
			return execUsageError{"--mode mega-brain cannot be combined with --use-spec."}
		}
		options.megaBrain = true
		options.selfCorrect = true
	}
	if options.model == "" && mode.Model != "" {
		options.model = mode.Model
	}
	if options.reasoningEffort == "" && mode.Effort != "" {
		options.reasoningEffort = string(mode.Effort)
	}
	if options.maxTurns == 0 && mode.MaxTurns > 0 {
		options.maxTurns = mode.MaxTurns
	}
	if len(options.enabledTools) == 0 && len(mode.EnabledTools) > 0 {
		options.enabledTools = append([]string{}, mode.EnabledTools...)
	}
	if len(options.disabledTools) == 0 && len(mode.DisabledTools) > 0 {
		options.disabledTools = append([]string{}, mode.DisabledTools...)
	}
	return nil
}

func execTurnBudget(resolved config.ResolvedConfig) int {
	if resolved.MaxTurnsSet {
		return resolved.MaxTurns
	}
	return defaultExecMaxTurns
}

func resolveSelectedModel(registry modelregistry.Registry, input string) (string, string) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return input, ""
	}
	entry, notice, ok := registry.ResolveWithFallback(trimmed)
	if !ok {
		return input, ""
	}
	return entry.ID, notice
}

func modelContextWindow(registry modelregistry.Registry, modelID string) int {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return 0
	}
	if entry, ok := registry.Resolve(trimmed); ok {
		return entry.ContextLimits.ContextWindow
	}
	return 0
}

type execModelDiscovery struct {
	mu      sync.Mutex
	profile config.ProviderProfile
	models  []providermodeldiscovery.Model
	loaded  bool
}

func (discovery *execModelDiscovery) ensure(ctx context.Context) []providermodeldiscovery.Model {
	discovery.mu.Lock()
	defer discovery.mu.Unlock()
	if discovery.loaded {
		return discovery.models
	}
	discovery.models = discoveredCatalogModels(ctx, discovery.profile)
	discovery.loaded = true
	return discovery.models
}

func (discovery *execModelDiscovery) get(ctx context.Context) []providermodeldiscovery.Model {
	return discovery.ensure(ctx)
}

func execReasoningNeedsCatalog(registry modelregistry.Registry, profile config.ProviderProfile, modelID string, requested modelregistry.ReasoningEffort) bool {
	effort, known := providermodeldiscovery.EffortModel(registry, profile, modelID, nil)
	if !known {
		return true
	}
	if len(effort.Declared) == 0 {
		return true
	}
	for _, level := range effort.Declared {
		if level == requested {
			return false
		}
	}
	return true
}

func resolveAgentContextWindow(ctx context.Context, registry modelregistry.Registry, profile config.ProviderProfile, discovery *execModelDiscovery) int {
	if window := modelContextWindow(registry, profile.Model); window > 0 {
		return window
	}
	if window := discoveredModelContextWindow(discovery.get(ctx), profile.Model); window > 0 {
		return window
	}
	if descriptor, ok := providercatalog.Get(strings.TrimSpace(profile.CatalogID)); ok && descriptor.Agent != nil {
		providerID := strings.TrimSpace(profile.CatalogID)
		if providerID == "" {
			providerID = strings.TrimSpace(descriptor.ID)
		}
		if window := acpagent.ResolveAgentWindow(providerID, strings.TrimSpace(profile.Model), ""); window > 0 {
			return window
		}
	}
	return modelregistry.AgentContextWindow(0)
}

func discoveredModelContextWindow(models []providermodeldiscovery.Model, modelID string) int {
	target := strings.TrimSpace(modelID)
	for _, model := range models {
		if strings.EqualFold(strings.TrimSpace(model.ID), target) && model.ContextWindow > 0 {
			return model.ContextWindow
		}
	}
	return 0
}

func discoveredCatalogModels(ctx context.Context, profile config.ProviderProfile) []providermodeldiscovery.Model {
	descriptor, ok := providercatalog.Get(strings.TrimSpace(profile.CatalogID))
	if !ok {
		return nil
	}
	authed := discoveryCredentialProfile(profile)
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	models, err := providermodeldiscovery.DiscoverCatalog(dctx, descriptor, authed, providermodeldiscovery.Options{})
	if err != nil && len(models) == 0 {
		return nil
	}
	return models
}

func resolveExecReasoningEffort(ctx context.Context, registry modelregistry.Registry, profile config.ProviderProfile, requested string, discovery *execModelDiscovery) (string, string) {
	want := modelregistry.ReasoningEffort(strings.ToLower(strings.TrimSpace(requested)))
	if want == "" || want == "auto" || want == modelregistry.ReasoningEffortNone {
		return "", ""
	}
	models := []providermodeldiscovery.Model(nil)
	if execReasoningNeedsCatalog(registry, profile, profile.Model, want) {
		models = discovery.ensure(ctx)
	}
	model, effective := providermodeldiscovery.ResolveReasoningEffort(registry, profile, profile.Model, models, want)
	switch effective {
	case modelregistry.ReasoningEffortNone:
		return "", fmt.Sprintf("%s does not support reasoning effort; ignoring --reasoning-effort %s", model.ID, requested)
	case want:
		return string(want), ""
	default:
		return string(effective), fmt.Sprintf("reasoning effort %q is not supported by %s; using %s instead", requested, model.ID, effective)
	}
}

func execClientToolEvents(provider qgruntime.Provider) int {
	if p, ok := provider.(*acpagent.Provider); ok {
		return p.ClientToolEvents()
	}
	return 0
}

func execPreventiveNoAccountText(catalogID string, currentID string) string {
	name := accountswitch.DisplayName(catalogID, currentID)
	if names := accountswitch.DisconnectedNames(catalogID, currentID, accountswitch.MarkTried(nil, currentID)); len(names) > 0 {
		return fmt.Sprintf("conta %s atingiu o limite preventivo e a conta %s não está conectada; continuando nesta conta.", name, strings.Join(names, ", "))
	}
	return fmt.Sprintf("conta %s atingiu o limite preventivo e não há outra conta para trocar; continuando nesta conta.", name)
}

func execAutoNoAccountText(name string, reset time.Time) string {
	text := fmt.Sprintf("sem outra conta disponível: %s atingiu o limite.", name)
	if !reset.IsZero() {
		text += " Volta " + acpagent.FormatLimitResetPT(reset) + "."
	}
	return text
}

func resolveExecRunMetadata(profile config.ProviderProfile) (execRunMetadata, error) {
	metadata, err := providers.ResolveRuntimeMetadata(profile, providers.Options{})
	if err != nil {
		return execRunMetadata{}, err
	}
	provider := strings.TrimSpace(string(metadata.ProviderKind))
	if provider == "" {
		provider = strings.TrimSpace(profile.Name)
	}
	apiModel := strings.TrimSpace(metadata.APIModel)
	if apiModel == "" {
		apiModel = strings.TrimSpace(profile.Model)
	}
	return execRunMetadata{
		Provider: provider,
		Model:    strings.TrimSpace(profile.Model),
		APIModel: apiModel,
	}, nil
}

func writeExecStreamJSONFinal(stdout io.Writer, cwd string, metadata execRunMetadata, permissionMode agent.PermissionMode, text string, exitCode int) int {
	runID, err := streamjson.CreateRunID(time.Now())
	if err != nil {
		return exitCrash
	}
	writer := execEventWriter{
		stdout:       stdout,
		format:       execOutputStreamJSON,
		runID:        runID,
		streamedText: &strings.Builder{},
	}
	writer.runStart(cwd, metadata, permissionMode)
	writer.final(text)
	writer.runEnd("success", exitCode)
	if writer.err != nil {
		return exitCrash
	}
	return exitCode
}

func execNotifyMode(options execOptions, resolved config.ResolvedConfig) string {
	if options.noNotify {
		return string(notify.ModeOff)
	}
	if options.notifyMode != "" {
		return options.notifyMode
	}
	return resolved.Notify.Mode
}

func resolveTracePath(options execOptions) string {
	if v := strings.TrimSpace(options.tracePath); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("QG_TRACE")); v != "" {
		return v
	}
	return ""
}

func writeTraceSnapshot(snapshot *trace.TurnTrace, dest string, stderr io.Writer) error {
	if snapshot == nil || dest == "" {
		return nil
	}
	if strings.TrimSpace(dest) == "-" {
		return trace.WriteNDJSON(stderr, snapshot)
	}
	file, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer file.Close()
	return trace.WriteNDJSON(file, snapshot)
}
