package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type characterizationLog struct {
	mu   sync.Mutex
	path string
	err  error
}

func newCharacterizationLog(t *testing.T) *characterizationLog {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sequence.log")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("WriteFile sequence log: %v", err)
	}
	return &characterizationLog{path: path}
}

func characterizationAppendLine(path, line string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(line + "\n")
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func (log *characterizationLog) add(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	log.mu.Lock()
	defer log.mu.Unlock()
	if log.err != nil {
		return
	}
	log.err = characterizationAppendLine(log.path, line)
}

func (log *characterizationLog) text(t *testing.T) string {
	t.Helper()
	log.mu.Lock()
	logErr := log.err
	log.mu.Unlock()
	if logErr != nil {
		t.Fatalf("append sequence log: %v", logErr)
	}
	data, err := os.ReadFile(log.path)
	if err != nil {
		t.Fatalf("ReadFile sequence log: %v", err)
	}
	return string(data)
}

func characterizationHermetic(t *testing.T) {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
}

var characterizationRetryWaitPattern = regexp.MustCompile(`tentando novamente em [^…]+…`)

func characterizationNormalizeRetryNotice(value string) string {
	return characterizationRetryWaitPattern.ReplaceAllString(value, "tentando novamente em <wait>…")
}

func characterizationCompact(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	if len(value) > 160 {
		return fmt.Sprintf("%q...<%d bytes elided>...%q", value[:70], len(value)-110, value[len(value)-40:])
	}
	return strconv.Quote(value)
}

func assertCharacterizationGolden(t *testing.T, name string, log *characterizationLog) {
	t.Helper()
	got := log.text(t)
	path := filepath.Join("testdata", "characterization", name+".golden")
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v\nactual:\n%s", err, got)
	}
	if got != string(want) {
		t.Fatalf("sequence mismatch for %s\nactual:\n%s\nwant:\n%s", name, got, string(want))
	}
}

type characterizationTool struct {
	name       string
	sideEffect tools.SideEffect
	permission tools.Permission
	reason     string
	run        func(context.Context, map[string]any) tools.Result
}

func (tool *characterizationTool) Name() string        { return tool.name }
func (tool *characterizationTool) Description() string { return "characterization tool" }
func (tool *characterizationTool) Parameters() tools.Schema {
	return tools.Schema{Type: "object", AdditionalProperties: false}
}
func (tool *characterizationTool) Safety() tools.Safety {
	return tools.Safety{SideEffect: tool.sideEffect, Permission: tool.permission, Reason: tool.reason, AdvertiseInAuto: true}
}
func (tool *characterizationTool) Capabilities() tools.ToolCapabilities {
	if tool.sideEffect == tools.SideEffectRead {
		return tools.ToolCapabilities{Effect: tools.EffectReadOnly, ThreadSafe: true}
	}
	return tools.UnknownCapabilities()
}
func (tool *characterizationTool) Run(ctx context.Context, args map[string]any) tools.Result {
	if tool.run != nil {
		return tool.run(ctx, args)
	}
	return tools.Result{Status: tools.StatusOK, Output: tool.name + " ok"}
}

type tuiCharacterizationProvider struct {
	mu       sync.Mutex
	scripts  [][]qgruntime.StreamEvent
	requests []qgruntime.CompletionRequest
	calls    int
}

func (provider *tuiCharacterizationProvider) StreamCompletion(_ context.Context, request qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	provider.mu.Lock()
	provider.requests = append(provider.requests, request)
	index := provider.calls
	provider.calls++
	provider.mu.Unlock()
	if len(provider.scripts) == 0 {
		ch := make(chan qgruntime.StreamEvent)
		close(ch)
		return ch, nil
	}
	if index >= len(provider.scripts) {
		index = len(provider.scripts) - 1
	}
	script := append([]qgruntime.StreamEvent(nil), provider.scripts[index]...)
	ch := make(chan qgruntime.StreamEvent, len(script))
	for _, event := range script {
		ch <- event
	}
	close(ch)
	return ch, nil
}

func (provider *tuiCharacterizationProvider) requestCount() int {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	return len(provider.requests)
}

