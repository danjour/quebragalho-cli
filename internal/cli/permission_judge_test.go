package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestNewPermissionJudgeUsesOfficialQGProfile(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	resolved := config.ResolvedConfig{
		Provider:  config.ProviderProfile{Name: "qg", CatalogID: "qg"},
		Providers: []config.ProviderProfile{{Name: "qg", CatalogID: "qg"}},
	}
	resolved.Sandbox.DecisionModel = "jev-1.14"
	judge := newPermissionJudge(resolved)
	if judge == nil {
		t.Fatal("newPermissionJudge returned nil")
	}
	if withModel, ok := judge.(interface{ Model() string }); !ok || withModel.Model() != "jev-1.14" {
		t.Fatalf("judge model = %#v", judge)
	}
}

func TestNewPermissionJudgeFindsQGProfileWhenActiveProviderIsCustom(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	qg := config.ProviderProfile{Name: "qg", CatalogID: "qg"}
	custom := config.ProviderProfile{Name: "custom", CatalogID: "openai-compatible", BaseURL: "https://openrouter.ai/api/v1"}
	resolved := config.ResolvedConfig{
		Provider:  custom,
		Providers: []config.ProviderProfile{custom, qg},
	}
	resolved.Sandbox.DecisionModel = "jev-1.13"
	if newPermissionJudge(resolved) == nil {
		t.Fatal("newPermissionJudge did not use the saved official QG profile")
	}
}

func TestNewPermissionJudgeRefusesCustomEndpointAndDisabledConfig(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	lookalike := config.ProviderProfile{Name: "qg", CatalogID: "qg", BaseURL: "https://api.quebragalho.dev.evil.example/v1"}
	resolved := config.ResolvedConfig{
		Provider:  lookalike,
		Providers: []config.ProviderProfile{lookalike},
	}
	resolved.Sandbox.DecisionModel = "jev-1.14"
	if judge := newPermissionJudge(resolved); judge != nil {
		t.Fatalf("newPermissionJudge trusted a custom endpoint: %#v", judge)
	}
	resolved.Provider = config.ProviderProfile{Name: "qg", CatalogID: "qg"}
	resolved.Providers = []config.ProviderProfile{resolved.Provider}
	resolved.Sandbox.DecisionModel = ""
	if judge := newPermissionJudge(resolved); judge != nil {
		t.Fatalf("newPermissionJudge enabled with an empty model: %#v", judge)
	}
}

func TestExecPermissionJudgeRequiresExplicitFlag(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	resolved := config.ResolvedConfig{
		Provider:  config.ProviderProfile{Name: "qg", CatalogID: "qg"},
		Providers: []config.ProviderProfile{{Name: "qg", CatalogID: "qg"}},
	}
	resolved.Sandbox.DecisionModel = "jev-1.14"
	if judge := execPermissionJudge(execOptions{}, resolved); judge != nil {
		t.Fatalf("execPermissionJudge enabled without the flag: %#v", judge)
	}
	if judge := execPermissionJudge(execOptions{permissionJudge: true}, resolved); judge == nil {
		t.Fatal("execPermissionJudge disabled with the flag and a configured model")
	}
}

func TestParseExecArgsPermissionJudgeFlag(t *testing.T) {
	options, _, err := parseExecArgs([]string{"--permission-judge", "-p", "test"})
	if err != nil {
		t.Fatalf("parseExecArgs: %v", err)
	}
	if !options.permissionJudge {
		t.Fatal("permissionJudge flag not parsed")
	}
	options, _, err = parseExecArgs([]string{"-p", "test"})
	if err != nil {
		t.Fatalf("parseExecArgs: %v", err)
	}
	if options.permissionJudge {
		t.Fatal("permissionJudge enabled by default")
	}
}

func TestNewPermissionJudgeEmptyConfigReturnsNilProperty(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	resolved := config.ResolvedConfig{
		Provider:  config.ProviderProfile{Name: "qg", CatalogID: "qg"},
		Providers: []config.ProviderProfile{{Name: "qg", CatalogID: "qg"}},
	}
	for _, model := range []string{"", "  "} {
		resolved.Sandbox.DecisionModel = model
		if judge := newPermissionJudge(resolved); judge != nil {
			t.Fatalf("newPermissionJudge with empty model %q = %#v", model, judge)
		}
	}
}

func TestNewPermissionJudgeRequiresQGProfile(t *testing.T) {
	resolved := config.ResolvedConfig{}
	resolved.Sandbox.DecisionModel = "jev-1.14"
	if judge := newPermissionJudge(resolved); judge != nil {
		t.Fatalf("expected nil judge without qg profile, got %T", judge)
	}
}

func TestJudgeDisabledRealPathNeverCallsServer(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	resolved := execResolvedConfig()
	resolved.Sandbox.DecisionModel = ""
	qg := config.ProviderProfile{Name: "qg", CatalogID: "qg", APIKey: "test-key"}
	resolved.Providers = append(resolved.Providers, qg)

	judge := execPermissionJudge(execOptions{permissionJudge: true}, resolved)
	if judge != nil {
		t.Fatalf("judge constructed with empty decisionModel: %#v", judge)
	}

	root := t.TempDir()
	registry := tools.NewRegistry()
	registry.Register(tools.NewScopedExecCommandTool(root, nil, nil))
	provider := toolCallingExecProvider{toolCallID: "call_1", toolName: "exec_command", arguments: `{"command":"echo hi"}`, answer: "done"}
	result, err := agent.Run(context.Background(), "run echo", provider, agent.Options{
		Registry:        registry,
		PermissionMode:  agent.PermissionModeAsk,
		Cwd:             root,
		PermissionJudge: judge,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.FinalAnswer == "" {
		t.Fatalf("expected final text, got %#v", result.FinalAnswer)
	}
	if requests != 0 {
		t.Fatalf("systemone server received %d requests with disabled judge", requests)
	}
}
