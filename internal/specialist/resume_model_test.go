package specialist

import (
	"context"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
)

func argValue(args []string, flag string) (string, bool) {
	for index, arg := range args {
		if arg == flag && index+1 < len(args) {
			return args[index+1], true
		}
	}
	return "", false
}

func pinnedManifest(model string, effort string) Manifest {
	return Manifest{
		Metadata: Metadata{
			Name:            "skim",
			Description:     "Bounded read-only lookups.",
			Model:           model,
			ReasoningEffort: effort,
			Tools:           []string{"read_file"},
		},
		SystemPrompt:  "Find the thing and stop.",
		ResolvedTools: []string{"read_file"},
	}
}

func indexOf(args []string, want string) int {
	for index, arg := range args {
		if arg == want {
			return index
		}
	}
	return -1
}

// Fresh launches follow the manifest/role/parent model precedence and are
// untouched by the resume route. A resume always carries the child's
// original profile/model, never the manifest pin or the current parent.
func TestAResumedSpecialistUsesItsOriginalRoute(t *testing.T) {
	manifest := pinnedManifest("claude-haiku-4.5", "")

	fresh, err := (Executor{}).BuildArgs(BuildArgsInput{
		Manifest:     manifest,
		Prompt:       "find the thing",
		CurrentDepth: 0,
		ParentModel:  "claude-opus-4.1",
	})
	if err != nil {
		t.Fatalf("BuildArgs: %v", err)
	}
	if freshModel, ok := argValue(fresh.Args, "--model"); !ok || freshModel != "claude-haiku-4.5" {
		t.Fatalf("SETUP INVALID: the fresh path passed --model %q (present=%t), want the manifest's model", freshModel, ok)
	}

	resumed, err := (Executor{}).BuildResumeArgs(BuildResumeArgsInput{
		SessionID:       "01HZZZZZZZZZZZZZZZZZZZZZZZ",
		Prompt:          "keep going",
		CurrentDepth:    0,
		Manifest:        manifest,
		ResumeModel:     "alpha/original-model",
		ParentSessionID: "parent_session",
	})
	if err != nil {
		t.Fatalf("BuildResumeArgs: %v", err)
	}
	if resumedModel, ok := argValue(resumed.Args, "--model"); !ok || resumedModel != "alpha/original-model" {
		t.Fatalf("a resumed specialist runs on %q (present=%t), want its original route %q: %v", resumedModel, ok, "alpha/original-model", resumed.Args)
	}
	if !containsSequence(resumed.Args, []string{"--tag", "specialist"}) {
		t.Fatalf("resume must carry --tag specialist: %v", resumed.Args)
	}
	if !containsSequence(resumed.Args, []string{"--calling-session-id", "parent_session"}) {
		t.Fatalf("resume must carry the real parent --calling-session-id: %v", resumed.Args)
	}
}

func TestBuildResumeArgsRequiresResumeModel(t *testing.T) {
	_, err := (Executor{}).BuildResumeArgs(BuildResumeArgsInput{
		SessionID: "01HZZZZZZZZZZZZZZZZZZZZZZZ",
		Prompt:    "keep going",
		Manifest:  pinnedManifest("", ""),
	})
	if err == nil || !strings.Contains(err.Error(), "resume model is required") {
		t.Fatalf("BuildResumeArgs without a resume model error = %v, want resume model required", err)
	}
}

// On resume the reasoning effort comes only from the manifest. The current
// parent session's effort and model role must not leak into the child.
func TestAResumedSpecialistEffortComesOnlyFromManifest(t *testing.T) {
	t.Run("manifest effort is kept", func(t *testing.T) {
		resumed, err := (Executor{}).BuildResumeArgs(BuildResumeArgsInput{
			SessionID:    "01HZZZZZZZZZZZZZZZZZZZZZZZ",
			Prompt:       "keep going",
			CurrentDepth: 0,
			Manifest:     pinnedManifest("claude-haiku-4.5", "low"),
			ResumeModel:  "alpha/original-model",
		})
		if err != nil {
			t.Fatalf("BuildResumeArgs: %v", err)
		}
		if effort, ok := argValue(resumed.Args, "--reasoning-effort"); !ok || effort != "low" {
			t.Fatalf("resume passed --reasoning-effort %q (present=%t), want the manifest's", effort, ok)
		}
	})

	t.Run("no manifest effort means no effort flag", func(t *testing.T) {
		resumed, err := (Executor{}).BuildResumeArgs(BuildResumeArgsInput{
			SessionID:    "01HZZZZZZZZZZZZZZZZZZZZZZZ",
			Prompt:       "keep going",
			CurrentDepth: 0,
			Manifest:     pinnedManifest("", ""),
			ResumeModel:  "alpha/original-model",
		})
		if err != nil {
			t.Fatalf("BuildResumeArgs: %v", err)
		}
		if effort, ok := argValue(resumed.Args, "--reasoning-effort"); ok {
			t.Fatalf("resume inherited a reasoning effort %q from the current parent session", effort)
		}
	})
}

