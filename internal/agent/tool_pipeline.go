package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
	"github.com/quebragalho-dev/quebragalho-cli/internal/yieldnow"
)

type toolExecutionPipeline struct {
	registry       *tools.Registry
	permissionMode PermissionMode
	options        *Options
	turn           *turnState
	guards         *guardState
	task           *taskState
	diagnostics    *asyncDiagnostics
}

func (p *toolExecutionPipeline) execute(ctx context.Context, call ToolCall) (ToolResult, error) {
	registry := p.registry
	permissionMode := p.permissionMode
	options := *p.options
	ctx = yieldnow.WithSignal(ctx, options.YieldNow)
	tool, toolFound := registry.Get(call.Name)
	args := map[string]any{}
	if call.Freeform {
		if !toolFound || !tools.IsBuiltInApplyPatch(tool) {
			return ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Status:     tools.StatusError,
				Output:     "Error: Unsupported freeform tool call for " + call.Name + ".",
			}, nil
		}
		prepared, err := tools.PrepareFreeformApplyPatchArguments(tool, call.Arguments)
		if err != nil {
			return ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Status:     tools.StatusError,
				Output:     "Error: Invalid freeform apply_patch input: " + err.Error(),
			}, nil
		}
		args = prepared
	} else if call.Arguments != "" {
		if err := decodeToolArguments(call.Arguments, &args); err != nil {
			output, redacted := argumentParseFailure(call.Name, err, call.Arguments)
			return ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Status:     tools.StatusError,
				Output:     output,
				Redacted:   redacted,
			}, nil
		}
	}
	if isShellCommandTool(call.Name) {
		normalizeNoopAdditionalPermissions(args, options.Cwd, options.Sandbox)
	}
	toolSearchAllowed := call.Name == tools.ToolSearchToolName && !containsToolName(options.DisabledTools, tools.ToolSearchToolName)
	if !toolSearchAllowed && !ToolAllowedByFilters(call.Name, options.EnabledTools, options.DisabledTools) {
		return ToolResult{
			ToolCallID:   call.ID,
			Name:         call.Name,
			Status:       tools.StatusError,
			Output:       `Error: Tool "` + call.Name + `" is not enabled for this run.`,
			DenialReason: DenialFiltered,
		}, nil
	}
	if (permissionMode == PermissionModeSpecDraft || permissionMode == PermissionModePlan) && toolFound && !ToolAdvertised(tool, permissionMode) {
		modeName := string(permissionMode)
		return ToolResult{
			ToolCallID:   call.ID,
			Name:         call.Name,
			Status:       tools.StatusError,
			Output:       `Error: Tool "` + call.Name + `" is not available in ` + modeName + ` mode.`,
			DenialReason: DenialFiltered,
		}, nil
	}
	if toolFound {
		if rejecter, ok := tool.(tools.PrePermissionRejecter); ok {
			if result, rejected := rejecter.RejectBeforePermission(args); rejected {
				return toolResultFromPrePermissionReject(call, result), nil
			}
		}
		if _, ok := tool.(tools.BalanceSpendingTool); !ok {
			if _, partial := tool.(spendingReasoner); partial {
				return ToolResult{
					ToolCallID: call.ID,
					Name:       call.Name,
					Status:     tools.StatusError,
					Output:     "Error: tool \"" + call.Name + "\" prices balance spending but does not declare an explicit model argument (ExplicitModelArg); refusing to run ungated.",
				}, nil
			}
		}
		if modelArg := mediaModelArgOf(tool); modelArg != "" {
			kind := mediaModelKindOf(tool)
			modelID, ok := checkExplicitModelGate(args, modelArg, kind, options.MediaModels, options.HumanPrompt)
			if !ok {
				return ToolResult{
					ToolCallID: call.ID,
					Name:       call.Name,
					Status:     tools.StatusError,
					Output:     "Error: " + explicitModelRefusal(call.Name, kind, options.MediaModels),
				}, nil
			}
			args[modelArg] = modelID
		}
	}

	if toolFound && isShellCommandTool(call.Name) {
		if _, _, err := inlineAdditionalPermissionsProfile(args, options.Cwd); err != nil {
			return ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Status:     tools.StatusError,
				Output:     "Error: " + err.Error(),
			}, nil
		}
	}

	if call.Name == "ask_user" {
		return executeAskUser(ctx, registry, call, args, permissionMode, options)
	}
	if call.Name == tools.RequestPermissionsToolName {
		return executeRequestPermissions(ctx, call, args, permissionMode, options)
	}

	permissionGranted := permissionMode == PermissionModeUnsafe
	if toolFound && effectivePermission(tool, args) == tools.PermissionAllow {
		permissionGranted = true
	}
	if toolFound && tools.IsBalanceSpendingTool(tool) {
		permissionGranted = false
	}

	decisionReason := ""
	var decisionAction PermissionDecisionAction
	var decisionCommandPrefix []string
	var decisionJudgeModel string
	var decisionJudgeProbability float64
	var decisionJudgeNote string
	var permissionCleanups []func()
	defer func() {
		for i := len(permissionCleanups) - 1; i >= 0; i-- {
			if permissionCleanups[i] != nil {
				permissionCleanups[i]()
			}
		}
	}()
	if toolFound && !permissionGranted {
		if grant, ok, session := matchCommandPrefix(call.Name, args, options); ok {
			permissionGranted = true
			if session {
				decisionAction = PermissionDecisionAllowPrefix
				decisionReason = "session command prefix approval matched"
			} else {
				decisionAction = PermissionDecisionAlwaysAllowPrefix
				decisionReason = "persistent command prefix approval matched"
			}
			decisionCommandPrefix = grant.Prefix
		}
	}
	if toolFound && !permissionGranted && isShellCommandTool(call.Name) && options.Sandbox != nil {
		if profile, requested, profileErr := inlineAdditionalPermissionsProfile(args, options.Cwd); profileErr == nil && requested && options.Sandbox.CoversRequestPermissions(profile) {
			permissionGranted = true
			decisionAction = PermissionDecisionAllowForSession
			decisionReason = "requested sandbox capabilities already granted for this session"
		}
	}

	var preflightDecision *sandbox.Decision
	if toolFound && options.Sandbox != nil {
		decision := options.Sandbox.Evaluate(ctx, sandboxRequest(call.Name, tool, args, permissionGranted, permissionMode, options))
		preflightDecision = &decision
	}

	if toolFound && tools.IsBalanceSpendingTool(tool) && !permissionGranted && options.OnPermissionRequest == nil &&
		shouldRequestPermission(tool, args, permissionGranted, preflightDecision) {
		model, _ := args[mediaModelArgOf(tool)].(string)
		return ToolResult{
			ToolCallID: call.ID,
			Name:       call.Name,
			Status:     tools.StatusError,
			Output:     "Error: " + balanceApprovalRefusal(call.Name, model),
		}, nil
	}
	if toolFound && (options.OnPermissionRequest != nil || options.PermissionJudge != nil) && shouldRequestPermission(tool, args, permissionGranted, preflightDecision) {
		requestEvent, ok := buildPermissionEvent(call, tool, args, permissionGranted, permissionMode, options, preflightDecision)
		if !ok {
			requestEvent = fallbackPermissionEvent(call, tool, args, permissionMode, options)
		}
		if spender, ok := tool.(tools.BalanceSpendingTool); ok {
			reason, err := spender.SpendingApprovalReason(ctx, args)
			if err != nil || strings.TrimSpace(reason) == "" {
				if err == nil {
					err = spendingApprovalReasonMissingError(call.Name)
				}
				return ToolResult{
					ToolCallID: call.ID,
					Name:       call.Name,
					Status:     tools.StatusError,
					Output:     "Error: " + err.Error(),
				}, nil
			}
			requestEvent.Reason = reason
			requestEvent.Action = PermissionActionPrompt
		}
		request := permissionRequestFromEvent(requestEvent, args, options)
		decision, err := requestPermission(ctx, request, options)
		if err != nil {
			decision = PermissionDecision{Action: PermissionDecisionDeny, Reason: err.Error()}
		}
		noInteractiveFallback := decision.NoInteractiveFallback
		if noInteractiveFallback {
			decision.Action = ""
		} else {
			decision.Action = normalizePermissionDecisionAction(decision.Action)
		}
		if toolFound && tools.IsBalanceSpendingTool(tool) {
			switch decision.Action {
			case PermissionDecisionAllow, PermissionDecisionAllowStrict, PermissionDecisionDeny, PermissionDecisionCancel:
			default:
				reason := "gasto de mídia exige aprovação a cada geração; permissão de sessão ou permanente não vale"
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
		}
		decisionJudgeNote = strings.TrimSpace(decision.JudgeNote)
		requestEvent.JudgeNote = decisionJudgeNote
		if !noInteractiveFallback {
			decisionReason = strings.TrimSpace(decision.Reason)
			decisionAction = decision.Action
			decisionJudgeModel = strings.TrimSpace(decision.JudgeModel)
			decisionJudgeProbability = decision.JudgeProbability
		}
		switch decision.Action {
		case "":
		case PermissionDecisionAllow, PermissionDecisionAllowStrict:
			permissionGranted = true
			requestEvent.DecisionAction = decision.Action
			cleanup, err := grantNetworkForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeTurn, options)
			if err != nil {
				reason := "failed to grant network permission: " + err.Error()
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
			permissionCleanups = append(permissionCleanups, cleanup)
			cleanup, err = grantInlineAdditionalPermissions(args, sandbox.PermissionGrantScopeTurn, options)
			if err != nil {
				reason := "failed to grant additional permissions: " + err.Error()
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
			permissionCleanups = append(permissionCleanups, cleanup)
			cleanup, err = grantFilesystemForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeTurn, options)
			if err != nil {
				reason := "failed to grant filesystem permission: " + err.Error()
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
			permissionCleanups = append(permissionCleanups, cleanup)
		case PermissionDecisionAllowForSession:
			permissionGranted = true
			requestEvent.DecisionAction = decision.Action
			if shellCommandAdditionalPermissionsRequested(args) {
				cleanup, err := grantInlineAdditionalPermissions(args, sandbox.PermissionGrantScopeSession, options)
				if err != nil {
					reason := "failed to grant session additional permissions: " + err.Error()
					emitDeniedPermission(options, call, requestEvent, reason)
					return deniedPermissionResult(call, reason, requestEvent), nil
				}
				permissionCleanups = append(permissionCleanups, cleanup)
			} else if networkSandboxPrompt(requestEvent) {
				cleanup, err := grantNetworkForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeSession, options)
				if err != nil {
					reason := "failed to grant session network permission: " + err.Error()
					emitDeniedPermission(options, call, requestEvent, reason)
					return deniedPermissionResult(call, reason, requestEvent), nil
				}
				permissionCleanups = append(permissionCleanups, cleanup)
			} else if filesystemSandboxPrompt(requestEvent) {
				cleanup, err := grantFilesystemForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeSession, options)
				if err != nil {
					reason := "failed to grant session filesystem permission: " + err.Error()
					emitDeniedPermission(options, call, requestEvent, reason)
					return deniedPermissionResult(call, reason, requestEvent), nil
				}
				permissionCleanups = append(permissionCleanups, cleanup)
			} else if options.Sandbox != nil {
				if grant, err := persistSessionPermissionGrant(call.Name, args, decisionReason, options); err == nil {
					requestEvent.GrantMatched = true
					requestEvent.Grant = &grant
				}
			}
		case PermissionDecisionAllowPrefix:
			if len(request.CommandPrefix) == 0 {
				emitDeniedPermission(options, call, requestEvent, decisionReason)
				return deniedPermissionResult(call, decisionReason, requestEvent), nil
			}
			permissionGranted = true
			requestEvent.DecisionAction = decision.Action
			decisionCommandPrefix = append([]string(nil), request.CommandPrefix...)
			if options.Sandbox != nil && len(decisionCommandPrefix) > 0 {
				options.Sandbox.GrantCommandPrefixForSession(call.Name, decisionCommandPrefix)
			}
			cleanup, err := grantNetworkForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeTurn, options)
			if err != nil {
				reason := "failed to grant network permission: " + err.Error()
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
			permissionCleanups = append(permissionCleanups, cleanup)
		case PermissionDecisionAlwaysAllowPrefix:
			if len(request.CommandPrefix) == 0 {
				emitDeniedPermission(options, call, requestEvent, decisionReason)
				return deniedPermissionResult(call, decisionReason, requestEvent), nil
			}
			permissionGranted = true
			requestEvent.DecisionAction = decision.Action
			decisionCommandPrefix = append([]string(nil), request.CommandPrefix...)
			if options.Sandbox != nil && len(decisionCommandPrefix) > 0 {
				if grant, err := persistCommandPrefixGrant(call.Name, decisionCommandPrefix, decisionReason, options); err == nil {
					decisionCommandPrefix = append([]string(nil), grant.Prefix...)
				}
			}
			cleanup, err := grantNetworkForSandboxPrompt(requestEvent, sandbox.PermissionGrantScopeTurn, options)
			if err != nil {
				reason := "failed to grant network permission: " + err.Error()
				emitDeniedPermission(options, call, requestEvent, reason)
				return deniedPermissionResult(call, reason, requestEvent), nil
			}
			permissionCleanups = append(permissionCleanups, cleanup)
		case PermissionDecisionAlwaysAllow:
			permissionGranted = true
			requestEvent.DecisionAction = decision.Action
			if options.Sandbox != nil {
				if grant, err := persistPermissionGrant(call.Name, args, decisionReason, options); err == nil {
					requestEvent.GrantMatched = true
					requestEvent.Grant = &grant
				}
			}
		case PermissionDecisionCancel:
			emitCanceledPermission(options, call, requestEvent, decisionReason)
			return canceledPermissionResult(call, decisionReason, requestEvent), fmt.Errorf("%w for %s", ErrPermissionApprovalCanceled, call.Name)
		default:
			emitDeniedPermission(options, call, requestEvent, decisionReason)
			return deniedPermissionResult(call, decisionReason, requestEvent), nil
		}
	}

	if toolFound {
		if outcome, blocked := dispatchBeforeTool(ctx, options, call, args); blocked {
			return blockedByHookResult(call, outcome), nil
		}
	}
	args = shellExecutionArgsForApproval(call.Name, args, decisionAction, options)

	var progressCallback func(streamjson.Event)
	if call.Name == "Task" && options.OnToolProgress != nil {
		toolCallID := call.ID
		onProgress := options.OnToolProgress
		progressCallback = func(event streamjson.Event) {
			onProgress(toolCallID, event)
		}
	}

	if permissionMode == PermissionModeUnsafe && toolFound && isShellCommandTool(call.Name) && options.Sandbox != nil {
		enabled := true
		if cleanup, err := options.Sandbox.GrantRequestPermissions(sandbox.RequestPermissionProfile{
			Network: &sandbox.NetworkPermissions{Enabled: &enabled},
		}, sandbox.PermissionGrantScopeTurn); err == nil {
			permissionCleanups = append(permissionCleanups, cleanup)
		}
	}

	result := registry.RunWithOptions(ctx, call.Name, args, tools.RunOptions{
		PermissionGranted:          permissionGranted,
		PermissionMode:             string(permissionMode),
		Autonomy:                   options.Autonomy,
		Sandbox:                    options.Sandbox,
		ToolCallID:                 call.ID,
		SessionID:                  options.SessionID,
		Provider:                   options.ProviderName,
		Model:                      options.Model,
		ModelRoles:                 options.ModelRoles,
		ReasoningEffort:            options.ReasoningEffort,
		Depth:                      options.Depth,
		Cwd:                        options.Cwd,
		FileTracker:                options.FileTracker,
		DeferFileObservationCommit: true,
		EnabledTools:               options.EnabledTools,
		DisabledTools:              options.DisabledTools,
		Progress:                   progressCallback,
	})
	if retryResult, directResult, retried, action, reason, prefix, abortErr := maybeRetryUnsandboxedAfterSandboxRestriction(ctx, registry, call, tool, args, result, permissionMode, options, progressCallback); retried || directResult != nil || abortErr != nil {
		if directResult != nil {
			return *directResult, abortErr
		}
		result = retryResult
		permissionGranted = true
		decisionAction = action
		decisionReason = reason
		decisionJudgeModel = ""
		decisionJudgeProbability = 0
		decisionJudgeNote = ""
		if len(prefix) > 0 {
			decisionCommandPrefix = append([]string(nil), prefix...)
		}
	}
	sandboxDecision := result.SandboxDecision
	if toolFound && options.OnPermission != nil {
		if event, ok := buildPermissionEvent(call, tool, args, permissionGranted, permissionMode, options, sandboxDecision); ok {
			event.DecisionReason = decisionReason
			if decisionAction != "" {
				event.DecisionAction = decisionAction
			}
			if len(decisionCommandPrefix) > 0 {
				event.CommandPrefix = append([]string(nil), decisionCommandPrefix...)
			}
			event.JudgeModel = decisionJudgeModel
			event.JudgeProbability = decisionJudgeProbability
			event.JudgeNote = decisionJudgeNote
			options.OnPermission(event)
		}
	}
	if toolFound {
		if feedback := dispatchAfterTool(ctx, options, call, args, result); feedback != "" {
			var didRedact bool
			result.Output, didRedact = appendHookFeedback(result.Output, feedback)
			if didRedact {
				result.Redacted = true
			}
			result = registry.RebudgetAfterHook(call.Name, args, result)
		}
	}
	result = registry.CommitFileObservation(result, options.FileTracker)
	executedRisk := sandbox.Risk{}
	if preflightDecision != nil {
		executedRisk = preflightDecision.Risk
	} else if toolFound {
		executedRisk = sandbox.Classify(sandboxRequest(call.Name, tool, args, permissionGranted, permissionMode, options))
	}

	resultMeta := result.Meta
	if prMutatingShellCommand(call.Name, args) {
		stamped := make(map[string]string, len(resultMeta)+1)
		for key, value := range resultMeta {
			stamped[key] = value
		}
		stamped[PrIdentityStaleMeta] = "1"
		resultMeta = stamped
	}
	return ToolResult{
		Risk:            executedRisk,
		ToolCallID:      call.ID,
		Name:            call.Name,
		Status:          result.Status,
		Output:          result.ModelOutput(),
		Truncated:       result.Truncated,
		Meta:            resultMeta,
		Images:          result.Images,
		Redacted:        result.Redacted,
		ChangedFiles:    result.ChangedFiles,
		FileDiffs:       result.FileDiffs,
		ChangeSummaries: result.ChangeSummaries,
		Display:         result.HumanDisplay(),
		Outcome:         result.Outcome,
		LoadedTools:     loadedToolsFromResult(result.Meta),
		RequestedModel:  result.Meta["escalate_to_model"],
	}, nil
}

