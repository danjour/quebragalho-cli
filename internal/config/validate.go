package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Issue struct {
	FieldPath string `json:"fieldPath,omitempty"`
	Message   string `json:"message"`
	Warning   bool   `json:"warning,omitempty"`
}

func ValidateBytes(data []byte) (FileConfig, []Issue) {
	var cfg FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return FileConfig{}, []Issue{{Message: fmt.Errorf("invalid config JSON: %w", err).Error()}}
	}
	issues := validateSemantics(cfg, data)
	issues = append(issues, unknownFieldIssues(data)...)
	return cfg, issues
}

func validateSemantics(cfg FileConfig, data []byte) []Issue {
	var issues []Issue
	var warnings []string
	options := normalizeOptions{defaultModels: true, warnings: &warnings}
	if _, _, err := normalizeProvidersWithOptions(cfg.Providers, cfg.ActiveProvider, options); err != nil {
		issues = append(issues, Issue{FieldPath: "providers", Message: err.Error()})
	}
	for _, warning := range warnings {
		issues = append(issues, Issue{FieldPath: "providers", Message: warning, Warning: true})
	}
	if err := ValidateSandboxDecisionModel(cfg.Sandbox.DecisionModel); err != nil {
		issues = append(issues, Issue{FieldPath: "sandbox.decisionModel", Message: err.Error()})
	}
	if err := validateSTTConfig(cfg.STT); err != nil {
		issues = append(issues, Issue{FieldPath: "stt", Message: err.Error()})
	}
	if err := ValidateModelRoles(cfg.Preferences.Roles); err != nil {
		field := "preferences.roles"
		var raw struct {
			ModelRoles json.RawMessage `json:"modelRoles"`
		}
		if json.Unmarshal(data, &raw) == nil && raw.ModelRoles != nil {
			field = "modelRoles"
		}
		issues = append(issues, Issue{FieldPath: field, Message: err.Error()})
	}
	return issues
}

func ValidateSandboxDecisionModel(model string) error {
	switch strings.TrimSpace(model) {
	case "", "jev-1.14", "jev-1.13", "gpt-6-luna-decisions":
		return nil
	default:
		return fmt.Errorf("invalid sandbox.decisionModel %q: expected jev-1.14, jev-1.13, gpt-6-luna-decisions, or empty", model)
	}
}