func TestBothBuildersPlaceTheModelBeforeTheAutonomyFlag(t *testing.T) {
	manifest := pinnedManifest("claude-haiku-4.5", "")
	fresh, err := (Executor{}).BuildArgs(BuildArgsInput{Manifest: manifest, Prompt: "go", CurrentDepth: 0})
	if err != nil {
		t.Fatalf("BuildArgs: %v", err)
	}
	resumed, err := (Executor{}).BuildResumeArgs(BuildResumeArgsInput{
		SessionID: "01HZZZZZZZZZZZZZZZZZZZZZZZ", Prompt: "go", CurrentDepth: 0, Manifest: manifest, ResumeModel: "alpha/original-model",
	})
	if err != nil {
		t.Fatalf("BuildResumeArgs: %v", err)
	}
	for _, argv := range [][]string{fresh.Args, resumed.Args} {
		model := indexOf(argv, "--model")
		auto := indexOf(argv, "--auto")
		if model < 0 || auto < 0 || model > auto {
			t.Fatalf("--model at %d, --auto at %d in %s", model, auto, strings.Join(argv, " "))
		}
	}
}

func capturingResumeExecutor(t *testing.T, store *sessions.Store, manifest Manifest, captured *[]string) Executor {
	t.Helper()
	zero := 0
	return Executor{
		BinaryPath:   "/usr/local/bin/qg",
		SessionStore: store,
		NewSessionID: func() (string, error) { return "child_task", nil },
		Load: func(LoadOptions) (LoadResult, error) {
			return LoadResult{Specialists: []Manifest{manifest}}, nil
		},
		RunChild: func(_ context.Context, _ string, args []string, _ func(streamjson.Event)) (ChildRunResult, error) {
			*captured = append([]string(nil), args...)
			return ChildRunResult{
				Events: []streamjson.Event{
					{Type: streamjson.EventRunStart, RunID: "run_1", SessionID: "child_task"},
					{Type: streamjson.EventFinal, RunID: "run_1", Text: "done"},
					{Type: streamjson.EventRunEnd, RunID: "run_1", Status: "success", ExitCode: &zero},
				},
			}, nil
		},
	}
}

func createResumeParentAndChild(t *testing.T, store *sessions.Store, child sessions.CreateInput) {
	t.Helper()
	if _, err := store.Create(sessions.CreateInput{SessionID: "parent_session"}); err != nil {
		t.Fatalf("create parent: %v", err)
	}
	if child.SessionID == "" {
		child.SessionID = "child_task"
	}
	child.SessionKind = sessions.SessionKindChild
	child.Tag = SessionTagSpecialist
	child.Depth = 1
	child.ParentSessionID = "parent_session"
	child.AgentName = "skim"
	child.TaskID = "child_task"
	if _, err := store.Create(child); err != nil {
		t.Fatalf("create child: %v", err)
	}
}

// The stored route (configured profile + bare model) wins over the current
// task role model, the current parent model/effort and the manifest pin.
// The transport in Provider ("openai") is never sent as the profile.
func TestRunResumeKeepsOriginalRouteOverRoleParentAndManifest(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	createResumeParentAndChild(t, store, sessions.CreateInput{
		ModelID:      "orig-model",
		Provider:     "openai",
		ProviderName: "alpha",
	})

	var captured []string
	executor := capturingResumeExecutor(t, store, pinnedManifest("manifest-model", ""), &captured)

	if _, err := executor.Run(context.Background(), TaskParameters{
		Name:   "skim",
		Prompt: "keep going",
		Resume: "child_task",
	}, TaskRunOptions{
		ParentSessionID:       "parent_session",
		TaskRoleModel:         "beta/role-model",
		ParentModel:           "gamma/parent-model",
		ParentReasoningEffort: "high",
	}); err != nil {
		t.Fatalf("Run(resume): %v", err)
	}

	if index := indexOf(captured, "--resume"); index < 0 {
		t.Fatalf("SETUP INVALID: the child was not resumed: %v", captured)
	}
	if model, ok := argValue(captured, "--model"); !ok || model != "alpha/orig-model" {
		t.Fatalf("the resumed child was launched with --model %q (present=%t), want the original route %q: %v", model, ok, "alpha/orig-model", captured)
	}
	for _, seq := range [][]string{
		{"--tag", "specialist"},
		{"--calling-session-id", "parent_session"},
	} {
		if !containsSequence(captured, seq) {
			t.Fatalf("resume args missing %v: %v", seq, captured)
		}
	}
	if effort, ok := argValue(captured, "--reasoning-effort"); ok {
		t.Fatalf("resume inherited the current parent effort %q", effort)
	}
}

