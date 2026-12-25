package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/lsp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/notify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/yieldnow"
)

type runController struct {
	model                   model
	runID                   int
	runCtx                  context.Context
	prompt                  string
	images                  []qgruntime.ImageBlock
	runOptions              tuiAgentRunOptions
	nextMessage             nextMessageStreamFilter
	callCatalog             map[string]qgaccount.ModelInfo
	started                 time.Time
	firstTokenElapsed       time.Duration
	firstTokenSeen          bool
	toolCalls               int
	rows                    []transcriptRow
	usageEvents             []qgruntime.Usage
	sessionEvents           []pendingSessionEvent
	usageModelID            string
	usageModelIDs           []string
	specReview              *pendingSpecReviewPrompt
	options                 agent.Options
	runSessionID            string
	runGoalKey              string
	continuationEligible    bool
	goalAwareRun            bool
	peerAwareRun            bool
	turnHead                int
	flushedLive             []sessions.Event
	liveAppendErr           error
	liveBroken              bool
	runPrefixTools          string
	runPrefixSystem         string
	runArmed                bool
	runCompacted            bool
	compactedSinceMainUsage bool
	callSeq                 map[string]int
	reasoningText           string
	reasoningSeq            int
	reasoningStarted        time.Time
	reasoningLast           time.Time
	interleaveSeq           int
}

func newRunController(m model, runID int, runCtx context.Context, prompt string, images []qgruntime.ImageBlock, runOptions tuiAgentRunOptions) *runController {
	m.agentOptions.ReasoningEffort = string(m.currentEffort())
	callCatalog := map[string]qgaccount.ModelInfo{}
	for _, candidate := range m.discoveredModelsForActiveProvider() {
		if candidate.Source == "live" && candidate.APIModel != nil {
			callCatalog[strings.ToLower(candidate.ID)] = *candidate.APIModel
		}
	}
	return &runController{
		model:       m,
		runID:       runID,
		runCtx:      runCtx,
		prompt:      prompt,
		images:      images,
		runOptions:  runOptions,
		callCatalog: callCatalog,
	}
}

func (c *runController) cmd() tea.Cmd {
	return func() tea.Msg {
		return c.execute()
	}
}

func (c *runController) execute() tea.Msg {
	c.started = c.model.now()
	if c.model.turnTimer != nil {
		c.model.turnTimer.start(c.started)
	}
	c.firstTokenSeen = false
	c.firstTokenElapsed = 0
	c.toolCalls = 0
	c.rows = []transcriptRow{}
	c.usageEvents = []qgruntime.Usage{}
	c.sessionEvents = []pendingSessionEvent{}
	c.usageModelID = c.model.modelName
	c.usageModelIDs = []string{}
	c.specReview = nil
	if c.model.awaitToolReadiness != nil {
		c.model.awaitToolReadiness(c.runCtx)
	}
	c.buildAgentOptions()
	c.initSessionPersistence()
	c.wireInterleave()
	c.wireRunIdentity()
	c.wireContextTracking()
	if cleanup := c.setupLSP(); cleanup != nil {
		defer cleanup()
	}
	c.wirePermissions()
	c.wireStreamingTranscriptUsage()
	return c.finishRun()
}

func (c *runController) buildAgentOptions() {
	c.options = c.model.agentOptions
	c.options.Registry = cloneToolRegistry(c.model.registry)
	if c.model.mediaCatalog != nil {
		if models := c.model.mediaCatalog.Models(); models != nil {
			c.options.MediaModels = models
		}
	}
	c.goalAwareRun = !c.runOptions.specDraft && c.model.activeLoopID == "" &&
		sessions.IsResumableKind(c.model.activeSession.SessionKind)
	if c.goalAwareRun {
		c.options.Registry = c.model.goalRegistry()
	}
	if c.runOptions.registry != nil {
		c.options.Registry = cloneToolRegistry(c.runOptions.registry)
		if c.goalAwareRun && c.model.activeSession.SessionID != "" {
			for _, tool := range tools.NewGoalTools(c.model.sessionStore, c.model.activeSession.SessionID) {
				c.options.Registry.Register(tool)
			}
		}
	}
	c.peerAwareRun = c.runOptions.transientSystemPrompt != "" || c.model.sessionContainsPeerMessages()
	if c.peerAwareRun && c.model.peerService != nil {
		c.options.Registry.Register(tools.NewPeerReplyTool(c.model.peerService))
	}
	c.options.PermissionMode = c.model.permissionMode
	if c.runOptions.permissionMode != "" {
		c.options.PermissionMode = c.runOptions.permissionMode
	}
	if c.runOptions.systemPrompt != "" {
		c.options.SystemPrompt = c.runOptions.systemPrompt
	}
	if c.runOptions.transientSystemPrompt != "" {
		c.options.TransientSystemPrompt = c.runOptions.transientSystemPrompt
	} else if c.peerAwareRun {
		c.options.TransientSystemPrompt = peerTurnSystemPrompt
	}
	if c.goalAwareRun {
		c.options.SystemPrompt = c.model.goalSystemPrompt(c.options.SystemPrompt)
	}
}

