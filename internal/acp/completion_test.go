package acp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func (h *clientHarness) newSession(t *testing.T, cwd string) string {
	t.Helper()
	var res NewSessionResult
	if err := h.client.Call(t.Context(), MethodSessionNew, NewSessionParams{Cwd: cwd}, &res); err != nil {
		t.Fatal(err)
	}
	return res.SessionID
}

func (h *clientHarness) prompt(t *testing.T, id, text string) string {
	t.Helper()
	var res PromptResult
	if err := h.client.Call(t.Context(), MethodSessionPrompt, PromptParams{SessionID: id, Prompt: []ContentBlock{TextBlock(text)}}, &res); err != nil {
		t.Fatal(err)
	}
	return res.StopReason
}

func TestACPIncomplete(t *testing.T) {
	deps := testDeps(t)
	const reason = "reached the max-turns limit without completing"
	deps.RunAgent = func(context.Context, string, qgruntime.Provider, agent.Options) (agent.Result, error) {
		return agent.Result{Incomplete: true, IncompleteReason: reason}, nil
	}
	h := newHarness(t, deps)
	defer h.stop()
	if got := h.prompt(t, h.newSession(t, t.TempDir()), "write"); got != "max_turn_requests" {
		t.Fatalf("stopReason = %q, want max_turn_requests", got)
	}
	if got := drainTextUntil(t, h.updates, func(text string) bool { return strings.Contains(text, reason) }); !strings.Contains(got, reason) {
		t.Fatalf("missing incomplete reason in %q", got)
	}
}

type scriptedProvider struct {
	requests []qgruntime.CompletionRequest
	turns    [][]qgruntime.StreamEvent
}

func (p *scriptedProvider) StreamCompletion(ctx context.Context, req qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	i := len(p.requests)
	p.requests = append(p.requests, req)
	if i >= len(p.turns) {
		return fakeProvider{text: "Done."}.StreamCompletion(ctx, req)
	}
	ch := make(chan qgruntime.StreamEvent, len(p.turns[i])+1)
	for _, ev := range p.turns[i] {
		ch <- ev
	}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

func (p *scriptedProvider) provider(config.ProviderProfile) (qgruntime.Provider, error) {
	return p, nil
}

func TestACPCompletionNudge(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  string
		want int
	}{{"default", "{}", 2}, {"off", `{"acpCompletionGate":false}`, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			deps := testDeps(t)
			p := &scriptedProvider{turns: [][]qgruntime.StreamEvent{{{Type: qgruntime.StreamEventText, Content: "Let me read the file:"}}}}
			deps.NewProvider = p.provider
			resolve := deps.ResolveConfig
			deps.ResolveConfig = func(root string, o config.Overrides) (config.ResolvedConfig, error) {
				cfg, err := resolve(root, o)
				if e := json.Unmarshal([]byte(tc.cfg), &cfg.Preferences); e != nil {
					return cfg, e
				}
				return cfg, err
			}
			h := newHarness(t, deps)
			defer h.stop()
			if reason := h.prompt(t, h.newSession(t, t.TempDir()), "inspect"); reason != StopEndTurn || len(p.requests) != tc.want {
				t.Fatalf("stopReason=%s after %d requests, want end_turn after %d", reason, len(p.requests), tc.want)
			}
		})
	}
}

func TestACPContinuation(t *testing.T) {
	for _, mode := range []string{"next prompt", "load", "missing"} {
		t.Run(mode, func(t *testing.T) {
			deps := testDeps(t)
			p := &scriptedProvider{turns: [][]qgruntime.StreamEvent{{
				{Type: qgruntime.StreamEventToolCallStart, ToolCallID: "plan", ToolName: "update_plan"},
				{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "plan", ArgumentsFragment: `{"plan":[{"content":"write","status":"completed"}]}`},
				{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: "plan"},
				{Type: qgruntime.StreamEventUsage, Usage: qgruntime.Usage{InputTokens: 23}},
			}}}
			deps.NewProvider = p.provider
			cwd := t.TempDir()
			h := newHarness(t, deps)
			defer h.stop()
			id := h.newSession(t, cwd)
			h.prompt(t, id, "first request")
			if mode == "load" {
				h = newHarness(t, deps)
				defer h.stop()
				if err := h.client.Call(t.Context(), MethodSessionLoad, LoadSessionParams{Cwd: cwd, SessionID: id}, &LoadSessionResult{}); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "missing" {
				if err := deps.Store.Continuations().Invalidate(id); err != nil {
					t.Fatal(err)
				}
			}
			h.prompt(t, id, "continua")
			messages := p.requests[len(p.requests)-1].Messages
			last := messages[len(messages)-1].Content
			if mode == "missing" {
				if !strings.Contains(last, "User: first request") || !strings.Contains(last, "Assistant: Done.") {
					t.Fatalf("fallback prompt = %q", last)
				}
				return
			}
			found := false
			for _, m := range messages {
				if m.Role == qgruntime.MessageRoleTool && m.ToolCallID == "plan" && m.Content != "" {
					found = true
				}
			}
			if !found || last != "continua" {
				t.Fatalf("tool result present=%v, last user message=%q", found, last)
			}
			events, err := deps.Store.ReadEvents(id)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range events {
				if e.Type == sessions.EventUsage && decodeACPTestPayload(t, e.Payload)["promptTokens"] == float64(23) {
					return
				}
			}
			t.Fatal("usage not recorded")
		})
	}
}
