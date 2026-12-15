package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestRolesCommandSetsPersistsAndClearsTaskRole(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	m := newModel(context.Background(), Options{
		ModelName:      "main-model",
		UserConfigPath: cfgPath,
	})

	next, text, changed, err := m.handleRolesCommand("set task beta/gpt-5-mini")
	if !changed {
		t.Fatal("expected changed=true on set")
	}
	if err != nil {
		t.Fatalf("handleRolesCommand(set) err = %v", err)
	}
	if !strings.Contains(text, "beta/gpt-5-mini") {
		t.Fatalf("unexpected set text: %q", text)
	}
	if got := next.roleModel(config.RoleTask); got != "beta/gpt-5-mini" {
		t.Fatalf("roleModel(task) = %q, want beta/gpt-5-mini", got)
	}

	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: cfgPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve error = %v", err)
	}
	if got := resolved.Preferences.RoleModel(config.RoleTask); got != "beta/gpt-5-mini" {
		t.Fatalf("persisted RoleModel(task) = %q, want beta/gpt-5-mini", got)
	}

	cleared, text, changed, err := next.handleRolesCommand("unset task")
	if !changed {
		t.Fatal("expected changed=true on unset")
	}
	if err != nil {
		t.Fatalf("handleRolesCommand(unset) err = %v", err)
	}
	if !strings.Contains(text, "desativada") {
		t.Fatalf("unexpected unset text: %q", text)
	}
	if got := cleared.roleModel(config.RoleTask); got != "" {
		t.Fatalf("roleModel(task) after unset = %q, want empty", got)
	}
}

func TestRolesSlashCommandOpensPicker(t *testing.T) {
	m := newModel(context.Background(), Options{
		ModelName:  "main-model",
		ModelRoles: map[string]string{config.RoleTask: "beta/gpt-5-mini"},
	})
	nextModel, _ := m.dispatchCommand(parseCommand("/roles"))
	next := nextModel.(model)
	if next.picker == nil || next.picker.kind != pickerRole {
		t.Fatalf("expected pickerRole, got %+v", next.picker)
	}
	if len(next.picker.items) != 1 || next.picker.items[0].Value != config.RoleTask || next.picker.items[0].Meta != "beta/gpt-5-mini" {
		t.Fatalf("unexpected role picker items: %+v", next.picker.items)
	}
}

func TestRoleModelPickerQualifiesNamedProviderAndSkipsUnnamedDisplayLabel(t *testing.T) {
	m := newModel(context.Background(), Options{
		ProviderName:    "openai-compatible",
		ModelName:       "local-model",
		ProviderProfile: config.ProviderProfile{Model: "local-model"},
		SavedProviders: []config.ProviderProfile{
			{Name: "work", Model: "gpt-5-mini"},
		},
		RecentModels: []config.RecentModelEntry{
			{Provider: "work", Model: "gpt-5-mini"},
		},
	})
	next, _ := m.openRoleModelPicker(config.RoleTask)
	if next.picker == nil || next.picker.kind != pickerRoleModel {
		t.Fatalf("expected pickerRoleModel, got %+v", next.picker)
	}
	var values []string
	for _, item := range next.picker.items {
		values = append(values, item.Value)
	}
	foundQualified := false
	foundBareSession := false
	for _, v := range values {
		if v == "work/gpt-5-mini" {
			foundQualified = true
		}
		if v == "local-model" {
			foundBareSession = true
		}
		if strings.HasPrefix(v, "openai-compatible/") {
			t.Fatalf("unnamed profile display label leaked into role picker value: %q", v)
		}
	}
	if !foundQualified {
		t.Fatalf("expected qualified work/gpt-5-mini in role picker, got %v", values)
	}
	if !foundBareSession {
		t.Fatalf("expected bare local-model for unnamed profile, got %v", values)
	}
}

func TestRolesUnavailableInBTWExceptList(t *testing.T) {
	if !btwCommandUnavailable(parseCommand("/roles")) {
		t.Fatal("expected bare /roles picker to be blocked in /btw")
	}
	if !btwCommandUnavailable(parseCommand("/roles set task gpt-5-mini")) {
		t.Fatal("expected /roles set to be blocked in /btw")
	}
	if btwCommandUnavailable(parseCommand("/roles list")) {
		t.Fatal("expected /roles list to be allowed in /btw")
	}
}
