package acp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/accountswitch"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"

	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type Deps struct {
	ResolveConfig        func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error)
	DiscoverModels       func(context.Context, config.ProviderProfile) ([]providermodeldiscovery.Model, error)
	NewProvider          func(profile config.ProviderProfile) (qgruntime.Provider, error)
	RunAgent             func(ctx context.Context, prompt string, provider qgruntime.Provider, opts agent.Options) (agent.Result, error)
	BuildWorkspace       func(ctx context.Context, workspaceRoot string, resolved config.ResolvedConfig, mode agent.PermissionMode) (*Workspace, error)
	ResolveTrust         func(trustRoot string) (bool, bool)
	ResolveWorkspaceRoot func(cwd string) (string, error)
	PersistEvents        func(sessionID string, inputs []sessions.AppendEventInput) error
	Store                *sessions.Store
	AgentInfo            Implementation
	Now                  func() time.Time
}

type Workspace struct {
	Registry       *tools.Registry
	Sandbox        *sandbox.Engine
	DeferThreshold int
	MediaCatalog   *agent.MediaCatalog
	Notices        []string
	Cleanup        func() error
	RefreshMCP     func(ctx context.Context)
}

func (w *Workspace) Close() error {
	if w == nil || w.Cleanup == nil {
		return nil
	}
	return w.Cleanup()
}

type Agent struct {
	conn *Conn
	deps Deps

	mu          sync.Mutex
	clientCaps  ClientCapabilities
	initialized bool
	sessions    map[string]*acpSession

	discoveryMu sync.Mutex
	discoveries map[string]*effortDiscoveryCall
}

type turnRecord struct {
	user      string
	assistant string
}

type acpSession struct {
	id  string
	cwd string

	turnMu   sync.Mutex
	modelMu  sync.Mutex
	modelGen uint64

	workspace    *Workspace
	workspaceKey string

	provider    qgruntime.Provider
	providerKey string

	mu               sync.Mutex
	mode             agent.PermissionMode
	model            string
	models           []SessionConfigOptionValue
	restrictModels   bool
	account          string
	accountCatalogID string
	efforts          effortCatalog
	effort           modelregistry.ReasoningEffort
	effortNotice     string
	cancel           context.CancelFunc
	history          []turnRecord
}

const effortOfferMaxAge = 5 * time.Minute

type effortDiscoveryCall struct {
	done   chan struct{}
	models []providermodeldiscovery.Model
	err    error
}

type effortCatalog struct {
	profile     config.ProviderProfile
	models      []providermodeldiscovery.Model
	attemptedAt time.Time
	failedAt    time.Time
}

func (catalog effortCatalog) matches(profile config.ProviderProfile) bool {
	profile.Model = catalog.profile.Model
	return reflect.DeepEqual(catalog.profile, profile)
}

func (catalog effortCatalog) resolve(model string, preferred modelregistry.ReasoningEffort) (modelregistry.ReasoningEffort, string) {
	if preferred == "" || preferred == modelregistry.ReasoningEffortNone {
		return "", ""
	}
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return preferred, ""
	}
	_, sent := providermodeldiscovery.ResolveReasoningEffort(registry, catalog.profile, model, catalog.models, preferred)
	switch sent {
	case preferred:
		return sent, ""
	case modelregistry.ReasoningEffortNone:
		return "", fmt.Sprintf("%s does not support reasoning effort; ignoring thought_level %s", model, preferred)
	default:
		return sent, fmt.Sprintf("reasoning effort %q is not supported by %s; using %s instead", preferred, model, sent)
	}
}

func (catalog effortCatalog) levels(model string) []modelregistry.ReasoningEffort {
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return nil
	}
	effort, _ := providermodeldiscovery.EffortModel(registry, catalog.profile, model, catalog.models)
	return effort.Offered()
}

func NewAgent(conn *Conn, deps Deps) *Agent {
	a := &Agent{conn: conn, deps: deps, sessions: make(map[string]*acpSession)}
	conn.Handle(MethodInitialize, a.handleInitialize)
	conn.Handle(MethodSessionNew, a.handleSessionNew)
	conn.Handle(MethodSessionLoad, a.handleSessionLoad)
	conn.Handle(MethodSessionList, a.handleSessionList)
	conn.Handle(MethodSessionResume, a.handleSessionResume)
	conn.Handle(MethodSessionPrompt, a.handleSessionPrompt)
	conn.Handle(MethodSessionSetMode, a.handleSetMode)
	conn.Handle(MethodSessionSetConfigOption, a.handleSetConfigOption)
	conn.Handle(MethodQGSetModel, a.handleQGSetModel)
	conn.HandleNotify(MethodSessionCancel, a.handleCancel)
	return a
}

func (a *Agent) handleInitialize(_ context.Context, params json.RawMessage) (any, error) {
	var p InitializeParams
	if len(params) > 0 {
		_ = json.Unmarshal(params, &p)
	}
	negotiated := ProtocolVersion
	if p.ProtocolVersion > 0 && p.ProtocolVersion < ProtocolVersion {
		negotiated = p.ProtocolVersion
	}
	a.mu.Lock()
	a.clientCaps = p.ClientCapabilities
	a.initialized = true
	a.mu.Unlock()

	info := a.deps.AgentInfo
	return InitializeResult{
		ProtocolVersion: negotiated,
		AgentCapabilities: AgentCapabilities{
			LoadSession:         true,
			PromptCapabilities:  PromptCapabilities{Image: true},
			SessionCapabilities: &SessionCapabilities{List: &struct{}{}, Resume: &struct{}{}},
		},
		AgentInfo:   &info,
		AuthMethods: []AuthMethod{},
	}, nil
}

func requestedWorkspace(cwd string) (string, error) {
	trimmed := strings.TrimSpace(cwd)
	if trimmed == "" {
		return "", RPCError(codeInvalidParams, "cwd is required and must be an absolute path")
	}
	if !filepath.IsAbs(trimmed) {
		return "", RPCError(codeInvalidParams, "cwd must be an absolute path: "+trimmed)
	}
	return trimmed, nil
}

func (a *Agent) handleSessionNew(ctx context.Context, params json.RawMessage) (any, error) {
	var p NewSessionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid session/new params")
	}
	cwd, err := requestedWorkspace(p.Cwd)
	if err != nil {
		return nil, err
	}
	root, err := a.deps.ResolveWorkspaceRoot(cwd)
	if err != nil {
		return nil, RPCError(codeInvalidParams, err.Error())
	}
	model, models, restrictModels, efforts, err := a.resolveModelChoices(ctx, root)
	if err != nil {
		return nil, RPCError(codeInternalError, "config: "+err.Error())
	}
	meta, err := a.deps.Store.Create(sessions.CreateInput{Title: "ACP session", Cwd: root, ModelID: model})
	if err != nil {
		return nil, RPCError(codeInternalError, "create session: "+err.Error())
	}
	sess, _ := a.registerSession(meta.SessionID, root, nil, model, models, restrictModels, efforts)
	return NewSessionResult{
		SessionID:     sess.id,
		ConfigOptions: a.configOptions(sess),
		Modes:         a.modeState(sess),
	}, nil
}

func (a *Agent) handleSessionLoad(ctx context.Context, params json.RawMessage) (any, error) {
	var p LoadSessionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid session/load params")
	}
	return a.activatePersistedSession(ctx, p, persistedSessionLoad)
}

func (a *Agent) handleSessionResume(ctx context.Context, params json.RawMessage) (any, error) {
	var p ResumeSessionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid session/resume params")
	}
	return a.activatePersistedSession(ctx, p, persistedSessionResume)
}

type persistedSessionOperation uint8

const (
	persistedSessionLoad persistedSessionOperation = iota
	persistedSessionResume
)

