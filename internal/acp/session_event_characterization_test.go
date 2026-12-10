package acp

import (
	"encoding/json"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func decodeACPTestPayload(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return decoded
}

func TestACPSessionEventPayloadCharacterization(t *testing.T) {
	callPayload := decodeACPTestPayload(t, toolCallEvent(agent.ToolCall{ID: "call_write", Name: "write_file", Arguments: `{"path":"notes.txt"}`}).Payload)
	wantCall := map[string]any{"id": "call_write", "name": "write_file", "arguments": `{"path":"notes.txt"}`}
	if got, want := canonicalACPTestJSON(t, callPayload), canonicalACPTestJSON(t, wantCall); got != want {
		t.Fatalf("tool call payload:\n got %s\nwant %s", got, want)
	}

	resultPayload := decodeACPTestPayload(t, toolResultEvent(agent.ToolResult{
		ToolCallID: "call_write", Name: "write_file", Status: tools.StatusOK, Output: "Created notes.txt.", ChangedFiles: []string{"notes.txt"},
	}).Payload)
	wantResult := map[string]any{
		"toolCallId": "call_write", "name": "write_file", "status": "ok", "output": "Created notes.txt.", "changedFiles": []any{"notes.txt"},
	}
	if got, want := canonicalACPTestJSON(t, resultPayload), canonicalACPTestJSON(t, wantResult); got != want {
		t.Fatalf("tool result payload:\n got %s\nwant %s", got, want)
	}

	emptyResultPayload := decodeACPTestPayload(t, toolResultEvent(agent.ToolResult{
		ToolCallID: "call_empty", Name: "read_file", Status: tools.StatusOK, Output: "ok",
	}).Payload)
	value, present := emptyResultPayload["changedFiles"]
	if !present || value != nil {
		t.Fatalf("empty ACP changedFiles = %#v (present %v), want explicit null", value, present)
	}
}

func canonicalACPTestJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("canonicalize: %v", err)
	}
	return string(raw)
}

func TestACPLegacyToolCallIDSessionStillLoadsForResume(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	if _, err := store.Create(sessions.CreateInput{SessionID: "legacy_acp", Title: "legacy", Cwd: t.TempDir()}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err := store.AppendEvents("legacy_acp", []sessions.AppendEventInput{
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "write"}},
		{Type: sessions.EventToolCall, Payload: map[string]any{"toolCallId": "legacy-call", "name": "write_file", "arguments": `{"path":"notes.txt"}`}},
		{Type: sessions.EventToolResult, Payload: map[string]any{"toolCallId": "legacy-call", "name": "write_file", "status": "ok", "output": "created", "changedFiles": []string{"notes.txt"}}},
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "assistant", "content": "done"}},
	})
	if err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}

	a := &Agent{deps: Deps{Store: store}}
	records, messages, rehydrateWarning, err := a.loadHistory("legacy_acp", true)
	if err != nil {
		t.Fatalf("loadHistory: %v", err)
	}
	if rehydrateWarning != nil {
		t.Fatalf("rehydrate warning: %v", rehydrateWarning)
	}
	if len(records) != 1 || records[0].user != "write" || records[0].assistant != "done" {
		t.Fatalf("resume records = %#v", records)
	}
	var startID, finishID string
	for _, message := range messages {
		if message.tool == nil {
			continue
		}
		switch message.tool.SessionUpdate {
		case UpdateToolCall:
			startID = message.tool.ToolCallID
		case UpdateToolCallUpdate:
			finishID = message.tool.ToolCallID
		}
	}
	if startID == "" || finishID == "" || startID != finishID {
		t.Fatalf("legacy tool updates not paired: start %q finish %q messages %#v", startID, finishID, messages)
	}
}
