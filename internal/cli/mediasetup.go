package cli

import (
	"context"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediajobs"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const mediaCatalogTimeout = 15 * time.Second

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

func fetchMediaModels(ctx context.Context, account *qgaccount.Client) ([]agent.MediaModel, error) {
	models, err := account.Models(ctx)
	if err != nil {
		return nil, err
	}
	catalog := make([]agent.MediaModel, 0, len(models))
	for _, entry := range qgaccount.ImageModels(models) {
		var names []string
		if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
			names = []string{strings.TrimSpace(*entry.DisplayName)}
		}
		catalog = append(catalog, agent.MediaModel{ID: entry.ID, DisplayNames: names, Kind: agent.MediaKindImage, Price1KBRL: imageGeneratePrice1KBRL(entry)})
	}
	for _, entry := range qgaccount.VideoModels(models) {
		var names []string
		if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
			names = []string{strings.TrimSpace(*entry.DisplayName)}
		}
		catalog = append(catalog, agent.MediaModel{ID: entry.ID, DisplayNames: names, Kind: agent.MediaKindVideo, PricePerSecondBRL: videoFloorPricePerSecondBRL(entry)})
	}
	if len(catalog) == 0 {
		return nil, nil
	}
	return catalog, nil
}

func videoFloorPricePerSecondBRL(entry qgaccount.ModelInfo) string {
	best := ""
	bestRat := new(big.Rat)
	bestRes := 0
	bestNumbered := false
	for _, row := range entry.VideoPricingBRL {
		price := strings.TrimSpace(row.PricePerSecond)
		amount, ok := new(big.Rat).SetString(price)
		if !ok {
			continue
		}
		res, numbered := videoResolutionPixels(row.Resolution)
		switch {
		case best == "":
			best, bestRat, bestRes, bestNumbered = price, amount, res, numbered
		case numbered && (!bestNumbered || res < bestRes || (res == bestRes && amount.Cmp(bestRat) < 0)):
			best, bestRat, bestRes, bestNumbered = price, amount, res, numbered
		case !numbered && !bestNumbered && amount.Cmp(bestRat) < 0:
			best, bestRat, bestRes, bestNumbered = price, amount, res, numbered
		}
	}
	return best
}

func videoResolutionPixels(resolution string) (int, bool) {
	digits := strings.TrimSpace(resolution)
	end := 0
	for end < len(digits) && digits[end] >= '0' && digits[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	number, err := strconv.Atoi(digits[:end])
	if err != nil {
		return 0, false
	}
	return number, true
}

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

func setupVideoTool(profile config.ProviderProfile, workspaceRoot string, tracker *mediajobs.Tracker) tools.Tool {
	account := mediaAccountFor(profile)
	if account == nil {
		return nil
	}
	var vt tools.VideoJobTracker
	if tracker != nil {
		vt = tracker
	}
	return tools.NewGenerateVideoTool(account, workspaceRoot, vt)
}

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
	if !hasImageModel(models) {
		return nil, models, nil
	}
	return tools.NewGenerateImageTool(account, workspaceRoot), models, nil
}

func hasImageModel(models []agent.MediaModel) bool {
	for _, entry := range models {
		if entry.Kind == agent.MediaKindImage {
			return true
		}
	}
	return false
}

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
		if hasImageModel(models) {
			registry.Register(tool)
		}
		catalog.Publish(models)
	}()
}
