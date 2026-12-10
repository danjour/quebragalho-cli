package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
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
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
}

func characterizationCompact(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	if len(value) > 180 {
		return fmt.Sprintf("%q...<%d bytes elided>...%q", value[:80], len(value)-120, value[len(value)-40:])
	}
	return strconv.Quote(value)
}

func characterizationNormalizeSystem(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	start := strings.Index(content, "<environment>")
	if start < 0 {
		return content
	}
	closeStart := strings.Index(content[start:], "</environment>")
	if closeStart < 0 {
		return content
	}
	closeEnd := start + closeStart + len("</environment>")
	return content[:start] + "<environment></environment>" + content[closeEnd:]
}

func characterizationCanonicalMessages(messages []qgruntime.Message) string {
	var builder strings.Builder
	for _, message := range messages {
		content := message.Content
		if message.Role == qgruntime.MessageRoleSystem {
			content = characterizationNormalizeSystem(content)
		}
		fmt.Fprintf(&builder, "role=%s;content_len=%d;content=%q;", message.Role, len(content), content)
		fmt.Fprintf(&builder, "tool_call_id=%q;provider_call_id=%q;is_error=%t;", message.ToolCallID, message.ToolCallProviderID, message.IsError)
		fmt.Fprintf(&builder, "changed=%q;", message.ChangedFiles)
		for _, call := range message.ToolCalls {
			fmt.Fprintf(&builder, "call(id=%q,provider=%q,name=%q,args=%q,freeform=%t,signature=%q);", call.ID, call.ProviderCallID, call.Name, call.Arguments, call.Freeform, call.Signature)
		}
		for _, image := range message.Images {
			sum := sha256.Sum256(image.Data)
			fmt.Fprintf(&builder, "image(media=%q,len=%d,sha=%s);", image.MediaType, len(image.Data), hex.EncodeToString(sum[:]))
		}
		for _, reasoning := range message.Reasoning {
			fmt.Fprintf(&builder, "reasoning(provider=%q,type=%q,text=%q,signature=%q,data=%q);", reasoning.Provider, reasoning.Type, reasoning.Text, reasoning.Signature, reasoning.Data)
		}
		builder.WriteByte(0)
	}
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}

func characterizationReadableMessage(message qgruntime.Message) string {
	content := message.Content
	if message.Role == qgruntime.MessageRoleSystem {
		content = characterizationNormalizeSystem(content)
	}
	parts := []string{string(message.Role) + ":" + characterizationCompact(content)}
	if message.ToolCallID != "" {
		parts = append(parts, "tool_call_id="+message.ToolCallID)
	}
	if message.ToolCallProviderID != "" {
		parts = append(parts, "provider_call_id="+message.ToolCallProviderID)
	}
	if message.IsError {
		parts = append(parts, "error=true")
	}
	if len(message.ToolCalls) > 0 {
		calls := make([]string, 0, len(message.ToolCalls))
		for _, call := range message.ToolCalls {
			calls = append(calls, fmt.Sprintf("%s/%s/%s", call.ID, call.Name, characterizationCompact(call.Arguments)))
		}
		parts = append(parts, "calls=["+strings.Join(calls, ",")+"]")
	}
	if len(message.Images) > 0 {
		parts = append(parts, fmt.Sprintf("images=%d", len(message.Images)))
	}
	if len(message.ChangedFiles) > 0 {
		parts = append(parts, "changed="+strings.Join(message.ChangedFiles, ","))
	}
	return strings.Join(parts, " ")
}

func characterizationCanonicalRequest(request qgruntime.CompletionRequest) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "reasoning_effort=%q;prompt_cache_key=%q;", request.ReasoningEffort, request.PromptCacheKey)
	for _, tool := range request.Tools {
		fmt.Fprintf(&builder, "tool(name=%q,description=%q,type=%q,parameters=%q);", tool.Name, tool.Description, tool.Type, localStableSchemaString(tool.Parameters))
		if tool.Format != nil {
			fmt.Fprintf(&builder, "format(type=%q,syntax=%q,definition=%q);", tool.Format.Type, tool.Format.Syntax, tool.Format.Definition)
		}
	}
	builder.WriteString("messages=")
	builder.WriteString(characterizationCanonicalMessages(request.Messages))
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}

