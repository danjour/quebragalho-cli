package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/jsonschema"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
)

const maxTurnsAnswer = "Agent reached maximum number of turns without a final answer."
const maxTurnsFinalAnswerPrompt = "You have reached the tool-turn limit. Do not call tools. Give a concise final answer now: summarize what you completed, what you found, and any remaining blockers."

const FallbackMaxTurns = 12

const (
	toolResultMetaControl       = "control"
	toolResultControlSpecReview = "spec_review_required"
)

const droppedToolCallNotice = "Your previous tool call was malformed (it was missing a tool name) and was not executed. " +
	"Re-issue the tool call with a valid tool name and JSON arguments, or reply with your final answer."

const escalationFailedNoticePrefix = "Note: could not switch to the requested model"

func Run(ctx context.Context, prompt string, provider Provider, options Options) (result Result, err error) {
	if provider == nil {
		return Result{}, errors.New("agent provider is required")
	}
	var compiledSchema *jsonschema.Schema
	if rawSchema := strings.TrimSpace(options.OutputSchema); rawSchema != "" {
		compiled, schemaErr := jsonschema.Compile([]byte(rawSchema))
		if schemaErr != nil {
			return Result{}, fmt.Errorf("invalid output schema: %w", schemaErr)
		}
		compiledSchema = compiled
	}

	if options.Trace != nil {
		ctx = trace.WithContext(ctx, options.Trace)
		options.Trace.Start()
		originalOnUsage := options.OnUsage
		options.OnUsage = func(usage Usage) {
			if originalOnUsage != nil {
				originalOnUsage(usage)
			}
			options.Trace.Counter(trace.CounterInputTokens, int64(usage.InputTokens))
			options.Trace.Counter(trace.CounterCachedInputTokens, int64(usage.CachedInputTokens))
			options.Trace.Counter(trace.CounterCacheWriteTokens, int64(usage.CacheWriteTokens))
			options.Trace.Counter(trace.CounterOutputTokens, int64(usage.OutputTokens))
		}
	}

	lifecycle := newRunLifecycle(&options)
	if sessionErr := lifecycle.openSession(ctx, provider); sessionErr != nil {
		return Result{}, sessionErr
	}
	defer lifecycle.closeSession()
	lifecycle.prewarmSession(ctx)
	lifecycle.useSessionProvider()

	maxTurns := options.MaxTurns
	if maxTurns <= 0 {
		maxTurns = FallbackMaxTurns
	}

	registry := options.Registry
	if registry == nil {
		registry = tools.NewRegistry()
	}

	permissionMode := options.PermissionMode
	if permissionMode == "" {
		permissionMode = PermissionModeAuto
	}
	runPermissions := &permissionRunState{}
	lifecycle.permissions = runPermissions
	options.runPermissions = runPermissions
	defer lifecycle.cleanupPermissions()

	promptParts := buildSystemPromptParts(options)
	var providerPermissionRequest func(context.Context, qgruntime.PermissionRequest) (qgruntime.PermissionDecision, error)
	if options.OnPermissionRequest != nil {
		permissionRequest := options.OnPermissionRequest
		providerPermissionRequest = func(ctx context.Context, req qgruntime.PermissionRequest) (qgruntime.PermissionDecision, error) {
			title := redaction.RedactString(req.Title, redaction.Options{})
			detail := redaction.RedactString(req.Detail, redaction.Options{})
			toolName := strings.TrimSpace(req.ToolName)
			if toolName == "" {
				toolName = strings.TrimSpace(title)
			}
			if provider := strings.TrimSpace(req.ProviderName); provider != "" && toolName != "" {
				toolName = provider + ": " + toolName
			} else if provider != "" {
				toolName = provider
			}
			reason := strings.TrimSpace(title)
			if reason == "" {
				reason = strings.TrimSpace(detail)
			}
			var decisions []PermissionDecisionAction
			for _, action := range req.AvailableDecisions {
				decisions = append(decisions, PermissionDecisionAction(strings.TrimSpace(action)))
			}
			decision, err := permissionRequest(ctx, PermissionRequest{
				ToolCallID:         req.ToolCallID,
				ToolName:           toolName,
				Action:             PermissionActionPrompt,
				PermissionMode:     permissionMode,
				SideEffect:         strings.TrimSpace(req.Kind),
				Reason:             reason,
				Scope:              strings.TrimSpace(detail),
				AvailableDecisions: decisions,
				Args: map[string]any{
					"provider": req.ProviderName,
					"title":    title,
					"kind":     req.Kind,
					"detail":   detail,
				},
			})
			return qgruntime.PermissionDecision{Action: string(decision.Action), Reason: decision.Reason}, err
		}
	}
	planner := newContextPlanner(contextPlannerConfig{
		contextWindow:  options.ContextWindow,
		promptCacheKey: options.SessionID,
		promptParts:    promptParts,
		permissionMode: string(permissionMode),
		depth:          options.Depth,
		sessionID:      options.SessionID,
		// Only this main planner carries the next-message instruction into
		// requests. The compaction summarizer uses its own planner: its output
		// becomes a persisted summary, not a user-facing final answer, so it
		// must not be asked for a suggestion. Requests rebuilt after a
		// compaction (or a reactive-compaction retry) go through Plan here.
		suggestNextMessage:  options.SuggestNextMessage,
		onPermissionRequest: providerPermissionRequest,
	})
	toolDefCache := schemaRenderMemo{}
	loaded := map[string]bool{}
	runTurn := newTurnState(seedRunMessages(promptParts, prompt, options), loaded, toolDefCache)
	if len(options.Continuation) > 0 {
		runTurn.seedLoaded(options.LoadedDeferredTools)
	}
	guards := newGuardState()
	task := newTaskState(prompt, options.Trace)
	onPermission := options.OnPermission
	options.OnPermission = func(event PermissionEvent) {
		task.observe(taskStateEvent{kind: taskStateEventPermission, permission: event})
		if onPermission != nil {
			onPermission(event)
		}
	}
	compactor := newCompactionState(options, task)
	defer func() {
		task.observePlanParity(result.Messages)
		task.emit()
	}()
	postEditDiagnostics := newAsyncDiagnostics(options.FileDiagnostics, options.Cwd, options.FileKnownClean)

	defer func() {
		if names := runTurn.deferredTools(); len(names) > 0 {
			result.LoadedDeferredTools = names
		}
	}()

	completion := &turnCompletionStage{
		options:     &options,
		turn:        runTurn,
		guards:      guards,
		task:        task,
		policy:      newCompletionPolicy(options.SelfCorrect != nil),
		diagnostics: postEditDiagnostics,
		schema:      compiledSchema,
	}
	interleave := &interleaveStage{options: &options, turn: runTurn}
	selfCorrection := &selfCorrectionStage{options: &options, turn: runTurn, task: task}

	result = Result{Messages: runTurn.snapshot()}
	runTurn.emitStep(options)
	dispatchSessionStart(ctx, options, prompt)
	defer lifecycle.sessionEnd(ctx, &result, &err)
	defer func() {
		if compiledSchema == nil || err != nil || completion.schemaValidated {
			return
		}
		// Guard stops answer in prose without reaching schema validation.
		if !result.Incomplete {
			result.Incomplete = true
			result.IncompleteReason = "output did not match json schema: " + result.FinalAnswer
		}
		task.observe(taskStateEvent{kind: taskStateEventCompletion, completion: completionEvaluation{Decision: CompletionIncomplete, Reason: result.IncompleteReason}})
	}()
	recovery := &streamRecovery{options: &options, turn: runTurn, compactor: compactor, planner: planner}
	pipeline := &toolExecutionPipeline{registry: registry, permissionMode: permissionMode, options: &options, turn: runTurn, guards: guards, task: task, diagnostics: postEditDiagnostics}
	modelSwitch := &modelSwitchStage{options: &options, turn: runTurn, planner: planner, compactor: compactor, lifecycle: lifecycle}
	for turn := 0; turn < maxTurns; turn++ {
		result.Turns = turn + 1

		if options.BetweenTurns != nil {
			options.BetweenTurns(ctx)
		}

		if nudge := postEditDiagnostics.drain(ctx); nudge != "" {
			runTurn.appendSuffixNote(nudge)
		}

		toolPartitionSpan := options.Trace.Span(trace.SpanToolPartition)
		exposed, _ := partitionToolsCached(registry, permissionMode, options, runTurn.loaded, runTurn.toolDefCache)
		toolPartitionSpan.End()

		compactionSpan := options.Trace.Span(trace.SpanCompaction)
		runTurn.messages = compactor.maybeCompact(ctx, lifecycle.provider, runTurn.messages, exposed)
		runTurn.suffixFused = false
		compactionSpan.End()
		plan := planner.Plan(runTurn.messages, exposed, options.ReasoningEffort)
		request := plan.Request
		recordContextPlan(options, plan)

		callRetry := newModelCallRetrier(options)
		stream, err := recovery.openStream(ctx, lifecycle.provider, callRetry, &request, exposed)
		if err != nil {
			result.Messages = runTurn.snapshot()
			return result, err
		}

		forwardingOpts := recovery.forwardingOptions()

		collected, err := recovery.collect(ctx, lifecycle.provider, stream, request, exposed, callRetry, forwardingOpts)
		if err != nil {
			if len(collected.ClientTools) > 0 {
				runTurn.appendAssistant(qgruntime.Message{
					Role:        qgruntime.MessageRoleAssistant,
					Content:     collected.Text,
					ClientTools: collected.ClientTools,
				}, options.SuggestNextMessage)
				result.ClientTools = append(result.ClientTools, collected.ClientTools...)
			}
			result.Messages = runTurn.snapshot()
			return result, err
		}

		compactor.calibrate(estimateTokens(runTurn.messages)+estimateToolDefTokens(exposed), collected.Usage.InputTokens)

		result.FinishReason = collected.FinishReason

		runTurn.appendAssistant(qgruntime.Message{
			Role:        qgruntime.MessageRoleAssistant,
			Content:     collected.Text,
			ToolCalls:   historySafeToolCalls(collected.ToolCalls),
			ClientTools: collected.ClientTools,
			Reasoning:   collected.ReasoningBlocks,
		}, options.SuggestNextMessage)
		result.ClientTools = append(result.ClientTools, collected.ClientTools...)
		runTurn.suffixFused = false
		runTurn.emitStep(options)

		if len(collected.ToolCalls) == 0 {
			if completion.finishWithoutToolCalls(ctx, collected, &result) {
				return result, nil
			}
			continue
		}

		guards.observeTurn(collected)
		for _, call := range collected.ToolCalls {
			if call.Name == planToolName {
				task.observe(taskStateEvent{kind: taskStateEventPlan, arguments: call.Arguments})
			}
		}

		failureHint, turnRequestedModel, changedFilesThisBatch, done, doneErr := pipeline.runBatch(ctx, collected, &result)
		if done {
			return result, doneErr
		}
		interleave.drain()
		selfCorrection.afterEdit(ctx, changedFilesThisBatch)

		modelSwitch.apply(ctx, turnRequestedModel)

		if collected.DroppedToolCalls > 0 {
			runTurn.appendSuffixNote(droppedToolCallNotice)
		}

		if failureHint != "" {
			runTurn.appendSuffixNote(failureHint)
		} else if reminder := guards.progressReminder(); reminder != "" {
			runTurn.appendSuffixNote(reminder)
		} else if reminder := guards.planReminder(result.Turns); reminder != "" {
			runTurn.appendSuffixNote(reminder)
		}

		runTurn.emitStep(options)
	}

	if ctx.Err() != nil {
		result.Messages = runTurn.snapshot()
		return result, ctx.Err()
	}
	if nudge := postEditDiagnostics.drainFinal(ctx); nudge != "" {
		runTurn.appendSuffixNote(nudge)
	}
	finalExposed, _ := partitionToolsCached(registry, permissionMode, options, runTurn.loaded, runTurn.toolDefCache)
	answer, finalMessages, finishReason := finalAnswerAfterMaxTurns(ctx, lifecycle.provider, planner, runTurn.messages, finalExposed, options)
	if strings.TrimSpace(answer) != "" {
		result.FinalAnswer = answer
		result.FinishReason = finishReason
		if len(finalMessages) > 0 {
			result.ClientTools = append(result.ClientTools, finalMessages[len(finalMessages)-1].ClientTools...)
		}
		result.Messages = copyMessages(finalMessages)
		runTurn.messages = finalMessages
		if compiledSchema != nil {
			if normalized, schemaErr := compiledSchema.ValidateText(answer); schemaErr == nil {
				completion.schemaValidated = true
				result.FinalAnswer = normalized
			} else {
				result.Incomplete = true
				result.IncompleteReason = "output did not match json schema: " + schemaErr.Error()
			}
		}
		runTurn.emitStep(options)
		if !result.Incomplete && options.RequireCompletionSignal {
			result.Incomplete = true
			result.IncompleteReason = "reached the max-turns limit without completing"
		}
		return result, nil
	}
	if len(finalMessages) > len(runTurn.messages) {
		result.ClientTools = append(result.ClientTools, finalMessages[len(finalMessages)-1].ClientTools...)
		runTurn.messages = finalMessages
	}

	result.FinalAnswer = maxTurnsAnswer
	result.Messages = runTurn.snapshot()
	runTurn.emitStep(options)
	if compiledSchema != nil {
		result.Incomplete = true
		result.IncompleteReason = "output did not match json schema: reached the max-turns limit without a final answer"
	} else if options.RequireCompletionSignal {
		result.Incomplete = true
		result.IncompleteReason = "reached the max-turns limit without a final answer"
	}
	return result, nil
}

