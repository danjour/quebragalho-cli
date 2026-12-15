package agent

import (
	"context"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type runOptionsProbeTool struct {
	got tools.RunOptions
}

func (tool *runOptionsProbeTool) Name() string        { return "ask_user" }
func (tool *runOptionsProbeTool) Description() string { return "records the options it ran with" }
func (tool *runOptionsProbeTool) Parameters() tools.Schema {
	return tools.Schema{Type: "object", Properties: map[string]tools.PropertySchema{}, AdditionalProperties: false}
}
func (tool *runOptionsProbeTool) Safety() tools.Safety {
	return tools.Safety{SideEffect: tools.SideEffectNone, Permission: tools.PermissionAllow}
}
func (tool *runOptionsProbeTool) Run(ctx context.Context, args map[string]any) tools.Result {
	return tool.RunWithOptions(ctx, args, tools.RunOptions{})
}
func (tool *runOptionsProbeTool) RunWithOptions(_ context.Context, _ map[string]any, options tools.RunOptions) tools.Result {
	tool.got = options
	return tools.Result{Status: tools.StatusOK, Output: "ok"}
}

func TestToolsRunWithTheSessionProviderAndModel(t *testing.T) {
	probe := &runOptionsProbeTool{}
	registry := tools.NewRegistry()
	registry.Register(probe)

	askUserFallbackResult(context.Background(), registry, ToolCall{ID: "call-1", Name: "ask_user"}, map[string]any{}, PermissionModeAuto, Options{
		ProviderName: "work",
		Model:        "gpt-5",
	})

	if got := probe.got.ModelRef(); got != "work/gpt-5" {
		t.Fatalf("tool saw model ref %q, want work/gpt-5 so a delegated agent starts on the session's provider", got)
	}
}
