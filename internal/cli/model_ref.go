package cli

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
)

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
