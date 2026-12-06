package config

import "testing"

func TestIsQGProfileRequiresGatewayBaseURL(t *testing.T) {
	const gateway = "https://api.quebragalho.dev/v1"
	cases := []struct {
		name    string
		profile ProviderProfile
		want    bool
	}{
		{"name qg without url", ProviderProfile{Name: "qg"}, true},
		{"catalog qg without url", ProviderProfile{Name: "work", CatalogID: "qg"}, true},
		{"catalog id is normalized", ProviderProfile{Name: "work", CatalogID: " QG "}, true},
		{"gateway url", ProviderProfile{Name: "qg", CatalogID: "qg", BaseURL: gateway}, true},
		{"gateway url with trailing slash", ProviderProfile{Name: "work", CatalogID: "qg", BaseURL: gateway + "/"}, true},
		{"gateway url with uppercase host", ProviderProfile{Name: "work", CatalogID: "qg", BaseURL: "HTTPS://API.QUEBRAGALHO.DEV/v1"}, true},
		{"gateway url with surrounding spaces", ProviderProfile{Name: "work", CatalogID: "qg", BaseURL: " " + gateway + " "}, true},
		{"catalog qg on a custom endpoint", ProviderProfile{Name: "meu-gw", CatalogID: "qg", BaseURL: "https://openrouter.ai/api/v1"}, false},
		{"name qg on a custom endpoint", ProviderProfile{Name: "qg", BaseURL: "https://openrouter.ai/api/v1"}, false},
		{"custom endpoint with a qg key env", ProviderProfile{Name: "meu-gw", CatalogID: "qg", BaseURL: "http://localhost:4000/v1", APIKeyEnv: "QG_API_KEY"}, false},
		{"gateway lookalike host", ProviderProfile{Name: "meu-gw", CatalogID: "qg", BaseURL: "https://api.quebragalho.dev.evil.example/v1"}, false},
		{"gateway host on another path", ProviderProfile{Name: "meu-gw", CatalogID: "qg", BaseURL: "https://api.quebragalho.dev/other"}, false},
		{"other profile without url", ProviderProfile{Name: "work"}, false},
		{"other catalog on its own url", ProviderProfile{Name: "or", CatalogID: "openrouter", BaseURL: "https://openrouter.ai/api/v1"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.profile.IsQGProfile(); got != tc.want {
				t.Fatalf("IsQGProfile() = %v, want %v for %#v", got, tc.want, tc.profile)
			}
		})
	}
}
