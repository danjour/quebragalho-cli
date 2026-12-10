package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendCompletedRedactsStdoutAndStderr(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	store, err := NewAuditStore(AuditStoreOptions{AuditPath: path})
	if err != nil {
		t.Fatalf("NewAuditStore: %v", err)
	}
	stdoutSecret := "ghp_1234567890abcdefghijklmnopqrstuvwxyz"
	stderrSecret := "glpat-abcdefghijklmnop1234"
	event, err := store.AppendCompleted(AppendCompletedInput{
		HookID: "hook-with-secrets",
		Event:  EventAfterTool,
		Status: AuditCompleted,
		Results: []AuditResult{{
			ExitCode: 0,
			Stdout:   "stdout leaked " + stdoutSecret,
			Stderr:   "stderr leaked " + stderrSecret,
		}},
	})
	if err != nil {
		t.Fatalf("AppendCompleted: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	contents := string(data)
	for _, secret := range []string{stdoutSecret, stderrSecret} {
		if strings.Contains(contents, secret) {
			t.Fatalf("audit log contains secret %q: %q", secret, contents)
		}
	}
	if !strings.Contains(contents, "[REDACTED]") {
		t.Fatalf("audit log does not contain a redaction marker: %q", contents)
	}
	if len(event.Results) != 1 {
		t.Fatalf("event results length = %d, want 1", len(event.Results))
	}
	if strings.Contains(event.Results[0].Stdout, stdoutSecret) || strings.Contains(event.Results[0].Stderr, stderrSecret) {
		t.Fatalf("returned event contains unredacted output: %#v", event.Results[0])
	}
	if !strings.Contains(event.Results[0].Stdout, "[REDACTED]") || !strings.Contains(event.Results[0].Stderr, "[REDACTED]") {
		t.Fatalf("returned event does not mark redaction in stdout and stderr: %#v", event.Results[0])
	}
}
