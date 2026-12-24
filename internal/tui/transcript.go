package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/termimage"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type rowKind int

const (
	rowWelcome rowKind = iota
	rowUser
	rowAssistant
	rowReasoning
	rowToolCall
	rowToolResult
	rowPermission
	rowAskUser
	rowSystem
	rowError
	rowSpecialist
	rowRecap
	rowMediaImage
)

type transcriptDedupKeyRef struct {
	index int
	token uint64
}

type transcriptDedupState struct {
	keys   map[string]transcriptDedupKeyRef
	length int
	tail   uint64
	next   uint64
}

type transcriptRow struct {
	kind          rowKind
	startupNotice bool
	id            string
	text          string
	tool          string
	status        tools.Status
	detail        string
	hint          string
	arg           string
	meta          map[string]string
	runID         int
	permission    *agent.PermissionEvent
	askUser       *agent.AskUserRequest
	expanded      bool
	dedupState    *transcriptDedupState
	dedupToken    uint64

	changedFiles    []string
	changeSummaries []execution.Change

	specialistInfo *specialistInfo

	final       bool
	turnTools   int
	turnElapsed time.Duration

	attachments transcriptAttachmentSummary

	mediaImage *termimage.Animation
}

type transcriptAttachmentSummary struct {
	images    int
	documents int
	videos    []videoAttachmentSummary
}

type videoAttachmentSummary struct {
	frames int
	gif    bool
}

const (
	persistedAttachmentCountLimit = 64
	attachmentSummaryVisibleItems = 4
)

func (summary transcriptAttachmentSummary) empty() bool {
	return summary.images <= 0 && summary.documents <= 0 && len(summary.videos) == 0
}

func attachmentSummaryPayload(summary transcriptAttachmentSummary) map[string]any {
	payload := map[string]any{
		"images":    summary.images,
		"documents": summary.documents,
	}
	if len(summary.videos) == 0 {
		return payload
	}
	videos := make([]any, 0, len(summary.videos))
	for _, video := range summary.videos {
		entry := map[string]any{"frames": video.frames}
		if video.gif {
			entry["gif"] = true
		}
		videos = append(videos, entry)
	}
	payload["videos"] = videos
	return payload
}

type transcriptActionKind int

const (
	actionAppendUser transcriptActionKind = iota
	actionAppendAssistant
	actionAppendSystem
	actionAppendError
	actionClear
)

type transcriptAction struct {
	kind        transcriptActionKind
	text        string
	attachments transcriptAttachmentSummary
}

func initialTranscript() []transcriptRow {
	return []transcriptRow{{
		kind: rowWelcome,
		text: i18n.T("tui.notice.transcript.welcome"),
	}}
}

func reduceTranscript(rows []transcriptRow, action transcriptAction) []transcriptRow {
	switch action.kind {
	case actionClear:
		return initialTranscript()
	case actionAppendUser:
		return appendTranscriptRow(rows, transcriptRow{kind: rowUser, text: action.text, attachments: action.attachments})
	case actionAppendAssistant:
		return appendRow(rows, rowAssistant, action.text)
	case actionAppendSystem:
		return appendRow(rows, rowSystem, action.text)
	case actionAppendError:
		return appendRow(rows, rowError, action.text)
	default:
		return rows
	}
}

func appendRow(rows []transcriptRow, kind rowKind, text string) []transcriptRow {
	return appendTranscriptRow(rows, transcriptRow{kind: kind, text: text})
}

func appendStartupNoticeRow(rows []transcriptRow, text string) []transcriptRow {
	return appendTranscriptRow(rows, transcriptRow{kind: rowSystem, text: text, startupNotice: true})
}

func appendTranscriptRow(rows []transcriptRow, row transcriptRow) []transcriptRow {
	rows, state := transcriptDedupRowsAndState(rows)
	if key := transcriptRowKey(row); key != "" {
		var dup bool
		rows, state, dup = transcriptDedupHas(rows, state, key)
		if dup {
			return rows
		}
	}
	return appendTranscriptRowWithState(rows, state, row)
}