func recordOutputBudgetTrace(recorder *trace.Recorder, result ToolResult) {
	if recorder == nil || result.Meta["output_budget_category"] == "" {
		return
	}
	if result.Outcome.Finalized() {
		diagnostics := result.Outcome.Diagnostics
		recorder.EmitOutputBudget(trace.OutputBudgetEvent{
			Tool:                    result.Name,
			Category:                diagnostics.Category,
			OriginalBytes:           diagnostics.OriginalBytes,
			RetainedBytes:           diagnostics.ModelBytes,
			EstimatedOriginalTokens: diagnostics.EstimatedOriginalTokens,
			EstimatedRetainedTokens: diagnostics.EstimatedModelTokens,
			Truncated:               diagnostics.Truncated,
			Reason:                  diagnostics.Reason,
			SpillCreated:            result.Outcome.Artifact != nil,
		})
		return
	}
	parseInt := func(key string) int {
		value, _ := strconv.Atoi(result.Meta[key])
		return value
	}
	spillCreated, _ := strconv.ParseBool(result.Meta["output_budget_spill_created"])
	recorder.EmitOutputBudget(trace.OutputBudgetEvent{
		Tool:                    result.Name,
		Category:                result.Meta["output_budget_category"],
		OriginalBytes:           parseInt("output_budget_original_bytes"),
		RetainedBytes:           parseInt("output_budget_retained_bytes"),
		EstimatedOriginalTokens: parseInt("output_budget_estimated_original_tokens"),
		EstimatedRetainedTokens: parseInt("output_budget_estimated_retained_tokens"),
		Truncated:               result.Truncated,
		Reason:                  result.Meta["output_budget_reason"],
		SpillCreated:            spillCreated,
	})
}

