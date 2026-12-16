package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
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

func TestRolesFailedSaveKeepsActiveModelAndContinuation(t *testing.T) {
	m := continuationHarness(t, testSessionStore(t), &scriptedProvider{scripts: textScripts("answer")}, nil)
	m.userConfigPath = filepath.Join(t.TempDir(), "config.json")
	m.modelRoles = map[string]string{config.RoleTask: "work/current"}
	m = runTextTurn(t, m, "question")
	if err := os.WriteFile(m.userConfigPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"set task work/new", "unset task"} {
		next, text, changed, err := m.handleRolesCommand(command)
		if err == nil || changed || !strings.Contains(text, "Falha ao salvar") || strings.Contains(text, "ativa com") || strings.Contains(text, "desativada") {
			t.Fatalf("%s: changed=%v err=%v text=%q", command, changed, err, text)
		}
		if got := next.roleModel(config.RoleTask); got != "work/current" {
			t.Fatalf("%s changed the active role to %q after a failed save", command, got)
		}
		if _, ok := next.validContinuation(); !ok {
			t.Fatalf("%s invalidated the continuation after a failed save", command)
		}
	}
}

func TestRolesRefreshFrozenPromptAfterSetAndInFlightUnset(t *testing.T) {
	provider := &scriptedProvider{scripts: textScripts("initial answer", "role answer", "late answer", "final answer")}
	m := continuationHarness(t, testSessionStore(t), provider, nil)
	m.userConfigPath = filepath.Join(t.TempDir(), "config.json")
	m = runTextTurn(t, m, "initial question")

	m, _, _, err := m.handleRolesCommand("set task work/special")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.validContinuation(); ok {
		t.Fatal("the previous system prompt was still valid after set")
	}
	m = runTextTurn(t, m, "with role")
	assertRealHistoryTurn(t, provider, 1, "with role", "initial answer")
	if !strings.Contains(provider.requests[1].Messages[0].Content, "work/special") {
		t.Fatal("the role must be in the new system message, not a user context update")
	}

	m, cmd := submitHeldTurn(t, m, "still with role")
	m, _, _, err = m.handleRolesCommand("unset task")
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := m.Update(execCmd(cmd))
	m = updated.(model)
	if _, ok := m.validContinuation(); ok {
		t.Fatal("a late response restored the frozen prompt from before unset")
	}
	m = runTextTurn(t, m, "without role")
	assertRealHistoryTurn(t, provider, 3, "without role", "late answer")
	if requestContains(provider.requests[3], "work/special") || requestContains(provider.requests[3], "<model_roles>") {
		t.Fatal("the disabled role leaked into the next request")
	}
	if transcriptContains(m.transcript, "Turno interrompido") {
		t.Fatal("a change of role was reported as an interruption")
	}
}

func TestRolesResumeRejectsSnapshotWithDifferentModelRoles(t *testing.T) {
	store := testSessionStore(t)
	m := continuationHarness(t, store, &scriptedProvider{scripts: textScripts("saved answer")}, nil)
	m.modelRoles = map[string]string{config.RoleTask: "work/previous"}
	m = runTextTurn(t, m, "question")
	provider := &scriptedProvider{scripts: textScripts("new answer")}
	fresh := continuationHarness(t, store, provider, nil)
	fresh, _ = fresh.handleResumeCommand(m.activeSession.SessionID)
	if fresh.resumedExact {
		t.Fatal("resumed a snapshot containing an inactive role")
	}
	_ = runTextTurn(t, fresh, "continue")
	assertRealHistoryTurn(t, provider, 0, "continue", "saved answer")
	if requestContains(provider.requests[0], "work/previous") {
		t.Fatal("the restored prompt still instructs the agent to use the old role")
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

func TestRolesPickerRefreshesSavedProfileWithoutLosingSelection(t *testing.T) {
	m := newModel(context.Background(), Options{
		ModelName:      "session-model",
		UserConfigPath: filepath.Join(t.TempDir(), "config.json"),
		ModelRoles:     map[string]string{config.RoleTask: "work/pick-current"},
		SavedProviders: []config.ProviderProfile{{Name: "work", Model: "pick-existing"}},
		DiscoverProviderModels: func(_ context.Context, profile config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
			if profile.Name != "work" {
				t.Fatalf("discovered unexpected profile %q", profile.Name)
			}
			return []providermodeldiscovery.Model{{ID: "pick-new"}, {ID: "pick-existing"}, {ID: "unrelated"}}, nil
		},
	})
	updated, _ := m.dispatchCommand(parseCommand("/roles"))
	updated, discover := updated.(model).Update(testKey(tea.KeyEnter))
	if discover == nil {
		t.Fatal("opening the role's model picker did not start discovery")
	}
	updated, _ = updated.(model).Update(testKeyText("pick"))
	updated, _ = updated.(model).Update(testKey(tea.KeyDown))
	m = updated.(model)
	if selected, ok := m.picker.current(); !ok || selected.Value != "work/pick-existing" {
		t.Fatalf("selection before discovery = %q", selected.Value)
	}
	updated, _ = m.Update(execCmd(discover))
	m = updated.(model)
	if m.picker == nil || m.picker.kind != pickerRoleModel || m.pendingRoleName != config.RoleTask || m.picker.query != "pick" {
		t.Fatalf("lost role or filter: pending=%q picker=%+v", m.pendingRoleName, m.picker)
	}
	if selected, ok := m.picker.current(); !ok || selected.Value != "work/pick-existing" {
		t.Fatalf("selection after discovery = %q", selected.Value)
	}
	values := pickerValues(m.picker.items)
	if !contains(values, "work/pick-new") || contains(values, "work/unrelated") {
		t.Fatalf("filtered discovered models = %v", values)
	}
	m.selectPickerValue("work/pick-new")
	updated, _ = m.Update(testKey(tea.KeyEnter))
	m = updated.(model)
	if m.roleModel(config.RoleTask) != "work/pick-new" || m.modelName != "session-model" {
		t.Fatalf("role = %q; session model = %q", m.roleModel(config.RoleTask), m.modelName)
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
