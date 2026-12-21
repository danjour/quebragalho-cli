package cli

import (
	"context"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func summarizerFactory(resolved config.ResolvedConfig, newProvider func(config.ProviderProfile) (qgruntime.Provider, error)) func(context.Context, string) (agent.Provider, error) {
	return providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, newProvider)
}