func recordContextPlan(options Options, plan contextPlan) {
	recordContextPlanTrace(options.Trace, plan)
	if options.OnContext != nil {
		options.OnContext(plan.Breakdown)
	}
}

func recordContextPlanTrace(recorder *trace.Recorder, plan contextPlan) {
	if recorder == nil {
		return
	}
	fingerprint := plan.PrefixFingerprint
	recorder.EmitPrefixHash(trace.PrefixHash{
		SystemPromptHash:       fingerprint.SystemPromptHash,
		BaseInstructionsHash:   fingerprint.BaseInstructionsHash,
		ConfirmationPolicyHash: fingerprint.ConfirmationPolicyHash,
		ProjectContextHash:     fingerprint.ProjectContextHash,
		SkillsHash:             fingerprint.SkillsHash,
		ToolsHash:              fingerprint.ToolsHash,
		SchemaHash:             fingerprint.SchemaHash,
		CompletePrefixHash:     fingerprint.CompletePrefixHash,
		InvalidationReason:     plan.Breakdown.PrefixInvalidationReason,
	})
}

func finalAnswerAfterMaxTurns(ctx context.Context, provider Provider, planner *contextPlanner, messages []qgruntime.Message, toolDefs []qgruntime.ToolDefinition, options Options) (string, []qgruntime.Message, string) {
	finalMessages := copyMessages(messages)
	finalMessages = append(finalMessages, qgruntime.Message{
		Role:    qgruntime.MessageRoleUser,
		Content: maxTurnsFinalAnswerPrompt,
	})
	plan := planner.Plan(finalMessages, toolDefs, options.ReasoningEffort)
	recordContextPlan(options, plan)
	stream, err := newModelCallRetrier(options).openStream(ctx, provider, plan.Request)
	if err != nil {
		return "", messages, ""
	}
	finalGenSpan := options.Trace.Span(trace.SpanGeneration)
	collected := qgruntime.CollectStreamWithOptions(ctx, stream, qgruntime.CollectOptions{
		OnText:          options.OnText,
		OnReasoning:     options.OnReasoning,
		OnUsage:         options.OnUsage,
		OnUsageProgress: options.OnUsageProgress,
		OnToolCallStart: options.OnToolCallStart,
		OnToolCallDelta: options.OnToolCallDelta,
	})
	finalGenSpan.End()
	if ctx.Err() != nil || collected.Error != "" || strings.TrimSpace(collected.Text) == "" {
		if len(collected.ClientTools) == 0 {
			return "", messages, ""
		}
		preserved := copyMessages(messages)
		preserved = append(preserved, qgruntime.Message{
			Role:        qgruntime.MessageRoleAssistant,
			Content:     storedAssistantText(collected.Text, options.SuggestNextMessage),
			ClientTools: collected.ClientTools,
		})
		return "", preserved, ""
	}
	finalMessages = append(finalMessages, qgruntime.Message{
		Role:        qgruntime.MessageRoleAssistant,
		Content:     storedAssistantText(collected.Text, options.SuggestNextMessage),
		ClientTools: collected.ClientTools,
	})
	return collected.Text, finalMessages, collected.FinishReason
}