func (a *Agent) activatePersistedSession(ctx context.Context, p LoadSessionParams, operation persistedSessionOperation) (any, error) {
	cwd, err := requestedWorkspace(p.Cwd)
	if err != nil {
		return nil, err
	}
	meta, err := a.deps.Store.Get(p.SessionID)
	if err != nil || meta == nil {
		return nil, RPCError(codeInvalidParams, "session not found: "+p.SessionID)
	}
	if operation == persistedSessionResume && !sessions.IsResumableKind(meta.SessionKind) {
		return nil, RPCError(codeInvalidParams, "session is not resumable: "+p.SessionID)
	}
	if strings.TrimSpace(meta.Cwd) == "" {
		return nil, RPCError(codeInvalidParams, "session has no persisted workspace: "+p.SessionID)
	}
	if !filepath.IsAbs(meta.Cwd) {
		return nil, RPCError(codeInvalidParams, "session workspace is not an absolute path, so it cannot be identified: "+p.SessionID)
	}
	persistedRoot, err := a.deps.ResolveWorkspaceRoot(meta.Cwd)
	if err != nil {
		return nil, RPCError(codeInvalidParams, "persisted session workspace is unavailable: "+err.Error())
	}
	root, err := a.deps.ResolveWorkspaceRoot(cwd)
	if err != nil {
		return nil, RPCError(codeInvalidParams, err.Error())
	}
	if !sameWorkspace(root, persistedRoot) {
		return nil, RPCError(codeInvalidParams, "session cwd does not match its persisted workspace")
	}
	requireHistoryLog := operation == persistedSessionResume && meta.EventCount > 0
	history, messages, historyWarning, historyErr := a.loadHistory(meta.SessionID, requireHistoryLog)
	if operation == persistedSessionResume && historyErr != nil {
		return nil, RPCError(codeInternalError, "restore session history: "+historyErr.Error())
	}
	var model string
	var models []SessionConfigOptionValue
	var restrictModels bool
	var efforts effortCatalog
	if existing := a.session(p.SessionID); existing != nil {
		existing.mu.Lock()
		model = existing.model
		models = append([]SessionConfigOptionValue{}, existing.models...)
		restrictModels = existing.restrictModels
		efforts = existing.efforts
		existing.mu.Unlock()
	} else {
		model, models, restrictModels, efforts, err = a.resolveModelChoices(ctx, root)
		if err != nil {
			return nil, RPCError(codeInternalError, "config: "+err.Error())
		}
		if persistedModel := strings.TrimSpace(meta.ModelID); persistedModel != "" && (!restrictModels || modelChoiceExists(models, persistedModel)) {
			model = persistedModel
			if !modelChoiceExists(models, persistedModel) {
				models = append(models, SessionConfigOptionValue{Value: persistedModel, Name: persistedModel})
			}
		}
	}
	sess, existed := a.registerSession(meta.SessionID, root, history, model, models, restrictModels, efforts)
	if existed {
		_, messages, historyWarning, historyErr = a.refreshSessionHistory(sess, requireHistoryLog)
		if operation == persistedSessionResume && historyErr != nil {
			return nil, RPCError(codeInternalError, "restore session history: "+historyErr.Error())
		}
		a.refreshEffortOffer(ctx, sess, nil, true)
	}
	note := &notifier{conn: a.conn, sessionID: sess.id}
	if operation == persistedSessionLoad && historyErr == nil {
		for _, message := range messages {
			if message.tool != nil {
				note.send(*message.tool)
				continue
			}
			note.send(replayMessageChunk(message.role, replayMessageID(message.eventID), message.content))
		}
	}
	a.warnPersistence(
		note,
		"rehydrate session compaction",
		"Could not apply session compaction. Raw session history was restored instead.",
		historyWarning,
		operation == persistedSessionLoad,
	)
	a.warnPersistence(
		note,
		"load session history",
		"Could not load session history. The session is open, but earlier turns may be missing until storage recovers.",
		historyErr,
		operation == persistedSessionLoad,
	)
	return LoadSessionResult{
		ConfigOptions: a.configOptions(sess),
		Modes:         a.modeState(sess),
	}, nil
}

func (a *Agent) handleSessionList(_ context.Context, params json.RawMessage) (any, error) {
	var p ListSessionsParams
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, RPCError(codeInvalidParams, "invalid session/list params")
		}
	}
	if p.Cursor != "" {
		return nil, RPCError(codeInvalidParams, "invalid session/list cursor")
	}
	items, err := a.deps.Store.ListResumable()
	if err != nil {
		return nil, RPCError(codeInternalError, "list sessions: "+err.Error())
	}
	var cwd string
	if strings.TrimSpace(p.Cwd) != "" {
		filter, err := requestedWorkspace(p.Cwd)
		if err != nil {
			return nil, err
		}
		cwd, err = a.deps.ResolveWorkspaceRoot(filter)
		if err != nil {
			return nil, RPCError(codeInvalidParams, err.Error())
		}
	}
	result := ListSessionsResult{Sessions: make([]SessionInfo, 0, len(items))}
	resolvedRoots := map[string]string{}
	failedRoots := map[string]bool{}
	for _, item := range items {
		if strings.TrimSpace(item.Cwd) == "" {
			continue
		}
		if !filepath.IsAbs(item.Cwd) {
			continue
		}
		if failedRoots[item.Cwd] {
			continue
		}
		itemRoot, ok := resolvedRoots[item.Cwd]
		if !ok {
			root, err := a.deps.ResolveWorkspaceRoot(item.Cwd)
			if err != nil {
				failedRoots[item.Cwd] = true
				continue
			}
			itemRoot = root
			resolvedRoots[item.Cwd] = root
		}
		if cwd != "" && !sameWorkspace(itemRoot, cwd) {
			continue
		}
		result.Sessions = append(result.Sessions, SessionInfo{
			SessionID: item.SessionID,
			Title:     item.Title,
			Cwd:       itemRoot,
			UpdatedAt: item.UpdatedAt,
			Meta:      &SessionInfoMeta{ModelID: item.ModelID, CreatedAt: item.CreatedAt},
		})
	}
	return result, nil
}

func (a *Agent) handleSessionPrompt(ctx context.Context, params json.RawMessage) (any, error) {
	var p PromptParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid session/prompt params")
	}
	sess := a.session(p.SessionID)
	if sess == nil {
		return nil, RPCError(codeInvalidParams, "unknown session: "+p.SessionID)
	}

	sess.turnMu.Lock()
	defer sess.turnMu.Unlock()

	userText := promptText(p.Prompt)
	images := promptImages(p.Prompt)

	turnCtx, cancel := context.WithCancel(ctx)
	sess.setCancel(cancel)
	defer func() {
		cancel()
		sess.setCancel(nil)
	}()

	reason, err := a.runTurn(turnCtx, sess, userText, images)
	if err != nil {
		return nil, err
	}
	return PromptResult{StopReason: reason}, nil
}