func characterizationReadableRequest(request qgruntime.CompletionRequest) string {
	messages := make([]string, 0, len(request.Messages))
	for _, message := range request.Messages {
		messages = append(messages, characterizationReadableMessage(message))
	}
	toolNames := make([]string, 0, len(request.Tools))
	for _, tool := range request.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	return fmt.Sprintf("request_hash=%s messages_hash=%s effort=%q cache=%q tools=[%s] messages=[%s]", characterizationCanonicalRequest(request), characterizationCanonicalMessages(request.Messages), request.ReasoningEffort, request.PromptCacheKey, strings.Join(toolNames, ","), strings.Join(messages, ";"))
}

type characterizationProvider struct {
	name string
	log  *characterizationLog
	mockProvider
	handler func(call int, request qgruntime.CompletionRequest) ([]qgruntime.StreamEvent, error)
	mu      sync.Mutex
	calls   int
}

func (provider *characterizationProvider) StreamCompletion(ctx context.Context, request qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	provider.mu.Lock()
	var call int
	handler := provider.handler
	if handler == nil {
		call = len(provider.requests) + 1
	} else {
		provider.calls++
		call = provider.calls
	}
	provider.mu.Unlock()
	provider.log.add("provider %s request %d %s", provider.name, call, characterizationReadableRequest(request))
	if handler == nil {
		return provider.mockProvider.StreamCompletion(ctx, request)
	}
	events, err := handler(call, request)
	if err != nil {
		provider.log.add("provider %s connect-error %d %s", provider.name, call, err.Error())
		return nil, err
	}
	return streamEvents(events), nil
}

func scriptedCharacterizationProvider(name string, log *characterizationLog, turns [][]qgruntime.StreamEvent) *characterizationProvider {
	return &characterizationProvider{
		name:         name,
		log:          log,
		mockProvider: mockProvider{turns: turns},
	}
}

func characterizationNormalizeCallback(value string) string {
	if strings.Contains(value, "tentando novamente em") {
		return fmt.Sprintf("<retry-notice discarded=%t>", strings.Contains(value, "saída parcial descartada"))
	}
	return value
}

func wireCharacterizationCallbacks(options *Options, log *characterizationLog) {
	options.OnText = func(text string) {
		log.add("callback text %s", characterizationCompact(text))
	}
	options.OnReasoning = func(text string) {
		log.add("callback reasoning %s", characterizationCompact(characterizationNormalizeCallback(text)))
	}
	options.OnToolCallStart = func(id, name string) {
		log.add("callback tool-call-start id=%s name=%s", id, name)
	}
	options.OnToolCallDelta = func(id, fragment string) {
		log.add("callback tool-call-delta id=%s fragment=%s", id, characterizationCompact(fragment))
	}
	options.OnToolCall = func(call ToolCall) {
		log.add("callback tool-call id=%s name=%s args=%s", call.ID, call.Name, characterizationCompact(call.Arguments))
	}
	options.OnToolResult = func(result ToolResult) {
		log.add("callback tool-result id=%s name=%s status=%s denial=%s output=%s", result.ToolCallID, result.Name, result.Status, result.DenialReason, characterizationCompact(result.Output))
	}
	options.OnPermission = func(event PermissionEvent) {
		log.add("callback permission id=%s name=%s action=%s decision=%s granted=%t permission=%s mode=%s autonomy=%s side_effect=%s reason=%s scope=%s decision_reason=%s risk=%s categories=[%s] grant_matched=%t block=%t grant=%t command_prefix=[%s] judge_model=%s judge_probability=%g judge_note=%s", event.ToolCallID, event.ToolName, event.Action, event.DecisionAction, event.PermissionGranted, event.Permission, event.PermissionMode, event.Autonomy, event.SideEffect, characterizationCompact(event.Reason), characterizationCompact(event.Scope), characterizationCompact(event.DecisionReason), event.Risk.Level, strings.Join(event.Risk.Categories, ","), event.GrantMatched, event.Block != nil, event.Grant != nil, strings.Join(event.CommandPrefix, ","), event.JudgeModel, event.JudgeProbability, characterizationCompact(event.JudgeNote))
	}
	step := 0
	options.OnStepMessages = func(messages []qgruntime.Message, loaded []string) {
		step++
		log.add("callback snapshot %d len=%d hash=%s loaded=[%s]", step, len(messages), characterizationCanonicalMessages(messages), strings.Join(loaded, ","))
	}
	options.OnCompaction = func() {
		log.add("callback compaction")
	}
	options.OnUsage = func(usage Usage) {
		log.add("callback usage model=%s input=%d output=%d cached=%d cache_write=%d reasoning=%d summarizer=%t", usage.ModelID, usage.EffectiveInputTokens(), usage.EffectiveOutputTokens(), usage.CachedInputTokens, usage.CacheWriteTokens, usage.ReasoningTokens, usage.Summarizer)
	}
	options.OnRetryWait = func(info RetryWaitInfo) {
		if !info.Active {
			log.add("callback retry-wait inactive")
			return
		}
		log.add("callback retry-wait active attempt=%d max=%d discarded=%t summary=%s", info.Attempt, info.MaxAttempts, info.DiscardedOutput, characterizationCompact(info.Summary))
	}
}

