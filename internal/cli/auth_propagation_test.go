package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerhealth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func seedStoredProviderKey(t *testing.T, providerName, key string) (userConfigPath string) {
	t.Helper()
	t.Setenv("QG_CRED_STORAGE", "encrypted-file")
	dir := t.TempDir()
	store, err := config.ProviderKeyStoreAt(dir)
	if err != nil {
		t.Fatalf("ProviderKeyStoreAt: %v", err)
	}
	if err := store.Set(providerName, key); err != nil {
		t.Fatalf("seed stored key: %v", err)
	}
	return filepath.Join(dir, "config.json")
}

func TestApplyStoredProviderKeyAtFillsFromCredstore(t *testing.T) {
	configPath := seedStoredProviderKey(t, "echo", "sk-stored-test")
	ucp := func() (string, error) { return configPath, nil }

	stored := applyStoredProviderKeyAt(config.ProviderProfile{Name: "echo", APIKeyStored: true}, ucp)
	if stored.APIKey != "sk-stored-test" {
		t.Fatalf("APIKey = %q, want the stored key", stored.APIKey)
	}

	plain := applyStoredProviderKeyAt(config.ProviderProfile{Name: "echo"}, ucp)
	if plain.APIKey != "" {
		t.Fatalf("non-stored profile APIKey = %q, want empty", plain.APIKey)
	}
}

func TestFillAppDepsWrapsNewProviderWithStoredKey(t *testing.T) {
	configPath := seedStoredProviderKey(t, "echo", "sk-stored-wrap")

	var captured config.ProviderProfile
	deps := fillAppDeps(appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			captured = profile
			return nil, nil
		},
	})

	if _, err := deps.newProvider(config.ProviderProfile{Name: "echo", APIKeyStored: true}); err != nil {
		t.Fatalf("wrapped newProvider: %v", err)
	}
	if captured.APIKey != "sk-stored-wrap" {
		t.Fatalf("wrapped newProvider built with APIKey = %q, want the stored key (unauthenticated regression)", captured.APIKey)
	}
}

func TestFillAppDepsWrapsProbeProviderHealthWithStoredKey(t *testing.T) {
	configPath := seedStoredProviderKey(t, "echo", "sk-stored-health")

	var captured config.ProviderProfile
	deps := fillAppDeps(appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
		probeProviderHealth: func(_ context.Context, options providerhealth.Options) providerhealth.Result {
			captured = options.Profile
			return providerhealth.Result{Status: providerhealth.StatusPass}
		},
	})

	deps.probeProviderHealth(context.Background(), providerhealth.Options{
		Profile: config.ProviderProfile{Name: "echo", APIKeyStored: true},
	})
	if captured.APIKey != "sk-stored-health" {
		t.Fatalf("wrapped probeProviderHealth ran with APIKey = %q, want the stored key (keyless health-check regression)", captured.APIKey)
	}
}

func TestBuildProviderNeverExportsSessionProviderToEnv(t *testing.T) {
	// The session provider must never be written into QG_PROVIDER: child
	// processes inherit the process environment, and a specialist that pins
	// a bare model would then resolve against the parent session's provider
	// instead of the user's configured default.
	t.Setenv(config.ActiveProviderEnv, "configured-default")
	deps := appDeps{
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return nil, nil
		},
	}

	resolved := config.ResolvedConfig{Provider: config.ProviderProfile{Name: "pinned", ProviderKind: config.ProviderKindAnthropic, Model: "m"}}
	if _, err := buildProvider(resolved, deps); err != nil {
		t.Fatalf("buildProvider: %v", err)
	}
	if got := os.Getenv(config.ActiveProviderEnv); got != "configured-default" {
		t.Fatalf("%s = %q after startup build, want it untouched (the session provider must not leak to children)", config.ActiveProviderEnv, got)
	}

	failing := appDeps{
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return nil, errors.New("boom")
		},
	}
	if _, err := buildProvider(resolved, failing); err == nil {
		t.Fatal("expected build error")
	}
	if got := os.Getenv(config.ActiveProviderEnv); got != "configured-default" {
		t.Fatalf("%s = %q after failed build, want it untouched", config.ActiveProviderEnv, got)
	}

	if _, err := buildProvider(config.ResolvedConfig{}, deps); err != nil {
		t.Fatalf("buildProvider(empty): %v", err)
	}
	if got := os.Getenv(config.ActiveProviderEnv); got != "configured-default" {
		t.Fatalf("%s = %q after profile-less build, want it untouched", config.ActiveProviderEnv, got)
	}
}

func TestRunExecEscalationSwitchKeepsStoredKey(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	cwd := t.TempDir()

	if _, ok := mustUpgradeTarget(t, "claude-haiku-4.5"); !ok {
		t.Skip("registry has no upgrade target for claude-haiku-4.5")
	}

	configPath := seedStoredProviderKey(t, "echo", "sk-stored-escalation")

	var builtProfiles []config.ProviderProfile
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{
		"exec",
		"--allow-escalation",
		"--model", "claude-haiku-4.5",
		"--init-session-id", "escalation_stored_key_run",
		"escalate please",
	}, &stdout, &stderr, appDeps{
		getwd:          func() (string, error) { return cwd, nil },
		userConfigPath: func() (string, error) { return configPath, nil },
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			model := "claude-haiku-4.5"
			if overrides.Provider.Model != "" {
				model = overrides.Provider.Model
			}
			cfg := execResolvedConfig()
			cfg.Provider.ProviderKind = config.ProviderKindAnthropic
			cfg.Provider.Model = model
			cfg.Provider.APIKeyStored = true
			cfg.MaxTurns = 3
			return cfg, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			builtProfiles = append(builtProfiles, profile)
			return &usageEmittingEscalatingProvider{escalate: len(builtProfiles) == 1}, nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want success; stderr=%s", exitCode, stderr.String())
	}
	if len(builtProfiles) < 2 {
		t.Fatalf("want at least 2 provider builds (initial + escalated), got %d", len(builtProfiles))
	}
	for i, profile := range builtProfiles {
		if profile.APIKey != "sk-stored-escalation" {
			t.Fatalf("provider build %d APIKey = %q, want the stored key (escalated build went out keyless)", i, profile.APIKey)
		}
	}
}
