package streamjson

import (
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func TestAuditRedactStringOpenAIParity(t *testing.T) {
	for _, clean := range []string{
		"updated the task-list yesterday",
		"sk-learn-machine-learning-model",
		"mask-abcdef1234567890xyz",
	} {
		if got := redaction.RedactString(clean, redaction.Options{}); got != clean {
			t.Errorf("redactString(%q) = %q, want unchanged", clean, got)
		}
	}
	for _, secret := range []string{
		"sk-abcdef1234567890",
		"sk-abcdef12345678901",
		"sk-abcdef1234567890123",
		"sk-ant-api03-AbCd1234EfGh5678",
		"sk-or-v1-0123abcd4567efgh",
		"sk-proj-abcdefghijklmnopqrstuvwx",
		"sk-abcdefghijklmnopqrstuvwxyz012345",
		"leaked sk-svcacct-abcdefghijklmnopqrstuvwx today",
	} {
		if got := redaction.RedactString(secret, redaction.Options{}); !strings.Contains(got, "[REDACTED]") {
			t.Errorf("redactString(%q) = %q, want redaction", secret, got)
		}
	}
}
