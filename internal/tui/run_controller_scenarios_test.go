package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestTUIRunControllerStreamCharacterization(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(&characterizationTool{name: "char_read", sideEffect: tools.SideEffectRead, permission: tools.PermissionAllow})
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventReasoning, Content: "think-"},
			{Type: qgruntime.StreamEventReasoning, Content: "ing"},
			{Type: qgruntime.StreamEventText, Content: "before "},
			{Type: qgruntime.StreamEventToolCallStart, ToolCallID: "call_read", ToolName: "char_read"},
			{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "call_read", ArgumentsFragment: "{"},
			{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "call_read", ArgumentsFragment: "}"},
			{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: "call_read"},
			{Type: qgruntime.StreamEventDone},
		},
		{
			{Type: qgruntime.StreamEventText, Content: "after"},
			{Type: qgruntime.StreamEventUsage, Usage: qgruntime.Usage{InputTokens: 11, OutputTokens: 7, CachedInputTokens: 3}},
			{Type: qgruntime.StreamEventDone},
		},
	}}
	h := newTUIRunCharacterization(t, provider, registry, nil)
	response := h.run(h.command())
	h.finish(response)
	assertCharacterizationGolden(t, "run-stream", h.log)
}

func TestTUIRunControllerRetryCharacterization(t *testing.T) {
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventText, Content: "partial"},
			{Type: qgruntime.StreamEventError, Error: "503 service unavailable", Err: errors.New("503 service unavailable")},
		},
		{
			{Type: qgruntime.StreamEventText, Content: "recovered"},
			{Type: qgruntime.StreamEventDone},
		},
	}}
	h := newTUIRunCharacterization(t, provider, nil, func(m *model) {
		m.agentOptions.RetrySleep = func(context.Context, time.Duration) error { return nil }
	})
	response := h.run(h.command())
	h.finish(response)
	if provider.requestCount() != 2 {
		t.Fatalf("provider requests = %d, want 2", provider.requestCount())
	}
	assertCharacterizationGolden(t, "run-retry", h.log)
}

type characterizationCancelProvider struct{}

func (provider *characterizationCancelProvider) StreamCompletion(ctx context.Context, _ qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	ch := make(chan qgruntime.StreamEvent, 1)
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: "before cancel"}
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func TestTUIRunControllerCancellationCharacterization(t *testing.T) {
	provider := &characterizationCancelProvider{}
	h := newTUIRunCharacterization(t, nil, nil, nil)
	h.model.provider = provider
	cmd := h.command()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	waitCharacterizedRuntimeMessage[agentTextMsg](t, h, done)
	h.cancel()
	response := awaitCharacterizedResponse(t, h, done)
	h.finish(response)
	assertCharacterizationGolden(t, "run-cancel", h.log)
}

func waitCharacterizedRuntimeMessage[T any](t *testing.T, h *tuiRunCharacterization, done <-chan tea.Msg) T {
	t.Helper()
	for {
		select {
		case msg := <-h.sink:
			h.apply(msg)
			if typed, ok := msg.(T); ok {
				return typed
			}
		case msg := <-done:
			t.Fatalf("run finished before requested prompt, response type %T", msg)
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for prompt")
		}
	}
}

func awaitCharacterizedResponse(t *testing.T, h *tuiRunCharacterization, done <-chan tea.Msg) agentResponseMsg {
	t.Helper()
	var response agentResponseMsg
	for {
		select {
		case msg := <-h.sink:
			h.apply(msg)
		case msg := <-done:
			typed, ok := msg.(agentResponseMsg)
			if !ok {
				t.Fatalf("response type = %T", msg)
			}
			response = typed
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for response")
		}
		if response.runID != 0 {
			h.drainAndApply()
			h.logResponse(response)
			return response
		}
	}
}

func pressCharacterizedKey(h *tuiRunCharacterization, label string, msg tea.KeyPressMsg) {
	h.log.add("input key=%s", label)
	updated, _ := h.model.Update(msg)
	if next, ok := updated.(model); ok {
		h.model = next
	}
}

