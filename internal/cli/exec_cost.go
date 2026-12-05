package cli

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

type execPricing struct {
	done   chan struct{}
	models map[string]qgaccount.ModelInfo
}

func startExecPricing(ctx context.Context, profile config.ProviderProfile) *execPricing {
	if strings.TrimSpace(profile.CatalogID) != providercatalog.QGID {
		return nil
	}
	descriptor, ok := providercatalog.Get(providercatalog.QGID)
	if !ok {
		return nil
	}
	pricing := &execPricing{done: make(chan struct{}), models: map[string]qgaccount.ModelInfo{}}
	go func() {
		defer close(pricing.done)
		dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		models, err := providermodeldiscovery.DiscoverCatalog(dctx, descriptor, discoveryCredentialProfile(profile), providermodeldiscovery.Options{})
		if err != nil {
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
		return nil, nil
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
	return brl, usd
}
