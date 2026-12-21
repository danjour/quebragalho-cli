package agent

import (
	"context"
	"strings"
	"unicode"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type contextPlannerConfig struct {
	contextWindow  int
	promptCacheKey string
	promptParts    systemPromptParts
	permissionMode string
	depth          int
	sessionID      string
	// suggestNextMessage appends the next-message instruction to the system
	// message of each request this planner builds. It stays out of the
	// planner's promptParts (and therefore out of every persisted message):
	// only the request copy carries it, so sessions, snapshots and resumed
	// runs in other clients never see it.
	suggestNextMessage  bool
	onPermissionRequest func(context.Context, qgruntime.PermissionRequest) (qgruntime.PermissionDecision, error)
}

type contextPlanner struct {
	config          contextPlannerConfig
	previousPrefix  prefixFingerprint
	hasPrevious     bool
	toolSnapshotKey string
	toolSnapshot    []qgruntime.ToolDefinition
}

type contextPlan struct {
	Request           qgruntime.CompletionRequest
	Breakdown         ContextBreakdown
	PrefixFingerprint prefixFingerprint
}

func newContextPlanner(config contextPlannerConfig) *contextPlanner {
	return &contextPlanner{config: config}
}

func (planner *contextPlanner) Plan(messages []qgruntime.Message, toolDefs []qgruntime.ToolDefinition, reasoningEffort string) contextPlan {
	return planner.plan(messages, toolDefs, reasoningEffort, planner.config.promptParts)
}

func (planner *contextPlanner) planWithPromptParts(messages []qgruntime.Message, toolDefs []qgruntime.ToolDefinition, reasoningEffort string, parts systemPromptParts) contextPlan {
	return planner.plan(messages, toolDefs, reasoningEffort, parts)
}

func (planner *contextPlanner) plan(messages []qgruntime.Message, toolDefs []qgruntime.ToolDefinition, reasoningEffort string, parts systemPromptParts) contextPlan {
	requestMessages := copyMessages(messages)
	// Compare (and possibly flatten) against the system prompt as persisted,
	// before the request-only next-message instruction is appended below:
	// flattening against the instructed system would discard the per-section
	// hashes even though the persisted prompt did not change.
	requestSystemPrompt := leadingSystemContent(requestMessages)
	if parts.prompt != requestSystemPrompt {
		parts = systemPromptParts{prompt: requestSystemPrompt}
	}
	if planner.config.suggestNextMessage {
		requestMessages = appendNextMessageInstruction(requestMessages)
	}
	fingerprint := computePrefixFingerprint(buildPromptSubstringsFromParts(parts, toolDefs))
	request := qgruntime.CompletionRequest{
		Messages:            requestMessages,
		Tools:               planner.snapshotTools(toolDefs, fingerprint),
		ReasoningEffort:     reasoningEffort,
		PromptCacheKey:      planner.config.promptCacheKey,
		PermissionMode:      planner.config.permissionMode,
		Depth:               planner.config.depth,
		SessionID:           planner.config.sessionID,
		OnPermissionRequest: planner.config.onPermissionRequest,
	}
	breakdown := MeasureContext(request.Messages, request.Tools, planner.config.contextWindow)
	breakdown.CompletePrefixHash = fingerprint.CompletePrefixHash
	breakdown.PrefixSystemHash = fingerprint.SystemPromptHash
	breakdown.PrefixToolsHash = fingerprint.ToolsHash + "\x00" + fingerprint.SchemaHash
	var previous *prefixFingerprint
	if planner.hasPrevious {
		previous = &planner.previousPrefix
	}
	breakdown.PrefixInvalidationReason = explainPrefixChange(previous, fingerprint)
	planner.previousPrefix = fingerprint
	planner.hasPrevious = true
	return contextPlan{
		Request:           request,
		Breakdown:         breakdown,
		PrefixFingerprint: fingerprint,
	}
}

func (planner *contextPlanner) snapshotTools(toolDefs []qgruntime.ToolDefinition, fingerprint prefixFingerprint) []qgruntime.ToolDefinition {
	key := fingerprint.ToolsHash + "\x00" + fingerprint.SchemaHash
	if planner.toolSnapshotKey != key {
		planner.toolSnapshot = copyToolDefinitions(toolDefs)
		planner.toolSnapshotKey = key
	}
	return planner.toolSnapshot
}

func copyToolDefinitions(toolDefs []qgruntime.ToolDefinition) []qgruntime.ToolDefinition {
	if toolDefs == nil {
		return nil
	}
	copied := make([]qgruntime.ToolDefinition, len(toolDefs))
	for index, definition := range toolDefs {
		copied[index] = definition
		copied[index].Parameters = copySchemaMap(definition.Parameters)
		if definition.Format != nil {
			format := *definition.Format
			copied[index].Format = &format
		}
	}
	return copied
}

func copySchemaMap(schema map[string]any) map[string]any {
	if schema == nil {
		return nil
	}
	copied := make(map[string]any, len(schema))
	for key, value := range schema {
		copied[key] = copySchemaValue(value)
	}
	return copied
}

func copySchemaValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return copySchemaMap(typed)
	case []any:
		copied := make([]any, len(typed))
		for index, item := range typed {
			copied[index] = copySchemaValue(item)
		}
		return copied
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}

