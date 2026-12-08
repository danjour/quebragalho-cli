package config

import (
	"os"
	"strings"
	"testing"
)

func TestValidateSandboxDecisionModelValues(t *testing.T) {
	for _, model := range []string{"", "jev-1.14", "jev-1.13", "gpt-6-luna-decisions"} {
		if err := ValidateSandboxDecisionModel(model); err != nil {
			t.Fatalf("ValidateSandboxDecisionModel(%q) error = %v", model, err)
		}
	}
	if err := ValidateSandboxDecisionModel("jev-latest"); err == nil {
		t.Fatal("ValidateSandboxDecisionModel accepted an unknown model")
	}
}

func TestValidateBytesReportsInvalidSandboxDecisionModel(t *testing.T) {
	_, issues := ValidateBytes([]byte(`{"sandbox":{"decisionModel":"gpt-5"}}`))
	if len(issues) != 1 || issues[0].FieldPath != "sandbox.decisionModel" {
		t.Fatalf("issues = %#v", issues)
	}
}

func TestResolveSandboxDecisionModelFromUserConfigOnly(t *testing.T) {
	userPath := writeConfig(t, `{"sandbox":{"decisionModel":"jev-1.14"}}`)
	projectPath := writeConfig(t, `{"sandbox":{"decisionModel":"jev-1.13"}}`)
	resolved, err := Resolve(ResolveOptions{UserConfigPath: userPath, ProjectConfigPath: projectPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Sandbox.DecisionModel != "jev-1.14" {
		t.Fatalf("DecisionModel = %q", resolved.Sandbox.DecisionModel)
	}

	resolved, err = Resolve(ResolveOptions{ProjectConfigPath: projectPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Sandbox.DecisionModel != "" {
		t.Fatalf("project DecisionModel should be ignored, got %q", resolved.Sandbox.DecisionModel)
	}
}

func TestSetSandboxDecisionModelRoundTripAndClear(t *testing.T) {
	path := writeConfig(t, `{}`)
	if _, err := SetSandboxDecisionModel(path, "jev-1.13"); err != nil {
		t.Fatalf("SetSandboxDecisionModel() error = %v", err)
	}
	resolved, err := Resolve(ResolveOptions{UserConfigPath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Sandbox.DecisionModel != "jev-1.13" {
		t.Fatalf("DecisionModel = %q", resolved.Sandbox.DecisionModel)
	}
	if _, err := SetSandboxDecisionModel(path, ""); err != nil {
		t.Fatalf("SetSandboxDecisionModel(clear) error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "decisionModel") {
		t.Fatalf("empty decisionModel should be omitted, got %s", data)
	}
	if _, err := SetSandboxDecisionModel(path, "gpt-5"); err == nil {
		t.Fatal("SetSandboxDecisionModel accepted an unknown model")
	}
}
