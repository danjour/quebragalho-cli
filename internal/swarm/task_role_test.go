package swarm

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/specialist"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestPolicyFromUsesTaskRoleModelWhenActive(t *testing.T) {
	pol := policyFrom(tools.RunOptions{
		Provider:       "alpha",
		Model:          "gpt-5",
		ModelRoles:     map[string]string{"task": "beta/gpt-5-mini"},
		PermissionMode: permissionModeAuto,
	})
	if pol.Model != "beta/gpt-5-mini" {
		t.Fatalf("Policy.Model = %q, want beta/gpt-5-mini", pol.Model)
	}
}

func TestPolicyFromFallsBackToQualifiedSessionModelWhenTaskRoleInactive(t *testing.T) {
	pol := policyFrom(tools.RunOptions{
		Provider:       "alpha",
		Model:          "gpt-5",
		PermissionMode: permissionModeAuto,
	})
	if pol.Model != "alpha/gpt-5" {
		t.Fatalf("Policy.Model = %q, want alpha/gpt-5", pol.Model)
	}
}

func TestSwarmSpawnToolRoutesTaskRoleModelToChildProcess(t *testing.T) {
	exitOK := 0
	var (
		mu      sync.Mutex
		gotArgs []string
	)
	executor := specialist.Executor{
		BinaryPath:   "/fake/qg",
		NewSessionID: func() (string, error) { return "sess-e2e-swarm-role", nil },
		Load: func(specialist.LoadOptions) (specialist.LoadResult, error) {
			return specialist.LoadResult{}, nil
		},
		RunChild: func(_ context.Context, _ string, args []string, _ func(streamjson.Event)) (specialist.ChildRunResult, error) {
			mu.Lock()
			gotArgs = append([]string(nil), args...)
			mu.Unlock()
			return specialist.ChildRunResult{
				Events: []streamjson.Event{
					{Type: streamjson.EventRunStart, SessionID: "sess-e2e-swarm-role"},
					{Type: streamjson.EventFinal, Text: "done"},
					{Type: streamjson.EventRunEnd, Status: "success", ExitCode: &exitOK},
				},
				ExitCode: 0,
				Started:  true,
			}, nil
		},
	}

	sw, err := New(Options{
		BaseDir:  filepath.Join(t.TempDir(), "swarm"),
		Launcher: NewSpecialistLauncher(executor),
	})
	if err != nil {
		t.Fatalf("swarm.New: %v", err)
	}
	defer sw.Close()

	reg := tools.NewRegistry()
	RegisterTools(reg, sw)

	res := reg.RunWithOptions(context.Background(), SpawnToolName, map[string]any{
		"agent_type": "subagent",
		"task":       "audit files",
	}, tools.RunOptions{
		PermissionGranted: true,
		Provider:          "alpha",
		Model:             "gpt-5",
		ModelRoles:        map[string]string{"task": "beta/gpt-5-mini"},
		Cwd:               t.TempDir(),
	})
	if res.Status != tools.StatusOK {
		t.Fatalf("swarm_spawn status = %q, output = %s", res.Status, res.Output)
	}

	collectRes := reg.RunWithOptions(context.Background(), CollectToolName, map[string]any{
		"task_ids": []any{res.Meta["task_id"]},
	}, tools.RunOptions{PermissionGranted: true})
	if collectRes.Status != tools.StatusOK {
		t.Fatalf("swarm_collect status = %q, output = %s", collectRes.Status, collectRes.Output)
	}

	mu.Lock()
	defer mu.Unlock()
	found := false
	for i := 0; i+1 < len(gotArgs); i++ {
		if gotArgs[i] == "--model" && gotArgs[i+1] == "beta/gpt-5-mini" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected swarm child args to include --model beta/gpt-5-mini, got %v", gotArgs)
	}
}