func newCharacterizationOptions(t *testing.T, log *characterizationLog) Options {
	t.Helper()
	characterizationHermetic(t)
	options := Options{
		Cwd:             t.TempDir(),
		SystemPrompt:    "sys",
		Model:           "char-model",
		SessionID:       "char-session",
		ReasoningEffort: "medium",
		Registry:        tools.NewRegistry(),
	}
	wireCharacterizationCallbacks(&options, log)
	return options
}

func characterizationLogRun(log *characterizationLog, result Result, err error) {
	if err != nil {
		log.add("run error %s", characterizationCompact(err.Error()))
		return
	}
	log.add("run final=%s turns=%d messages_len=%d messages_hash=%s incomplete=%t incomplete_reason=%s", characterizationCompact(result.FinalAnswer), result.Turns, len(result.Messages), characterizationCanonicalMessages(result.Messages), result.Incomplete, characterizationCompact(result.IncompleteReason))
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
	name            string
	sideEffect      tools.SideEffect
	permission      tools.Permission
	reason          string
	advertiseInAuto bool
	run             func(ctx context.Context, args map[string]any) tools.Result
}

func (tool *characterizationTool) Name() string        { return tool.name }
func (tool *characterizationTool) Description() string { return "characterization tool" }
func (tool *characterizationTool) Parameters() tools.Schema {
	return tools.Schema{Type: "object", AdditionalProperties: false}
}
func (tool *characterizationTool) Safety() tools.Safety {
	return tools.Safety{SideEffect: tool.sideEffect, Permission: tool.permission, Reason: tool.reason, AdvertiseInAuto: tool.advertiseInAuto}
}
func (tool *characterizationTool) Capabilities() tools.ToolCapabilities {
	switch tool.sideEffect {
	case tools.SideEffectRead:
		return tools.ToolCapabilities{Effect: tools.EffectReadOnly, ThreadSafe: true}
	case tools.SideEffectWrite:
		return tools.ToolCapabilities{Effect: tools.EffectWorkspaceWrite, ThreadSafe: false}
	default:
		return tools.UnknownCapabilities()
	}
}
func (tool *characterizationTool) Run(ctx context.Context, args map[string]any) tools.Result {
	if tool.run != nil {
		return tool.run(ctx, args)
	}
	return tools.Result{Status: tools.StatusOK, Output: tool.name + " ok"}
}

func characterizationCallEvents(callID, toolName, args string) []qgruntime.StreamEvent {
	return []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventToolCallStart, ToolCallID: callID, ToolName: toolName},
		{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: callID, ArgumentsFragment: args},
		{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: callID},
	}
}

func TestRunCharacterizationStreamRetry(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventText, Content: "partial"},
			{Type: qgruntime.StreamEventError, Error: "500 Internal Server Error"},
		},
		{
			{Type: qgruntime.StreamEventText, Content: "final"},
			{Type: qgruntime.StreamEventUsage, Usage: qgruntime.Usage{ModelID: "char-model", InputTokens: 11, OutputTokens: 3, CachedInputTokens: 2}},
			{Type: qgruntime.StreamEventDone},
		},
	})
	options.RetrySleep = func(context.Context, time.Duration) error {
		log.add("callback retry-sleep")
		return nil
	}

	result, err := Run(context.Background(), "go", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "stream-retry", log)
}

func characterizationContinuation() []qgruntime.Message {
	return []qgruntime.Message{
		{Role: qgruntime.MessageRoleUser, Content: strings.Repeat("u", 4000)},
		{Role: qgruntime.MessageRoleAssistant, Content: strings.Repeat("a", 4000)},
		{Role: qgruntime.MessageRoleUser, Content: "u2"},
		{Role: qgruntime.MessageRoleAssistant, Content: "a2"},
		{Role: qgruntime.MessageRoleUser, Content: "u3"},
	}
}