func (c *runController) initSessionPersistence() {
	c.runSessionID = c.model.activeSession.SessionID
	c.runGoalKey = c.model.continuationKey(c.model.activeSession)
	c.continuationEligible = !c.runOptions.specDraft && c.runOptions.registry == nil &&
		c.runOptions.systemPrompt == "" && c.runOptions.transientSystemPrompt == "" &&
		c.runOptions.permissionMode == "" && !c.runOptions.goalContinuation &&
		c.model.activeLoopID == "" && sessions.IsResumableKind(c.model.activeSession.SessionKind) && !c.peerAwareRun
	c.turnHead = c.model.activeSession.EventCount
	c.flushedLive = []sessions.Event{}
	c.liveAppendErr = nil
	c.liveBroken = false
}

func (c *runController) queueLiveEvents(inputs []pendingSessionEvent) {
	if len(inputs) == 0 {
		return
	}
	c.sessionEvents = append(c.sessionEvents, inputs...)
	if c.liveBroken || c.model.sessionStore == nil || c.model.activeSession.SessionID == "" {
		return
	}
	storeInputs := make([]sessions.AppendEventInput, 0, len(inputs))
	for _, event := range inputs {
		storeInputs = append(storeInputs, sessions.AppendEventInput{Type: event.Type, Payload: event.Payload})
	}
	appended, err := c.model.sessionStore.AppendEvents(c.model.activeSession.SessionID, storeInputs)
	if err != nil {
		if c.liveAppendErr == nil {
			c.liveAppendErr = err
		}
		c.liveBroken = true
		return
	}
	c.flushedLive = append(c.flushedLive, appended...)
	if len(appended) > 0 {
		c.turnHead = appended[len(appended)-1].Sequence
	}
}

func (c *runController) wireInterleave() {
	if interleave := c.model.interleave; interleave != nil {
		c.interleaveSeq = 0
		c.options.InterleaveMessages = func() []qgruntime.Message {
			messages := interleave.drain()
			tracked := make([]deliveredInterleave, 0, len(messages))
			for _, message := range messages {
				c.queueLiveEvents([]pendingSessionEvent{{
					Type:    sessions.EventMessage,
					Payload: map[string]any{"role": "user", "content": message.Content},
				}})
				row := transcriptRow{kind: rowUser, text: message.Content}
				row.runID = c.runID
				c.interleaveSeq++
				row.id = fmt.Sprintf("interleave-%d-%d", c.runID, c.interleaveSeq)
				c.rows = append(c.rows, row)
				c.model.sendAgentRow(c.runID, row)
				tracked = append(tracked, deliveredInterleave{id: row.id, text: message.Content})
			}
			if len(tracked) > 0 {
				interleave.noteDelivered(tracked)
			}
			return messages
		}
	}
}