func appendTranscriptRowsDedup(rows []transcriptRow, newRows []transcriptRow) []transcriptRow {
	if len(newRows) == 0 {
		return rows
	}
	rows, state := transcriptDedupRowsAndState(rows)
	for _, row := range newRows {
		if key := transcriptRowKey(row); key != "" {
			var dup bool
			rows, state, dup = transcriptDedupHas(rows, state, key)
			if dup {
				continue
			}
		}
		rows = appendTranscriptRowWithState(rows, state, row)
	}
	return rows
}

func transcriptDedupRowsAndState(rows []transcriptRow) ([]transcriptRow, *transcriptDedupState) {
	if len(rows) > 0 {
		last := rows[len(rows)-1]
		if state := last.dedupState; state != nil && state.length == len(rows) && state.tail == last.dedupToken {
			return rows, state
		}
	}
	return rebuildTranscriptDedupRowsAndState(rows)
}

func rebuildTranscriptDedupRowsAndState(rows []transcriptRow) ([]transcriptRow, *transcriptDedupState) {
	out := make([]transcriptRow, len(rows))
	copy(out, rows)
	state := &transcriptDedupState{
		keys:   make(map[string]transcriptDedupKeyRef, len(out)),
		length: len(out),
		next:   1,
	}
	for index := range out {
		token := state.next
		state.next++
		out[index].dedupState = state
		out[index].dedupToken = token
		if key := transcriptRowKey(out[index]); key != "" {
			state.keys[key] = transcriptDedupKeyRef{index: index, token: token}
		}
	}
	if len(out) > 0 {
		state.tail = out[len(out)-1].dedupToken
	}
	return out, state
}

func transcriptDedupHas(rows []transcriptRow, state *transcriptDedupState, key string) ([]transcriptRow, *transcriptDedupState, bool) {
	ref, ok := state.keys[key]
	if !ok {
		return rows, state, false
	}
	if ref.index >= 0 && ref.index < len(rows) {
		candidate := rows[ref.index]
		if candidate.dedupState == state && candidate.dedupToken == ref.token && transcriptRowKey(candidate) == key {
			return rows, state, true
		}
	}
	rows, state = rebuildTranscriptDedupRowsAndState(rows)
	_, dup := state.keys[key]
	return rows, state, dup
}

func appendTranscriptRowWithState(rows []transcriptRow, state *transcriptDedupState, row transcriptRow) []transcriptRow {
	key := transcriptRowKey(row)
	index := len(rows)
	token := state.next
	state.next++
	row.dedupState = state
	row.dedupToken = token
	rows = append(rows, row)
	if key != "" {
		state.keys[key] = transcriptDedupKeyRef{index: index, token: token}
	}
	state.length++
	state.tail = token
	return rows
}

func isSwarmStatusTool(name string) bool {
	return name == "swarm_status" || name == "swarm_collect"
}

func collapseRepeatedStatusCard(rows []transcriptRow, newResult transcriptRow) []transcriptRow {
	if newResult.kind != rowToolResult || !isSwarmStatusTool(newResult.tool) {
		return rows
	}
	n := len(rows)
	if n < 3 {
		return rows
	}
	newCall, prevResult, prevCall := rows[n-1], rows[n-2], rows[n-3]
	if newCall.kind != rowToolCall || newCall.tool != newResult.tool {
		return rows
	}
	if prevResult.kind != rowToolResult || prevResult.tool != newResult.tool || prevResult.detail != newResult.detail {
		return rows
	}
	if prevCall.kind != rowToolCall || prevCall.tool != newResult.tool {
		return rows
	}
	return append(rows[:n-3], newCall)
}

