package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Issue struct {
	FieldPath string `json:"fieldPath,omitempty"`
	Message   string `json:"message"`
}

func ValidateBytes(data []byte) (FileConfig, []Issue) {
	var cfg FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return FileConfig{}, []Issue{{Message: fmt.Errorf("invalid config JSON: %w", err).Error()}}
	}
	issues := validateSemantics(cfg)
	issues = append(issues, unknownFieldIssues(data)...)
	return cfg, issues
}

func validateSemantics(cfg FileConfig) []Issue {
	var issues []Issue
	if _, _, err := normalizeProviders(cfg.Providers, cfg.ActiveProvider); err != nil {
		issues = append(issues, Issue{FieldPath: "providers", Message: err.Error()})
	}
	if err := ValidateSandboxDecisionModel(cfg.Sandbox.DecisionModel); err != nil {
		issues = append(issues, Issue{FieldPath: "sandbox.decisionModel", Message: err.Error()})
	}
	if err := validateSTTConfig(cfg.STT); err != nil {
		issues = append(issues, Issue{FieldPath: "stt", Message: err.Error()})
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
