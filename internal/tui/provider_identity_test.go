package tui

import (
	"os"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
)

func TestProviderIdentityNameIsAConfiguredNameNeverATransportLabel(t *testing.T) {
	for _, tc := range []struct {
		name string
		m    model
		want string
	}{
		{
			"named profile",
			model{providerName: "work", providerProfile: config.ProviderProfile{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible}},
			"work",
		},
		{
			// The status line falls back to the transport kind for a profile
			// with no name; that label does not exist in config.Providers.
			"nameless profile shown by its transport kind",
			model{providerName: "openai-compatible", providerProfile: config.ProviderProfile{ProviderKind: config.ProviderKindOpenAICompatible}},
			"",
		},
		{
			// Without a profile Name there is no configured identity to
			// forward, even when options carried a display providerName.
			"session started from options, no profile yet",
			model{providerName: "qg"},
			"",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.m.providerIdentityName(); got != tc.want {
				t.Fatalf("providerIdentityName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSwitchingProviderIsPerSessionAndLeavesTheProcessEnvironmentAlone(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "startup")
	m := model{providerName: "startup", providerProfile: config.ProviderProfile{Name: "startup"}}

	next, err := m.applySwitchedProvider(
		config.ProviderProfile{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible},
		providers.RuntimeMetadata{},
		&fakeProvider{},
		"gpt-5",
	)
	if err != nil {
		t.Fatalf("applySwitchedProvider: %v", err)
	}
	if got := next.providerIdentityName(); got != "work" {
		t.Fatalf("session provider = %q, want work", got)
	}
	if got := os.Getenv(config.ActiveProviderEnv); got != "startup" {
		t.Fatalf("%s = %q: a session switch must not rewrite the process-wide default", config.ActiveProviderEnv, got)
	}
}
