package specialist

import (
	"context"
	"slices"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestBuildArgsPrefersTaskRoleModelOverParentModel(t *testing.T) {
	executor := Executor{
		NewSessionID: func() (string, error) { return "sess-task-role", nil },
	}
	manifest := Manifest{
		Metadata:      Metadata{Name: "worker"},
		SystemPrompt:  "do work",
		ResolvedTools: []string{"read_file"},
	}

	built, err := executor.BuildArgs(BuildArgsInput{
		Manifest:              manifest,
		Prompt:                "check files",
		TaskRoleModel:         "beta/gpt-5-mini",
		ParentModel:           "alpha/gpt-5",
		ParentReasoningEffort: "high",
	})
	if err != nil {
		t.Fatalf("BuildArgs error = %v", err)
	}
	if !containsSequence(built.Args, []string{"--model", "beta/gpt-5-mini"}) {
		t.Fatalf("expected --model beta/gpt-5-mini, got %v", built.Args)
	}
	if slices.Contains(built.Args, "--reasoning-effort") {
		t.Fatalf("expected parent reasoning effort not to leak when task role overrides model, got %v", built.Args)
	}
}

func TestBuildArgsManifestModelBeatsTaskRoleModel(t *testing.T) {
	executor := Executor{
		NewSessionID: func() (string, error) { return "sess-manifest-wins", nil },
	}
	manifest := Manifest{
		Metadata:      Metadata{Name: "worker", Model: "manifest-pinned-model"},
		SystemPrompt:  "do work",
		ResolvedTools: []string{"read_file"},
	}

	built, err := executor.BuildArgs(BuildArgsInput{
		Manifest:      manifest,
		Prompt:        "check files",
		TaskRoleModel: "beta/gpt-5-mini",
		ParentModel:   "alpha/gpt-5",
	})
	if err != nil {
		t.Fatalf("BuildArgs error = %v", err)
	}
	if !containsSequence(built.Args, []string{"--model", "manifest-pinned-model"}) {
		t.Fatalf("expected --model manifest-pinned-model, got %v", built.Args)
	}
}

func TestTaskToolBareTaskRoleDoesNotInheritParentProvider(t *testing.T) {
	exitOK := 0
	var gotArgs []string
	executor := Executor{
		BinaryPath:   "/fake/qg",
		NewSessionID: func() (string, error) { return "sess-e2e-bare-role", nil },
		Load: func(LoadOptions) (LoadResult, error) {
			return LoadResult{
				Specialists: []Manifest{{
					Metadata:      Metadata{Name: "worker"},
					SystemPrompt:  "do work",
					ResolvedTools: []string{"read_file"},
				}},
			}, nil
		},
		RunChild: func(_ context.Context, _ string, args []string, _ func(streamjson.Event)) (ChildRunResult, error) {
			gotArgs = append([]string(nil), args...)
			return ChildRunResult{
				Events: []streamjson.Event{
					{Type: streamjson.EventRunStart, SessionID: "sess-e2e-bare-role"},
					{Type: streamjson.EventFinal, Text: "ok"},
					{Type: streamjson.EventRunEnd, Status: "success", ExitCode: &exitOK},
				},
				ExitCode: 0,
				Started:  true,
			}, nil
		},
	}

	tool := NewTaskTool(executor)
	res := tool.RunWithOptions(context.Background(), map[string]any{
		"name":   "worker",
		"prompt": "inspect repository",
	}, tools.RunOptions{
		Provider:   "alpha",
		Model:      "gpt-5",
		ModelRoles: map[string]string{"task": "muse-spark"},
		Cwd:        t.TempDir(),
	})
	if res.Status != tools.StatusOK {
		t.Fatalf("TaskTool status = %q, output = %s", res.Status, res.Output)
	}
	if !containsSequence(gotArgs, []string{"--model", "muse-spark"}) {
		t.Fatalf("expected bare --model muse-spark (no parent provider alpha/), got %v", gotArgs)
	}
}
