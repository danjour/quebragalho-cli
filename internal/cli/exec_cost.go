package cli

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

type execPricing struct {
	done             chan struct{}
	models           map[string]qgaccount.ModelInfo
	registry         *modelregistry.Registry
	allowAllRegistry bool
}

type budgetExceededError struct {
	Currency string
	Spent    float64
	Limit    float64
}

func (err budgetExceededError) Error() string {
	switch err.Currency {
	case "BRL":
		return fmt.Sprintf("Execution stopped: budget limit reached (R$%.4f BRL >= R$%.4f BRL)", err.Spent, err.Limit)
	default:
		return fmt.Sprintf("Execution stopped: budget limit reached ($%.4f USD >= $%.4f USD)", err.Spent, err.Limit)
	}
}

type execBudgetTracker struct {
	mu       sync.Mutex
	maxUSD   float64
	maxBRL   float64
	spentUSD float64
	spentBRL float64
	pricing  *execPricing
}

func newExecBudgetTracker(maxUSD float64, maxBRL float64, pricing *execPricing) *execBudgetTracker {
	if maxUSD <= 0 && maxBRL <= 0 {
		return nil
	}
	return &execBudgetTracker{
		maxUSD:  maxUSD,
		maxBRL:  maxBRL,
		pricing: pricing,
	}
}

func (tracker *execBudgetTracker) record(modelID string, usage agent.Usage) error {
	if tracker == nil || tracker.pricing == nil {
		return nil
	}
	brl, usd := tracker.pricing.cost(modelID, usage)
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if usd != nil && *usd > 0 {
		tracker.spentUSD += *usd
	}
	if brl != nil && *brl > 0 {
		tracker.spentBRL += *brl
	}
	if tracker.maxUSD > 0 && tracker.spentUSD >= tracker.maxUSD {
		return budgetExceededError{Currency: "USD", Spent: tracker.spentUSD, Limit: tracker.maxUSD}
	}
	if tracker.maxBRL > 0 && tracker.spentBRL >= tracker.maxBRL {
		return budgetExceededError{Currency: "BRL", Spent: tracker.spentBRL, Limit: tracker.maxBRL}
	}
	return nil
}

func startExecPricing(ctx context.Context, profile config.ProviderProfile, discovery *execModelDiscovery) *execPricing {
	return startExecPricingWithMode(ctx, profile, discovery, false)
}

func startExecBudgetPricing(ctx context.Context, profile config.ProviderProfile, discovery *execModelDiscovery) *execPricing {
	if strings.TrimSpace(profile.CatalogID) == providercatalog.QGID {
		if pricing := startExecPricingWithMode(ctx, profile, discovery, true); pricing != nil {
			return pricing
		}
	}
	return newStaticExecPricing()
}

func newStaticExecPricing() *execPricing {
	done := make(chan struct{})
	close(done)
	pricing := &execPricing{
		done:             done,
		models:           map[string]qgaccount.ModelInfo{},
		allowAllRegistry: true,
	}
	if registry, err := modelregistry.DefaultRegistry(); err == nil {
		pricing.registry = &registry
	}
	return pricing
}

func startExecPricingWithMode(ctx context.Context, profile config.ProviderProfile, discovery *execModelDiscovery, allowAllRegistry bool) *execPricing {
	if strings.TrimSpace(profile.CatalogID) != providercatalog.QGID {
		return nil
	}
	descriptor, ok := providercatalog.Get(providercatalog.QGID)
	if !ok {
		return nil
	}
	pricing := &execPricing{
		done:             make(chan struct{}),
		models:           map[string]qgaccount.ModelInfo{},
		allowAllRegistry: allowAllRegistry,
	}
	if registry, err := modelregistry.DefaultRegistry(); err == nil {
		pricing.registry = &registry
	}
	go func() {
		defer close(pricing.done)
		models := []providermodeldiscovery.Model(nil)
		if discovery != nil {
			models = discovery.ensure(ctx)
		} else {
			dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			fetched, _ := providermodeldiscovery.DiscoverCatalog(dctx, descriptor, discoveryCredentialProfile(profile), providermodeldiscovery.Options{})
			if len(fetched) > 0 {
				models = fetched
			}
		}
		if len(models) == 0 {
			return
		}
		for _, model := range models {
			if model.APIModel != nil {
				pricing.models[strings.ToLower(strings.TrimSpace(model.ID))] = *model.APIModel
			}
		}
	}()
	return pricing
}

func (pricing *execPricing) cost(modelID string, usage agent.Usage) (brl *float64, usd *float64) {
	if pricing == nil {
		return nil, nil
	}
	<-pricing.done
	info, ok := pricing.models[strings.ToLower(strings.TrimSpace(modelID))]
	if !ok {
		return pricing.staticCost(modelID, usage)
	}
	for _, rates := range []qgaccount.ModelPricing{info.PricingBRL, info.Pricing} {
		amount, err := rates.Cost(usage)
		if err != nil {
			continue
		}
		value, _ := new(big.Rat).Set(amount).Float64()
		switch rates.Currency {
		case "BRL":
			if brl == nil {
				brl = &value
			}
		case "USD":
			if usd == nil {
				usd = &value
			}
		}
	}
	if brl == nil && usd == nil {
		return pricing.staticCost(modelID, usage)
	}
	if usd == nil && pricing.allowAllRegistry {
		_, usd = pricing.staticCost(modelID, usage)
	}
	return brl, usd
}

func (pricing *execPricing) staticCost(modelID string, usage agent.Usage) (brl *float64, usd *float64) {
	if pricing.registry == nil {
		return nil, nil
	}
	model, ok := pricing.registry.Get(modelID)
	if !ok || (!pricing.allowAllRegistry && model.Type != modelregistry.ModelTypeDecision) {
		return nil, nil
	}
	breakdown, err := modelregistry.CalculateCost(model, usage)
	if err != nil || breakdown.Currency != "USD" {
		return nil, nil
	}
	value := breakdown.TotalCost
	return nil, &value
}