func (a *Agent) runTurn(ctx context.Context, sess *acpSession, userText string, images []qgruntime.ImageBlock) (string, error) {
	model, preferred := sess.turnSettings()
	account, _ := sess.accountState()
	overrides := config.Overrides{}
	if model != "" {
		overrides.Provider.Model = model
	}
	resolved, err := a.deps.ResolveConfig(sess.cwd, overrides)
	if err != nil {
		return "", RPCError(codeInternalError, "config: "+err.Error())
	}
	if account != "" && agentaccounts.Supported(resolved.Provider.CatalogID) {
		if agentaccounts.IsSistema(account) {
			resolved.Provider.Account = ""
		} else {
			resolved.Provider.Account = account
		}
	}
	catalog := a.refreshEffortOffer(ctx, sess, &resolved.Provider, false)
	effort, effortNotice := catalog.resolve(resolved.Provider.Model, preferred)
	provider, err := a.providerForTurn(sess, resolved.Provider)
	if err != nil {
		return "", RPCError(codeInternalError, "provider: "+err.Error())
	}
	autoThreshold := resolved.Preferences.AccountAutoSwitchThreshold()
	autoCatalogID := strings.TrimSpace(resolved.Provider.CatalogID)
	var autoProbe accountswitch.Probe
	autoTried := map[string]bool{}
	var autoNotices []string
	autoSelection := account
	autoProbation := false
	autoProbationPreventive := false
	autoProbationFallbackDone := false
	autoProbationPrev := ""
	autoProbationPrevName := ""
	autoProbationCandidate := ""
	autoProbationCandidateName := ""
	autoProbationLimit := ""
	autoPendingAccount := ""
	if autoThreshold != 0 && agentaccounts.Supported(autoCatalogID) {
		autoProbe = accountswitch.ProbeFor(autoCatalogID, resolved.Provider.AgentAuthMethod, resolved.Provider.Model)
		hit, reached, probeErr := a.acpCurrentHit(ctx, provider, resolved.Provider, autoCatalogID, autoThreshold, autoProbe)
		if probeErr != nil {
			autoNotices = append(autoNotices, i18n.T(i18n.FinalAccountPrecheckFailed, probeErr))
		} else if reached {
			chosen, found, earliest := accountswitch.NextExcluding(ctx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(nil, resolved.Provider.Account))
			if !found && accountswitch.PreventiveHit(hit, autoThreshold) {
				autoNotices = append(autoNotices, acpPreventiveNoAccountText(autoCatalogID, resolved.Provider.Account))
			}
			if !found && !accountswitch.PreventiveHit(hit, autoThreshold) {
				reset := hit.ResetsAt
				if !earliest.IsZero() && (reset.IsZero() || earliest.Before(reset)) {
					reset = earliest
				}
				text := acpAutoNoAccountText(accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account), reset)
				(&notifier{conn: a.conn, sessionID: sess.id}).text("\n\n[qg warning] " + text + "\n")
				return "", RPCError(codeInternalError, text)
			}
			if found {
				oldName := accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account)
				chosenName := strings.TrimSpace(chosen.Name)
				if chosenName == "" {
					chosenName = chosen.ID
				}
				prevAccount := resolved.Provider.Account
				if agentaccounts.IsSistema(chosen.ID) {
					resolved.Provider.Account = ""
				} else {
					resolved.Provider.Account = chosen.ID
				}
				nextProvider, err := a.providerForTurn(sess, resolved.Provider)
				if err != nil {
					return "", RPCError(codeInternalError, i18n.T(i18n.FinalACPProviderSwitchFailed, chosenName, err.Error()))
				}
				provider = nextProvider
				autoProbation = true
				autoProbationPreventive = accountswitch.PreventiveHit(hit, autoThreshold)
				autoProbationPrev = prevAccount
				autoProbationPrevName = oldName
				autoProbationCandidate = chosen.ID
				autoProbationCandidateName = chosenName
				if !autoProbationPreventive {
					autoProbationLimit = acpAutoNoAccountText(oldName, hit.ResetsAt)
				}
				autoPendingAccount = acpAutoAccountValue(chosen.ID)
				autoTried = accountswitch.MarkTried(nil, chosen.ID, chosen.Name)
				autoNotices = append(autoNotices, i18n.T(i18n.FinalAccountSwitched, oldName, chosenName))
			}
		}
	}
	mode := sess.currentMode()
	workspace, isNewWorkspace, err := a.workspaceForTurn(ctx, sess, resolved, mode)
	if err != nil {
		return "", RPCError(codeInternalError, "workspace: "+err.Error())
	}
	if workspace == nil || workspace.Registry == nil {
		return "", RPCError(codeInternalError, "workspace: missing tool registry")
	}
	registry := workspace.Registry
	sandboxEngine := workspace.Sandbox
	note := &notifier{conn: a.conn, sessionID: sess.id}
	notices := append([]string{}, autoNotices...)
	if isNewWorkspace {
		notices = append(notices, workspace.Notices...)
	}
	if sess.claimEffortNotice(effortNotice) {
		notices = append(notices, effortNotice)
	}
	for _, notice := range notices {
		if text := strings.TrimSpace(redaction.RedactString(notice, redaction.Options{})); text != "" {
			note.text("\n\n[qg warning] " + text + "\n")
		}
	}
	pendingEvents := make([]sessions.AppendEventInput, 0, 4)
	queue := func(input sessions.AppendEventInput) {
		pendingEvents = append(pendingEvents, input)
	}
	queue(messageEvent("user", userText))

	models, _ := modelregistry.DefaultRegistry()
	windowFor := func(id string) int {
		if entry, ok := models.Resolve(id); ok && entry.ContextLimits.ContextWindow > 0 {
			return entry.ContextLimits.ContextWindow
		}
		for _, m := range catalog.models {
			if strings.EqualFold(m.ID, id) && m.ContextWindow > 0 {
				return m.ContextWindow
			}
		}
		if descriptor, ok := providercatalog.Get(resolved.Provider.CatalogID); ok && descriptor.Agent != nil {
			return modelregistry.AgentContextWindow(acpagent.ResolveAgentWindow(descriptor.ID, id, ""))
		}
		return modelregistry.AgentContextWindow(0)
	}
	gate := resolved.Preferences.ACPCompletionGate
	var autoAttemptText strings.Builder
	var autoAttemptTextCurrent strings.Builder
	var autoAttemptToolText strings.Builder
	autoAttemptTools := 0
	autoClientTools := 0
	opts := agent.Options{
		RequireCompletionSignal: gate == nil || *gate,
		ContextWindow:           windowFor(resolved.Provider.Model),
		ContextWindowFor:        windowFor,
		AutoCompactLimit:        resolved.Preferences.AutoCompactLimit,
		Summarizer:              providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, a.deps.NewProvider),
		OnUsage: func(u agent.Usage) {
			queue(sessions.AppendEventInput{Type: sessions.EventUsage, Payload: sessions.UsagePayload(u)})
		},
		Cwd:             sess.cwd,
		HumanPrompt:     userText,
		SessionID:       sess.id,
		BetweenTurns:    workspace.RefreshMCP,
		ProviderName:    resolved.Provider.Name,
		Model:           resolved.Provider.Model,
		ReasoningEffort: string(effort),
		Registry:        registry,
		Sandbox:         sandboxEngine,
		PermissionMode:  mode,
		DeferThreshold:  workspace.DeferThreshold,
		MediaModels:     workspace.MediaCatalog.Models(),
		MaxTurns:        resolved.MaxTurns,
		Images:          images,
		OnText: func(text string) {
			autoAttemptText.WriteString(text)
			autoAttemptTextCurrent.WriteString(text)
			note.text(text)
		},
		OnReasoning: func(text string) {
			if strings.HasPrefix(text, "→") {
				autoAttemptToolText.WriteString(text)
			}
			note.thought(text)
		},
		OnToolCall: func(call agent.ToolCall) {
			autoAttemptTools++
			autoAttemptToolText.WriteString(call.Name + "\n")
			queue(toolCallEvent(call))
			note.toolCall(call)
		},
		OnToolResult: func(result agent.ToolResult) {
			queue(toolResultEvent(result))
			note.toolResult(result)
			if result.Name == "update_plan" {
				a.emitPlan(registry, note)
			}
		},
		OnPermissionRequest: func(ctx context.Context, req agent.PermissionRequest) (agent.PermissionDecision, error) {
			return a.requestPermission(ctx, sess.id, req)
		},
	}

	agentPrompt, baseSeq, snapshotAtEnd := a.prepareContinuation(sess, userText, &opts)
	if autoProbe != nil {
		opts.OnStepMessages = func([]qgruntime.Message, []string) {
			autoAttemptTextCurrent.Reset()
			autoAttemptToolText.Reset()
		}
	}
	var result agent.Result
	var runErr error
	autoMergedPartial := ""
	autoHadProgress := false
	var autoContinuation []qgruntime.Message
	var autoContinuationLoaded []string
	attemptPrompt := agentPrompt
	attemptOpts := opts
	confirmPendingAccount := func() {
		if autoPendingAccount != "" && sess.confirmAccount(autoSelection, autoPendingAccount, autoCatalogID) {
			autoSelection = autoPendingAccount
		}
		autoPendingAccount = ""
	}
	for {
		autoAttemptText.Reset()
		autoAttemptTextCurrent.Reset()
		autoAttemptToolText.Reset()
		autoAttemptTools = 0
		autoClientTools = 0
		clientToolsBefore := acpClientToolEvents(provider)
		result, runErr = a.deps.RunAgent(ctx, attemptPrompt, provider, attemptOpts)
		clientToolsDelta := acpClientToolEvents(provider) - clientToolsBefore
		if clientToolsDelta < 0 {
			clientToolsDelta = 0
		}
		if runErr == nil {
			confirmPendingAccount()
			if autoMergedPartial != "" {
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
		if autoProbation && !autoProbationFallbackDone && autoThreshold != 0 && autoProbe != nil && ctx.Err() == nil && !errors.Is(runErr, context.Canceled) && !errors.Is(runErr, context.DeadlineExceeded) && !acpagent.IsUsageLimitText(runErr.Error()) && partialTotal == "" && attemptTools == 0 && attemptToolText == "" {
			autoPendingAccount = ""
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
				nextProvider, switchErr := a.providerForTurn(sess, prevProfile)
				if switchErr != nil {
					note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountCandidateFailedBack, autoProbationCandidateName, autoProbationPrevName) + "\n")
					runErr = fmt.Errorf("trocar de conta para %s: %w", autoProbationPrevName, switchErr)
					break
				}
				resolved.Provider = prevProfile
				provider = nextProvider
				opts.Summarizer = providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, a.deps.NewProvider)
				attemptOpts.Summarizer = opts.Summarizer
				note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountCandidateFailedBack, autoProbationCandidateName, autoProbationPrevName) + "\n")
				continue
			}
			chosen, found, _ := accountswitch.NextExcluding(ctx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(autoTried, resolved.Provider.Account, autoProbationPrev))
			if !found {
				note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountCandidateFailed, autoProbationCandidateName) + "\n")
				if autoProbationLimit != "" {
					runErr = fmt.Errorf("%s", autoProbationLimit)
				}
				break
			}
			chosenName := strings.TrimSpace(chosen.Name)
			if chosenName == "" {
				chosenName = chosen.ID
			}
			if agentaccounts.IsSistema(chosen.ID) {
				resolved.Provider.Account = ""
			} else {
				resolved.Provider.Account = chosen.ID
			}
			nextProvider, switchErr := a.providerForTurn(sess, resolved.Provider)
			if switchErr != nil {
				runErr = fmt.Errorf("trocar de conta para %s: %w", chosenName, switchErr)
				break
			}
			provider = nextProvider
			autoPendingAccount = acpAutoAccountValue(chosen.ID)
			opts.Summarizer = providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, a.deps.NewProvider)
			attemptOpts.Summarizer = opts.Summarizer
			autoTried = accountswitch.MarkTried(autoTried, chosen.ID, chosen.Name)
			note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountCandidateSkipped, autoProbationCandidateName, chosenName) + "\n")
			continue
		}
		if partialTotal != "" || attemptTools > 0 || attemptToolText != "" || acpagent.IsUsageLimitText(runErr.Error()) {
			confirmPendingAccount()
		}
		if autoThreshold == 0 || autoProbe == nil || ctx.Err() != nil || !acpagent.IsUsageLimitText(runErr.Error()) {
			break
		}
		chosen, found, earliest := accountswitch.NextExcluding(ctx, autoCatalogID, resolved.Provider.Account, autoThreshold, autoProbe, accountswitch.MarkTried(autoTried, resolved.Provider.Account))
		if !found {
			reset := earliest
			hit, reached, probeErr := a.acpCurrentHit(ctx, provider, resolved.Provider, autoCatalogID, autoThreshold, autoProbe)
			if probeErr != nil {
				note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountPrecheckFailed, probeErr) + "\n")
			} else if reached && !hit.ResetsAt.IsZero() && (reset.IsZero() || hit.ResetsAt.Before(reset)) {
				reset = hit.ResetsAt
			}
			note.text("\n\n[qg warning] " + acpAutoNoAccountText(accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account), reset) + "\n")
			break
		}
		oldName := accountswitch.DisplayName(autoCatalogID, resolved.Provider.Account)
		chosenName := strings.TrimSpace(chosen.Name)
		if chosenName == "" {
			chosenName = chosen.ID
		}
		prevAccount := resolved.Provider.Account
		if agentaccounts.IsSistema(chosen.ID) {
			resolved.Provider.Account = ""
		} else {
			resolved.Provider.Account = chosen.ID
		}
		nextProvider, switchErr := a.providerForTurn(sess, resolved.Provider)
		if switchErr != nil {
			runErr = fmt.Errorf("trocar de conta para %s: %w", chosenName, switchErr)
			break
		}
		provider = nextProvider
		autoProbation = true
		autoProbationPreventive = false
		autoProbationPrev = prevAccount
		autoProbationPrevName = oldName
		autoProbationCandidate = chosen.ID
		autoProbationCandidateName = chosenName
		autoProbationLimit = runErr.Error()
		autoPendingAccount = acpAutoAccountValue(chosen.ID)
		opts.Summarizer = providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, a.deps.NewProvider)
		autoTried = accountswitch.MarkTried(autoTried, chosen.ID, chosen.Name)
		note.text("\n\n[qg warning] " + i18n.T(i18n.FinalAccountSwitched, oldName, chosenName) + "\n")
		if partialTotal != "" {
			autoMergedPartial = accountswitch.ConcatVisible(autoMergedPartial, partialTotal)
		}
		if partialTotal != "" || attemptTools > 0 {
			autoHadProgress = true
			continuation := append([]qgruntime.Message(nil), result.Messages...)
			if len(continuation) == 0 {
				continuation = append(continuation, autoContinuation...)
				if len(autoContinuation) == 0 {
					continuation = append(continuation, opts.Continuation...)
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
			attemptOpts = opts
			continue
		}
		attemptOpts = opts
		attemptOpts.Continuation = autoContinuation
		attemptOpts.LoadedDeferredTools = autoContinuationLoaded
		attemptPrompt = accountswitch.ContinueInstruction
	}
	if result.FinalAnswer != "" {
		queue(messageEvent("assistant", result.FinalAnswer))
	}
	reason, stopErr := stopReasonFor(result, runErr)
	if stopErr != nil {
		return "", RPCError(codeInternalError, stopErr.Error())
	}
	if reason == StopMaxTurnRequests && result.IncompleteReason != "" {
		note.text("\n\n[qg] " + result.IncompleteReason + "\n")
	}
	events, persistenceErr := a.persistTurn(sess.id, pendingEvents)
	if persistenceErr == nil && snapshotAtEnd && len(events) > 0 && events[0].Sequence == baseSeq+1 {
		a.saveContinuation(&opts, events[len(events)-1].Sequence, result.Messages, result.LoadedDeferredTools)
	}
	sess.appendHistory(turnRecord{user: userText, assistant: result.FinalAnswer})
	a.warnPersistence(
		note,
		"save session history",
		"Could not save session history. This turn is available in memory, but future resume may miss it until storage recovers.",
		persistenceErr,
		true,
	)
	return reason, nil
}