// appendNextMessageInstruction adds the next-message instruction at the end
// of the leading system block of a request copy and returns the copy. The
// caller's messages are never touched: requestMessages is already a copy, so
// nothing persisted (session history, exact-resume snapshots) gains it.
func appendNextMessageInstruction(messages []qgruntime.Message) []qgruntime.Message {
	lastSystem := -1
	for index, message := range messages {
		if message.Role != qgruntime.MessageRoleSystem {
			break
		}
		lastSystem = index
	}
	if lastSystem < 0 {
		return append([]qgruntime.Message{{Role: qgruntime.MessageRoleSystem, Content: nextMessageContext}}, messages...)
	}
	content := messages[lastSystem].Content
	// A session frozen by an older build may already carry the instruction in
	// its system prompt; appending again would duplicate it in the request.
	if strings.Contains(content, nextMessageContext) {
		return messages
	}
	if strings.TrimSpace(content) == "" {
		messages[lastSystem].Content = nextMessageContext
		return messages
	}
	messages[lastSystem].Content = strings.TrimRightFunc(content, unicode.IsSpace) + "\n\n" + nextMessageContext
	return messages
}

func leadingSystemContent(messages []qgruntime.Message) string {
	contents := make([]string, 0, 1)
	for _, message := range messages {
		if message.Role != qgruntime.MessageRoleSystem {
			break
		}
		contents = append(contents, message.Content)
	}
	return strings.Join(contents, "\n\n")
}

func explainPrefixChange(previous *prefixFingerprint, current prefixFingerprint) string {
	if previous == nil {
		return "initial"
	}
	if previous.CompletePrefixHash == current.CompletePrefixHash {
		return "unchanged"
	}
	reasons := make([]string, 0, 3)
	if previous.SystemPromptHash != current.SystemPromptHash {
		parts := make([]string, 0, 4)
		if previous.BaseInstructionsHash != current.BaseInstructionsHash {
			parts = append(parts, "base_instructions")
		}
		if previous.ConfirmationPolicyHash != current.ConfirmationPolicyHash {
			parts = append(parts, "confirmation_policy")
		}
		if previous.ProjectContextHash != current.ProjectContextHash {
			parts = append(parts, "project_context")
		}
		if previous.SkillsHash != current.SkillsHash {
			parts = append(parts, "skills")
		}
		if len(parts) == 0 {
			parts = append(parts, "system_prompt")
		}
		reasons = append(reasons, parts...)
	}
	if previous.ToolsHash != current.ToolsHash {
		reasons = append(reasons, "tools")
	}
	if previous.SchemaHash != current.SchemaHash {
		reasons = append(reasons, "schema")
	}
	if len(reasons) == 0 {
		return "prefix_changed"
	}
	return strings.Join(reasons, ",")
}