func TestRunCharacterizationProactiveCompaction(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{textTurn("compacted answer")})
	summarizer := scriptedCharacterizationProvider("summary", log, [][]qgruntime.StreamEvent{textTurn("SUMMARY")})
	options.Continuation = characterizationContinuation()
	options.ContextWindow = 1000
	options.CompactionPreserveLast = 2
	options.Summarizer = func(_ context.Context, model string) (Provider, error) {
		log.add("callback summarizer-factory model=%s", model)
		return summarizer, nil
	}

	result, err := Run(context.Background(), "next", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "compaction-proactive", log)
}

func TestRunCharacterizationReactiveCompactionAfterError(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		{{Type: qgruntime.StreamEventError, Error: "This model's maximum context length is 1000 tokens. Please reduce the length of the messages."}},
		textTurn("recovered"),
	})
	summarizer := scriptedCharacterizationProvider("summary", log, [][]qgruntime.StreamEvent{textTurn("REACTIVE SUMMARY")})
	options.Continuation = characterizationContinuation()
	options.ContextWindow = 100000
	options.CompactionPreserveLast = 2
	options.Summarizer = func(_ context.Context, model string) (Provider, error) {
		log.add("callback summarizer-factory model=%s", model)
		return summarizer, nil
	}

	result, err := Run(context.Background(), "next", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "compaction-reactive-after-error", log)
}

func TestRunCharacterizationReactiveCompactionAfterConnectError(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	provider := &characterizationProvider{
		name: "main",
		log:  log,
		handler: func(call int, _ qgruntime.CompletionRequest) ([]qgruntime.StreamEvent, error) {
			if call == 1 {
				return nil, errors.New("context_length_exceeded")
			}
			if call == 2 {
				return textTurn("recovered from connect error"), nil
			}
			return nil, fmt.Errorf("unexpected scripted request %d", call)
		},
	}
	summarizer := scriptedCharacterizationProvider("summary", log, [][]qgruntime.StreamEvent{textTurn("CONNECT SUMMARY")})
	options.Continuation = characterizationContinuation()
	options.ContextWindow = 100000
	options.CompactionPreserveLast = 2
	options.Summarizer = func(_ context.Context, model string) (Provider, error) {
		log.add("callback summarizer-factory model=%s", model)
		return summarizer, nil
	}

	result, err := Run(context.Background(), "next", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "compaction-reactive-connect-error", log)
}

func TestRunCharacterizationDroppedToolCall(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventText, Content: "Let me write the files."},
			{Type: qgruntime.StreamEventToolCallDropped},
			{Type: qgruntime.StreamEventDone},
		},
		textTurn("All done."),
	})

	result, err := Run(context.Background(), "build it", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "dropped-tool-call", log)
}

func TestRunCharacterizationMalformedToolArguments(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	tool := &characterizationTool{name: "char_read", sideEffect: tools.SideEffectRead, permission: tools.PermissionAllow}
	options.Registry.Register(tool)
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		toolTurn("m1", "char_read", `{"path":`),
		textTurn("recovered final"),
	})

	result, err := Run(context.Background(), "read", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "malformed-tool-arguments", log)
}

type characterizationBarrierReadTool struct {
	gate       chan struct{}
	mu         sync.Mutex
	active     int
	concurrent bool
}

func (tool *characterizationBarrierReadTool) Name() string        { return "char_barrier_read" }
func (tool *characterizationBarrierReadTool) Description() string { return "barrier read" }
func (tool *characterizationBarrierReadTool) Parameters() tools.Schema {
	return tools.Schema{
		Type:                 "object",
		Properties:           map[string]tools.PropertySchema{"id": {Type: "string"}},
		AdditionalProperties: false,
	}
}
func (tool *characterizationBarrierReadTool) Safety() tools.Safety {
	return tools.Safety{SideEffect: tools.SideEffectRead, Permission: tools.PermissionAllow}
}
func (tool *characterizationBarrierReadTool) Capabilities() tools.ToolCapabilities {
	return tools.ToolCapabilities{Effect: tools.EffectReadOnly, ThreadSafe: true}
}
func (tool *characterizationBarrierReadTool) Run(ctx context.Context, args map[string]any) tools.Result {
	id, _ := args["id"].(string)
	tool.mu.Lock()
	tool.active++
	if tool.active == 2 {
		tool.concurrent = true
		close(tool.gate)
	}
	tool.mu.Unlock()
	select {
	case <-tool.gate:
	case <-ctx.Done():
		tool.mu.Lock()
		tool.active--
		tool.mu.Unlock()
		return tools.Result{Status: tools.StatusError, Output: "barrier timeout"}
	}
	tool.mu.Lock()
	tool.active--
	tool.mu.Unlock()
	return tools.Result{Status: tools.StatusOK, Output: "read " + id}
}

