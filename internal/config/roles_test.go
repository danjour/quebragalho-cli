package config

import (
	"path/filepath"
	"testing"
)

func TestSetRoleModelPersistsAndClears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	cfg, err := SetRoleModel(path, "TASK", "  openrouter/openai/gpt-5.6-sol  ")
	if err != nil {
		t.Fatalf("SetRoleModel(set) error = %v", err)
	}
	if got := cfg.Preferences.RoleModel(RoleTask); got != "openrouter/openai/gpt-5.6-sol" {
		t.Fatalf("RoleModel(task) = %q, want openrouter/openai/gpt-5.6-sol", got)
	}

	resolved, err := Resolve(ResolveOptions{UserConfigPath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve error = %v", err)
	}
	if got := resolved.Preferences.RoleModel(RoleTask); got != "openrouter/openai/gpt-5.6-sol" {
		t.Fatalf("resolved RoleModel(task) = %q, want openrouter/openai/gpt-5.6-sol", got)
	}

	cleared, err := SetRoleModel(path, RoleTask, "")
	if err != nil {
		t.Fatalf("SetRoleModel(clear) error = %v", err)
	}
	if got := cleared.Preferences.RoleModel(RoleTask); got != "" {
		t.Fatalf("cleared RoleModel(task) = %q, want empty", got)
	}
	if cleared.Preferences.Roles != nil {
		t.Fatalf("cleared Roles = %#v, want nil", cleared.Preferences.Roles)
	}
}

func TestSetRoleModelRejectsUnknownRoleAndMalformedProviderPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := SetRoleModel(path, "reviewer", "gpt-5"); err == nil {
		t.Fatal("expected error for unknown role")
	}
	for _, bad := range []string{"/gpt-5", "openai/", "bad provider/gpt-5", "../gpt-5"} {
		if _, err := SetRoleModel(path, RoleTask, bad); err == nil {
			t.Fatalf("expected error for malformed model ref %q", bad)
		}
	}
	if _, err := SetRoleModel(path, RoleTask, "openai/gpt-5.6-sol"); err != nil {
		t.Fatalf("expected gateway-style ref to pass, got %v", err)
	}
}

func TestResolveIgnoresProjectRoles(t *testing.T) {
	userPath := writeConfig(t, `{"preferences":{"roles":{"task":"user-task-model"}}}`)
	projectPath := writeConfig(t, `{"preferences":{"roles":{"task":"project-task-model"}}}`)

	resolved, err := Resolve(ResolveOptions{
		UserConfigPath:    userPath,
		ProjectConfigPath: projectPath,
		Env:               map[string]string{},
	})
	if err != nil {
		t.Fatalf("Resolve error = %v", err)
	}
	if got := resolved.Preferences.RoleModel(RoleTask); got != "user-task-model" {
		t.Fatalf("RoleModel(task) = %q, want user-task-model", got)
	}
}

func TestValidateBytesRejectsUnknownRoleAndBadPrefix(t *testing.T) {
	_, issues := ValidateBytes([]byte(`{"preferences":{"roles":{"bogus":"gpt-5"}}}`))
	if len(issues) == 0 || issues[0].FieldPath != "preferences.roles" {
		t.Fatalf("expected preferences.roles issue for unknown role, got %+v", issues)
	}
	_, issues = ValidateBytes([]byte(`{"preferences":{"roles":{"task":"bad provider/gpt-5"}}}`))
	if len(issues) == 0 || issues[0].FieldPath != "preferences.roles" {
		t.Fatalf("expected preferences.roles issue for malformed prefix, got %+v", issues)
	}
}
