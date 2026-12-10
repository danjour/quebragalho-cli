package acp

import (
	"context"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestACPWiringCharacterizationOmitsInteractiveOnlyAgentServices(t *testing.T) {
	deps := testDeps(t)
	var captured agent.Options
	deps.RunAgent = func(_ context.Context, _ string, _ qgruntime.Provider, opts agent.Options) (agent.Result, error) {
		captured = opts
		return agent.Result{FinalAnswer: "ok"}, nil
	}
	h := newHarness(t, deps)
	defer h.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var created NewSessionResult
	if err := h.client.Call(ctx, MethodSessionNew, NewSessionParams{Cwd: t.TempDir(), McpServers: []McpServer{}}, &created); err != nil {
		t.Fatalf("session/new: %v", err)
	}
	if err := h.client.Call(ctx, MethodSessionPrompt, PromptParams{SessionID: created.SessionID, Prompt: []ContentBlock{TextBlock("hi")}}, &PromptResult{}); err != nil {
		t.Fatalf("session/prompt: %v", err)
	}
	if captured.Hooks != nil {
		t.Fatal("ACP unexpectedly wired a hooks dispatcher")
	}
	if captured.PermissionJudge != nil {
		t.Fatal("ACP unexpectedly wired a permission judge")
	}
	if len(captured.Specialists) != 0 {
		t.Fatalf("ACP specialist definitions = %#v, want none", captured.Specialists)
	}
	if len(captured.Skills) != 0 {
		t.Fatalf("ACP plugin skill infos = %#v, want none", captured.Skills)
	}
}