func TestRunCharacterizationParallelReadBatch(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	tool := &characterizationBarrierReadTool{gate: make(chan struct{})}
	options.Registry.Register(tool)
	turn := append(probeCallEvents("p1", "char_barrier_read", "a"), probeCallEvents("p2", "char_barrier_read", "b")...)
	turn = append(turn, qgruntime.StreamEvent{Type: qgruntime.StreamEventDone})
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		turn,
		textTurn("batch done"),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	result, err := Run(ctx, "read both", provider, options)
	tool.mu.Lock()
	concurrent := tool.concurrent
	tool.mu.Unlock()
	log.add("run barrier-concurrent=%t", concurrent)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "parallel-read-batch", log)
}

func TestRunCharacterizationPermissionDecisions(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		decision PermissionDecisionAction
	}{
		{name: "allow", decision: PermissionDecisionAllow},
		{name: "deny", decision: PermissionDecisionDeny},
		{name: "cancel", decision: PermissionDecisionCancel},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			log := newCharacterizationLog(t)
			options := newCharacterizationOptions(t, log)
			runs := 0
			tool := &characterizationTool{
				name:            "char_prompt",
				sideEffect:      tools.SideEffectWrite,
				permission:      tools.PermissionPrompt,
				reason:          "test approval required",
				advertiseInAuto: true,
				run: func(context.Context, map[string]any) tools.Result {
					runs++
					return tools.Result{Status: tools.StatusOK, Output: "prompt tool ran"}
				},
			}
			options.Registry.Register(tool)
			options.OnPermissionRequest = func(_ context.Context, request PermissionRequest) (PermissionDecision, error) {
				log.add("callback permission-request id=%s name=%s action=%s permission=%s mode=%s autonomy=%s side_effect=%s reason=%s scope=%s risk=%s categories=[%s] args_nil=%t args=%s grant_matched=%t block=%t grant=%t command_prefix=[%s] decisions=[%s] prefix_escalates=%t sandbox_escalation=%t judge_note=%s", request.ToolCallID, request.ToolName, request.Action, request.Permission, request.PermissionMode, request.Autonomy, request.SideEffect, characterizationCompact(request.Reason), characterizationCompact(request.Scope), request.Risk.Level, strings.Join(request.Risk.Categories, ","), request.Args == nil, stableStringify(request.Args), request.GrantMatched, request.Block != nil, request.Grant != nil, strings.Join(request.CommandPrefix, ","), joinPermissionDecisions(request.AvailableDecisions), request.PrefixApprovalEscalates, request.SandboxEscalation, characterizationCompact(request.JudgeNote))
				return PermissionDecision{Action: testCase.decision, Reason: "decision from test"}, nil
			}
			provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
				toolTurn("perm1", "char_prompt", `{}`),
				textTurn("after permission"),
			})

			result, err := Run(context.Background(), "permit", provider, options)
			log.add("run tool-runs=%d", runs)
			characterizationLogRun(log, result, err)
			if testCase.decision == PermissionDecisionCancel && !errors.Is(err, ErrPermissionApprovalCanceled) {
				t.Fatalf("cancel decision error = %v", err)
			}
			assertCharacterizationGolden(t, "permission-"+testCase.name, log)
		})
	}
}

func joinPermissionDecisions(decisions []PermissionDecisionAction) string {
	values := make([]string, 0, len(decisions))
	for _, decision := range decisions {
		values = append(values, string(decision))
	}
	return strings.Join(values, ",")
}

func TestCharacterizationHookHelper(t *testing.T) {
	separator := -1
	for index, arg := range os.Args {
		if arg == "--" {
			separator = index
			break
		}
	}
	if separator < 0 || len(os.Args) < separator+3 {
		return
	}
	mode := os.Args[separator+1]
	path := os.Args[separator+2]
	if err := characterizationAppendLine(path, "hook "+mode); err != nil {
		os.Exit(3)
	}
	switch mode {
	case "before-read-ok":
		os.Exit(0)
	case "after-read-feedback":
		_, _ = fmt.Fprintln(os.Stdout, "after feedback")
		os.Exit(1)
	case "before-write-block":
		_, _ = fmt.Fprintln(os.Stderr, "before veto")
		os.Exit(2)
	case "session-start", "session-end":
		os.Exit(0)
	default:
		os.Exit(4)
	}
}

