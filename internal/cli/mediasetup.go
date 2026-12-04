package cli

import (
	"context"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// mediaCatalogTimeout bounds one catalog fetch. Slow gateways degrade to no
// media rather than stalling startup: the background fetch (startMediaSetup)
// is the only caller that can wait this out, never the run path.
const mediaCatalogTimeout = 15 * time.Second

// mediaAccountFor resolves the QG account client, or nil when there is no QG
// account to bill (different provider, or no key). Pure and local: no network.
func mediaAccountFor(profile config.ProviderProfile) *qgaccount.Client {
	if profile.CatalogID != providercatalog.QGID && profile.Name != providercatalog.QGID {
		return nil
	}
	authed := discoveryCredentialProfile(profile)
	if strings.TrimSpace(authed.APIKey) == "" {
		return nil
	}
	account := qgaccount.NewClient(authed.APIKey)
	if baseURL := strings.TrimSpace(authed.BaseURL); baseURL != "" {
		account.BaseURL = baseURL
	}
	return account
}

// fetchMediaModels lists the image models of the catalog for the
// explicit-model gate (id plus display names).
func fetchMediaModels(ctx context.Context, account *qgaccount.Client) ([]agent.MediaModel, error) {
	models, err := account.Models(ctx)
	if err != nil {
		return nil, err
	}
	images := qgaccount.ImageModels(models)
	if len(images) == 0 {
		return nil, nil
	}
	catalog := make([]agent.MediaModel, 0, len(images))
	for _, entry := range images {
		var names []string
		if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
			names = []string{strings.TrimSpace(*entry.DisplayName)}
		}
		catalog = append(catalog, agent.MediaModel{ID: entry.ID, DisplayNames: names, Price1KBRL: imageGeneratePrice1KBRL(entry)})
	}
	return catalog, nil
}

// imageGeneratePrice1KBRL returns the catalog's raw decimal price for
// operation "generate" at resolution "1K" in reais, or "" when unpublished.
// Case and surrounding spaces never matter; unparseable rows never match.
func imageGeneratePrice1KBRL(entry qgaccount.ModelInfo) string {
	for _, row := range entry.ImagePricingBRL {
		if !strings.EqualFold(strings.TrimSpace(row.Operation), "generate") {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(row.Resolution), "1K") {
			continue
		}
		if strings.TrimSpace(row.Price) == "" {
			continue
		}
		return strings.TrimSpace(row.Price)
	}
	return ""
}

// setupMediaGeneration is the synchronous core: tool plus catalog, or
// nil/nil when there is no QG account or no image models. A fetch error is
// returned so callers decide how loud to be; the background path stays
// silent. Used directly by tests (httptest, never the real gateway).
func setupMediaGeneration(ctx context.Context, profile config.ProviderProfile, workspaceRoot string) (tools.Tool, []agent.MediaModel, error) {
	account := mediaAccountFor(profile)
	if account == nil {
		return nil, nil, nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, mediaCatalogTimeout)
	defer cancel()
	models, err := fetchMediaModels(fetchCtx, account)
	if err != nil {
		return nil, nil, err
	}
	if len(models) == 0 {
		return nil, nil, nil
	}
	return tools.NewGenerateImageTool(account, workspaceRoot), models, nil
}

// startMediaSetup fetches the image catalog in the background and publishes
// the tool and the catalog when it arrives. It always returns immediately:
// with a slow or unreachable gateway the gate simply keeps failing closed
// until (and unless) the fetch completes, and startup is never slower for it.
// Callers pass the live registry the tool joins and the catalog the agent
// loop reads per run; both are mutex-guarded for the late publish.
func startMediaSetup(ctx context.Context, profile config.ProviderProfile, workspaceRoot string, registry *tools.Registry, catalog *agent.MediaCatalog) {
	account := mediaAccountFor(profile)
	if account == nil || registry == nil || catalog == nil {
		return
	}
	tool := tools.NewGenerateImageTool(account, workspaceRoot)
	go func() {
		fetchCtx, cancel := context.WithTimeout(ctx, mediaCatalogTimeout)
		defer cancel()
		models, err := fetchMediaModels(fetchCtx, account)
		if err != nil || len(models) == 0 {
			return
		}
		registry.Register(tool)
		catalog.Publish(models)
	}()
}
