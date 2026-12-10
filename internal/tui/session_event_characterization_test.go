package tui

import (
	"context"
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func canonicalSessionPayload(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var normalized any
	if err := json.Unmarshal(data, &normalized); err != nil {
		t.Fatalf("normalize payload: %v", err)
	}
	out, err := json.Marshal(normalized)
	if err != nil {
		t.Fatalf("canonicalize payload: %v", err)
	}
	return string(out)
}

func assertSessionPayloadExact(t *testing.T, event sessions.Event, want any) {
	t.Helper()
	var got any
	if err := json.Unmarshal(event.Payload, &got); err != nil {
		t.Fatalf("decode %s payload: %v\n%s", event.Type, err, event.Payload)
	}
	gotJSON := canonicalSessionPayload(t, got)
	wantJSON := canonicalSessionPayload(t, want)
	if gotJSON != wantJSON {
		t.Fatalf("%s payload:\n got %s\nwant %s", event.Type, gotJSON, wantJSON)
	}
}

func TestTUISessionEventPayloadCharacterization(t *testing.T) {
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}
	store := testSessionStore(t)
	root := t.TempDir()
	provider := &scriptedProvider{scripts: [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventToolCallStart, ToolCallID: "call_write", ToolName: "write_file"},
			{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "call_write", ArgumentsFragment: `{"path":"notes.txt","content":"hello"}`},
			{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: "call_write"},
			{Type: qgruntime.StreamEventDone},
		},
		{
			{Type: qgruntime.StreamEventUsage, Usage: qgruntime.Usage{InputTokens: 11, OutputTokens: 5, CachedInputTokens: 3, CacheWriteTokens: 2, ReasoningTokens: 1}},
			{Type: qgruntime.StreamEventText, Content: "tui done"},
			{Type: qgruntime.StreamEventDone},
		},
	}}
	registry := tools.NewRegistry()
	registry.Register(tools.NewScopedWriteFileTool(root, nil))
	m := newModel(context.Background(), Options{
		Cwd:            root,
		ProviderName:   "openai",
		ModelName:      "gpt-4.1",
		Provider:       provider,
		Registry:       registry,
		SessionStore:   store,
		PermissionMode: agent.PermissionModeAuto,
		AgentOptions: agent.Options{
			Sandbox: sandbox.NewEngine(sandbox.EngineOptions{
				WorkspaceRoot: root,
				Policy:        sandbox.DefaultPolicy(),
			}),
		},
	})
	m.input.SetValue("write notes")

	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	if cmd == nil {
		t.Fatal("expected prompt submit to start an agent run")
	}
	_, _ = next.Update(execCmd(cmd))

	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("session count = %d, want 1", len(list))
	}
	events, err := store.ReadEvents(list[0].SessionID)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	wantTypes := []sessions.EventType{
		sessions.EventMessage,
		sessions.EventToolCall,
		sessions.EventSessionCheckpoint,
		sessions.EventPermissionDecision,
		sessions.EventToolResult,
		sessions.EventUsage,
		sessions.EventMessage,
	}
	if len(events) != len(wantTypes) {
		t.Fatalf("event count = %d, want %d: %#v", len(events), len(wantTypes), events)
	}
	for index := range wantTypes {
		if events[index].Type != wantTypes[index] {
			t.Fatalf("event %d type = %s, want %s; events %#v", index, events[index].Type, wantTypes[index], events)
		}
	}
	assertSessionPayloadExact(t, events[1], map[string]any{
		"id": "call_write", "name": "write_file", "arguments": `{"path":"notes.txt","content":"hello"}`,
	})
	assertSessionPayloadExact(t, events[3], map[string]any{
		"toolCallId": "call_write", "name": "write_file", "action": "allow", "permission": "prompt",
		"permissionMode": "auto", "sideEffect": "write", "reason": "workspace write is allowed", "scope": "notes.txt",
		"risk": map[string]any{"level": "medium", "categories": []any{"write"}, "reason": "medium risk: write"},
	})
	assertSessionPayloadExact(t, events[4], map[string]any{
		"toolCallId": "call_write",
		"name":       "write_file",
		"status":     "ok",
		"output":     "Created notes.txt (1 lines).",
		"meta": map[string]any{
			"emitted_bytes":                           "28",
			"estimated_tokens":                        "7",
			"output_budget_category":                  "default",
			"output_budget_estimated_original_tokens": "7",
			"output_budget_estimated_retained_tokens": "7",
			"output_budget_original_bytes":            "28",
			"output_budget_retained_bytes":            "28",
			"output_budget_spill_created":             "false",
		},
		"changedFiles":   []any{"notes.txt"},
		"displayPreview": "--- notes.txt\n+++ notes.txt\n@@ -0,0 +1 @@\n+hello\n\\ No newline at end of file\n",
	})
	var usagePayload map[string]any
	if err := json.Unmarshal(events[5].Payload, &usagePayload); err != nil {
		t.Fatalf("decode usage payload: %v", err)
	}
	elapsed, ok := usagePayload["call_elapsed_ns"].(float64)
	if !ok || elapsed < 0 {
		t.Fatalf("usage elapsed = %#v, want non-negative number", usagePayload["call_elapsed_ns"])
	}
	usagePayload["call_elapsed_ns"] = float64(0)
	assertSessionPayloadExact(t, sessions.Event{Type: events[5].Type, Payload: json.RawMessage(canonicalSessionPayload(t, usagePayload))}, map[string]any{
		"promptTokens": float64(11), "completionTokens": float64(5), "totalTokens": float64(16),
		"cachedInputTokens": float64(3), "cacheWriteTokens": float64(2), "reasoningTokens": float64(1),
		"model": "gpt-4.1", "call_id": "usage_1_1", "call_label": "gpt-4.1", "call_tokens": "16",
		"cost_exact": "", "cost_currency": "", "call_elapsed_ns": float64(0),
	})
}
