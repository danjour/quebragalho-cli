package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestKnownRolesIncludesAllModelRoles(t *testing.T) {
	want := []string{RoleTask, RolePlan, RoleCompaction, RoleSpec, RoleBTW, RoleFast}
	defs := KnownRoles()
	if len(defs) != len(want) {
		t.Fatalf("KnownRoles() = %d entries, want %d", len(defs), len(want))
	}
	for i, name := range want {
		if defs[i].Name != name {
			t.Fatalf("KnownRoles()[%d].Name = %q, want %q", i, defs[i].Name, name)
		}
		if !IsValidRole(name) {
			t.Fatalf("IsValidRole(%q) = false", name)
		}
		if def, ok := LookupRole(name); !ok || def.Name != name || def.Description == "" {
			t.Fatalf("LookupRole(%q) = %#v ok=%v", name, def, ok)
		}
	}
	if got := strings.Join(KnownRoleNames(), ","); got != "task,plan,compaction,spec,btw,fast" {
		t.Fatalf("KnownRoleNames() = %q", got)
	}
}

func TestEffectiveCompactionModelPrecedence(t *testing.T) {
	prefs := PreferencesConfig{}
	if got := prefs.EffectiveCompactionModel(); got != "" {
		t.Fatalf("empty preferences EffectiveCompactionModel() = %q, want empty", got)
	}
	prefs.CompactionModel = "  legacy-model  "
	if got := prefs.EffectiveCompactionModel(); got != "legacy-model" {
		t.Fatalf("legacy compactionModel EffectiveCompactionModel() = %q, want legacy-model", got)
	}
	prefs.Roles = map[string]string{RoleCompaction: "role-model"}
	if got := prefs.EffectiveCompactionModel(); got != "role-model" {
		t.Fatalf("role must win over legacy compactionModel, got %q", got)
	}
	prefs.Roles[RoleCompaction] = "  "
	if got := prefs.EffectiveCompactionModel(); got != "legacy-model" {
		t.Fatalf("blank role must fall back to legacy compactionModel, got %q", got)
	}
}

func TestSetRoleModelRoundTripsNewRoles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, role := range []string{RolePlan, RoleCompaction, RoleSpec, RoleBTW, RoleFast} {
		if _, err := SetRoleModel(path, role, "fast/gpt-mini"); err != nil {
			t.Fatalf("SetRoleModel(%s) error = %v", role, err)
		}
	}
	resolved, err := Resolve(ResolveOptions{UserConfigPath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve error = %v", err)
	}
	for _, role := range []string{RolePlan, RoleCompaction, RoleSpec, RoleBTW, RoleFast} {
		if got := resolved.Preferences.RoleModel(role); got != "fast/gpt-mini" {
			t.Fatalf("RoleModel(%s) = %q, want fast/gpt-mini", role, got)
		}
	}
	if got := resolved.Preferences.EffectiveCompactionModel(); got != "fast/gpt-mini" {
		t.Fatalf("EffectiveCompactionModel() = %q, want fast/gpt-mini", got)
	}
}

func TestRoleSurvivesReplacementOfPreferencesByOlderWriter(t *testing.T) {
	path := writeConfig(t, `{"preferences":{"roles":{" TASK ":"beta/original"}}}`)
	if _, err := SetTheme(path, "dracula"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Pre-roles versions retain unknown root keys but re-encode only known preferences.
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	root["preferences"] = json.RawMessage(`{"theme":"default"}`)
	data, err = json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	cfg, issues := ValidateBytes(data)
	if len(issues) != 0 || cfg.Preferences.RoleModel(RoleTask) != "beta/original" {
		t.Fatalf("after downgrade: role = %q, issues = %+v", cfg.Preferences.RoleModel(RoleTask), issues)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SetRoleModel(path, RoleTask, ""); err != nil {
		t.Fatal(err)
	}
	resolved, err := Resolve(ResolveOptions{UserConfigPath: path, Env: map[string]string{}})
	if err != nil || len(resolved.Preferences.Roles) != 0 {
		t.Fatalf("unset resurrected old roles: %v, err = %v", resolved.Preferences.Roles, err)
	}
}

func TestDuplicateRoleNamesRejectedBeforeNormalization(t *testing.T) {
	for field, data := range map[string]string{
		"preferences.roles": `{"preferences":{"roles":{"task":"a"," TASK ":"b"}}}`,
		"modelRoles":        `{"modelRoles":{" TASK ":"b","task":"a"}}`,
	} {
		cfg, issues := ValidateBytes([]byte(data))
		if len(issues) != 1 || issues[0].FieldPath != field || !strings.Contains(issues[0].Message, "duplicate role") {
			t.Fatalf("%s: issues = %+v", field, issues)
		}
		if got := cfg.Preferences.RoleModel(RoleTask); got != "" {
			t.Fatalf("ambiguous lookup selected %q", got)
		}
		path := writeConfig(t, data)
		if _, err := Resolve(ResolveOptions{UserConfigPath: path}); err == nil || !strings.Contains(err.Error(), "duplicate role") {
			t.Fatalf("Resolve error = %v", err)
		}
		if _, err := SetRoleModel(path, RoleTask, "c"); err == nil {
			t.Fatalf("SetRoleModel silently overwrote conflicting %s", field)
		}
	}
	if _, issues := ValidateBytes([]byte(`{"modelRoles":{"task":"a"},"preferences":{"roles":{"task":"b"}}}`)); len(issues) == 0 {
		t.Fatal("accepted two sources of role assignments")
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
	projectPath := writeConfig(t, `{"modelRoles":{"task":"project-task-model"}}`)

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
