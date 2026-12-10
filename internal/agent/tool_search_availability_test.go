package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestToolSearchEagerClaimMatchesNextAutoRequest(t *testing.T) {
	registry := tools.NewRegistry()
	registry.Register(tools.NewScopedExecCommandTool(t.TempDir(), nil, nil))
	registry.Register(tools.NewToolSearchTool(registry))

	result := registry.RunWithOptions(context.Background(), tools.ToolSearchToolName, map[string]any{"query": "select:exec_command"}, tools.RunOptions{PermissionMode: string(PermissionModeAuto)})
	if result.Status != tools.StatusOK {
		t.Fatalf("tool_search status = %s output=%q", result.Status, result.Output)
	}
	if !strings.Contains(result.Output, "exec_command is already in your tool list") {
		t.Fatalf("tool_search should report exec_command as eager only when it is exposed, got %q", result.Output)
	}

	exposed, _ := partitionTools(registry, PermissionModeAuto, Options{}, map[string]bool{})
	for _, definition := range exposed {
		if definition.Name == "exec_command" {
			return
		}
	}
	t.Fatalf("exec_command was claimed as available but is absent from the next request: %#v", exposed)
}