func (p *toolExecutionPipeline) runBatch(ctx context.Context, collected qgruntime.CollectedStream, result *Result) (string, string, []string, bool, error) {
	failureHint := ""
	turnRequestedModel := ""
	var changedFilesThisBatch []string
	var toolImageMessages []qgruntime.Message
	var precomputed []precomputedToolResult
	precomputedStart, precomputedEnd := 0, 0
	for index, call := range collected.ToolCalls {
		if index >= precomputedEnd {
			runEndExclusive := scanParallelReadEndExclusive(p.registry, collected.ToolCalls, index, *p.options)
			if runEndExclusive-index >= 2 {
				batchSpan := p.options.Trace.Span(trace.SpanToolExecution)
				precomputed = executeParallelReadBatch(ctx, p.registry, collected.ToolCalls, index, runEndExclusive, p.permissionMode, *p.options)
				batchSpan.End()
				precomputedStart, precomputedEnd = index, runEndExclusive
			}
		}
		if p.options.OnToolCall != nil {
			p.options.OnToolCall(call)
		}
		p.options.Trace.StampFirstUsefulAction()
		var toolResult ToolResult
		var abortErr error
		if index >= precomputedStart && index < precomputedEnd {
			toolResult, abortErr = precomputed[index-precomputedStart].result, precomputed[index-precomputedStart].abortErr
		} else {
			toolSpan := p.options.Trace.Span(trace.SpanToolExecution)
			toolResult, abortErr = p.execute(ctx, call)
			toolSpan.End()
		}
		p.options.Trace.Counter(trace.CounterToolCalls, 1)
		recordOutputBudgetTrace(p.options.Trace, toolResult)
		p.task.observe(taskStateEvent{kind: taskStateEventToolResult, arguments: call.Arguments, toolResult: toolResult})
		if p.options.OnToolResult != nil {
			p.options.OnToolResult(toolResult)
		}
		if strings.TrimSpace(toolResult.HumanAnswer) != "" {
			p.options.HumanPrompt = appendHumanPrompt(p.options.HumanPrompt, toolResult.HumanAnswer)
		}
		for _, name := range toolResult.LoadedTools {
			p.turn.loaded[name] = true
		}
		if turnRequestedModel == "" && toolResult.RequestedModel != "" {
			turnRequestedModel = toolResult.RequestedModel
		}
		p.turn.messages = append(p.turn.messages, qgruntime.Message{
			Role:               qgruntime.MessageRoleTool,
			Content:            toolResult.ModelOutput(),
			ToolCallID:         toolResult.ToolCallID,
			ToolCallProviderID: call.ProviderCallID,
			IsError:            toolResult.Status == tools.StatusError,
			ChangedFiles:       append([]string(nil), toolResult.ChangedFiles...),
		})
		p.turn.suffixFused = false
		if imageMessage, ok := toolResultImageMessage(toolResult); ok {
			toolImageMessages = append(toolImageMessages, imageMessage)
		}

		if abortErr == nil && ctx.Err() != nil {
			abortErr = ctx.Err()
		}
		if abortErr != nil {
			p.turn.messages = appendAbortedToolResults(p.turn.messages, collected.ToolCalls[index+1:])
			p.turn.messages = append(p.turn.messages, toolImageMessages...)
			result.Messages = p.turn.snapshot()
			p.turn.emitStep(*p.options)
			return "", "", nil, true, abortErr
		}
		if stopReason := stopReasonFromToolResult(toolResult); stopReason != "" {
			p.turn.messages = appendAbortedToolResults(p.turn.messages, collected.ToolCalls[index+1:])
			p.turn.messages = append(p.turn.messages, toolImageMessages...)
			result.FinalAnswer = toolResult.ModelOutput()
			result.StopReason = stopReason
			result.Messages = p.turn.snapshot()
			p.turn.emitStep(*p.options)
			return "", "", nil, true, nil
		}

		retriableFailure := isRetriableToolError(toolResult)
		outcome := p.guards.observeToolResult(call.Name, retriableFailure, toolResult.ModelOutput())
		if outcome.Stop {
			p.turn.messages = appendAbortedToolResults(p.turn.messages, collected.ToolCalls[index+1:])
			p.turn.messages = append(p.turn.messages, toolImageMessages...)
			result.FinalAnswer = toolFailureStopAnswer(call.Name, outcome.Count)
			result.Messages = p.turn.snapshot()
			p.turn.emitStep(*p.options)
			return "", "", nil, true, nil
		}
		if outcome.InjectHint && failureHint == "" {
			failureHint = toolFailureHint(call.Name, toolSchemaJSON(p.registry, call.Name), toolResult.ModelOutput())
		}

		if toolResult.Status == tools.StatusOK && len(toolResult.ChangedFiles) > 0 {
			changedFilesThisBatch = append(changedFilesThisBatch, toolResult.ChangedFiles...)
			p.diagnostics.enqueue(ctx, toolResult.ChangedFiles)
		}
	}
	p.turn.messages = append(p.turn.messages, toolImageMessages...)
	p.turn.suffixFused = false
	return failureHint, turnRequestedModel, changedFilesThisBatch, false, nil
}
