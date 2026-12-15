package agent

import (
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestModelRolesContextOmittedWhenInactive(t *testing.T) {
	parts := buildSystemPromptParts(Options{Cwd: t.TempDir()})
	if strings.Contains(parts.prompt, "<model_roles>") {
		t.Fatalf("unexpected <model_roles> block when no roles are active:\n%s", parts.prompt)
	}
}

func TestModelRolesContextInjectedWhenTaskRoleActive(t *testing.T) {
	parts := buildSystemPromptParts(Options{
		Cwd:        t.TempDir(),
		ModelRoles: map[string]string{config.RoleTask: "openrouter/openai/gpt-5.6-sol"},
	})
	if !strings.Contains(parts.prompt, "<model_roles>") {
		t.Fatalf("expected <model_roles> block when task role is active")
	}
	if !strings.Contains(parts.prompt, "openrouter/openai/gpt-5.6-sol") {
		t.Fatalf("expected task role model in system prompt:\n%s", parts.prompt)
	}
	if !strings.Contains(parts.prompt, "Task") || !strings.Contains(parts.prompt, "swarm_spawn") {
		t.Fatalf("expected delegation tools to be referenced in <model_roles>:\n%s", parts.prompt)
	}
}

func TestModelRolesContextOmittedInChildDepth(t *testing.T) {
	parts := buildSystemPromptParts(Options{
		Cwd:        t.TempDir(),
		Depth:      1,
		ModelRoles: map[string]string{config.RoleTask: "gpt-4o-mini"},
	})
	if strings.Contains(parts.prompt, "<model_roles>") {
		t.Fatalf("expected <model_roles> omitted at depth > 0, got:\n%s", parts.prompt)
	}
}