func (provider *tuiCharacterizationProvider) requestAt(index int) (qgruntime.CompletionRequest, bool) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if index < 0 || index >= len(provider.requests) {
		return qgruntime.CompletionRequest{}, false
	}
	return provider.requests[index], true
}

func characterizeRowKind(kind rowKind) string {
	switch kind {
	case rowWelcome:
		return "welcome"
	case rowUser:
		return "user"
	case rowAssistant:
		return "assistant"
	case rowReasoning:
		return "reasoning"
	case rowToolCall:
		return "tool-call"
	case rowToolResult:
		return "tool-result"
	case rowPermission:
		return "permission"
	case rowAskUser:
		return "ask-user"
	case rowSystem:
		return "system"
	case rowError:
		return "error"
	case rowSpecialist:
		return "specialist"
	case rowRecap:
		return "recap"
	case rowMediaImage:
		return "media-image"
	default:
		return fmt.Sprintf("kind-%d", kind)
	}
}

func characterizeTranscriptRow(row transcriptRow) string {
	parts := []string{
		"kind=" + characterizeRowKind(row.kind),
		"id=" + row.id,
		"tool=" + row.tool,
		"status=" + string(row.status),
		"text=" + characterizationCompact(characterizationNormalizeRetryNotice(row.text)),
		"detail=" + characterizationCompact(row.detail),
		"final=" + strconv.FormatBool(row.final),
		"tools=" + strconv.Itoa(row.turnTools),
	}
	if row.permission != nil {
		parts = append(parts, "permission_action="+string(row.permission.Action), "permission_decision="+string(row.permission.DecisionAction), "permission_reason="+characterizationCompact(row.permission.DecisionReason))
	}
	if row.askUser != nil {
		parts = append(parts, "ask_questions="+strconv.Itoa(len(row.askUser.Questions)))
	}
	return strings.Join(parts, " ")
}

func characterizeTUIMessage(log *characterizationLog, msg tea.Msg) {
	switch msg := msg.(type) {
	case agentTextMsg:
		log.add("msg agent-text run=%d delta=%s", msg.runID, characterizationCompact(msg.delta))
	case agentTextFlushMsg:
		log.add("msg agent-text-flush run=%d", msg.runID)
	case agentReasoningMsg:
		log.add("msg agent-reasoning run=%d delta=%s", msg.runID, characterizationCompact(characterizationNormalizeRetryNotice(msg.delta)))
	case toolCallStreamStartMsg:
		log.add("msg tool-stream-start run=%d id=%s name=%s", msg.runID, msg.id, msg.name)
	case toolCallStreamDeltaMsg:
		log.add("msg tool-stream-delta run=%d id=%s fragment=%s", msg.runID, msg.id, characterizationCompact(msg.fragment))
	case permissionRequestMsg:
		decisions := make([]string, 0, len(msg.request.AvailableDecisions))
		for _, decision := range msg.request.AvailableDecisions {
			decisions = append(decisions, string(decision))
		}
		log.add("msg permission-request run=%d id=%s tool=%s action=%s side=%s reason=%s scope=%s decisions=[%s]", msg.runID, msg.request.ToolCallID, msg.request.ToolName, msg.request.Action, msg.request.SideEffect, characterizationCompact(msg.request.Reason), characterizationCompact(msg.request.Scope), strings.Join(decisions, ","))
	case askUserRequestMsg:
		questions := make([]string, 0, len(msg.request.Questions))
		for _, question := range msg.request.Questions {
			questions = append(questions, question.Question+"|"+strings.Join(question.Options, ",")+"|"+question.Recommended)
		}
		log.add("msg ask-user-request run=%d id=%s header=%s questions=[%s]", msg.runID, msg.request.ToolCallID, characterizationCompact(msg.request.Header), strings.Join(questions, ";"))
	case agentRetryWaitMsg:
		log.add("msg retry-wait run=%d attempt=%d max=%d wait=%s discarded=%t summary=%s", msg.runID, msg.attempt, msg.max, "<wait>", msg.discarded, characterizationCompact(msg.summary))
	case agentRetryClearMsg:
		log.add("msg retry-clear run=%d", msg.runID)
	case agentUsageProgressMsg:
		log.add("msg usage-progress run=%d input=%d output=%d cached=%d", msg.runID, msg.usage.EffectiveInputTokens(), msg.usage.EffectiveOutputTokens(), msg.usage.CachedInputTokens)
	case agentUsageMsg:
		log.add("msg usage run=%d model=%s input=%d output=%d cached=%d receipt=%s", msg.runID, msg.modelID, msg.usage.EffectiveInputTokens(), msg.usage.EffectiveOutputTokens(), msg.usage.CachedInputTokens, characterizeTranscriptRow(msg.receipt))
	case agentCompactionContextMsg:
		log.add("msg compaction-context run=%d tokens=%d", msg.runID, msg.tokens)
	case agentRowMsg:
		log.add("msg agent-row run=%d %s", msg.runID, characterizeTranscriptRow(msg.row))
	default:
		log.add("msg %T", msg)
	}
}

