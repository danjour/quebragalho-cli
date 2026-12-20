package cli

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

type execPricing struct {
	done     chan struct{}
	models   map[string]qgaccount.ModelInfo
	registry *modelregistry.Registry
}

func startExecPricing(ctx context.Context, profile config.ProviderProfile, discovery *execModelDiscovery) *execPricing {
	if strings.TrimSpace(profile.CatalogID) != providercatalog.QGID {
		return nil
	}
	descriptor, ok := providercatalog.Get(providercatalog.QGID)
	if !ok {
		return nil
	}
	pricing := &execPricing{done: make(chan struct{}), models: map[string]qgaccount.ModelInfo{}}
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
	return brl, usd
}

func (pricing *execPricing) staticCost(modelID string, usage agent.Usage) (brl *float64, usd *float64) {
	if pricing.registry == nil {
		return nil, nil
	}
	model, ok := pricing.registry.Get(modelID)
	if !ok || model.Type != modelregistry.ModelTypeDecision {
		return nil, nil
	}
	breakdown, err := modelregistry.CalculateCost(model, usage)
	if err != nil || breakdown.Currency != "USD" {
		return nil, nil
	}
	value := breakdown.TotalCost
	return nil, &value
}