func TestRunCharacterizationBeforeAfterHooks(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	readRuns := 0
	writeRuns := 0
	readTool := &characterizationTool{
		name:       "char_hook_read",
		sideEffect: tools.SideEffectRead,
		permission: tools.PermissionAllow,
		run: func(context.Context, map[string]any) tools.Result {
			readRuns++
			return tools.Result{Status: tools.StatusOK, Output: "read output"}
		},
	}
	writeTool := &characterizationTool{
		name:       "char_hook_write",
		sideEffect: tools.SideEffectWrite,
		permission: tools.PermissionAllow,
		run: func(context.Context, map[string]any) tools.Result {
			writeRuns++
			return tools.Result{Status: tools.StatusOK, Output: "write output"}
		},
	}
	options.Registry.Register(readTool)
	options.Registry.Register(writeTool)
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	helperArgs := func(mode string) []string {
		return []string{"-test.run=^TestCharacterizationHookHelper$", "--", mode, log.path}
	}
	options.Hooks = hooks.NewDispatcher(hooks.DispatcherOptions{
		Config: hooks.Config{Enabled: true, Hooks: []hooks.Definition{
			{ID: "before-read", Event: hooks.EventBeforeTool, Matcher: "char_hook_read", Command: executable, Args: helperArgs("before-read-ok"), Enabled: true},
			{ID: "after-read", Event: hooks.EventAfterTool, Matcher: "char_hook_read", Command: executable, Args: helperArgs("after-read-feedback"), Enabled: true},
			{ID: "before-write", Event: hooks.EventBeforeTool, Matcher: "char_hook_write", Command: executable, Args: helperArgs("before-write-block"), Enabled: true},
			{ID: "session-start", Event: hooks.EventSessionStart, Command: executable, Args: helperArgs("session-start"), Enabled: true},
			{ID: "session-end", Event: hooks.EventSessionEnd, Command: executable, Args: helperArgs("session-end"), Enabled: true},
		}},
		Cwd: options.Cwd,
	})
	turn := append(characterizationCallEvents("h1", "char_hook_read", `{}`), characterizationCallEvents("h2", "char_hook_write", `{}`)...)
	turn = append(turn, qgruntime.StreamEvent{Type: qgruntime.StreamEventDone})
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		turn,
		textTurn("hooks done"),
	})

	result, err := Run(context.Background(), "hook", provider, options)
	log.add("run hook-tool-runs read=%d write=%d", readRuns, writeRuns)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "hooks-before-after", log)
}

func TestRunCharacterizationContinuationSnapshots(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	options.Continuation = []qgruntime.Message{
		{Role: qgruntime.MessageRoleUser, Content: "prior question"},
		{Role: qgruntime.MessageRoleAssistant, Content: "prior answer"},
	}
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{textTurn("continued answer")})

	result, err := Run(context.Background(), "next question", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "continuation-snapshots", log)
}

func TestRunCharacterizationMaxTurnsFinalization(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	options.MaxTurns = 1
	options.Registry.Register(&characterizationTool{name: "char_read", sideEffect: tools.SideEffectRead, permission: tools.PermissionAllow})
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		toolTurn("max1", "char_read", `{}`),
		textTurn("forced final answer"),
	})

	result, err := Run(context.Background(), "loop", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "max-turns", log)
}

func TestRunCharacterizationCompletionGate(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	options.RequireCompletionSignal = true
	provider := scriptedCharacterizationProvider("main", log, [][]qgruntime.StreamEvent{
		textTurn("Let me read the file:"),
		textTurn("Done. The file has 42 lines."),
	})

	result, err := Run(context.Background(), "count the lines", provider, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "completion-gate", log)
}

func TestRunCharacterizationModelEscalation(t *testing.T) {
	log := newCharacterizationLog(t)
	options := newCharacterizationOptions(t, log)
	options.MaxTurns = 4
	options.Model = "char-small"
	options.Registry.Register(escalatingTool{target: "char-large"})
	first := scriptedCharacterizationProvider("first", log, [][]qgruntime.StreamEvent{
		toolTurn("e1", "escalate", `{}`),
	})
	second := scriptedCharacterizationProvider("second", log, [][]qgruntime.StreamEvent{
		textTurn("answered on large"),
	})
	options.ModelSwitcher = func(_ context.Context, modelID string) (Provider, error) {
		log.add("callback model-switch model=%s", modelID)
		return second, nil
	}

	result, err := Run(context.Background(), "go", first, options)
	characterizationLogRun(log, result, err)
	assertCharacterizationGolden(t, "model-escalation", log)
}