func characterizeRunOptions(log *characterizationLog, options agent.Options) {
	names := []string{}
	if options.Registry != nil {
		for _, tool := range options.Registry.All() {
			names = append(names, tool.Name())
		}
		sort.Strings(names)
	}
	log.add("options session=%s provider=%s model=%s effort=%q style=%q permission=%s continuation=%d loaded=[%s] extra=%d human=%s images=%d tools=[%s] context=%d auto_compact=%d callbacks{text=%t,reasoning=%t,tool=%t,permission=%t,ask=%t,usage=%t,step=%t,retry=%t} interleave=%t yield=%t turn_session=%t self_correct=%t",
		options.SessionID, options.ProviderName, options.Model, options.ReasoningEffort, options.ResponseStyle, options.PermissionMode,
		len(options.Continuation), strings.Join(options.LoadedDeferredTools, ","), len(options.ExtraUserMessages), characterizationCompact(options.HumanPrompt), len(options.Images), strings.Join(names, ","), options.ContextWindow, options.AutoCompactLimit,
		options.OnText != nil, options.OnReasoning != nil, options.OnToolCall != nil, options.OnPermissionRequest != nil, options.OnAskUser != nil, options.OnUsage != nil, options.OnStepMessages != nil, options.OnRetryWait != nil,
		options.InterleaveMessages != nil, options.YieldNow != nil, options.TurnSessionProvider != nil, options.SelfCorrect != nil)
}

func characterizeSessionEvents(t *testing.T, store *sessions.Store, sessionID string, log *characterizationLog) {
	t.Helper()
	events, err := store.ReadEvents(sessionID)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	for index, event := range events {
		var value any
		if err := json.Unmarshal(event.Payload, &value); err != nil {
			t.Fatalf("decode event %d payload: %v", index, err)
		}
		if object, ok := value.(map[string]any); ok {
			if _, exists := object["call_elapsed_ns"]; exists {
				object["call_elapsed_ns"] = "<elapsed>"
			}
		}
		log.add("session-event %d type=%s payload=%s", index, event.Type, canonicalSessionPayload(t, value))
	}
}

type tuiRunCharacterization struct {
	t         *testing.T
	cancel    context.CancelFunc
	model     model
	provider  *tuiCharacterizationProvider
	store     *sessions.Store
	log       *characterizationLog
	sink      chan tea.Msg
	sessionID string
}

