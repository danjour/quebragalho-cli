package cli

import (
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestValidateProviderRuntimeReadyCredentialRules(t *testing.T) {
	cases := []struct {
		name    string
		profile config.ProviderProfile
		wantErr bool
	}{
		{
			name: "catalog provider missing key still errors",
			profile: config.ProviderProfile{
				Name:      "qg",
				CatalogID: "qg",
				Model:     "muse-spark-1.3-contributor",
			},
			wantErr: true,
		},
		{
			name: "stale catalog profile with a credential passes",
			profile: config.ProviderProfile{
				Name:         "legacy",
				ProviderKind: config.ProviderKindOpenAICompatible,
				BaseURL:      "http://192.168.1.50:8080/v1",
				APIKey:       "sk-legacy",
				Model:        "custom-model",
			},
			wantErr: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateProviderRuntimeReady(c.profile)
			if (err != nil) != c.wantErr {
				t.Fatalf("validateProviderRuntimeReady() error = %v, wantErr %v", err, c.wantErr)
			}
		})
	}
}
