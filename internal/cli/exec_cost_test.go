package cli

import (
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func TestExecPricingUsesStaticDecisionModelCost(t *testing.T) {
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	done := make(chan struct{})
	close(done)
	pricing := &execPricing{done: done, models: map[string]qgaccount.ModelInfo{}, registry: &registry}
	_, usd := pricing.cost("jev-1.14", agent.Usage{InputTokens: 1_000_000})
	if usd == nil || *usd != 0.042 {
		t.Fatalf("jev-1.14 usd cost = %v, want 0.042", usd)
	}
}

func TestExecPricingUsesLunaDecisionModelCost(t *testing.T) {
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	done := make(chan struct{})
	close(done)
	pricing := &execPricing{done: done, models: map[string]qgaccount.ModelInfo{}, registry: &registry}
	_, usd := pricing.cost("gpt-6-luna-decisions", agent.Usage{InputTokens: 1_000_000})
	if usd == nil || *usd != 0.10 {
		t.Fatalf("gpt-6-luna-decisions usd cost = %v, want 0.10", usd)
	}
	_, usd = pricing.cost("gpt-6-luna-decisions", agent.Usage{InputTokens: 285})
	if usd == nil || *usd < 0.0000284 || *usd > 0.0000286 {
		t.Fatalf("285 input tokens cost = %v, want ~0.0000285", usd)
	}
}

func TestExecPricingUnknownModelHasNoCost(t *testing.T) {
	done := make(chan struct{})
	close(done)
	pricing := &execPricing{done: done, models: map[string]qgaccount.ModelInfo{}}
	if brl, usd := pricing.cost("missing-model", agent.Usage{InputTokens: 1}); brl != nil || usd != nil {
		t.Fatalf("unknown cost = %v/%v", brl, usd)
	}
}