func (a *Agent) acpCurrentHit(ctx context.Context, provider qgruntime.Provider, profile config.ProviderProfile, catalogID string, threshold int, probe accountswitch.Probe) (accountswitch.Hit, bool, error) {
	if p, ok := provider.(*acpagent.Provider); ok {
		if snapshot, has := p.LatestQuota(ctx); has {
			hit, reached := accountswitch.Reached(snapshot, threshold)
			if !reached || hit.ResetsAt.IsZero() || hit.ResetsAt.After(a.now()) {
				return hit, reached, nil
			}
			if probe == nil {
				return hit, reached, nil
			}
		}
	}
	return accountswitch.CurrentReached(ctx, catalogID, profile.Account, threshold, probe)
}

func acpClientToolEvents(provider qgruntime.Provider) int {
	if p, ok := provider.(*acpagent.Provider); ok {
		return p.ClientToolEvents()
	}
	return 0
}

func acpAutoAccountValue(id string) string {
	if agentaccounts.IsSistema(id) {
		return "sistema"
	}
	return id
}

func acpPreventiveNoAccountText(catalogID string, currentID string) string {
	name := accountswitch.DisplayName(catalogID, currentID)
	if names := accountswitch.DisconnectedNames(catalogID, currentID, accountswitch.MarkTried(nil, currentID)); len(names) > 0 {
		return i18n.T(i18n.FinalAccountPreventiveOffline, name, strings.Join(names, ", "))
	}
	return i18n.T(i18n.FinalAccountPreventiveNoSwitch, name)
}

