package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func hooksSuppressed(options Options) bool {
	return options.PermissionMode == PermissionModePlan
}

func dispatchBeforeTool(ctx context.Context, options Options, call ToolCall, args map[string]any) (hooks.DispatchOutcome, bool) {
	if options.Hooks == nil {
		return hooks.DispatchOutcome{}, false
	}
	outcome := options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event:      hooks.EventBeforeTool,
		ToolName:   call.Name,
		ToolCallID: call.ID,
		Payload: map[string]any{
			"event":      string(hooks.EventBeforeTool),
			"tool":       call.Name,
			"toolCallId": call.ID,
			"sessionId":  options.SessionID,
			"cwd":        options.Cwd,
			"args":       args,
		},
	})
	return outcome, outcome.Blocked
}

func dispatchAfterTool(ctx context.Context, options Options, call ToolCall, args map[string]any, result tools.Result) string {
	if options.Hooks == nil || hooksSuppressed(options) {
		return ""
	}
	outcome := options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event:      hooks.EventAfterTool,
		ToolName:   call.Name,
		ToolCallID: call.ID,
		Payload: map[string]any{
			"event":        string(hooks.EventAfterTool),
			"tool":         call.Name,
			"toolCallId":   call.ID,
			"sessionId":    options.SessionID,
			"cwd":          options.Cwd,
			"status":       string(result.Status),
			"changedFiles": result.ChangedFiles,
		},
	})
	return strings.TrimSpace(strings.Join(outcome.Messages, "\n"))
}

func dispatchSessionStart(ctx context.Context, options Options, prompt string) {
	if options.Hooks == nil || hooksSuppressed(options) {
		return
	}
	options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event: hooks.EventSessionStart,
		Payload: map[string]any{
			"event":        string(hooks.EventSessionStart),
			"sessionId":    options.SessionID,
			"cwd":          options.Cwd,
			"provider":     options.ProviderName,
			"model":        options.Model,
			"depth":        options.Depth,
			"tag":          options.Tag,
			"sessionTitle": options.SessionTitle,
			"prompt":       prompt,
		},
	})
}

func dispatchPermissionRequest(ctx context.Context, options Options, request PermissionRequest) {
	if options.Hooks == nil || hooksSuppressed(options) {
		return
	}
	payload := map[string]any{
		"event":          string(hooks.EventPermissionRequest),
		"sessionId":      options.SessionID,
		"cwd":            options.Cwd,
		"toolCallId":     request.ToolCallID,
		"tool":           request.ToolName,
		"permission":     request.Permission,
		"permissionMode": string(request.PermissionMode),
		"risk":           request.Risk,
		"reason":         request.Reason,
		"scope":          request.Scope,
	}
	if note := strings.TrimSpace(request.JudgeNote); note != "" {
		payload["judgeNote"] = note
	}
	options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event:      hooks.EventPermissionRequest,
		ToolName:   request.ToolName,
		ToolCallID: request.ToolCallID,
		Payload:    payload,
	})
}

func dispatchAskUser(ctx context.Context, options Options, request AskUserRequest) {
	if options.Hooks == nil || hooksSuppressed(options) {
		return
	}
	questions := make([]string, 0, len(request.Questions))
	for _, question := range request.Questions {
		questions = append(questions, question.Question)
	}
	options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event:      hooks.EventAskUser,
		ToolCallID: request.ToolCallID,
		Payload: map[string]any{
			"event":      string(hooks.EventAskUser),
			"sessionId":  options.SessionID,
			"cwd":        options.Cwd,
			"toolCallId": request.ToolCallID,
			"header":     request.Header,
			"questions":  questions,
		},
	})
}

func dispatchSessionEnd(ctx context.Context, options Options, result Result, runErr error) {
	if options.Hooks == nil || hooksSuppressed(options) {
		return
	}
	payload := map[string]any{
		"event":        string(hooks.EventSessionEnd),
		"sessionId":    options.SessionID,
		"cwd":          options.Cwd,
		"provider":     options.ProviderName,
		"model":        options.Model,
		"turns":        result.Turns,
		"stopReason":   string(result.StopReason),
		"finishReason": result.FinishReason,
		"incomplete":   result.Incomplete,
	}
	if runErr != nil {
		payload["error"] = runErr.Error()
	}
	options.Hooks.Dispatch(ctx, hooks.DispatchInput{
		Event:   hooks.EventSessionEnd,
		Payload: payload,
	})
}

func blockedByHookResult(call ToolCall, outcome hooks.DispatchOutcome) ToolResult {
	scrubbed := redaction.RedactString(outcome.Reason, redaction.Options{})
	redacted := scrubbed != outcome.Reason
	reason := strings.TrimSpace(scrubbed)
	if reason == "" {
		reason = "blocked by a beforeTool hook"
	}
	message := fmt.Sprintf("Error: %q was blocked by hook %q: %s", call.Name, outcome.BlockedBy, reason)
	return ToolResult{
		ToolCallID:   call.ID,
		Name:         call.Name,
		Status:       tools.StatusError,
		Output:       message,
		Redacted:     redacted,
		DenialReason: DenialHookBlocked,
	}
}

func appendHookFeedback(output string, feedback string) (string, bool) {
	scrubbed := redaction.RedactString(feedback, redaction.Options{})
	redacted := scrubbed != feedback
	if strings.TrimSpace(scrubbed) == "" {
		return output, redacted
	}
	if strings.TrimSpace(output) == "" {
		return "Hook output:\n" + scrubbed, redacted
	}
	return output + "\n\nHook output:\n" + scrubbed, redacted
}
