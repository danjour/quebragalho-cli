package config

import (
	"os"
	"testing"
)

func TestSetActiveProviderEnvRoundTrips(t *testing.T) {
	t.Setenv(ActiveProviderEnv, "")

	if err := os.Unsetenv(ActiveProviderEnv); err != nil {
		t.Fatalf("unset: %v", err)
	}
	SetActiveProviderEnv("")
	if got := os.Getenv(ActiveProviderEnv); got != "" {
		t.Fatalf("empty name set the env to %q, want unset", got)
	}

	if err := os.Setenv(ActiveProviderEnv, "stale-provider"); err != nil {
		t.Fatalf("seed stale: %v", err)
	}
	SetActiveProviderEnv("")
	if got := os.Getenv(ActiveProviderEnv); got != "" {
		t.Fatalf("blank name left stale env %q, want cleared", got)
	}
	cfgStale := &FileConfig{}
	applyEnv(cfgStale, nil)
	if cfgStale.ActiveProvider != "" {
		t.Fatalf("applyEnv still resolved stale provider %q after clear", cfgStale.ActiveProvider)
	}

	SetActiveProviderEnv("ollama-cloud")
	if got := os.Getenv(ActiveProviderEnv); got != "ollama-cloud" {
		t.Fatalf("env = %q, want ollama-cloud", got)
	}

	cfg := &FileConfig{}
	applyEnv(cfg, nil)
	if cfg.ActiveProvider != "ollama-cloud" {
		t.Fatalf("applyEnv ActiveProvider = %q, want ollama-cloud (inherited env not read)", cfg.ActiveProvider)
	}
}