func (c *runController) wireRunIdentity() {
	c.options.SessionID = c.model.activeSession.SessionID
	c.options.ProviderName = c.model.providerIdentityName()
	c.options.ProviderLabel = c.model.providerName
	c.options.Model = c.model.modelName
	c.options.ModelRoles = config.CloneModelRoles(c.model.modelRoles)
	c.options.ResponseStyle = c.model.responseStyle
	// A suggestion is only asked for when it can actually be offered: goal
	// continuations, runs launched for a peer message and /btw side runs all
	// end by launching something else (or in another conversation), which
	// discards it. The explicit peer launch is the one carrying the peer
	// transient prompt; a normal user turn in a session that merely contains
	// peer history still counts. Runs behind queued messages keep the flag:
	// they execute like any other turn with the same prefix, and toggling
	// the instruction between them would bust the prompt cache;
	// offerComposerPrediction already declines to offer while a queue waits.
	c.options.SuggestNextMessage = c.model.composerPredictionsEnabled && !c.runOptions.specDraft &&
		c.model.activeLoopID == "" && !c.runOptions.goalContinuation &&
		c.runOptions.transientSystemPrompt == "" && !c.model.btw.active
	c.options.Cwd = c.model.cwd
	c.options.Images = c.images
	c.options.Continuation = c.runOptions.continuation
	c.options.LoadedDeferredTools = c.runOptions.loadedTools
	c.options.ExtraUserMessages = c.runOptions.extraUserMessages
	c.options.HumanPrompt = c.runOptions.humanPrompt
	wireVideoNotesIntoOptions(&c.model, &c.options)
	if signal, ok := c.model.yieldNow.(*yieldnow.Signal); ok {
		c.options.YieldNow = signal
	}
	if c.model.snapshotWriter != nil && c.model.sessionStore != nil {
		writer := c.model.snapshotWriter
		snapSessionID := c.runSessionID
		snapProvider := c.model.providerIdentityName()
		snapEffort := string(c.model.reasoningEffort)
		snapGoalKey := c.runGoalKey
		snapRunID := int64(c.model.runID)
		c.options.OnStepMessages = func(messages []qgruntime.Message, loaded []string) {
			writer.Queue(buildContinuationSnapshot(snapSessionID, c.usageModelID, snapProvider, snapEffort, snapGoalKey, c.turnHead, messages, loaded), snapRunID)
		}
	}
}

func (c *runController) wireContextTracking() {
	c.runPrefixTools = ""
	c.runPrefixSystem = ""
	c.runArmed = false
	c.runCompacted = false
	c.compactedSinceMainUsage = false
	prevOnContext := c.options.OnContext
	c.options.OnContext = func(breakdown agent.ContextBreakdown) {
		// OnContext fires before every request. A text-only step that turns
		// out not to be final (completion gate, diagnostics nudge) has no
		// tool call to trigger flushNextMessageStep, so settle the filter
		// here: a closed block is dropped (as storedAssistantText strips it
		// from history) instead of being glued to the next step's text.
		c.finishNextMessage()
		c.runPrefixTools = breakdown.PrefixToolsHash
		c.runPrefixSystem = breakdown.PrefixSystemHash
		c.runArmed = true
		if c.compactedSinceMainUsage && c.model.runtimeMessageSink != nil && breakdown.MessageTokens > 0 {
			c.model.runtimeMessageSink(agentCompactionContextMsg{runID: c.runID, tokens: breakdown.MessageTokens})
		}
		if prevOnContext != nil {
			prevOnContext(breakdown)
		}
	}
	prevOnCompaction := c.options.OnCompaction
	c.options.OnCompaction = func() {
		c.runCompacted = true
		c.compactedSinceMainUsage = true
		if prevOnCompaction != nil {
			prevOnCompaction()
		}
	}
	if c.model.newTurnSessionProvider != nil && c.model.provider != nil {
		c.options.TurnSessionProvider = c.model.newTurnSessionProvider(c.model.providerProfile, c.model.provider)
	}
	if c.model.captureRunImages != nil {
		c.model.captureRunImages(c.images)
	}
	c.options.ContextWindow = modelregistry.AgentContextWindow(c.model.modelContextWindow(c.model.modelName))
	c.options.AutoCompactLimit = c.model.autoCompactLimit
	c.options.Summarizer = providers.CompactionSummarizerFactory(c.model.providerProfile, c.model.effectiveCompactionModel(), c.model.savedProviders, c.model.newProvider)
	c.options.ContextWindowFor = func(modelID string) int {
		return modelregistry.AgentContextWindow(c.model.modelContextWindow(modelID))
	}
	if c.model.allowEscalation {
		c.options.ModelSwitcher, c.options.ModelSessionSwitcher = providers.EscalationSwitchers(
			c.model.providerProfile, c.model.provider, c.model.newProvider,
			func(modelID string) { c.usageModelID = modelID },
		)
	}
}

func (c *runController) setupLSP() func() {
	if c.runOptions.specDraft || c.options.Cwd == "" {
		return nil
	}
	lspManager := c.model.lspManager
	owned := false
	if lspManager == nil {
		lspManager = lsp.NewManager(c.options.Cwd)
		owned = true
	}
	c.options.SelfCorrect = nil
	if c.model.selfCorrectTests || c.model.megaBrain {
		c.options.SelfCorrect = agent.NewSelfCorrector(agent.NewProjectVerifier(c.options.Cwd), agent.SelfCorrectConfig{
			Enabled:           true,
			IncludeTests:      true,
			ReusePassedChecks: c.model.megaBrain,
			Autonomy:          selfCorrectAutonomyForMode(c.options.PermissionMode),
		})
	}
	c.options.FileDiagnostics = agent.NewFileDiagnostics(lspManager, c.options.Cwd)
	c.options.FileKnownClean = lspManager.KnownClean
	if !owned {
		return nil
	}
	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = lspManager.Shutdown(shutdownCtx)
	}
}

