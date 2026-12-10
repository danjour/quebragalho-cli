package config

import (
	"strings"
	"testing"
)

func TestAuditRedactSecretsOpenAIParity(t *testing.T) {
	for _, clean := range []string{
		"updated the task-list yesterday",
		"sk-learn-machine-learning-model",
		"mask-abcdef1234567890xyz",
		"key sk-abcdefghijklmnop done",
	} {
		if got := redactSecrets(clean); got != clean {
			t.Errorf("redactSecrets(%q) = %q, want unchanged", clean, got)
		}
	}
	for _, secret := range []string{
		"key sk-abcdef1234567890 done",
		"key sk-abcdef12345678901 done",
		"key sk-abcdef1234567890123 done",
		"key sk-ant-api03-AbCd1234EfGh5678 done",
		"key sk-or-v1-0123abcd4567efgh done",
		"key sk-proj-abcdefghijklmnopqrstuvwx done",
		"key sk-abcdefghijklmnopqrstuvwxyz012345 done",
		"key sk-svcacct-abcdefghijklmnopqrstuvwx done",
	} {
		if got := redactSecrets(secret); !strings.Contains(got, "[REDACTED]") || strings.Contains(got, "sk-") {
			t.Errorf("redactSecrets(%q) = %q, want redaction", secret, got)
		}
	}
}

func TestRedactSecretsUsesCentralSecretShapes(t *testing.T) {
	input := "provider failed with glpat-abcdefghijklmnop1234"
	got := redactSecrets(input)
	if strings.Contains(got, "glpat-abcdefghijklmnop1234") {
		t.Fatalf("redactSecrets leaked central secret shape: %q", got)
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("redactSecrets(%q) = %q, want redaction marker", input, got)
	}
}
