package sessions

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func canonicalPayloadForTest(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	canonical, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("canonicalize payload: %v", err)
	}
	return string(canonical)
}

func assertPayloadEqual(t *testing.T, got, want any) {
	t.Helper()
	gotJSON := canonicalPayloadForTest(t, got)
	wantJSON := canonicalPayloadForTest(t, want)
	if gotJSON != wantJSON {
		t.Fatalf("payload:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}

func TestToolCallPayload(t *testing.T) {
	assertPayloadEqual(t, ToolCallPayload("call-1", "write_file", `{"path":"notes.txt"}`), map[string]any{
		"id": "call-1", "name": "write_file", "arguments": `{"path":"notes.txt"}`,
	})
}

func TestToolResultPayload(t *testing.T) {
	assertPayloadEqual(t, ToolResultPayload(ToolResultPayloadInput{
		ToolCallID: "call-1", Name: "write_file", Status: "ok", Output: "created",
		Meta: map[string]string{"key": "value"}, Truncated: true, RecordTruncated: true, Redacted: true,
		ChangedFiles: []string{"notes.txt"}, DisplayPreview: "diff", ChangeSummaries: []string{"change"},
	}), map[string]any{
		"toolCallId": "call-1", "name": "write_file", "status": "ok", "output": "created",
		"meta": map[string]any{"key": "value"}, "truncated": true, "redacted": true,
		"changedFiles": []any{"notes.txt"}, "displayPreview": "diff", "changeSummaries": []any{"change"},
	})
}

func TestToolResultPayloadCanForceNullChangedFiles(t *testing.T) {
	payload := ToolResultPayload(ToolResultPayloadInput{
		ToolCallID: "call-1", Name: "read_file", Status: "ok", Output: "ok", AlwaysIncludeChangedFiles: true,
	})
	if _, present := payload["changedFiles"]; !present {
		t.Fatalf("changedFiles missing from %#v", payload)
	}
	decoded := canonicalPayloadForTest(t, payload)
	if !strings.Contains(decoded, `"changedFiles":null`) {
		t.Fatalf("changedFiles did not encode as explicit null: %s", decoded)
	}
}

func TestUsagePayload(t *testing.T) {
	assertPayloadEqual(t, UsagePayload(qgruntime.Usage{
		InputTokens: 11, OutputTokens: 5, CachedInputTokens: 3, CacheWriteTokens: 2, ReasoningTokens: 1,
	}), map[string]any{
		"promptTokens": 11, "completionTokens": 5, "totalTokens": 16,
		"cachedInputTokens": 3, "cacheWriteTokens": 2, "reasoningTokens": 1,
	})
}

func TestPermissionPayload(t *testing.T) {
	risk := sandbox.Risk{Level: sandbox.RiskMedium, Categories: []string{"write"}, Reason: "medium risk: write"}
	grant := &sandbox.Grant{ToolName: "write_file", Decision: sandbox.GrantAllow, ApprovedAt: "2026-01-01T00:00:00Z"}
	block := &sandbox.Block{Code: sandbox.BlockOutsideWorkspace, ToolName: "write_file", Action: sandbox.ActionPrompt, Risk: risk, Reason: "outside", Recoverable: true}
	assertPayloadEqual(t, PermissionPayload(PermissionEventInput{
		ToolCallID: "call-1", ToolName: "write_file", Action: "allow", DecisionAction: "allow_for_session",
		Permission: "prompt", PermissionGranted: true, PermissionMode: "auto", Autonomy: "low", SideEffect: "write",
		Reason: "reason", Scope: "notes.txt", DecisionReason: "decision", Risk: risk, Block: block,
		GrantMatched: true, Grant: grant, CommandPrefix: []string{"cmd"}, JudgeModel: "judge", JudgeProbability: 0.7, JudgeNote: "note",
	}), map[string]any{
		"toolCallId": "call-1", "name": "write_file", "action": "allow", "decisionAction": "allow_for_session",
		"permission": "prompt", "permissionGranted": true, "permissionMode": "auto", "autonomy": "low", "sideEffect": "write",
		"reason": "reason", "scope": "notes.txt", "decisionReason": "decision",
		"risk":  map[string]any{"level": "medium", "categories": []any{"write"}, "reason": "medium risk: write"},
		"block": json.RawMessage(mustMarshalForTest(t, block)), "grantMatched": true, "grant": json.RawMessage(mustMarshalForTest(t, grant)),
		"commandPrefix": []any{"cmd"}, "judgeModel": "judge", "judgeProbability": 0.7, "judgeNote": "note",
	})
}

func mustMarshalForTest(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return raw
}

func TestPermissionEventType(t *testing.T) {
	cases := map[string]EventType{
		"prompt": EventPermissionRequest,
		"allow":  EventPermissionDecision,
		"deny":   EventPermissionDecision,
		"cancel": EventPermissionDecision,
		"other":  EventPermission,
	}
	for action, want := range cases {
		if got := PermissionEventType(action); got != want {
			t.Fatalf("PermissionEventType(%q) = %s, want %s", action, got, want)
		}
	}
}