func acpAutoNoAccountText(name string, reset time.Time) string {
	if !reset.IsZero() {
		return i18n.T(i18n.FinalAccountNoneAvailableReset, name, acpagent.FormatLimitReset(reset))
	}
	return i18n.T(i18n.FinalAccountNoneAvailable, name)
}

func stopReasonFor(result agent.Result, err error) (string, error) {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return StopCancelled, nil
		}
		if errors.Is(err, agent.ErrPermissionApprovalCanceled) {
			return StopCancelled, nil
		}
		return "", err
	}
	if result.Incomplete {
		return StopMaxTurnRequests, nil
	}
	if result.FinishReason == "length" {
		return StopMaxTokens, nil
	}
	if result.FinishReason == "content_filter" {
		return StopRefusal, nil
	}
	return StopEndTurn, nil
}

func (a *Agent) requestPermission(ctx context.Context, sessionID string, req agent.PermissionRequest) (agent.PermissionDecision, error) {
	options := buildPermissionOptions(req)
	params := RequestPermissionParams{
		SessionID: sessionID,
		ToolCall:  permissionToolCall(req),
		Options:   options,
	}
	var result RequestPermissionResult
	if err := a.conn.Call(ctx, MethodSessionRequestPerm, params, &result); err != nil {
		if errors.Is(err, context.Canceled) {
			return agent.PermissionDecision{Action: agent.PermissionDecisionCancel, Reason: "cancelled"}, nil
		}
		return agent.PermissionDecision{Action: agent.PermissionDecisionDeny, Reason: "permission request failed: " + err.Error()}, nil
	}
	return decisionFromOutcome(result.Outcome, options), nil
}

func (a *Agent) emitPlan(registry *tools.Registry, note *notifier) {
	t, ok := registry.Get("update_plan")
	if !ok {
		return
	}
	planner, ok := t.(interface{ CurrentPlan() []tools.PlanItem })
	if !ok {
		return
	}
	note.plan(planner.CurrentPlan())
}

func (a *Agent) handleSetMode(_ context.Context, params json.RawMessage) (any, error) {
	var p SetSessionModeParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid set_mode params")
	}
	sess := a.session(p.SessionID)
	if sess == nil {
		return nil, RPCError(codeInvalidParams, "unknown session: "+p.SessionID)
	}
	sess.turnMu.Lock()
	defer sess.turnMu.Unlock()
	mode := agent.PermissionMode(p.ModeID)
	switch mode {
	case agent.PermissionModeAuto, agent.PermissionModeAsk, agent.PermissionModePlan:
		sess.setMode(mode)
		(&notifier{conn: a.conn, sessionID: sess.id}).currentMode(string(mode))
		return SetSessionModeResult{}, nil
	case agent.PermissionModeUnsafe:
		return nil, RPCError(codeInvalidParams, "mode not permitted over ACP: "+p.ModeID)
	default:
		return nil, RPCError(codeInvalidParams, "unknown mode: "+p.ModeID)
	}
}

func (a *Agent) handleSetConfigOption(ctx context.Context, params json.RawMessage) (any, error) {
	var p SetSessionConfigOptionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid set_config_option params")
	}
	sess := a.session(p.SessionID)
	if sess == nil {
		return nil, RPCError(codeInvalidParams, "unknown session: "+p.SessionID)
	}
	switch p.ConfigID {
	case configIDModel:
		model := strings.TrimSpace(p.Value)
		if err := a.updateModel(ctx, sess, model, sess.restrictModels); err != nil {
			return nil, err
		}
	case configIDMode:
		sess.turnMu.Lock()
		defer sess.turnMu.Unlock()
		mode := agent.PermissionMode(p.Value)
		switch mode {
		case agent.PermissionModeAuto, agent.PermissionModeAsk, agent.PermissionModePlan:
			sess.setMode(mode)
			(&notifier{conn: a.conn, sessionID: sess.id}).currentMode(string(mode))
		case agent.PermissionModeUnsafe:
			return nil, RPCError(codeInvalidParams, "mode not permitted over ACP: "+p.Value)
		default:
			return nil, RPCError(codeInvalidParams, "unknown mode: "+p.Value)
		}
	case configIDThoughtLevel:
		a.refreshEffortOffer(ctx, sess, nil, true)
		if !sess.setEffort(strings.TrimSpace(p.Value)) {
			return nil, RPCError(codeInvalidParams, "thought level not offered for this model: "+p.Value)
		}
	case configIDAccount:
		if err := a.updateAccount(ctx, sess, strings.TrimSpace(p.Value)); err != nil {
			return nil, err
		}
	default:
		return nil, RPCError(codeInvalidParams, "unknown config option: "+p.ConfigID)
	}
	return SetSessionConfigOptionResult{ConfigOptions: a.configOptions(sess)}, nil
}

func (a *Agent) handleQGSetModel(ctx context.Context, params json.RawMessage) (any, error) {
	var p QGSetModelParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, RPCError(codeInvalidParams, "invalid _qg/set_model params")
	}
	sess := a.session(p.SessionID)
	if sess == nil {
		return nil, RPCError(codeInvalidParams, "unknown session: "+p.SessionID)
	}
	model := strings.TrimSpace(p.Model)
	if err := a.updateModel(ctx, sess, model, false); err != nil {
		return nil, err
	}
	return QGSetModelResult{Model: model}, nil
}

func (a *Agent) updateModel(ctx context.Context, sess *acpSession, model string, restrictModels bool) error {
	if restrictModels && !sess.hasModel(model) {
		return RPCError(codeInvalidParams, "unknown model: "+model)
	}
	sess.modelMu.Lock()
	sess.modelGen++
	gen := sess.modelGen
	sess.modelMu.Unlock()
	a.refreshEffortOffer(ctx, sess, nil, true)
	sess.modelMu.Lock()
	defer sess.modelMu.Unlock()
	if gen != sess.modelGen {
		return nil
	}
	if _, err := a.deps.Store.UpdateModel(sess.id, model); err != nil {
		return RPCError(codeInternalError, "save model selection: "+err.Error())
	}
	sess.setModel(model)
	return nil
}

func (a *Agent) updateAccount(ctx context.Context, sess *acpSession, value string) error {
	_, catalogID := sess.accountState()
	var fallback *config.ProviderProfile
	if !agentaccounts.Supported(catalogID) && a.deps.ResolveConfig != nil {
		if resolved, err := a.deps.ResolveConfig(sess.cwd, config.Overrides{}); err == nil && agentaccounts.Supported(resolved.Provider.CatalogID) {
			catalogID = resolved.Provider.CatalogID
			profile := resolved.Provider
			fallback = &profile
		}
	}
	if !agentaccounts.Supported(catalogID) {
		return RPCError(codeInvalidParams, i18n.T(i18n.FinalACPAccountUnsupported, value))
	}
	canonical := ""
	for _, option := range accountOptionValues(catalogID) {
		if strings.EqualFold(option.Value, value) {
			canonical = option.Value
			break
		}
	}
	if canonical == "" {
		return RPCError(codeInvalidParams, i18n.T(i18n.FinalACPAccountUnknown, value))
	}
	sess.setAccount(canonical, catalogID)
	profile := fallback
	if profile == nil {
		sess.mu.Lock()
		candidate := sess.efforts.profile
		sess.mu.Unlock()
		if candidate.CatalogID != "" {
			profile = &candidate
		}
	}
	if profile != nil {
		updated := *profile
		if agentaccounts.IsSistema(canonical) {
			updated.Account = ""
		} else {
			updated.Account = canonical
		}
		a.refreshEffortOffer(ctx, sess, &updated, true)
	}
	return nil
}

