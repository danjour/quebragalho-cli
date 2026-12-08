package mcp

import (
	"strings"
	"testing"
)

// A per-run server's ${VAR} values are redacted whatever their length; other
// servers keep the minimum length that avoids mangling ordinary text.
func TestRedactRunScopedServerRedactsShortSecrets(t *testing.T) {
	text := "POST http://127.0.0.1:1/zq7/mcp failed"
	runScoped := Server{RunScoped: true, Secrets: map[string]string{"UI_PATH": "zq7"}}
	if got := runScoped.Redact(text); strings.Contains(got, "zq7") || !strings.Contains(got, "${UI_PATH}") {
		t.Fatalf("run-scoped Redact = %q, want the short value replaced by its reference", got)
	}
	configured := Server{Secrets: map[string]string{"UI_PATH": "zq7"}}
	if got := configured.Redact(text); got != text {
		t.Fatalf("configured Redact = %q, want the text unchanged below the minimum length", got)
	}
}

// A per-run server never opens the token store, even if auth reaches the
// client: opening it runs the legacy migration and the by-name fallback.
func TestOAuthHTTPClientRefusesRunScopedServer(t *testing.T) {
	t.Setenv("QG_MCP_OAUTH_TOKENS_PATH", t.TempDir()+"/must-not-be-read.json")
	_, err := oauthHTTPClient(Server{Name: "linear", Type: ServerTypeHTTP, URL: "http://127.0.0.1:1/mcp", Auth: ServerAuthOAuth, RunScoped: true})
	if err == nil || !strings.Contains(err.Error(), "per-run") {
		t.Fatalf("err = %v, want a per-run OAuth refusal", err)
	}
}