func recoverableToolArguments(arguments string) (first string, ok bool) {
	dec := json.NewDecoder(strings.NewReader(arguments))
	var head json.RawMessage
	if err := dec.Decode(&head); err != nil {
		return "", false
	}
	for {
		var rest json.RawMessage
		if err := dec.Decode(&rest); err != nil {
			if errors.Is(err, io.EOF) {
				return strings.TrimSpace(string(head)), true
			}
			return "", false
		}
	}
}

func decodeToolArguments(arguments string, v any) error {
	if first, ok := recoverableToolArguments(arguments); ok {
		return json.Unmarshal([]byte(first), v)
	}
	return json.Unmarshal([]byte(arguments), v)
}

const toolArgumentsEchoLimit = 600

func argumentParseFailure(name string, err error, arguments string) (string, bool) {
	scrubbed, redacted := scrubInterceptedOutput(arguments)
	return "Error: Failed to parse arguments for " + name + ": " + err.Error() +
		"\n\nArguments as received (invalid JSON, middle omitted when long):\n" +
		clipHeadTailBytes(scrubbed, toolArgumentsEchoLimit), redacted
}

func executeToolCall(ctx context.Context, registry *tools.Registry, call ToolCall, permissionMode PermissionMode, options Options) (ToolResult, error) {
	pipeline := &toolExecutionPipeline{registry: registry, permissionMode: permissionMode, options: &options}
	return pipeline.execute(ctx, call)
}

