package agent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/localcontrol"
	"github.com/quebragalho-dev/quebragalho-cli/internal/permissionjudge"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type desktopPermissionRunner struct {
	calls [][]string
}

func (runner *desktopPermissionRunner) Run(_ context.Context, _ string, args []string, _ []string, _ time.Duration) (localcontrol.CommandResult, error) {
	runner.calls = append(runner.calls, append([]string(nil), args...))
	return localcontrol.CommandResult{Stdout: `{"ok":true,"command":"skills","data":{"status":"ok"}}` + "\n"}, nil
}

type desktopPermissionJudge struct {
	calls int
}

func (judge *desktopPermissionJudge) Decide(context.Context, permissionjudge.Input) (permissionjudge.Verdict, error) {
	judge.calls++
	return permissionjudge.Verdict{Allow: true, Choice: "liberar", Model: "judge-test", Probability: 0.99}, nil
}

type promptPermissionScenario struct {
	name       string
	toolName   string
	arguments  string
	desktop    bool
	withJudge  bool
	wantOutput string
}

type promptPermissionRun struct {
	runner      *desktopPermissionRunner
	judge       *desktopPermissionJudge
	requests    []PermissionRequest
	toolResults []ToolResult
}

func runPromptPermissionScenario(t *testing.T, scenario promptPermissionScenario) promptPermissionRun {
	t.Helper()
	workspace := t.TempDir()
	registry := tools.NewRegistry()
	runner := &desktopPermissionRunner{}
	if scenario.desktop {
		helper := filepath.Join(t.TempDir(), "agent-desktop")
		if err := os.WriteFile(helper, []byte("helper"), 0o755); err != nil {
			t.Fatalf("write helper: %v", err)
		}
		registry.RegisterBatch(tools.NewLocalDesktopTools(localcontrol.DesktopOptions{
			Enabled:    true,
			HelperPath: helper,
			Runner:     runner,
		}))
	} else {
		if err := os.WriteFile(filepath.Join(workspace, "bash-proof"), []byte("proof"), 0o644); err != nil {
			t.Fatalf("write bash fixture: %v", err)
		}
		registry.Register(tools.NewScopedBashTool(workspace, nil))
	}
	provider := &mockProvider{turns: [][]qgruntime.StreamEvent{
		{
			{Type: qgruntime.StreamEventToolCallStart, ToolCallID: "call-1", ToolName: scenario.toolName},
			{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: "call-1", ArgumentsFragment: scenario.arguments},
			{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: "call-1"},
			{Type: qgruntime.StreamEventDone},
		},
		{
			{Type: qgruntime.StreamEventText, Content: "done"},
			{Type: qgruntime.StreamEventDone},
		},
	}}
	policy := sandbox.DefaultPolicy()
	policy.Mode = sandbox.ModeDisabled
	var requests []PermissionRequest
	var toolResults []ToolResult
	options := Options{
		Registry:       registry,
		PermissionMode: PermissionModeAsk,
		Cwd:            workspace,
		Sandbox: sandbox.NewEngine(sandbox.EngineOptions{
			WorkspaceRoot: workspace,
			Policy:        policy,
		}),
		OnPermissionRequest: func(_ context.Context, request PermissionRequest) (PermissionDecision, error) {
			requests = append(requests, request)
			return PermissionDecision{Action: PermissionDecisionAllow}, nil
		},
		OnToolResult: func(result ToolResult) {
			toolResults = append(toolResults, result)
		},
	}
	var judge *desktopPermissionJudge
	if scenario.withJudge {
		judge = &desktopPermissionJudge{}
		options.PermissionJudge = judge
	}

	result, err := Run(context.Background(), "run the tool", provider, options)
	if err != nil {
		t.Fatal(err)
	}
	if result.FinalAnswer != "done" {
		t.Fatalf("final answer = %q, want done", result.FinalAnswer)
	}
	return promptPermissionRun{runner: runner, judge: judge, requests: requests, toolResults: toolResults}
}

func TestRunPromptsForPromptToolsWhenSandboxDisabled(t *testing.T) {
	for _, tc := range []promptPermissionScenario{
		{name: "desktop without permission judge", toolName: "desktop_action", arguments: `{"command":"skills","args":["get","desktop"]}`, desktop: true},
		{name: "desktop with permission judge", toolName: "desktop_action", arguments: `{"command":"skills","args":["get","desktop"]}`, desktop: true, withJudge: true},
		{name: "bash without permission judge", toolName: "bash", arguments: `{"command":"ls"}`, wantOutput: "bash-proof"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := runPromptPermissionScenario(t, tc)
			if len(run.requests) != 1 {
				t.Fatalf("permission requests = %d, want 1", len(run.requests))
			}
			if run.requests[0].ToolName != tc.toolName || run.requests[0].Action != PermissionActionPrompt {
				t.Fatalf("permission request = %#v, want %s prompt", run.requests[0], tc.toolName)
			}
			if tc.withJudge {
				if run.judge.calls != 0 {
					t.Fatalf("permission judge calls = %d, want 0 for a desktop tool", run.judge.calls)
				}
				if run.requests[0].JudgeNote != "fora do juiz: desktop_action" {
					t.Fatalf("judge note = %q, want desktop exclusion", run.requests[0].JudgeNote)
				}
			} else if run.requests[0].JudgeNote != "" {
				t.Fatalf("judge note = %q, want empty without judge", run.requests[0].JudgeNote)
			}
			if tc.desktop {
				want := [][]string{{"skills", "get", "desktop"}}
				if !reflect.DeepEqual(run.runner.calls, want) {
					t.Fatalf("desktop helper calls = %#v, want %#v", run.runner.calls, want)
				}
				return
			}
			if len(run.toolResults) != 1 {
				t.Fatalf("tool results = %d, want 1", len(run.toolResults))
			}
			if run.toolResults[0].Status != tools.StatusOK || !strings.Contains(run.toolResults[0].Output, tc.wantOutput) {
				t.Fatalf("bash result = (status=%s output=%q), want OK containing %q", run.toolResults[0].Status, run.toolResults[0].Output, tc.wantOutput)
			}
		})
	}
}
