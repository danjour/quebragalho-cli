package providers

import (
	"context"
	"os"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelref"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const CompactionModelEnv = "QG_COMPACTION_MODEL"

const compactionMainSentinel = "main"

func CompactionModelID(preference string) string {
	value := strings.TrimSpace(os.Getenv(CompactionModelEnv))
	if value == "" {
		value = strings.TrimSpace(preference)
	}
	if value == "" || strings.EqualFold(value, compactionMainSentinel) {
		return ""
	}
	return value
}

func compactionProfileFor(profiles []config.ProviderProfile, base config.ProviderProfile, name string) (config.ProviderProfile, bool) {
	for _, profile := range profiles {
		if strings.EqualFold(strings.TrimSpace(profile.Name), name) {
			return profile, true
		}
	}
	if strings.EqualFold(strings.TrimSpace(base.Name), name) {
		return base, true
	}
	return config.ProviderProfile{}, false
}

func CompactionSummarizerFactory(base config.ProviderProfile, preference string, profiles []config.ProviderProfile, newProvider func(config.ProviderProfile) (qgruntime.Provider, error)) func(context.Context, string) (qgruntime.Provider, error) {
	if newProvider == nil {
		return nil
	}
	return func(_ context.Context, mainModelID string) (qgruntime.Provider, error) {
		profile := base
		modelRef := strings.TrimSpace(preference)
		providerSwitched := false
		if head, rest, ok := providermodelref.Cut(modelRef); ok {
			if target, found := compactionProfileFor(profiles, base, head); found {
				profile = target
				modelRef = rest
				providerSwitched = !strings.EqualFold(strings.TrimSpace(target.Name), strings.TrimSpace(base.Name))
			}
		}
		modelID := CompactionModelID(modelRef)
		if modelID == "" {
			return nil, nil
		}
		if strings.TrimSpace(mainModelID) != "" {
			profile.Model = mainModelID
		}
		if !providerSwitched && strings.EqualFold(modelID, strings.TrimSpace(profile.Model)) {
			return nil, nil
		}
		profile.Model = modelID
		return newProvider(profile)
	}
}