func (c *runController) stampFirstToken(at time.Time) {
	if c.firstTokenSeen {
		return
	}
	c.firstTokenSeen = true
	c.firstTokenElapsed = c.model.activeTurnElapsedAt(c.started, at)
}

func (c *runController) flushReasoning(closedAt time.Time) {
	if row, ok := reasoningTranscriptRow(fmt.Sprintf("reasoning_%d", c.reasoningSeq+1), c.runID, c.reasoningText); ok {
		if !c.reasoningStarted.IsZero() {
			if closedAt.IsZero() {
				closedAt = c.reasoningLast
			}
			if !c.reasoningLast.IsZero() && closedAt.Before(c.reasoningLast) {
				closedAt = c.reasoningLast
			}
			if elapsed := closedAt.Sub(c.reasoningStarted); elapsed > 0 {
				row.turnElapsed = elapsed
			}
		}
		c.reasoningSeq++
		c.rows = append(c.rows, row)
		c.model.sendAgentRow(c.runID, row)
	}
	c.reasoningText = ""
	c.reasoningStarted = time.Time{}
	c.reasoningLast = time.Time{}
}

func (c *runController) wirePermissions() {
	onPermissionRequest := c.options.OnPermissionRequest
	c.options.OnPermissionRequest = func(ctx context.Context, request agent.PermissionRequest) (agent.PermissionDecision, error) {
		if c.model.turnTimer != nil {
			c.model.turnTimer.pause(c.model.now())
			defer func() {
				c.model.turnTimer.resume(c.model.now())
			}()
		}
		if onPermissionRequest != nil {
			return onPermissionRequest(ctx, request)
		}
		if c.model.runtimeMessageSink == nil {
			return agent.PermissionDecision{Action: agent.PermissionDecisionDeny, Reason: "permission prompt unavailable"}, nil
		}
		if c.model.notifier != nil {
			c.model.notifier.Notify(notify.AwaitingInput, notify.DefaultMessage(notify.AwaitingInput))
		}
		decisionCh := make(chan agent.PermissionDecision, 1)
		c.model.sendPermissionRequest(c.runID, request, func(decision agent.PermissionDecision) {
			select {
			case decisionCh <- decision:
			default:
			}
		})
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.EventPermissionRequest,
			Payload: request,
		}})
		select {
		case decision := <-decisionCh:
			if strings.TrimSpace(decision.Reason) == "" {
				decision.Reason = permissionDecisionReason(permissionDecision(decision.Action))
			}
			return decision, nil
		case <-ctx.Done():
			return agent.PermissionDecision{Action: agent.PermissionDecisionDeny, Reason: ctx.Err().Error()}, ctx.Err()
		}
	}
	onAskUser := c.options.OnAskUser
	c.options.OnAskUser = func(ctx context.Context, request agent.AskUserRequest) (agent.AskUserResponse, error) {
		if onAskUser != nil {
			return onAskUser(ctx, request)
		}
		if c.model.runtimeMessageSink == nil {
			return agent.AskUserResponse{}, fmt.Errorf("ask_user prompt unavailable")
		}
		if c.model.notifier != nil && len(request.Questions) > 0 {
			c.model.notifier.Notify(notify.AwaitingInput, notify.DefaultMessage(notify.AwaitingInput))
		}
		answerCh := make(chan askUserAnswer, 1)
		c.model.sendAskUserRequest(c.runID, request, func(answers []string, human bool) {
			select {
			case answerCh <- askUserAnswer{answers: answers, human: human}:
			default:
			}
		})
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.EventMessage,
			Payload: askUserSessionPayload(request),
		}})
		select {
		case answered := <-answerCh:
			answers := answered.answers
			c.queueLiveEvents([]pendingSessionEvent{{
				Type: sessions.EventMessage,
				Payload: map[string]any{
					"role":       "ask_user_answers",
					"toolCallId": request.ToolCallID,
					"answers":    answers,
				},
			}})
			return agent.AskUserResponse{Answers: answers, Human: answered.human}, nil
		case <-ctx.Done():
			return agent.AskUserResponse{}, ctx.Err()
		}
	}
}