// Legacy sessions without ProviderName fall back to the saved continuation
// snapshot's provider + model.
func TestRunResumeUsesLegacySnapshotRoute(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	createResumeParentAndChild(t, store, sessions.CreateInput{
		Provider: "openai",
	})
	if err := store.WriteContinuation(sessions.ContinuationSnapshot{
		SessionID: "child_task",
		Provider:  "legacy-profile",
		ModelID:   "legacy-model",
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "sys"},
			{Role: qgruntime.MessageRoleUser, Content: "hi"},
		},
	}); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}

	var captured []string
	executor := capturingResumeExecutor(t, store, pinnedManifest("", ""), &captured)

	if _, err := executor.Run(context.Background(), TaskParameters{
		Name:   "skim",
		Prompt: "keep going",
		Resume: "child_task",
	}, TaskRunOptions{
		ParentSessionID: "parent_session",
		TaskRoleModel:   "beta/role-model",
		ParentModel:     "gamma/parent-model",
	}); err != nil {
		t.Fatalf("Run(resume legacy): %v", err)
	}
	if model, ok := argValue(captured, "--model"); !ok || model != "legacy-profile/legacy-model" {
		t.Fatalf("the resumed child was launched with --model %q (present=%t), want the snapshot route %q: %v", model, ok, "legacy-profile/legacy-model", captured)
	}
}

// Without a reliable route (no profile in metadata and no snapshot) the
// resume is refused before any child is launched, so no history is sent to
// a guessed provider/model. The transport alone is not a route.
func TestRunResumeRefusesWithoutReliableRoute(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	createResumeParentAndChild(t, store, sessions.CreateInput{
		ModelID:  "orig-model",
		Provider: "openai",
	})

	called := false
	executor := Executor{
		BinaryPath:   "/usr/local/bin/qg",
		SessionStore: store,
		Load: func(LoadOptions) (LoadResult, error) {
			return LoadResult{Specialists: []Manifest{pinnedManifest("", "")}}, nil
		},
		RunChild: func(_ context.Context, _ string, args []string, _ func(streamjson.Event)) (ChildRunResult, error) {
			called = true
			return ChildRunResult{}, nil
		},
	}

	_, err := executor.Run(context.Background(), TaskParameters{
		Name:   "skim",
		Prompt: "keep going",
		Resume: "child_task",
	}, TaskRunOptions{
		ParentSessionID: "parent_session",
		TaskRoleModel:   "beta/role-model",
		ParentModel:     "gamma/parent-model",
	})
	if err == nil || !strings.Contains(err.Error(), "cannot determine original provider and model") {
		t.Fatalf("Run(resume without route) error = %v, want route refusal", err)
	}
	if called {
		t.Fatal("RunChild was called for a resume refused for lack of a reliable route")
	}
}

func TestRunFreshPassesTheParentModelThroughToTheChild(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	parent, err := store.Create(sessions.CreateInput{SessionID: "parent_session"})
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}

	qg := 0
	var captured []string
	executor := Executor{
		BinaryPath:   "/usr/local/bin/qg",
		SessionStore: store,
		NewSessionID: func() (string, error) { return "child_task", nil },
		Load: func(LoadOptions) (LoadResult, error) {
			return LoadResult{Specialists: []Manifest{pinnedManifest("", "")}}, nil
		},
		RunChild: func(_ context.Context, _ string, args []string, _ func(streamjson.Event)) (ChildRunResult, error) {
			captured = append([]string(nil), args...)
			return ChildRunResult{
				Events: []streamjson.Event{
					{Type: streamjson.EventRunStart, RunID: "run_1", SessionID: "child_task"},
					{Type: streamjson.EventFinal, RunID: "run_1", Text: "done"},
					{Type: streamjson.EventRunEnd, RunID: "run_1", Status: "success", ExitCode: &qg},
				},
			}, nil
		},
	}

	if _, err := executor.Run(context.Background(), TaskParameters{
		Name:   "skim",
		Prompt: "find the thing",
	}, TaskRunOptions{
		ParentSessionID: parent.SessionID,
		ParentModel:     "claude-opus-4.1",
	}); err != nil {
		t.Fatalf("Run(fresh): %v", err)
	}

	if indexOf(captured, "--resume") >= 0 {
		t.Fatalf("SETUP INVALID: the child was resumed rather than freshly spawned: %v", captured)
	}
	model, ok := argValue(captured, "--model")
	if !ok || model != "claude-opus-4.1" {
		t.Fatalf("the fresh child was launched with --model %q (present=%t), want the parent's", model, ok)
	}
}