func accountOptionValues(catalogID string) []SessionConfigOptionValue {
	values := []SessionConfigOptionValue{{Value: "sistema", Name: i18n.T(i18n.FinalACPAccountSystemName)}}
	accounts, err := agentaccounts.List(catalogID)
	if err != nil {
		return values
	}
	for _, account := range accounts {
		label := account.Name
		if _, email := agentaccounts.State(catalogID, account); email != "" {
			label += " <" + email + ">"
		}
		values = append(values, SessionConfigOptionValue{Value: account.ID, Name: label})
	}
	return values
}

func (a *Agent) handleCancel(_ context.Context, params json.RawMessage) {
	var p CancelParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	if sess := a.session(p.SessionID); sess != nil {
		sess.invokeCancel()
	}
}

func (a *Agent) modeState(s *acpSession) *SessionModeState {
	return &SessionModeState{
		CurrentModeID: string(s.currentMode()),
		AvailableModes: []SessionMode{
			{ID: string(agent.PermissionModeAuto), Name: "Auto", Description: "Run safe tools automatically; ask before risky ones."},
			{ID: string(agent.PermissionModeAsk), Name: "Ask", Description: "Ask before every tool that changes state."},
			{ID: string(agent.PermissionModePlan), Name: "Plan", Description: "Read-only planning; write and shell tools are hidden."},
		},
	}
}

func (a *Agent) resolveModelChoices(ctx context.Context, cwd string) (string, []SessionConfigOptionValue, bool, effortCatalog, error) {
	resolved, err := a.deps.ResolveConfig(cwd, config.Overrides{})
	if err != nil {
		return "", nil, false, effortCatalog{}, err
	}
	efforts := effortCatalog{profile: resolved.Provider}
	selected := strings.TrimSpace(resolved.Provider.Model)
	options := make([]SessionConfigOptionValue, 0, 8)
	seen := make(map[string]bool)
	add := func(id, description string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		options = append(options, SessionConfigOptionValue{Value: id, Name: id, Description: description})
	}
	add(selected, "")
	descriptor, knownProvider := providercatalog.Get(resolved.Provider.CatalogID)
	restrictModels := knownProvider && descriptor.ID == providercatalog.QGID
	if a.deps.DiscoverModels != nil {
		discovered, discoverErr := a.deps.DiscoverModels(ctx, resolved.Provider)
		if ctx.Err() != nil {
			return "", nil, false, effortCatalog{}, ctx.Err()
		}
		if discoverErr == nil && len(discovered) > 0 {
			efforts.models = discovered
			efforts.attemptedAt = a.now()
			for _, model := range discovered {
				if restrictModels && !providermodeldiscovery.LiveModelUsable(descriptor, model) {
					continue
				}
				add(model.ID, model.Description)
			}
		} else if discoverErr != nil {
			efforts.failedAt = a.now()
		}
	}
	return selected, options, restrictModels, efforts, nil
}

func modelChoiceExists(models []SessionConfigOptionValue, model string) bool {
	for _, option := range models {
		if option.Value == model {
			return true
		}
	}
	return false
}

func (a *Agent) configOptions(s *acpSession) []SessionConfigOption {
	model, models, mode, effort, levels := s.configState()
	thoughtLevels := []SessionConfigOptionValue{{Value: thoughtLevelAuto, Name: thoughtLevelAuto, Description: "Omit reasoning_effort; the server picks the level."}}
	for _, level := range levels {
		thoughtLevels = append(thoughtLevels, SessionConfigOptionValue{Value: string(level), Name: string(level)})
	}
	currentLevel := string(effort)
	if currentLevel == "" {
		currentLevel = thoughtLevelAuto
	}
	options := []SessionConfigOption{{
		ID:           configIDModel,
		Name:         "Model",
		Description:  "Model used for this session.",
		Category:     configCategoryModel,
		Type:         configOptionTypeSelect,
		CurrentValue: model,
		Options:      models,
	}, {
		ID:           configIDMode,
		Name:         "Mode",
		Description:  "Permission mode used for this session.",
		Category:     configCategoryMode,
		Type:         configOptionTypeSelect,
		CurrentValue: string(mode),
		Options: []SessionConfigOptionValue{
			{Value: string(agent.PermissionModeAuto), Name: "Auto", Description: "Run safe tools automatically; ask before risky ones."},
			{Value: string(agent.PermissionModeAsk), Name: "Ask", Description: "Ask before every tool that changes state."},
			{Value: string(agent.PermissionModePlan), Name: "Plan", Description: "Read-only planning; write and shell tools are hidden."},
		},
	}, {
		ID:           configIDThoughtLevel,
		Name:         "Thought level",
		Description:  "Reasoning effort sent with each request for the current model.",
		Category:     configCategoryThoughtLevel,
		Type:         configOptionTypeSelect,
		CurrentValue: currentLevel,
		Options:      thoughtLevels,
	}}
	account, catalogID := s.accountState()
	if agentaccounts.Supported(catalogID) {
		currentAccount := account
		if currentAccount == "" {
			currentAccount = "sistema"
		}
		values := accountOptionValues(catalogID)
		found := false
		for _, value := range values {
			if value.Value == currentAccount {
				found = true
				break
			}
		}
		if !found && currentAccount != "sistema" {
			values = append(values, SessionConfigOptionValue{Value: currentAccount, Name: currentAccount})
		}
		options = append(options, SessionConfigOption{
			ID:           configIDAccount,
			Name:         i18n.T(i18n.FinalACPAccountOptionName),
			Description:  i18n.T(i18n.FinalACPAccountOptionDesc),
			Category:     configCategoryAccount,
			Type:         configOptionTypeSelect,
			CurrentValue: currentAccount,
			Options:      values,
		})
	}
	return options
}

func (a *Agent) persistTurn(sessionID string, inputs []sessions.AppendEventInput) ([]sessions.Event, error) {
	if a.deps.PersistEvents != nil {
		return nil, a.deps.PersistEvents(sessionID, inputs)
	}
	if a.deps.Store == nil {
		return nil, nil
	}
	return a.deps.Store.AppendEvents(sessionID, inputs)
}

func messageEvent(role, content string) sessions.AppendEventInput {
	return sessions.AppendEventInput{
		Type:    sessions.EventMessage,
		Payload: map[string]any{"role": role, "content": content},
	}
}

func toolCallEvent(call agent.ToolCall) sessions.AppendEventInput {
	return sessions.AppendEventInput{
		Type:    sessions.EventToolCall,
		Payload: sessions.ToolCallPayload(call.ID, call.Name, call.Arguments),
	}
}

func toolResultEvent(result agent.ToolResult) sessions.AppendEventInput {
	return sessions.AppendEventInput{
		Type: sessions.EventToolResult,
		Payload: sessions.ToolResultPayload(sessions.ToolResultPayloadInput{
			ToolCallID:                result.ToolCallID,
			Name:                      result.Name,
			Status:                    string(result.Status),
			Output:                    result.Output,
			ChangedFiles:              result.ChangedFiles,
			AlwaysIncludeChangedFiles: true,
		}),
	}
}

type persistedMessage struct {
	eventID string
	role    string
	content string
	tool    *ToolCallUpdate
}

