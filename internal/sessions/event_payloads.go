package sessions

import (
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func ToolCallPayload(id, name, arguments string) map[string]any {
	return map[string]any{
		"id":        id,
		"name":      name,
		"arguments": arguments,
	}
}

type ToolResultPayloadInput struct {
	ToolCallID                string
	Name                      string
	Status                    string
	Output                    string
	Meta                      map[string]string
	Truncated                 bool
	RecordTruncated           bool
	Redacted                  bool
	ChangedFiles              []string
	AlwaysIncludeChangedFiles bool
	DisplayPreview            string
	ChangeSummaries           any
}

func ToolResultPayload(input ToolResultPayloadInput) map[string]any {
	payload := map[string]any{
		"toolCallId": input.ToolCallID,
		"name":       input.Name,
		"status":     input.Status,
		"output":     input.Output,
	}
	if input.DisplayPreview != "" {
		payload["displayPreview"] = input.DisplayPreview
	}
	if len(input.Meta) > 0 {
		payload["meta"] = input.Meta
	}
	if input.RecordTruncated && input.Truncated {
		payload["truncated"] = true
	}
	if input.Redacted {
		payload["redacted"] = true
	}
	if input.AlwaysIncludeChangedFiles {
		payload["changedFiles"] = append([]string(nil), input.ChangedFiles...)
	} else if len(input.ChangedFiles) > 0 {
		payload["changedFiles"] = input.ChangedFiles
	}
	if input.ChangeSummaries != nil {
		payload["changeSummaries"] = input.ChangeSummaries
	}
	return payload
}

type PermissionEventInput struct {
	ToolCallID        string
	ToolName          string
	Action            string
	DecisionAction    string
	Permission        string
	PermissionGranted bool
	PermissionMode    string
	Autonomy          string
	SideEffect        string
	Reason            string
	Scope             string
	DecisionReason    string
	Risk              sandbox.Risk
	Block             *sandbox.Block
	GrantMatched      bool
	Grant             *sandbox.Grant
	CommandPrefix     []string
	JudgeModel        string
	JudgeProbability  float64
	JudgeNote         string
}

func PermissionPayload(input PermissionEventInput) map[string]any {
	payload := map[string]any{
		"toolCallId":     input.ToolCallID,
		"name":           input.ToolName,
		"action":         input.Action,
		"permission":     input.Permission,
		"permissionMode": input.PermissionMode,
		"sideEffect":     input.SideEffect,
		"risk":           input.Risk,
	}
	if input.DecisionAction != "" {
		payload["decisionAction"] = input.DecisionAction
	}
	if input.PermissionGranted {
		payload["permissionGranted"] = true
	}
	if input.Autonomy != "" {
		payload["autonomy"] = input.Autonomy
	}
	if input.Reason != "" {
		payload["reason"] = input.Reason
	}
	if input.Scope != "" {
		payload["scope"] = input.Scope
	}
	if input.DecisionReason != "" {
		payload["decisionReason"] = input.DecisionReason
	}
	if input.Block != nil {
		payload["block"] = input.Block
	}
	if input.GrantMatched {
		payload["grantMatched"] = true
	}
	if input.Grant != nil {
		payload["grant"] = input.Grant
	}
	if len(input.CommandPrefix) > 0 {
		payload["commandPrefix"] = input.CommandPrefix
	}
	if input.JudgeModel != "" {
		payload["judgeModel"] = input.JudgeModel
	}
	if input.JudgeProbability != 0 {
		payload["judgeProbability"] = input.JudgeProbability
	}
	if input.JudgeNote != "" {
		payload["judgeNote"] = input.JudgeNote
	}
	return payload
}

func PermissionEventType(action string) EventType {
	switch action {
	case "prompt":
		return EventPermissionRequest
	case "allow", "deny", "cancel":
		return EventPermissionDecision
	default:
		return EventPermission
	}
}

func UsagePayload(u qgruntime.Usage) map[string]any {
	payload := map[string]any{
		"promptTokens":     u.EffectiveInputTokens(),
		"completionTokens": u.EffectiveOutputTokens(),
		"totalTokens":      u.TotalTokens(),
	}
	if u.CachedInputTokens > 0 {
		payload["cachedInputTokens"] = u.CachedInputTokens
	}
	if u.CacheWriteTokens > 0 {
		payload["cacheWriteTokens"] = u.CacheWriteTokens
	}
	if u.ReasoningTokens > 0 {
		payload["reasoningTokens"] = u.ReasoningTokens
	}
	return payload
}
