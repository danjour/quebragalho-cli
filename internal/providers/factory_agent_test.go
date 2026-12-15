package providers

import (
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

func agentProfile() config.ProviderProfile {
	return config.ProviderProfile{
		Name:            "gemini",
		CatalogID:       "gemini-agent",
		ProviderKind:    config.ProviderKindACPAgent,
		AuthMethod:      config.AuthMethodAgent,
		Model:           "default",
		AgentAuthMethod: "oauth-personal",
	}
}

func TestAnOfficialClientProfileBuildsTheACPProvider(t *testing.T) {
	provider, err := New(agentProfile(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	built, ok := provider.(*acpagent.Provider)
	if !ok {
		t.Fatalf("provider = %T, want *acpagent.Provider", provider)
	}
	t.Cleanup(func() { _ = built.Close() })

	metadata, err := ResolveRuntimeMetadata(agentProfile(), Options{})
	if err != nil {
		t.Fatalf("ResolveRuntimeMetadata: %v", err)
	}
	if metadata.ProviderKind != config.ProviderKindACPAgent || metadata.APIModel != "default" {
		t.Fatalf("metadata = %+v, want the acp-agent kind and the client's own model", metadata)
	}
}

func TestAnUnknownOfficialClientIsRefused(t *testing.T) {
	profile := agentProfile()
	profile.CatalogID = "not-a-client"
	if _, err := New(profile, Options{}); err == nil {
		t.Fatal("New accepted an unknown catalog id for an acp-agent profile")
	}
	profile.CatalogID = "openai"
	if _, err := New(profile, Options{}); err == nil {
		t.Fatal("New accepted an API provider as an official client")
	}
}
