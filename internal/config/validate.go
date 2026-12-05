package config

import (
	"encoding/json"
	"fmt"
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
	if _, _, err := normalizeProviders(cfg.Providers, cfg.ActiveProvider); err != nil {
		return []Issue{{FieldPath: "providers", Message: err.Error()}}
	}
	if err := validateSTTConfig(cfg.STT); err != nil {
		return []Issue{{FieldPath: "stt", Message: err.Error()}}
	}
	return nil
}
