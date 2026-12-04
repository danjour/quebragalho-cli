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

// fetchMediaModels lists the image and video models of the catalog for the
// explicit-model gate (id plus display names) and the /imagem and /video
// commands (plus the 1K image price and the floor per-second video price).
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

// videoFloorPricePerSecondBRL returns the catalog's raw decimal per-second
// price in reais at the smallest published resolution, or "" when
// unpublished. Resolutions read as a leading pixel count ("768p" → 768);
// rows without one lose to any numbered row. Ties break on the decimal
// value (big.Rat: "9.5" beats "10.0", which a string compare gets wrong);
// unparseable prices never match.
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

// videoResolutionPixels reads the leading pixel count of a resolution
// ("768p" → 768, "1K" → 0, false: not a pixel count).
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

// setupVideoTool builds the generate_video tool for a workspace when a QG
// account exists, or nil when there is nothing to bill. The tracker follows
// each created job; pass nil (ACP, exec, or a TUI without account) and
// every video call refuses before spending instead of running unwatched.
// The tracker arrives as a concrete pointer so a nil tracker stays a nil
// interface inside the tool: a typed-nil crossing here would silently
// defeat the tool's fail-closed and spend headless.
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
	// The image tool only exists when the catalog carries an image model;
	// a video-only catalog still publishes (for /video and the video tool)
	// without advertising image generation.
	if !hasImageModel(models) {
		return nil, models, nil
	}
	return tools.NewGenerateImageTool(account, workspaceRoot), models, nil
}

// hasImageModel reports whether the catalog carries at least one image entry.
func hasImageModel(models []agent.MediaModel) bool {
	for _, entry := range models {
		if entry.Kind == agent.MediaKindImage {
			return true
		}
	}
	return false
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
		// Same rule as setupMediaGeneration: the image tool joins only
		// with an image model; the catalog always publishes for /video,
		// the video tool, and the gate.
		if hasImageModel(models) {
			registry.Register(tool)
		}
		catalog.Publish(models)
	}()
}
