package oauth

import (
	"strings"
	"testing"
)

func TestResolveConfigHuggingFaceWithoutEnvNamesClientID(t *testing.T) {
	r := NewRegistry()
	_, _, err := r.ResolveConfig("huggingface", map[string]string{})
	if err == nil {
		t.Fatal("huggingface must not resolve without a client ID")
	}
	if !strings.Contains(err.Error(), "QG_OAUTH_HUGGINGFACE_CLIENT_ID") {
		t.Fatalf("error should point at %s, got: %v", "QG_OAUTH_HUGGINGFACE_CLIENT_ID", err)
	}
	if strings.Contains(err.Error(), "QG_OAUTH_ALLOW_PRESETS") {
		t.Fatalf("error should not mention the removed presets flag, got: %v", err)
	}
}

func TestResolveConfigHuggingFaceRequiresClientID(t *testing.T) {
	r := NewRegistry()
	_, _, err := r.ResolveConfig("huggingface", map[string]string{"QG_OAUTH_ALLOW_PRESETS": "1"})
	if err == nil {
		t.Fatal("huggingface must not resolve from the preset alone (no baked-in client_id)")
	}
	if !strings.Contains(err.Error(), "QG_OAUTH_HUGGINGFACE_CLIENT_ID") {
		t.Fatalf("error should point at the env var, got: %v", err)
	}
}
