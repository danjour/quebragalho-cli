package providermodeldiscovery

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
)

type noAgentNetwork struct{ t *testing.T }

func (n noAgentNetwork) RoundTrip(request *http.Request) (*http.Response, error) {
	n.t.Errorf("model discovery for an official client reached the network: %s", request.URL)
	return nil, errors.New("no network")
}

func TestAnOfficialClientHasOneModelAndNeverReachesTheNetwork(t *testing.T) {
	descriptor, _ := providercatalog.Get("gemini-agent")
	profile := config.ProviderProfile{Name: "g", CatalogID: "gemini-agent", ProviderKind: config.ProviderKindACPAgent, AuthMethod: config.AuthMethodAgent, Model: "default"}
	models, err := DiscoverCatalog(context.Background(), descriptor, profile, Options{HTTPClient: &http.Client{Transport: noAgentNetwork{t}}})
	if err != nil {
		t.Fatalf("DiscoverCatalog: %v", err)
	}
	if len(models) != 1 || models[0].ID != "default" {
		t.Fatalf("models = %+v, want the single model the client chooses", models)
	}
}