func toolResultFromPrePermissionReject(call ToolCall, result tools.Result) ToolResult {
	result = tools.ScrubResultSecrets(result)
	output, outputRedacted := scrubInterceptedOutput(result.Output)
	display := result.Display
	summary, summaryRedacted := scrubInterceptedOutput(display.Summary)
	display.Summary = summary

	meta := result.Meta
	metaRedacted := false
	if len(result.Meta) > 0 {
		meta = make(map[string]string, len(result.Meta))
		for key, value := range result.Meta {
			scrubbed := redaction.RedactString(value, redaction.Options{})
			if scrubbed != value {
				metaRedacted = true
			}
			meta[key] = scrubbed
		}
	}

	return ToolResult{
		ToolCallID:      call.ID,
		Name:            call.Name,
		Status:          result.Status,
		Output:          output,
		Truncated:       result.Truncated,
		Meta:            meta,
		Redacted:        result.Redacted || outputRedacted || summaryRedacted || metaRedacted,
		ChangedFiles:    result.ChangedFiles,
		FileDiffs:       result.FileDiffs,
		ChangeSummaries: result.ChangeSummaries,
		Display:         display,
		LoadedTools:     loadedToolsFromResult(meta),
		RequestedModel:  meta["escalate_to_model"],
	}
}

func isRetriableToolError(result ToolResult) bool {
	if result.Status != tools.StatusError {
		return false
	}
	if result.DenialReason != DenialNone {
		return false
	}
	if result.Meta["permission_action"] == string(PermissionActionDeny) {
		return false
	}
	switch {
	case strings.Contains(result.Output, "is not enabled for this run"),
		strings.Contains(result.Output, "Permission denied for "),
		strings.Contains(result.Output, "Permission required for "),
		strings.Contains(result.Output, "Sandbox block"),
		strings.Contains(result.Output, "Sandbox approval required for "):
		return false
	}
	return true
}

func stopReasonFromToolResult(result ToolResult) StopReason {
	if result.Meta == nil {
		return ""
	}
	if result.Meta[toolResultMetaControl] == toolResultControlSpecReview {
		return StopReasonSpecReviewRequired
	}
	return ""
}