func TestTUIRunControllerPermissionRoundTripCharacterization(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(&characterizationTool{name: "char_write", sideEffect: tools.SideEffectWrite, permission: tools.PermissionPrompt, reason: "writes workspace state"})
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		characterizationToolTurn("call_write", "char_write", `{}`),
		characterizationTextTurn("write finished"),
	}}
	h := newTUIRunCharacterization(t, provider, registry, func(m *model) {
		m.permissionMode = agent.PermissionModeAsk
	})
	cmd := h.command()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	waitCharacterizedRuntimeMessage[permissionRequestMsg](t, h, done)
	pressCharacterizedKey(h, "a", testKeyText("a"))
	response := awaitCharacterizedResponse(t, h, done)
	h.finish(response)
	assertCharacterizationGolden(t, "permission-allow", h.log)
}

func TestTUIRunControllerPermissionDenyRoundTripCharacterization(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(&characterizationTool{name: "char_write", sideEffect: tools.SideEffectWrite, permission: tools.PermissionPrompt, reason: "writes workspace state"})
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		characterizationToolTurn("call_write", "char_write", `{}`),
		characterizationTextTurn("write refused"),
	}}
	h := newTUIRunCharacterization(t, provider, registry, func(m *model) {
		m.permissionMode = agent.PermissionModeAsk
	})
	cmd := h.command()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	waitCharacterizedRuntimeMessage[permissionRequestMsg](t, h, done)
	pressCharacterizedKey(h, "d", testKeyText("d"))
	response := awaitCharacterizedResponse(t, h, done)
	h.finish(response)
	assertCharacterizationGolden(t, "permission-deny", h.log)
}

func TestTUIRunControllerAskUserRoundTripCharacterization(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(tools.NewAskUserTool())
	arguments := `{"questions":[{"question":"Pick one","header":"Choice","options":["Alpha","Beta"],"recommended":"Beta"}]}`
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		characterizationToolTurn("call_ask", "ask_user", arguments),
		characterizationTextTurn("answer received"),
	}}
	h := newTUIRunCharacterization(t, provider, registry, nil)
	cmd := h.command()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	waitCharacterizedRuntimeMessage[askUserRequestMsg](t, h, done)
	pressCharacterizedKey(h, "enter", testKey(tea.KeyEnter))
	response := awaitCharacterizedResponse(t, h, done)
	h.finish(response)
	assertCharacterizationGolden(t, "ask-user", h.log)
}

func characterizeInterleavePlacement(t *testing.T, provider *tuiCharacterizationProvider, log *characterizationLog, needle string) {
	t.Helper()
	request, ok := provider.requestAt(1)
	if !ok {
		t.Fatalf("second provider request missing")
	}
	index := -1
	for i, message := range request.Messages {
		if message.Content == needle {
			index = i
		}
	}
	if index < 0 {
		t.Fatalf("interleaved message missing from second request: %#v", request.Messages)
	}
	previous := "start"
	if index > 0 {
		previous = string(request.Messages[index-1].Role) + ":" + characterizationCompact(request.Messages[index-1].Content)
	}
	next := "end"
	if index+1 < len(request.Messages) {
		next = string(request.Messages[index+1].Role) + ":" + characterizationCompact(request.Messages[index+1].Content)
	}
	log.add("provider-request index=1 messages=%d interleave_at=%d previous=%s next=%s", len(request.Messages), index, previous, next)
}

func TestTUIRunControllerInterleaveCharacterization(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(&characterizationTool{name: "char_read", sideEffect: tools.SideEffectRead, permission: tools.PermissionAllow})
	provider := &tuiCharacterizationProvider{scripts: [][]qgruntime.StreamEvent{
		characterizationToolTurn("call_read", "char_read", `{}`),
		characterizationTextTurn("interleave answered"),
	}}
	h := newTUIRunCharacterization(t, provider, registry, nil)
	cmd := h.command()
	h.model.interleave.push("while working")
	response := h.run(cmd)
	h.finish(response)
	characterizeInterleavePlacement(t, provider, h.log, "while working")
	assertCharacterizationGolden(t, "run-interleave", h.log)
}
