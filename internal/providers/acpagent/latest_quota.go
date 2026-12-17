package acpagent

import (
	"context"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
)

func (p *Provider) LatestQuota(ctx context.Context) (providerquota.Snapshot, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if descriptor, ok := providercatalog.Get(p.options.ProviderID); ok && descriptor.Agent != nil && len(descriptor.Agent.UsageArgs) > 0 && strings.TrimSpace(descriptor.Agent.UsageFormat) != "" {
		p.commandQuotaMu.Lock()
		if !p.commandQuotaAt.IsZero() && time.Since(p.commandQuotaAt) < 2*time.Minute {
			snapshot := p.commandQuota
			p.commandQuotaMu.Unlock()
			return snapshot, true
		}
		p.commandQuotaMu.Unlock()
		snapshot, err := QuotaFromCommand(ctx, p.options, append([]string(nil), descriptor.Agent.UsageArgs...), strings.TrimSpace(descriptor.Agent.UsageFormat))
		if err != nil {
			return providerquota.Snapshot{}, false
		}
		p.commandQuotaMu.Lock()
		p.commandQuota = snapshot
		p.commandQuotaAt = time.Now()
		p.commandQuotaMu.Unlock()
		return snapshot, true
	}
	p.mu.Lock()
	client := p.client
	p.mu.Unlock()
	if client == nil {
		return providerquota.Snapshot{}, false
	}
	select {
	case <-client.Done():
		return providerquota.Snapshot{}, false
	default:
	}
	if snapshot, at, ok := client.LatestQuota(); ok && time.Since(at) < time.Minute {
		return convertQuotaSnapshot(snapshot), true
	}
	callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	snapshot, err := client.QuotaStatus(callCtx)
	if err != nil {
		return providerquota.Snapshot{}, false
	}
	return convertQuotaSnapshot(snapshot), true
}
