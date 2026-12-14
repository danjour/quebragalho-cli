package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func modelRefConfig(overrides config.Overrides) config.ResolvedConfig {
	resolved := configHonoringModelOverride(overrides)
	resolved.Providers = []config.ProviderProfile{resolved.Provider, {Name: "work"}}
	return resolved
}

func TestSplitModelRefOnlyConsultsConfigForQualifiedValues(t *testing.T) {
	calls := 0
	deps := configDeps{resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
		calls++
		return modelRefConfig(config.Overrides{}), nil
	}}

	if provider, model := splitModelRef(deps, "", "gpt-5"); provider != "" || model != "gpt-5" || calls != 0 {
		t.Fatalf("bare model: provider %q model %q after %d resolves, want no resolve at all", provider, model, calls)
	}
	if provider, model := splitModelRef(deps, "", "work/gpt-5"); provider != "work" || model != "gpt-5" {
		t.Fatalf("work/gpt-5 = %q, %q, want provider work", provider, model)
	}
	// "openai" is not a configured provider here, so this is a gateway model id.
	if provider, model := splitModelRef(deps, "", "openai/gpt-5.6-sol"); provider != "" || model != "openai/gpt-5.6-sol" {
		t.Fatalf("openai/gpt-5.6-sol = %q, %q, want the whole id kept", provider, model)
	}
}

func TestRootModelFlagWithProviderSelectsThatProviderForTheSession(t *testing.T) {
	isolateCLIUserState(t)
	var launched []config.Overrides
	workspace := t.TempDir()
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"-m", "work/gpt-5"}, &bytes.Buffer{}, &stderr, appDeps{
		getwd: func() (string, error) { return workspace, nil },
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			launched = append(launched, overrides)
			return modelRefConfig(overrides), nil
		},
		runTUI: func(context.Context, tui.Options) int { return exitSuccess },
	})
	if exitCode != exitSuccess {
		t.Fatalf("exitCode = %d stderr=%s", exitCode, stderr.String())
	}
	var applied config.Overrides
	for _, overrides := range launched {
		if overrides.ActiveProviderModel != "" {
			applied = overrides
		}
	}
	if applied.ActiveProvider != "work" || applied.ActiveProviderModel != "gpt-5" {
		t.Fatalf("overrides = provider %q model %q, want work / gpt-5", applied.ActiveProvider, applied.ActiveProviderModel)
	}
}

func TestExecModelFlagWithProviderSelectsThatProvider(t *testing.T) {
	var launched []config.Overrides
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--list-tools", "--model", "work/gpt-5"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			launched = append(launched, overrides)
			return modelRefConfig(overrides), nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("exitCode = %d stderr=%s", exitCode, stderr.String())
	}
	var applied config.Overrides
	for _, overrides := range launched {
		if overrides.Provider.Model != "" {
			applied = overrides
		}
	}
	if applied.ActiveProvider != "work" || applied.Provider.Model != "gpt-5" {
		t.Fatalf("overrides = provider %q model %q, want work / gpt-5", applied.ActiveProvider, applied.Provider.Model)
	}
}

func TestExecModelFlagWithAGatewayModelIDKeepsTheActiveProvider(t *testing.T) {
	var launched []config.Overrides
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--list-tools", "--model", "openai/gpt-5.6-sol"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
			launched = append(launched, overrides)
			return modelRefConfig(overrides), nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("exitCode = %d stderr=%s", exitCode, stderr.String())
	}
	var applied config.Overrides
	for _, overrides := range launched {
		if overrides.Provider.Model != "" {
			applied = overrides
		}
	}
	if applied.ActiveProvider != "" || applied.Provider.Model != "openai/gpt-5.6-sol" {
		t.Fatalf("overrides = provider %q model %q, want no provider and the whole model id", applied.ActiveProvider, applied.Provider.Model)
	}
}
