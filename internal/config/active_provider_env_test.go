package config

import (
	"testing"
)

func TestApplyEnvReadsActiveProviderFromEnvironment(t *testing.T) {
	t.Setenv(ActiveProviderEnv, "")
	cfgStale := &FileConfig{}
	applyEnv(cfgStale, nil, false)
	if cfgStale.ActiveProvider != "" {
		t.Fatalf("applyEnv resolved %q from an empty environment, want none", cfgStale.ActiveProvider)
	}

	t.Setenv(ActiveProviderEnv, "ollama-cloud")
	cfg := &FileConfig{}
	applyEnv(cfg, nil, false)
	if cfg.ActiveProvider != "ollama-cloud" {
		t.Fatalf("applyEnv ActiveProvider = %q, want ollama-cloud (inherited env not read)", cfg.ActiveProvider)
	}
}
