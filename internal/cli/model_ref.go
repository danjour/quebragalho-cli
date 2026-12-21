package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerhealth"
)

// Validate the successor with the child's configuration before stopping a
// working member. Building a provider checks local readiness without a prompt.
func (deps appDeps) validateHandoffModel(cwd, model string) error {
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return err
	}
	resolved, _, err := resolveConfigWithModel(deps.configView(), cwd, config.Overrides{Specialist: true}, model, registry)
	if err != nil {
		return err
	}
	if !config.HasProviderProfile(resolved.Provider) || resolved.ProviderSynthesizedFromModelOverride {
		return config.ErrNoActiveProvider
	}
	profile := resolved.Provider
	health := deps.probeProviderHealth(context.Background(), providerhealth.Options{Profile: profile})
	if health.Status == providerhealth.StatusFail {
		return fmt.Errorf("handoff provider %q: %s", profile.Name, health.PrimaryCheck().Message)
	}
	provider, err := deps.newProvider(profile)
	if err != nil {
		return fmt.Errorf("handoff provider %q: %w", profile.Name, err)
	}
	closeProvider(io.Discard, provider)
	return nil
}

// Resolve the reference while loading the providers, including any supplied by
// QG_PROVIDER_COMMAND. Only the bare model goes through the alias registry.
func resolveConfigWithModel(deps configDeps, root string, overrides config.Overrides, raw string, registry modelregistry.Registry) (config.ResolvedConfig, string, error) {
	raw = strings.TrimSpace(raw)
	var notice string
	qualified := strings.Contains(raw, "/")
	if raw != "" && !qualified {
		raw, notice = resolveSelectedModel(registry, raw)
	}
	overrides.ActiveProviderModel = raw
	resolved, err := deps.resolveConfig(root, overrides)
	if err != nil || raw == "" || !config.HasProviderProfile(resolved.Provider) {
		return resolved, notice, err
	}
	if qualified {
		raw, notice = resolveSelectedModel(registry, resolved.Provider.Model)
	}
	if raw != resolved.Provider.Model {
		resolved.Provider.Model = raw
		for i := range resolved.Providers {
			if resolved.Providers[i].Name == resolved.Provider.Name {
				resolved.Providers[i].Model = raw
				break
			}
		}
	}
	return resolved, notice, nil
}

func applyOpenLastModel(resolved *config.ResolvedConfig) {
	if resolved == nil || !resolved.Preferences.OpenLastModelEnabled() {
		return
	}
	last, ok := resolved.Preferences.LastModelSelection()
	if !ok {
		return
	}
	if registry, err := modelregistry.DefaultRegistry(); err == nil {
		if entry, known := registry.Resolve(last.Model); known && !entry.ConversationUsable() {
			return
		}
	}
	for _, profile := range usableSavedProviders(resolved.Providers) {
		if last.Provider != "" {
			if !strings.EqualFold(strings.TrimSpace(profile.Name), last.Provider) {
				continue
			}
		} else if !strings.EqualFold(strings.TrimSpace(profile.Name), strings.TrimSpace(resolved.ActiveProvider)) {
			continue
		}
		profile.Model = last.Model
		resolved.Provider = profile
		resolved.ActiveProvider = profile.Name
		for i := range resolved.Providers {
			if strings.EqualFold(strings.TrimSpace(resolved.Providers[i].Name), profile.Name) {
				resolved.Providers[i].Model = last.Model
				break
			}
		}
		return
	}
}
