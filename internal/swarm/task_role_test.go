package swarm

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/specialist"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestPolicyFromUsesTaskRoleModelWhenActive(t *testing.T) {
	pol := policyFrom(tools.RunOptions{
		Provider:       "alpha",
		Model:          "gpt-5",
		ModelRoles:     map[string]string{config.RoleTask: "beta/gpt-5-mini"},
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
		"team":       "role-routing",
	}, tools.RunOptions{
		PermissionGranted: true,
		Provider:          "alpha",
		Model:             "gpt-5",
		ModelRoles:        map[string]string{config.RoleTask: "beta/gpt-5-mini"},
		Cwd:               t.TempDir(),
	})
	if res.Status != tools.StatusOK {
		t.Fatalf("swarm_spawn status = %q, output = %s", res.Status, res.Output)
	}

	// swarm_collect has no task_ids filter: scope it by the explicit team
	// the member was spawned into and bound the wait explicitly.
	collectRes := reg.RunWithOptions(context.Background(), CollectToolName, map[string]any{
		"team":            "role-routing",
		"timeout_seconds": float64(30),
	}, tools.RunOptions{PermissionGranted: true})
	if collectRes.Status != tools.StatusOK {
		t.Fatalf("swarm_collect status = %q, output = %s", collectRes.Status, collectRes.Output)
	}
	taskID := res.Meta["task_id"]
	if !strings.Contains(collectRes.Output, taskID) {
		t.Fatalf("swarm_collect output does not mention task %s: %s", taskID, collectRes.Output)
	}
	task, ok := sw.Coordinator().Get(taskID)
	if !ok || task.Team != "role-routing" || task.Status != StatusDone || task.SessionID != "sess-e2e-swarm-role" || !strings.Contains(task.Result, "done") {
		t.Fatalf("spawned task = %+v ok=%v, want done result on team role-routing from sess-e2e-swarm-role", task, ok)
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