func (a *Agent) loadHistory(sessionID string, requireHistoryLog bool) ([]turnRecord, []persistedMessage, error, error) {
	if a.deps.Store == nil {
		return nil, nil, nil, nil
	}
	events, eventLogPresent, err := a.deps.Store.ReadRehydratedEventsWithPresence(sessionID)
	var rehydrateWarning error
	if err != nil {
		rehydrateWarning = err
		events, eventLogPresent, err = a.deps.Store.ReadEventsWithPresence(sessionID)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if requireHistoryLog && !eventLogPresent {
		return nil, nil, nil, fmt.Errorf("qg session %s event log is missing", sessionID)
	}
	var records []turnRecord
	var messages []persistedMessage
	activeToolCalls := make(map[string]string)
	var pendingUser string
	havePending := false
	for _, e := range events {
		if e.Type == sessions.EventCompaction {
			raw, marshalErr := json.Marshal(e.Payload)
			if marshalErr != nil {
				continue
			}
			var payload struct {
				Summary string `json:"summary"`
			}
			if json.Unmarshal(raw, &payload) != nil || strings.TrimSpace(payload.Summary) == "" {
				continue
			}
			messages = append(messages, persistedMessage{
				eventID: persistedMessageIdentity(sessionID, e),
				role:    "assistant",
				content: payload.Summary,
			})
			records = append(records, turnRecord{user: pendingUser, assistant: payload.Summary})
			pendingUser = ""
			havePending = false
			continue
		}
		if e.Type == sessions.EventToolCall || e.Type == sessions.EventToolResult {
			if upd := replayToolUpdate(e); upd != nil {
				rawID := upd.ToolCallID
				if e.Type == sessions.EventToolResult {
					replayID, ok := activeToolCalls[rawID]
					if !ok {
						continue
					}
					upd.ToolCallID = replayID
					delete(activeToolCalls, rawID)
				} else {
					replayID := replayToolCallID(persistedMessageIdentity(sessionID, e))
					activeToolCalls[rawID] = replayID
					upd.ToolCallID = replayID
				}
				messages = append(messages, persistedMessage{
					eventID: persistedMessageIdentity(sessionID, e),
					tool:    upd,
				})
			}
			continue
		}
		if e.Type != sessions.EventMessage {
			continue
		}
		raw, err := json.Marshal(e.Payload)
		if err != nil {
			continue
		}
		var msg struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		switch msg.Role {
		case "user":
			messages = append(messages, persistedMessage{eventID: persistedMessageIdentity(sessionID, e), role: msg.Role, content: msg.Content})
			if havePending {
				records = append(records, turnRecord{user: pendingUser})
			}
			pendingUser = msg.Content
			havePending = true
		case "assistant":
			messages = append(messages, persistedMessage{eventID: persistedMessageIdentity(sessionID, e), role: msg.Role, content: msg.Content})
			records = append(records, turnRecord{user: pendingUser, assistant: msg.Content})
			pendingUser = ""
			havePending = false
		}
	}
	if havePending {
		records = append(records, turnRecord{user: pendingUser})
	}
	return records, messages, rehydrateWarning, nil
}

func replayToolUpdate(event sessions.Event) *ToolCallUpdate {
	raw, err := json.Marshal(event.Payload)
	if err != nil {
		return nil
	}
	var payload struct {
		Name         string   `json:"name"`
		ToolCallID   string   `json:"toolCallId"`
		ID           string   `json:"id"`
		Arguments    string   `json:"arguments"`
		Status       string   `json:"status"`
		Output       string   `json:"output"`
		ChangedFiles []string `json:"changedFiles"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	id := payload.ToolCallID
	if id == "" {
		id = payload.ID
	}
	if id == "" {
		return nil
	}
	if event.Type == sessions.EventToolCall {
		upd := toolCallStart(agent.ToolCall{ID: id, Name: payload.Name, Arguments: payload.Arguments})
		return &upd
	}
	status := tools.Status(payload.Status)
	if status == "" {
		status = tools.StatusOK
	}
	upd := toolCallResult(agent.ToolResult{
		ToolCallID:   id,
		Name:         payload.Name,
		Status:       status,
		Output:       payload.Output,
		ChangedFiles: append([]string(nil), payload.ChangedFiles...),
	})
	return &upd
}

func persistedMessageIdentity(sessionID string, event sessions.Event) string {
	if event.ID != "" {
		return event.ID
	}
	return fmt.Sprintf("%s:%d", sessionID, event.Sequence)
}

func replayMessageID(eventID string) string {
	return replayOpaqueID("message", eventID)
}

func replayToolCallID(eventID string) string {
	return replayOpaqueID("tool-call", eventID)
}

func replayOpaqueID(kind, eventID string) string {
	sum := sha256.Sum256([]byte("qg-acp-" + kind + ":" + eventID))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (a *Agent) warnPersistence(note *notifier, action string, message string, err error, notify bool) {
	if err == nil {
		return
	}
	sessionID := ""
	if note != nil {
		sessionID = note.sessionID
	}
	log.Printf("qg acp: failed to %s for session %s: %v", action, sessionID, err)
	if note != nil && notify {
		note.text("\n\n[qg warning] " + message + "\n")
	}
}

func buildPrompt(history []turnRecord, userText string) string {
	if len(history) == 0 {
		return userText
	}
	var b strings.Builder
	b.WriteString("Conversation so far:\n")
	for _, t := range history {
		b.WriteString("User: ")
		b.WriteString(t.user)
		b.WriteString("\n")
		if t.assistant != "" {
			b.WriteString("Assistant: ")
			b.WriteString(t.assistant)
			b.WriteString("\n")
		}
	}
	b.WriteString("\n---\nContinue with this request:\n")
	b.WriteString(userText)
	return b.String()
}

func promptImages(blocks []ContentBlock) []qgruntime.ImageBlock {
	var images []qgruntime.ImageBlock
	for _, blk := range blocks {
		if blk.Type != "image" || blk.Data == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(blk.Data)
		if err != nil {
			continue
		}
		images = append(images, qgruntime.ImageBlock{MediaType: blk.MimeType, Data: data})
	}
	return images
}

func (a *Agent) registerSession(id, cwd string, history []turnRecord, model string, models []SessionConfigOptionValue, restrictModels bool, efforts effortCatalog) (*acpSession, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing := a.sessions[id]; existing != nil {
		return existing, true
	}
	accountCatalogID := efforts.profile.CatalogID
	account := ""
	if agentaccounts.Supported(accountCatalogID) {
		account = strings.TrimSpace(efforts.profile.Account)
		if agentaccounts.IsSistema(account) {
			account = "sistema"
		} else {
			account = strings.ToLower(account)
		}
	}
	sess := &acpSession{id: id, cwd: cwd, mode: agent.PermissionModeAuto, model: model, models: models, restrictModels: restrictModels, account: account, accountCatalogID: accountCatalogID, efforts: efforts, history: history}
	a.sessions[id] = sess
	return sess, false
}

func (a *Agent) refreshSessionHistory(sess *acpSession, requireHistoryLog bool) ([]turnRecord, []persistedMessage, error, error) {
	sess.turnMu.Lock()
	defer sess.turnMu.Unlock()
	history, messages, warning, err := a.loadHistory(sess.id, requireHistoryLog)
	if err == nil {
		sess.setHistory(history)
	}
	return history, messages, warning, err
}

func (a *Agent) providerForTurn(sess *acpSession, profile config.ProviderProfile) (qgruntime.Provider, error) {
	data, err := json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%x", sha256.Sum256(data))
	if sess.provider != nil && sess.providerKey == key {
		return sess.provider, nil
	}
	provider, err := a.deps.NewProvider(profile)
	if err != nil {
		return nil, err
	}
	if sess.provider != nil {
		if closer, ok := sess.provider.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	}
	sess.provider = provider
	sess.providerKey = key
	return provider, nil
}

func (a *Agent) workspaceForTurn(ctx context.Context, sess *acpSession, resolved config.ResolvedConfig, mode agent.PermissionMode) (*Workspace, bool, error) {
	resolveTrust := a.deps.ResolveTrust
	if resolveTrust == nil {
		resolveTrust = func(string) (bool, bool) { return false, false }
	}
	excludeProject, trustCheckErrored := resolveTrust(sess.cwd)
	resolvedBytes, _ := json.Marshal(resolved)
	key := sess.cwd + "\x00" + string(mode) + "\x00" + resolved.Provider.Name + "\x00" + resolved.Provider.Model + "\x00" + resolved.Provider.BaseURL + "\x00" + fmt.Sprintf("%t/%t", excludeProject, trustCheckErrored) + "\x00" + string(resolvedBytes)
	if sess.workspace != nil && sess.workspaceKey == key {
		return sess.workspace, false, nil
	}
	workspace, err := a.deps.BuildWorkspace(ctx, sess.cwd, resolved, mode)
	if err != nil {
		return nil, false, err
	}
	if workspace == nil || workspace.Registry == nil {
		if workspace != nil {
			_ = workspace.Close()
		}
		return nil, false, fmt.Errorf("missing tool registry")
	}
	if sess.workspace != nil {
		_ = sess.workspace.Close()
	}
	sess.workspace = workspace
	sess.workspaceKey = key
	return workspace, true, nil
}

func (a *Agent) Close() {
	a.mu.Lock()
	sessions := make([]*acpSession, 0, len(a.sessions))
	for _, sess := range a.sessions {
		sessions = append(sessions, sess)
	}
	a.mu.Unlock()
	for _, sess := range sessions {
		sess.turnMu.Lock()
		if sess.workspace != nil {
			_ = sess.workspace.Close()
			sess.workspace = nil
			sess.workspaceKey = ""
		}
		if sess.provider != nil {
			if closer, ok := sess.provider.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
			sess.provider = nil
			sess.providerKey = ""
		}
		sess.turnMu.Unlock()
	}
}

func (a *Agent) session(id string) *acpSession {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessions[id]
}

func (s *acpSession) setCancel(cancel context.CancelFunc) {
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
}

func (s *acpSession) invokeCancel() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *acpSession) setMode(mode agent.PermissionMode) {
	s.mu.Lock()
	s.mode = mode
	s.mu.Unlock()
}

func (s *acpSession) currentMode() agent.PermissionMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

func (s *acpSession) confirmAccount(expected string, value string, catalogID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.account
	catalogIDCurrent := s.accountCatalogID
	if catalogIDCurrent == "" {
		catalogIDCurrent = s.efforts.profile.CatalogID
	}
	if current == "" && agentaccounts.Supported(catalogIDCurrent) {
		current = strings.TrimSpace(s.efforts.profile.Account)
		if agentaccounts.IsSistema(current) {
			current = "sistema"
		} else {
			current = strings.ToLower(current)
		}
	}
	if current != expected {
		return false
	}
	s.account = value
	if catalogID != "" {
		s.accountCatalogID = catalogID
	}
	return true
}

func (s *acpSession) setAccount(value, catalogID string) {
	s.mu.Lock()
	s.account = value
	if catalogID != "" {
		s.accountCatalogID = catalogID
	}
	s.mu.Unlock()
}

func (s *acpSession) accountState() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	catalogID := s.accountCatalogID
	if catalogID == "" {
		catalogID = s.efforts.profile.CatalogID
	}
	account := s.account
	if account == "" && agentaccounts.Supported(catalogID) {
		account = strings.TrimSpace(s.efforts.profile.Account)
		if agentaccounts.IsSistema(account) {
			account = "sistema"
		} else {
			account = strings.ToLower(account)
		}
	}
	return account, catalogID
}

func (s *acpSession) setModel(model string) {
	model = strings.TrimSpace(model)
	s.mu.Lock()
	found := false
	for _, option := range s.models {
		if option.Value == model {
			found = true
			break
		}
	}
	if !found && model != "" {
		s.models = append(s.models, SessionConfigOptionValue{Value: model, Name: model})
	}
	if model != s.model && !slices.Contains(s.efforts.levels(model), s.effort) {
		s.effort = ""
	}
	s.model = model
	s.mu.Unlock()
}

func (s *acpSession) setEffort(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	s.mu.Lock()
	defer s.mu.Unlock()
	if value == thoughtLevelAuto {
		s.effort = ""
		return true
	}
	effort := modelregistry.ReasoningEffort(value)
	if !slices.Contains(s.efforts.levels(s.model), effort) {
		return false
	}
	s.effort = effort
	return true
}

func (s *acpSession) turnSettings() (string, modelregistry.ReasoningEffort) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.model, s.effort
}

func (s *acpSession) claimEffortNotice(notice string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if notice == s.effortNotice {
		return false
	}
	s.effortNotice = notice
	return notice != ""
}

func (a *Agent) discoverModels(ctx context.Context, profile config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
	credentialHash := sha256.New()
	for _, value := range []string{profile.APIKey, profile.APIKeyEnv, profile.AuthMethod, profile.AgentAuthMethod, profile.Account, profile.AuthHeader, profile.AuthScheme, profile.AuthHeaderValue} {
		credentialHash.Write([]byte(value))
		credentialHash.Write([]byte{0})
	}
	headerNames := make([]string, 0, len(profile.CustomHeaders))
	for name := range profile.CustomHeaders {
		headerNames = append(headerNames, name)
	}
	slices.Sort(headerNames)
	for _, name := range headerNames {
		credentialHash.Write([]byte(name))
		credentialHash.Write([]byte{0})
		credentialHash.Write([]byte(profile.CustomHeaders[name]))
		credentialHash.Write([]byte{0})
	}
	key := profile.CatalogID + "\x00" + profile.BaseURL + "\x00" + profile.Name + "\x00" + fmt.Sprintf("%x", credentialHash.Sum(nil))
	a.discoveryMu.Lock()
	if a.discoveries == nil {
		a.discoveries = make(map[string]*effortDiscoveryCall)
	}
	if call, ok := a.discoveries[key]; ok {
		a.discoveryMu.Unlock()
		select {
		case <-call.done:
			return call.models, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &effortDiscoveryCall{done: make(chan struct{})}
	a.discoveries[key] = call
	a.discoveryMu.Unlock()
	go func() {
		call.models, call.err = a.deps.DiscoverModels(context.WithoutCancel(ctx), profile)
		a.discoveryMu.Lock()
		if a.discoveries[key] == call {
			delete(a.discoveries, key)
		}
		a.discoveryMu.Unlock()
		close(call.done)
	}()
	select {
	case <-call.done:
		return call.models, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *Agent) refreshEffortOffer(ctx context.Context, s *acpSession, profile *config.ProviderProfile, force bool) effortCatalog {
	now := a.now()
	s.mu.Lock()
	changed := profile != nil && !s.efforts.matches(*profile)
	if changed {
		s.efforts = effortCatalog{profile: *profile}
	}
	catalog := s.efforts
	s.mu.Unlock()
	if a.deps.DiscoverModels == nil {
		return catalog
	}
	if !changed && now.Sub(catalog.attemptedAt) < effortOfferMaxAge {
		return catalog
	}
	if !changed && !force && !catalog.failedAt.IsZero() && now.Sub(catalog.failedAt) < 30*time.Second {
		return catalog
	}
	models, err := a.discoverModels(ctx, catalog.profile)
	if err != nil && ctx.Err() != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.efforts
	}
	completedAt := a.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.efforts.matches(catalog.profile) {
		return s.efforts
	}
	if s.efforts.attemptedAt.After(now) {
		return s.efforts
	}
	if err == nil && len(models) > 0 {
		s.efforts.models = models
		s.efforts.attemptedAt = completedAt
		s.efforts.failedAt = time.Time{}
	} else if err != nil {
		s.efforts.failedAt = completedAt
	}
	return s.efforts
}

func (a *Agent) now() time.Time {
	if a.deps.Now != nil {
		return a.deps.Now()
	}
	return time.Now()
}

func (s *acpSession) hasModel(model string) bool {
	model = strings.TrimSpace(model)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, option := range s.models {
		if option.Value == model {
			return true
		}
	}
	return false
}

func (s *acpSession) configState() (string, []SessionConfigOptionValue, agent.PermissionMode, modelregistry.ReasoningEffort, []modelregistry.ReasoningEffort) {
	s.mu.Lock()
	defer s.mu.Unlock()
	effort, _ := s.efforts.resolve(s.model, s.effort)
	return s.model, append([]SessionConfigOptionValue(nil), s.models...), s.mode, effort, s.efforts.levels(s.model)
}

func (s *acpSession) appendHistory(rec turnRecord) {
	s.mu.Lock()
	s.history = append(s.history, rec)
	s.mu.Unlock()
}

func (s *acpSession) setHistory(history []turnRecord) {
	s.mu.Lock()
	s.history = append([]turnRecord(nil), history...)
	s.mu.Unlock()
}

func (s *acpSession) snapshotHistory() []turnRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]turnRecord(nil), s.history...)
}

func sameWorkspace(left, right string) bool {
	if left == right {
		return true
	}
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}