func newTUIRunCharacterization(t *testing.T, provider *tuiCharacterizationProvider, registry *tools.Registry, configure func(*model)) *tuiRunCharacterization {
	t.Helper()
	characterizationHermetic(t)
	log := newCharacterizationLog(t)
	store := testSessionStore(t)
	if registry == nil {
		registry = tools.NewRegistry()
	}
	sink := make(chan tea.Msg, 256)
	root := t.TempDir()
	m := newModel(context.Background(), Options{
		Cwd:                root,
		ProviderName:       "char-provider",
		ProviderProfile:    config.ProviderProfile{Name: "char-provider"},
		ModelName:          "char-model",
		Provider:           provider,
		Registry:           registry,
		SessionStore:       store,
		PermissionMode:     agent.PermissionModeAuto,
		RuntimeMessageSink: func(msg tea.Msg) { sink <- msg },
	})
	now := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.captureRunOptions = func(options agent.Options) { characterizeRunOptions(log, options) }
	if configure != nil {
		configure(&m)
	}
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowUser, text: "characterize"})
	var err error
	m, err = m.ensureActiveSession("characterize")
	if err != nil {
		t.Fatalf("ensureActiveSession: %v", err)
	}
	if next, appendErr := m.appendSessionEvent(sessions.EventMessage, map[string]any{"role": "user", "content": "characterize"}); appendErr != nil {
		t.Fatalf("append user session event: %v", appendErr)
	} else {
		m = next
	}
	return &tuiRunCharacterization{t: t, model: m, provider: provider, store: store, log: log, sink: sink, sessionID: m.activeSession.SessionID}
}

func (h *tuiRunCharacterization) run(cmd tea.Cmd) agentResponseMsg {
	msg := cmd()
	response, ok := msg.(agentResponseMsg)
	if !ok {
		h.log.add("response unexpected-type=%T", msg)
		return agentResponseMsg{}
	}
	h.drainAndApply()
	h.logResponse(response)
	return response
}

func (h *tuiRunCharacterization) logResponse(response agentResponseMsg) {
	errText := "<nil>"
	if response.err != nil {
		errText = response.err.Error()
	}
	finalText := ""
	finalSeen := false
	for _, row := range response.rows {
		if row.kind == rowAssistant && row.final {
			finalText = row.text
			finalSeen = true
		}
	}
	h.log.add("response run=%d err=%s rows=%d usage=%d events=%d flushed=%d final_seen=%t final=%s continuation=%t spec=%t",
		response.runID, characterizationCompact(errText), len(response.rows), len(response.usageEvents), len(response.sessionEvents), len(response.flushedEvents), finalSeen, characterizationCompact(finalText), response.continuation != nil, response.specReview != nil)
}

func (h *tuiRunCharacterization) apply(msg tea.Msg) {
	characterizeTUIMessage(h.log, msg)
	updated, _ := h.model.Update(msg)
	if next, ok := updated.(model); ok {
		h.model = next
	}
}

func (h *tuiRunCharacterization) drainAndApply() {
	for {
		select {
		case msg := <-h.sink:
			h.apply(msg)
		default:
			return
		}
	}
}

func (h *tuiRunCharacterization) finish(response agentResponseMsg) {
	h.drainAndApply()
	h.apply(response)
	h.logState()
	characterizeSessionEvents(h.t, h.store, h.sessionID, h.log)
}

func (h *tuiRunCharacterization) logState() {
	rows := make([]string, 0, len(h.model.transcript))
	for _, row := range h.model.transcript {
		rows = append(rows, characterizeTranscriptRow(row))
	}
	h.log.add("state pending=%t active_run=%d stream_text=%s stream_reasoning=%s retry_wait=%t queued=[%s] interleave=%d transcript=[%s]",
		h.model.pending, h.model.activeRunID, characterizationCompact(h.model.streamingTextString()), characterizationCompact(h.model.streamingReasoningString()), h.model.retryWait != nil,
		strings.Join(h.model.queuedMessages, ","), h.model.interleave.pendingCount(), strings.Join(rows, ";"))
}

func (h *tuiRunCharacterization) command() tea.Cmd {
	runCtx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	h.model = h.model.beginRun(cancel)
	return h.model.runAgentWithOptions(h.model.activeRunID, runCtx, "characterize", nil, tuiAgentRunOptions{})
}

func characterizationToolTurn(callID, name, args string) []qgruntime.StreamEvent {
	return []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventToolCallStart, ToolCallID: callID, ToolName: name},
		{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: callID, ArgumentsFragment: args},
		{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: callID},
		{Type: qgruntime.StreamEventDone},
	}
}

func characterizationTextTurn(text string) []qgruntime.StreamEvent {
	return []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: text},
		{Type: qgruntime.StreamEventDone},
	}
}