func (c *runController) wireStreamingTranscriptUsage() {
	c.callSeq = map[string]int{}
	c.reasoningText = ""
	c.reasoningSeq = 0
	c.reasoningStarted = time.Time{}
	c.reasoningLast = time.Time{}
	onText := c.options.OnText
	c.options.OnText = func(delta string) {
		now := c.model.now()
		c.stampFirstToken(now)
		if strings.TrimSpace(c.reasoningText) != "" {
			c.flushReasoning(now)
		}
		visible := delta
		if c.options.SuggestNextMessage {
			visible = c.nextMessage.write(delta)
		}
		if visible == "" {
			return
		}
		c.model.sendAgentText(c.runID, visible)
		if onText != nil {
			onText(visible)
		}
	}
	c.options.OnToolCallStart = func(id, name string) {
		c.model.sendToolCallStreamStart(c.runID, id, name)
	}
	c.options.OnToolCallDelta = func(id, fragment string) {
		c.model.sendToolCallStreamDelta(c.runID, id, fragment)
	}
	onReasoning := c.options.OnReasoning
	c.options.OnReasoning = func(delta string) {
		now := c.model.now()
		if strings.TrimSpace(delta) != "" {
			c.stampFirstToken(now)
		}
		if strings.TrimSpace(c.reasoningText) == "" && strings.TrimSpace(delta) != "" {
			c.reasoningStarted = now
		}
		if strings.TrimSpace(delta) != "" {
			c.reasoningLast = now
		}
		c.reasoningText += delta
		c.model.sendAgentReasoning(c.runID, delta)
		if onReasoning != nil {
			onReasoning(delta)
		}
	}
	c.options.OnRetryWait = func(info agent.RetryWaitInfo) {
		if info.DiscardedOutput {
			// The discarded attempt's held tail must not poison the retry.
			c.nextMessage.reset()
		}
		if c.model.runtimeMessageSink == nil {
			return
		}
		if !info.Active {
			c.model.runtimeMessageSink(agentRetryClearMsg{runID: c.runID})
			return
		}
		c.model.runtimeMessageSink(agentRetryWaitMsg{
			runID:     c.runID,
			attempt:   info.Attempt,
			max:       info.MaxAttempts,
			wait:      info.Wait,
			summary:   info.Summary,
			discarded: info.DiscardedOutput,
		})
	}
	onToolCall := c.options.OnToolCall
	c.options.OnToolCall = func(call agent.ToolCall) {
		c.flushReasoning(c.model.now())
		c.flushNextMessageStep()
		c.toolCalls++
		c.callSeq[call.ID]++
		row := transcriptRow{
			kind:   rowToolCall,
			id:     effectiveToolRowID(call.ID, c.callSeq[call.ID]),
			text:   "tool call: " + call.Name,
			tool:   call.Name,
			detail: argHint(call.Arguments),
			arg:    argHintSecondary(call.Arguments),
			runID:  c.runID,
		}
		if !toolCallCardSuppressedInTranscript(call.Name) {
			c.rows = append(c.rows, row)
			c.model.sendAgentRow(c.runID, row)
		}
		if call.Name == tools.ExecCommandToolName && execCallWantsTTY(call.Arguments) && c.model.runtimeMessageSink != nil {
			known := map[int]bool{}
			if controller, ok := c.model.execSessionController(); ok {
				for _, session := range controller.ExecSessions() {
					known[session.ID] = true
				}
			}
			c.model.runtimeMessageSink(interactiveExecStartMsg{runID: c.runID, known: known})
		}
		if call.Name == "Task" {
			name, desc := parseTaskCallArgs(call.Arguments)
			if c.model.runtimeMessageSink != nil {
				c.model.runtimeMessageSink(specialistStartMsg{
					runID:          c.runID,
					name:           name,
					description:    desc,
					childSessionID: call.ID,
					background:     argFlagTrue(call.Arguments, "run_in_background"),
				})
			}
		}
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.EventToolCall,
			Payload: sessions.ToolCallPayload(call.ID, call.Name, call.Arguments),
		}})
		if c.model.sessionStore != nil && c.model.activeSession.SessionID != "" {
			var args map[string]any
			if call.Arguments != "" {
				_ = json.Unmarshal([]byte(call.Arguments), &args)
			}
			if targets := tools.MutationTargets(c.model.cwd, call.Name, args); len(targets) > 0 {
				if payload, ok := c.model.sessionStore.SnapshotForCheckpoint(c.model.activeSession.SessionID, c.model.cwd, call.Name, targets); ok {
					c.queueLiveEvents([]pendingSessionEvent{{
						Type:    sessions.EventSessionCheckpoint,
						Payload: payload,
					}})
				}
			}
		}
		if onToolCall != nil {
			onToolCall(call)
		}
	}
	usageTracker := newTaskUsageTracker(c.runID, c.model.runtimeMessageSink)
	c.options.OnToolProgress = func(toolCallID string, event streamjson.Event) {
		usageTracker.progress(toolCallID, event)
	}
	onToolResult := c.options.OnToolResult
	c.options.OnToolResult = func(result agent.ToolResult) {
		if c.runOptions.specDraft {
			if info, ok := tuiSpecReviewFromToolResult(result, c.model.activeSession.SessionID); ok {
				c.specReview = &info
			}
		}
		row := transcriptRow{
			kind:            rowToolResult,
			id:              effectiveToolRowID(result.ToolCallID, c.callSeq[result.ToolCallID]),
			text:            toolResultRowText(result),
			tool:            result.Name,
			status:          result.Status,
			detail:          withMediaCaption(result.Name, toolResultDetail(result), result.Meta),
			meta:            result.Meta,
			runID:           c.runID,
			changedFiles:    result.ChangedFiles,
			changeSummaries: result.ChangeSummaries,
		}
		if !toolResultCardSuppressedInTranscript(result.Name, result.Status) {
			c.rows = append(c.rows, row)
			c.model.sendAgentRow(c.runID, row)
			if mediaRow, ok := mediaImageRow(row.id+"/img", c.runID, result.Name, result.Status, result.Meta, result.Images, c.model.cwd); ok {
				c.rows = append(c.rows, mediaRow)
				c.model.sendAgentRow(c.runID, mediaRow)
			}
		}
		if result.Name == "update_plan" && c.model.registry != nil {
			if planTool, ok := c.model.registry.Get("update_plan"); ok {
				if reader, ok := planTool.(interface{ CurrentPlan() []tools.PlanItem }); ok {
					if c.model.runtimeMessageSink != nil {
						c.model.runtimeMessageSink(planUpdateMsg{runID: c.runID, items: reader.CurrentPlan()})
					}
				}
			}
		}
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.EventToolResult,
			Payload: toolResultSessionPayload(result),
		}})
		if result.Name == "Task" {
			status := specialistCompleted
			if result.Status == tools.StatusError {
				status = specialistError
			}
			childSessionID := result.ToolCallID
			if sid, ok := result.Meta["session_id"]; ok && sid != "" {
				childSessionID = sid
			}
			if c.model.runtimeMessageSink != nil {
				c.model.runtimeMessageSink(specialistCompleteMsg{
					runID:          c.runID,
					toolCallID:     result.ToolCallID,
					childSessionID: childSessionID,
					status:         status,
					errorMsg:       result.Output,
				})
			}
		}
		if result.Name == "swarm_collect" && len(result.Meta) > 0 && c.model.runtimeMessageSink != nil {
			c.model.runtimeMessageSink(swarmSessionsMsg{runID: c.runID, sessions: result.Meta})
		}
		if onToolResult != nil {
			onToolResult(result)
		}
	}
	onPermission := c.options.OnPermission
	c.options.OnPermission = func(event agent.PermissionEvent) {
		if permissionEventIsNoteworthy(event) {
			row := permissionTranscriptRow(event)
			row.runID = c.runID
			c.rows = append(c.rows, row)
			c.model.sendAgentRow(c.runID, row)
		}
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.PermissionEventType(string(event.Action)),
			Payload: sessions.PermissionPayload(event.SessionPayloadInput()),
		}})
		if onPermission != nil {
			onPermission(event)
		}
	}
	onProgress := c.options.OnUsageProgress
	c.options.OnUsageProgress = func(event qgruntime.Usage) {
		if c.model.runtimeMessageSink != nil {
			c.model.runtimeMessageSink(agentUsageProgressMsg{runID: c.runID, usage: event})
		}
		if onProgress != nil {
			onProgress(event)
		}
	}
	onUsage := c.options.OnUsage
	c.options.OnUsage = func(event qgruntime.Usage) {
		callModelID := c.usageModelID
		if event.ModelID != "" {
			callModelID = event.ModelID
		}
		receipt := callUsageRow(c.runID, len(c.usageEvents)+1, callModelID, event, c.callCatalog[strings.ToLower(callModelID)])
		if descriptor, ok := c.model.activeProviderDescriptor(); ok && descriptor.Agent != nil {
			if receipt.meta == nil {
				receipt.meta = map[string]string{}
			}
			receipt.meta["agent"] = "1"
		}
		if c.runArmed {
			if receipt.meta == nil {
				receipt.meta = map[string]string{}
			}
			receipt.meta["cache_prefix_tools"] = c.runPrefixTools
			receipt.meta["cache_prefix_system"] = c.runPrefixSystem
			if c.runCompacted {
				receipt.meta["cache_compacted"] = "1"
			}
			c.runArmed = false
			c.runCompacted = false
		}
		c.rows = append(c.rows, receipt)
		c.model.sendAgentRow(c.runID, receipt)
		c.usageEvents = append(c.usageEvents, event)
		c.usageModelIDs = append(c.usageModelIDs, callModelID)
		payload := sessions.UsagePayload(event)
		payload["model"] = callModelID
		if event.Summarizer {
			payload["summarizer"] = true
		} else {
			c.compactedSinceMainUsage = false
		}
		payload["call_id"] = receipt.id
		payload["call_label"] = receipt.text
		payload["call_tokens"] = receipt.meta["tokens"]
		payload["cost_exact"] = receipt.meta["amount"]
		payload["cost_currency"] = receipt.meta["currency"]
		payload["call_elapsed_ns"] = event.Elapsed.Nanoseconds()
		if receipt.meta != nil && receipt.meta["agent"] == "1" {
			payload["agent"] = true
		}
		c.queueLiveEvents([]pendingSessionEvent{{
			Type:    sessions.EventUsage,
			Payload: payload,
		}})
		c.model.sendAgentUsage(c.runID, callModelID, event, receipt)
		if onUsage != nil {
			onUsage(event)
		}
	}
}

