package cli

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelref"
)

// splitModelRef separates a --model value written as provider/model into the
// configured provider it names and the bare model. A value whose first segment
// is not a configured provider (for example openai/gpt-5.6-sol on a gateway)
// stays whole, with an empty provider.
//
// Provider names are read with a best-effort resolve: a config that fails to
// resolve here fails again, with its real error, in the resolve that follows.
func splitModelRef(deps configDeps, workspaceRoot, raw string) (provider string, model string) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "/") {
		return "", raw
	}
	resolved, _ := deps.resolveConfig(workspaceRoot, config.Overrides{})
	names := make([]string, 0, len(resolved.Providers))
	for _, profile := range resolved.Providers {
		names = append(names, profile.Name)
	}
	ref := providermodelref.Resolve(raw, names)
	return ref.Provider, ref.Model
}
