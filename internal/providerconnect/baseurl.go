package providerconnect

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
)

func EffectiveBaseURL(profile config.ProviderProfile) string {
	if baseURL := strings.TrimSpace(profile.BaseURL); baseURL != "" {
		return baseURL
	}
	descriptor, ok := providercatalog.Get(profile.CatalogID)
	if !ok {
		return ""
	}
	if profile.UsesOAuth() && descriptor.OAuth != nil {
		return descriptor.OAuth.BaseURL
	}
	return descriptor.DefaultBaseURL
}
