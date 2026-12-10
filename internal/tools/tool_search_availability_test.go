package tools

import (
	"context"
	"strings"
	"testing"
)

func TestToolSearchDoesNotPromiseToolHiddenFromNextRequest(t *testing.T) {
	registry := NewRegistry()
	registry.Register(NewScopedBashTool(t.TempDir(), nil))
	tool := NewToolSearchTool(registry).(optionsAwareTool)

	result := tool.RunWithOptions(context.Background(), map[string]any{"query": "select:bash"}, RunOptions{PermissionMode: "auto"})

	if got := result.Meta["load_tools"]; got != "" {
		t.Fatalf("auto mode must not load hidden bash, got load_tools=%q output=%q", got, result.Output)
	}
	if strings.Contains(result.Output, "Loaded 1 tool") || strings.Contains(result.Output, "already in your tool list") {
		t.Fatalf("tool_search promised an unavailable tool: %q", result.Output)
	}
	if !strings.Contains(result.Output, "bash is unavailable in auto permission mode") {
		t.Fatalf("tool_search must explain why bash is unavailable, got %q", result.Output)
	}
}
