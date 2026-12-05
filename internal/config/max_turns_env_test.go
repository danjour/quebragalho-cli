package config

import (
	"os"
	"testing"
)

func TestSetMaxTurnsEnvRoundTrips(t *testing.T) {
	t.Setenv(MaxTurnsEnv, "")

	if err := os.Unsetenv(MaxTurnsEnv); err != nil {
		t.Fatalf("unset: %v", err)
	}
	SetMaxTurnsEnv(0)
	if got := os.Getenv(MaxTurnsEnv); got != "" {
		t.Fatalf("n<=0 set the env to %q, want unset", got)
	}

	SetMaxTurnsEnv(150)
	if got := os.Getenv(MaxTurnsEnv); got != "150" {
		t.Fatalf("env = %q, want 150", got)
	}

	cfg := &FileConfig{MaxTurns: defaultMaxTurns}
	applyEnv(cfg, nil)
	if cfg.MaxTurns != 150 {
		t.Fatalf("applyEnv MaxTurns = %d, want 150 (inherited env not read)", cfg.MaxTurns)
	}

	if err := os.Setenv(MaxTurnsEnv, "not-a-number"); err != nil {
		t.Fatalf("set: %v", err)
	}
	cfg2 := &FileConfig{MaxTurns: defaultMaxTurns}
	applyEnv(cfg2, nil)
	if cfg2.MaxTurns != defaultMaxTurns {
		t.Fatalf("garbage env clobbered MaxTurns to %d, want default %d", cfg2.MaxTurns, defaultMaxTurns)
	}

	if err := os.Setenv(MaxTurnsEnv, "999999"); err != nil {
		t.Fatalf("set: %v", err)
	}
	cfg3 := &FileConfig{MaxTurns: defaultMaxTurns}
	applyEnv(cfg3, nil)
	if cfg3.MaxTurns != MaxTurnsCeiling {
		t.Fatalf("applyEnv MaxTurns = %d, want clamped to ceiling %d", cfg3.MaxTurns, MaxTurnsCeiling)
	}
}
