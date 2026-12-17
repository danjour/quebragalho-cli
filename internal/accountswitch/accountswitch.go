package accountswitch

import (
	"context"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
)

func Threshold(value string) int {
	switch strings.TrimSpace(value) {
	case "98":
		return 98
	case "100":
		return 100
	default:
		return 0
	}
}

type Hit struct {
	Meter    providerquota.Meter
	Window   string
	Percent  float64
	HasPct   bool
	ResetsAt time.Time
}

func Reached(snapshot providerquota.Snapshot, threshold int) (Hit, bool) {
	if threshold != 98 && threshold != 100 {
		return Hit{}, false
	}
	var best *providerquota.Meter
	bestPct := -1.0
	bestHasPct := false
	for poolIndex := range snapshot.Pools {
		for meterIndex := range snapshot.Pools[poolIndex].Meters {
			meter := &snapshot.Pools[poolIndex].Meters[meterIndex]
			if meter.Disabled {
				continue
			}
			pct := 0.0
			hasPct := meter.UsedPercent != nil
			if hasPct {
				pct = *meter.UsedPercent
			}
			reached := hasPct && pct >= float64(threshold)
			if meter.Remaining != nil && *meter.Remaining == 0 {
				reached = true
			}
			if !reached {
				continue
			}
			score := -1.0
			if hasPct {
				score = pct
			}
			if best == nil || score > bestPct {
				copyMeter := *meter
				best = &copyMeter
				bestPct = score
				bestHasPct = hasPct
			}
		}
	}
	if best == nil {
		return Hit{}, false
	}
	hit := Hit{Meter: *best, Window: strings.TrimSpace(best.Window), ResetsAt: best.ResetsAt, HasPct: bestHasPct}
	if bestHasPct {
		hit.Percent = bestPct
	}
	return hit, true
}

type Probe func(ctx context.Context, account agentaccounts.Account) (providerquota.Snapshot, error)

func Next(ctx context.Context, catalogID string, currentID string, threshold int, probe Probe) (agentaccounts.Account, bool, time.Time) {
	return NextExcluding(ctx, catalogID, currentID, threshold, probe, nil)
}

func NextExcluding(ctx context.Context, catalogID string, currentID string, threshold int, probe Probe, tried map[string]bool) (agentaccounts.Account, bool, time.Time) {
	if !agentaccounts.Supported(catalogID) || (threshold != 98 && threshold != 100) {
		return agentaccounts.Account{}, false, time.Time{}
	}
	entries, err := Entries(catalogID)
	if err != nil || len(entries) == 0 {
		return agentaccounts.Account{}, false, time.Time{}
	}
	current := normalizeID(currentID)
	isCurrent := func(account agentaccounts.Account) bool {
		if normalizeID(account.ID) == current {
			return true
		}
		trimmed := strings.TrimSpace(currentID)
		if trimmed == "" {
			return false
		}
		return strings.EqualFold(strings.TrimSpace(account.ID), trimmed) || strings.EqualFold(strings.TrimSpace(account.Name), trimmed) || strings.EqualFold(agentaccounts.Slug(account.Name), trimmed)
	}
	start := -1
	for index, account := range entries {
		if isCurrent(account) {
			start = index
			break
		}
	}
	first := 0
	if start >= 0 {
		first = start + 1
	}
	var earliest time.Time
	for offset := 0; offset < len(entries); offset++ {
		account := entries[(first+offset)%len(entries)]
		if isCurrent(account) {
			continue
		}
		if tried[normalizeID(account.ID)] || tried[normalizeID(account.Name)] {
			continue
		}
		if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
			continue
		}
		if probe != nil {
			probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			snapshot, probeErr := probe(probeCtx, account)
			cancel()
			if probeErr == nil {
				if hit, reached := Reached(snapshot, threshold); reached {
					if !hit.ResetsAt.IsZero() && (earliest.IsZero() || hit.ResetsAt.Before(earliest)) {
						earliest = hit.ResetsAt
					}
					continue
				}
			}
		}
		return account, true, earliest
	}
	return agentaccounts.Account{}, false, earliest
}

func Entries(catalogID string) ([]agentaccounts.Account, error) {
	entries := []agentaccounts.Account{}
	if sistema, err := agentaccounts.DefaultAccount(catalogID); err == nil {
		entries = append(entries, sistema)
	}
	stored, err := agentaccounts.List(catalogID)
	if err != nil {
		return nil, err
	}
	return append(entries, stored...), nil
}

func normalizeID(id string) string {
	if agentaccounts.IsSistema(id) {
		return "sistema"
	}
	return strings.ToLower(strings.TrimSpace(id))
}
