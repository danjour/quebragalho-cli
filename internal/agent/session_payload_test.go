package agent

import (
	"encoding/json"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func decodeSessionPayloadTestJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return decoded
}

func TestPermissionSessionPayloadMatchesPermissionEventJSON(t *testing.T) {
	risk := sandbox.Risk{Level: sandbox.RiskHigh, Categories: []string{"shell"}, Reason: "high risk: shell"}
	event := PermissionEvent{
		ToolCallID: "call-1", ToolName: "run_command", Action: PermissionActionAllow,
		DecisionAction: PermissionDecisionAllowForSession, Permission: "prompt", PermissionGranted: true,
		PermissionMode: PermissionModeAuto, Autonomy: "low", SideEffect: "shell", Reason: "reason", Scope: "scope",
		DecisionReason: "decision", Risk: risk, GrantMatched: true,
		Grant:         &sandbox.Grant{ToolName: "run_command", Decision: sandbox.GrantAllow, ApprovedAt: "2026-01-01T00:00:00Z"},
		CommandPrefix: []string{"go", "test"}, JudgeModel: "judge", JudgeProbability: 0.75, JudgeNote: "note",
	}
	got := canonicalPermissionTestJSON(t, sessions.PermissionPayload(event.SessionPayloadInput()))
	want := canonicalPermissionTestJSON(t, decodeSessionPayloadTestJSON(t, event))
	if got != want {
		t.Fatalf("permission session payload:\n got %s\nwant %s", got, want)
	}
}

func canonicalPermissionTestJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(decodeSessionPayloadTestJSON(t, value))
	if err != nil {
		t.Fatalf("canonicalize: %v", err)
	}
	return string(raw)
}