func transcriptRowKey(row transcriptRow) string {
	switch row.kind {
	case rowSystem:
		if row.tool == "model-usage" && row.id != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.id)
		}
	case rowToolCall, rowToolResult:
		if row.id != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.id)
		}
	case rowReasoning:
		if row.id != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.id)
		}
	case rowUser:
		if row.id != "" {
			return fmt.Sprintf("%d:%s", row.kind, row.id)
		}
	case rowPermission:
		if row.permission != nil && row.permission.ToolCallID != "" {
			return fmt.Sprintf("%d:%d:%s:%s", row.kind, row.runID, row.permission.ToolCallID, row.permission.Action)
		}
	case rowAskUser:
		if row.id != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.id)
		}
		if row.askUser != nil && row.askUser.ToolCallID != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.askUser.ToolCallID)
		}
	case rowMediaImage:
		if row.id != "" {
			return fmt.Sprintf("%d:%d:%s", row.kind, row.runID, row.id)
		}
	}
	return ""
}

func reasoningTranscriptRow(id string, runID int, text string) (transcriptRow, bool) {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return transcriptRow{}, false
	}
	return transcriptRow{kind: rowReasoning, id: id, runID: runID, text: text}, true
}

func previousVisibleTranscriptKind(rows []transcriptRow, before int, rc rowContext) (rowKind, bool) {
	if before > len(rows) {
		before = len(rows)
	}
	for index := before - 1; index >= 0; index-- {
		row := rows[index]
		if row.kind == rowWelcome || rc.skip(row) {
			continue
		}
		return row.kind, true
	}
	return rowWelcome, false
}

func effectiveToolRowID(id string, seq int) string {
	if id == "" || seq <= 1 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, seq)
}

func askUserTranscriptRow(request agent.AskUserRequest) transcriptRow {
	return transcriptRow{
		kind:    rowAskUser,
		id:      request.ToolCallID,
		text:    askUserRowText(request),
		detail:  askUserDetailText(request),
		askUser: &request,
	}
}

func askUserRowText(request agent.AskUserRequest) string {
	parts := []string{"ask_user:"}
	if header := strings.TrimSpace(request.Header); header != "" {
		parts = append(parts, header)
	} else {
		parts = append(parts, i18n.T("tui.notice.transcript.questions", len(request.Questions)))
	}
	return strings.Join(parts, " ")
}

