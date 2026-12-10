package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileOutputKeepsSourceCodeConfigAndProse(t *testing.T) {
	root := t.TempDir()
	lines := []string{
		"apiKey: process.env.OPENAI_API_KEY",
		"api_key=settings.openai_api_key",
		"const apiKey = getConfig().providerKey",
		"apiKey = config.ProviderKeyFromEnvironment(\"x\")",
		"apiKey := os.Getenv(\"OPENAI_API_KEY\")",
		"const apiKey = process.env.OPENAI_API_KEY",
		"api_key = os.environ[\"OPENAI_API_KEY\"]",
		"apiKey: ${OPENAI_API_KEY}",
		"OPENAI_API_KEY=sk-your-key-here",
		"API_KEY=replace-with-your-openai-key",
		"Bearer authentication",
		"Use Bearer authentication for this endpoint",
		"headers: { Authorization: `Bearer ${token}` }",
	}
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(root, "source.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry()
	registry.Register(NewScopedReadFileTool(root, nil))
	result := registry.Run(context.Background(), "read_file", map[string]any{"path": "source.txt"})
	if result.Status != StatusOK {
		t.Fatalf("read_file failed: %s", result.Output)
	}
	for _, line := range lines {
		if !strings.Contains(result.Output, line) {
			t.Errorf("read_file output changed source line %q: %q", line, result.Output)
		}
	}
	if result.Redacted || strings.Contains(result.Output, "[REDACTED]") {
		t.Errorf("read_file output was redacted for non-secret source: redacted=%t output=%q", result.Redacted, result.Output)
	}
}

func TestReadFileOutputStillRedactsLiteralSecrets(t *testing.T) {
	root := t.TempDir()
	secrets := []string{
		"abcdef1234567890abcdef",
		"abcdefghijklmnop1234567890",
	}
	content := "apiKey: " + secrets[0] + "\n" +
		"Bearer " + secrets[0] + "\n" +
		"OPENAI_API_KEY=" + secrets[1] + "\n"
	if err := os.WriteFile(filepath.Join(root, "secrets.env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry()
	registry.Register(NewScopedReadFileTool(root, nil))
	result := registry.Run(context.Background(), "read_file", map[string]any{"path": "secrets.env"})
	if result.Status != StatusOK {
		t.Fatalf("read_file failed: %s", result.Output)
	}
	for _, secret := range secrets {
		if strings.Contains(result.Output, secret) {
			t.Errorf("read_file output leaked secret %q: %q", secret, result.Output)
		}
	}
	if !result.Redacted || !strings.Contains(result.Output, "[REDACTED]") {
		t.Errorf("read_file output did not mark redaction: redacted=%t output=%q", result.Redacted, result.Output)
	}
}