// flushNextMessageStep settles the streaming filter when a step ends
// without becoming the final answer (a tool call follows), with the same
// semantics as the end of a run: a valid closed block is dropped, matching
// storedAssistantText stripping it from the stored history, and anything
// else held is released so a would-be block in intermediate text stays visible.
func (c *runController) flushNextMessageStep() {
	if !c.options.SuggestNextMessage {
		return
	}
	if visible := c.nextMessage.finish(); visible != "" {
		c.model.sendAgentText(c.runID, visible)
	}
}

// finishNextMessage settles the streaming filter at a step boundary,
// before each request and at the end of a run: a valid closed block stays
// hidden (and is dropped), anything else held is released.
func (c *runController) finishNextMessage() {
	if !c.options.SuggestNextMessage {
		return
	}
	if visible := c.nextMessage.finish(); visible != "" {
		c.model.sendAgentText(c.runID, visible)
	}
}

func (c *runController) finishRun() tea.Msg {
	if c.model.captureRunOptions != nil {
		c.model.captureRunOptions(c.options)
	}
	result, err := agent.Run(c.runCtx, c.prompt, c.model.provider, c.options)
	c.finishNextMessage()
	if c.model.runtimeMessageSink != nil {
		// Force the text coalescer to drain buffered text (held up to 16ms)
		// before the agentResponseMsg below is handled and clears
		// activeRunID: any non-text message makes it flush synchronously.
		// agentTextFlushMsg is a sink-only no-op marker for exactly this.
		c.model.runtimeMessageSink(agentTextFlushMsg{runID: c.runID})
	}
	if err != nil {
		c.flushReasoning(c.model.now())
		if c.runCtx.Err() == nil {
			c.queueLiveEvents([]pendingSessionEvent{{
				Type:    sessions.EventError,
				Payload: map[string]any{"message": err.Error()},
			}})
		}
		msg := agentResponseMsg{runID: c.runID, rows: c.rows, usageEvents: c.usageEvents, usageModelID: c.usageModelID, usageModelIDs: c.usageModelIDs, sessionEvents: c.sessionEvents, err: err, goalAware: c.goalAwareRun, turnTools: c.toolCalls, turnElapsed: c.model.activeTurnElapsed(c.started), persistErr: c.liveAppendErr, flushedEvents: c.flushedLive}
		if c.compactedSinceMainUsage && len(result.Messages) > 0 {
			msg.postCompactTokens = compactedContextTokens(result.Messages, nil, 0)
			msg.hasPostCompactTokens = msg.postCompactTokens > 0
		}
		if c.continuationEligible && c.runSessionID != "" && len(result.Messages) > 0 {
			msg.continuation = &turnContinuation{
				sessionID:   c.runSessionID,
				modelID:     c.usageModelID,
				goalKey:     c.runGoalKey,
				messages:    append([]qgruntime.Message(nil), result.Messages...),
				loadedTools: append([]string(nil), result.LoadedDeferredTools...),
				runID:       int64(c.runID),
			}
		}
		return msg
	}
	if c.runOptions.specDraft {
		if result.StopReason != agent.StopReasonSpecReviewRequired || c.specReview == nil || c.specReview.SpecID == "" || c.specReview.SpecFilePath == "" {
			eventErr := "spec draft ended without submit_spec"
			err := errors.New(i18n.T("tui.notice.spec.endedWithoutSubmit"))
			c.flushReasoning(c.model.now())
			c.queueLiveEvents([]pendingSessionEvent{{
				Type:    sessions.EventError,
				Payload: map[string]any{"message": eventErr},
			}})
			return agentResponseMsg{runID: c.runID, rows: c.rows, usageEvents: c.usageEvents, usageModelID: c.usageModelID, usageModelIDs: c.usageModelIDs, sessionEvents: c.sessionEvents, err: err, goalAware: c.goalAwareRun, turnTools: c.toolCalls, turnElapsed: c.model.activeTurnElapsed(c.started), persistErr: c.liveAppendErr, flushedEvents: c.flushedLive}
		}
		c.flushReasoning(c.model.now())
		return agentResponseMsg{runID: c.runID, rows: c.rows, usageEvents: c.usageEvents, usageModelID: c.usageModelID, usageModelIDs: c.usageModelIDs, sessionEvents: c.sessionEvents, specReview: c.specReview, goalAware: c.goalAwareRun, turnTools: c.toolCalls, turnElapsed: c.model.activeTurnElapsed(c.started), persistErr: c.liveAppendErr, flushedEvents: c.flushedLive}
	}
	c.flushReasoning(c.model.now())
	elapsed := c.model.activeTurnElapsed(c.started)
	answer, nextMessage := result.FinalAnswer, ""
	if c.options.SuggestNextMessage {
		answer, nextMessage = agent.SplitNextMessage(result.FinalAnswer)
	}
	c.rows = append(c.rows, transcriptRow{
		kind:        rowAssistant,
		text:        answer,
		final:       true,
		turnTools:   c.toolCalls,
		turnElapsed: elapsed,
	})
	if notice := result.TruncationNotice(); notice != "" {
		c.rows = append(c.rows, transcriptRow{kind: rowSystem, text: notice})
	}
	assistantPayload := map[string]any{
		"role":    "assistant",
		"content": answer,
	}
	if tools := qgruntime.NormalizeClientToolUses(result.ClientTools); len(tools) > 0 {
		assistantPayload["clientTools"] = tools
	}
	c.queueLiveEvents([]pendingSessionEvent{{
		Type:    sessions.EventMessage,
		Payload: assistantPayload,
	}})
	var continuation *turnContinuation
	if c.continuationEligible && c.runSessionID != "" && len(result.Messages) > 0 {
		continuation = &turnContinuation{
			sessionID:   c.runSessionID,
			modelID:     c.usageModelID,
			goalKey:     c.runGoalKey,
			messages:    append([]qgruntime.Message(nil), result.Messages...),
			loadedTools: append([]string(nil), result.LoadedDeferredTools...),
			runID:       int64(c.runID),
		}
	}
	var postCompactTokens int
	var hasPostCompactTokens bool
	if c.compactedSinceMainUsage && len(result.Messages) > 0 {
		postCompactTokens = compactedContextTokens(result.Messages, nil, 0)
		hasPostCompactTokens = postCompactTokens > 0
	}
	return agentResponseMsg{runID: c.runID, rows: c.rows, usageEvents: c.usageEvents, postCompactTokens: postCompactTokens, hasPostCompactTokens: hasPostCompactTokens, usageModelID: c.usageModelID, usageModelIDs: c.usageModelIDs, sessionEvents: c.sessionEvents, goalAware: c.goalAwareRun, turnTools: c.toolCalls, turnElapsed: elapsed, ttft: c.firstTokenElapsed, continuation: continuation, persistErr: c.liveAppendErr, flushedEvents: c.flushedLive, nextMessage: nextMessage}
}