func askUserDetailText(request agent.AskUserRequest) string {
	lines := make([]string, 0, len(request.Questions))
	for index, question := range request.Questions {
		line := fmt.Sprintf("%d. %s", index+1, question.Question)
		if len(question.Options) > 0 {
			line += "  (" + strings.Join(question.Options, ", ") + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func askUserSessionPayload(request agent.AskUserRequest) map[string]any {
	questions := make([]map[string]any, 0, len(request.Questions))
	for _, question := range request.Questions {
		entry := map[string]any{"question": question.Question}
		if len(question.Options) > 0 {
			entry["options"] = question.Options
		}
		if question.MultiSelect {
			entry["multiSelect"] = true
		}
		questions = append(questions, entry)
	}
	payload := map[string]any{
		"role":       "ask_user",
		"toolCallId": request.ToolCallID,
		"questions":  questions,
	}
	if header := strings.TrimSpace(request.Header); header != "" {
		payload["header"] = header
	}
	return payload
}

func permissionTranscriptRow(event agent.PermissionEvent) transcriptRow {
	return transcriptRow{
		kind:       rowPermission,
		id:         event.ToolCallID,
		text:       permissionRowText(event),
		tool:       event.ToolName,
		detail:     permissionDetailText(event),
		permission: &event,
	}
}

func permissionEventIsNoteworthy(event agent.PermissionEvent) bool {
	switch event.Action {
	case agent.PermissionActionPrompt, agent.PermissionActionDeny, agent.PermissionActionCancel:
		return true
	}
	if strings.TrimSpace(string(event.DecisionAction)) != "" {
		return true
	}
	if event.Block != nil {
		return true
	}
	return false
}

func permissionEventFromRequest(request agent.PermissionRequest) agent.PermissionEvent {
	return agent.PermissionEvent{
		ToolCallID:     request.ToolCallID,
		ToolName:       request.ToolName,
		Action:         request.Action,
		Permission:     request.Permission,
		PermissionMode: request.PermissionMode,
		Autonomy:       request.Autonomy,
		SideEffect:     request.SideEffect,
		Reason:         request.Reason,
		Scope:          request.Scope,
		Risk:           request.Risk,
		Block:          request.Block,
		GrantMatched:   request.GrantMatched,
		Grant:          request.Grant,
	}
}

func permissionRowText(event agent.PermissionEvent) string {
	parts := []string{"permission:"}
	if event.ToolName != "" {
		parts = append(parts, event.ToolName)
	}
	if event.Action != "" {
		parts = append(parts, string(event.Action))
	}
	return strings.Join(parts, " ")
}

func permissionDetailText(event agent.PermissionEvent) string {
	parts := []string{}
	if event.DecisionAction != "" {
		parts = append(parts, permissionDecisionDetail(event.DecisionAction))
	}
	if event.GrantMatched {
		parts = append(parts, i18n.T("tui.final.transcript.savedGrant"))
	}
	if event.Action == agent.PermissionActionPrompt {
		if reason := permissionDisplayReason(event.Reason); reason != "" {
			parts = append(parts, reason)
		}
	}
	if event.Block != nil {
		parts = append(parts, permissionBlockDetail(event))
	}
	return strings.Join(parts, "  ")
}

func permissionDecisionDetail(decision agent.PermissionDecisionAction) string {
	switch decision {
	case agent.PermissionDecisionAllow:
		return i18n.T("tui.final.transcript.decAllow")
	case agent.PermissionDecisionAllowStrict:
		return i18n.T("tui.final.transcript.decStrict")
	case agent.PermissionDecisionAllowForSession:
		return i18n.T("tui.final.transcript.decSession")
	case agent.PermissionDecisionAllowPrefix:
		return i18n.T("tui.final.transcript.decPrefix")
	case agent.PermissionDecisionAlwaysAllowPrefix:
		return i18n.T("tui.final.transcript.decPrefixAlways")
	case agent.PermissionDecisionAlwaysAllow:
		return i18n.T("tui.final.transcript.decAlways")
	case agent.PermissionDecisionDeny:
		return i18n.T("tui.final.transcript.decDeny")
	case agent.PermissionDecisionCancel:
		return i18n.T("tui.final.transcript.decCancel")
	default:
		return strings.ReplaceAll(string(decision), "_", " ")
	}
}

func permissionBlockDetail(event agent.PermissionEvent) string {
	if event.Block == nil {
		return ""
	}
	parts := []string{i18n.T("tui.final.transcript.blocked", permissionBlockLabel(string(event.Block.Code)))}
	if path := strings.TrimSpace(event.Block.Path); path != "" {
		parts = append(parts, i18n.T("tui.final.transcript.path", path))
	}
	reason := permissionDisplayReason(event.Block.Reason)
	eventReason := permissionDisplayReason(event.Reason)
	if reason != "" && reason != eventReason {
		parts = append(parts, reason)
	}
	return strings.Join(parts, "  ")
}

func permissionBlockLabel(code string) string {
	switch code {
	case "outside_workspace":
		return i18n.T("tui.final.transcript.blockOutside")
	case "symlink_traversal":
		return i18n.T("tui.final.transcript.blockSymlink")
	case "network":
		return i18n.T("tui.final.transcript.blockNetwork")
	case "destructive_command":
		return i18n.T("tui.final.transcript.blockDestructive")
	case "persistent_deny":
		return i18n.T("tui.final.transcript.blockPersistentDeny")
	case "denied_permission":
		return i18n.T("tui.final.transcript.blockDeniedPerm")
	case "context_canceled":
		return i18n.T("tui.final.transcript.blockCanceled")
	case "denied":
		return i18n.T("tui.final.transcript.blockDenied")
	default:
		return strings.ReplaceAll(code, "_", " ")
	}
}

func permissionDisplayReason(reason string) string {
	return agent.DisplayPermissionReason(reason)
}

func truncateTUIOutput(output string, limit int) string {
	output = strings.TrimSpace(strings.ReplaceAll(output, "\r\n", "\n"))
	output = strings.ReplaceAll(output, "\n", " ")
	if limit <= 0 || len(output) <= limit {
		return output
	}
	return cutRunes(output, limit) + i18n.T("tui.notice.transcript.truncated")
}

func cutRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
