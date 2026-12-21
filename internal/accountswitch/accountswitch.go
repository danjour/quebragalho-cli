package accountswitch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

const ContinueInstruction = "Your previous reply was cut off when the account reached its usage limit. Continue exactly where it stopped, without repeating what was already written or redoing finished steps. Before repeating any action that may already have taken effect, verify the current state and only redo it if it has not happened yet."

func ConcatVisible(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if strings.HasPrefix(b, a) {
		return b
	}
	if strings.HasPrefix(a, b) {
		return a
	}
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for overlap := limit; overlap > 0; overlap-- {
		if strings.HasSuffix(a, b[:overlap]) {
			return a + b[overlap:]
		}
	}
	return a + b
}

func ProbeFor(catalogID string, authMethod string, modelID string) Probe {
	return func(ctx context.Context, account agentaccounts.Account) (providerquota.Snapshot, error) {
		descriptor, ok := providercatalog.Get(catalogID)
		if !ok {
			return providerquota.Snapshot{}, fmt.Errorf("%s", i18n.T(i18n.FinalAccountSwitchUnknownProvider, catalogID))
		}
		spec, err := acpagent.SpecFor(descriptor, authMethod)
		if err != nil {
			return providerquota.Snapshot{}, err
		}
		options := acpagent.Options{Spec: spec, Model: modelID, Account: account.ID}
		if descriptor.Agent != nil && len(descriptor.Agent.UsageArgs) > 0 && strings.TrimSpace(descriptor.Agent.UsageFormat) != "" {
			return acpagent.QuotaFromCommand(ctx, options, append([]string(nil), descriptor.Agent.UsageArgs...), strings.TrimSpace(descriptor.Agent.UsageFormat))
		}
		return acpagent.QuotaFromACP(ctx, options)
	}
}

func matchesCurrent(account agentaccounts.Account, currentID string) bool {
	if normalizeID(account.ID) == normalizeID(currentID) {
		return true
	}
	trimmed := strings.TrimSpace(currentID)
	if trimmed == "" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(account.ID), trimmed) || strings.EqualFold(strings.TrimSpace(account.Name), trimmed) || strings.EqualFold(agentaccounts.Slug(account.Name), trimmed)
}

func CurrentReached(ctx context.Context, catalogID string, currentID string, threshold int, probe Probe) (Hit, bool, error) {
	if !agentaccounts.Supported(catalogID) || (threshold != 98 && threshold != 100) || probe == nil {
		return Hit{}, false, nil
	}
	entries, err := Entries(catalogID)
	if err != nil {
		return Hit{}, false, fmt.Errorf("%s: %w", i18n.T(i18n.FinalAccountListAccounts), err)
	}
	account := agentaccounts.Account{ID: strings.TrimSpace(currentID)}
	if agentaccounts.IsSistema(currentID) {
		account.ID = "sistema"
	}
	for _, entry := range entries {
		if matchesCurrent(entry, currentID) {
			account = entry
			break
		}
	}
	for _, entry := range entries {
		if matchesCurrent(entry, account.ID) {
			if signedIn, _ := agentaccounts.State(catalogID, entry); !signedIn {
				return Hit{}, false, nil
			}
			break
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	snapshot, probeErr := probe(probeCtx, account)
	cancel()
	if probeErr != nil {
		return Hit{}, false, fmt.Errorf("%s: %w", i18n.T(i18n.FinalAccountCheckLimit), probeErr)
	}
	hit, reached := Reached(snapshot, threshold)
	return hit, reached, nil
}

func DisplayName(catalogID string, currentID string) string {
	if entries, err := Entries(catalogID); err == nil {
		for _, entry := range entries {
			if matchesCurrent(entry, currentID) {
				if strings.TrimSpace(entry.Name) != "" {
					return entry.Name
				}
				return entry.ID
			}
		}
	}
	if agentaccounts.IsSistema(currentID) {
		return "sistema"
	}
	return strings.TrimSpace(currentID)
}

func MarkTried(tried map[string]bool, ids ...string) map[string]bool {
	out := map[string]bool{}
	for key, value := range tried {
		if value {
			out[key] = true
		}
	}
	for _, id := range ids {
		if strings.TrimSpace(id) != "" {
			out[normalizeID(id)] = true
		}
	}
	return out
}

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
	Meter         providerquota.Meter
	Window        string
	Percent       float64
	HasPct        bool
	ResetsAt      time.Time
	RemainingZero bool
}

func Reached(snapshot providerquota.Snapshot, threshold int) (Hit, bool) {
	if threshold != 98 && threshold != 100 {
		return Hit{}, false
	}
	now := time.Now()
	var best *providerquota.Meter
	bestPct := -1.0
	bestHasPct := false
	var creditsBest *providerquota.Meter
	creditsBestPct := -1.0
	creditsBestHasPct := false
	planAvailable := false
	remainingZero := false
	for poolIndex := range snapshot.Pools {
		unavailable := strings.EqualFold(strings.TrimSpace(snapshot.Pools[poolIndex].State), "unavailable")
		poolExhausted := strings.EqualFold(strings.TrimSpace(snapshot.Pools[poolIndex].State), "exhausted")
		creditsPool := strings.EqualFold(strings.TrimSpace(snapshot.Pools[poolIndex].ID), "credits")
		for meterIndex := range snapshot.Pools[poolIndex].Meters {
			meter := &snapshot.Pools[poolIndex].Meters[meterIndex]
			if meter.Disabled {
				continue
			}
			creditsMeter := (creditsPool || strings.EqualFold(strings.TrimSpace(meter.Unit), "credits")) && strings.TrimSpace(meter.Window) == ""
			exhausted := (meter.Remaining != nil && *meter.Remaining == 0) || (meter.UsedPercent != nil && *meter.UsedPercent >= 100)
			if !creditsMeter && !unavailable && !poolExhausted && !exhausted && ((meter.UsedPercent != nil && *meter.UsedPercent < float64(threshold)) || (meter.Remaining != nil && *meter.Remaining > 0)) {
				planAvailable = true
			}
			if unavailable && !exhausted {
				continue
			}
			if !meter.ResetsAt.IsZero() && !meter.ResetsAt.After(now) && !exhausted {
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
			if !creditsMeter && meter.Remaining != nil && *meter.Remaining == 0 {
				remainingZero = true
			}
			if creditsMeter {
				if creditsBest == nil || score > creditsBestPct {
					copyMeter := *meter
					creditsBest = &copyMeter
					creditsBestPct = score
					creditsBestHasPct = hasPct
				}
				continue
			}
			if best == nil || score > bestPct {
				copyMeter := *meter
				best = &copyMeter
				bestPct = score
				bestHasPct = hasPct
			}
		}
	}
	if best == nil && creditsBest != nil && !planAvailable {
		best = creditsBest
		bestPct = creditsBestPct
		bestHasPct = creditsBestHasPct
	}
	if best == nil {
		return Hit{}, false
	}
	hit := Hit{Meter: *best, Window: strings.TrimSpace(best.Window), ResetsAt: best.ResetsAt, HasPct: bestHasPct, RemainingZero: remainingZero || (best.Remaining != nil && *best.Remaining == 0)}
	if bestHasPct {
		hit.Percent = bestPct
	}
	return hit, true
}

func PreventiveHit(hit Hit, threshold int) bool {
	if threshold != 98 {
		return false
	}
	if hit.RemainingZero {
		return false
	}
	if hit.HasPct && hit.Percent >= 100 {
		return false
	}
	return !(hit.Meter.Remaining != nil && *hit.Meter.Remaining == 0)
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
	start := -1
	for index, account := range entries {
		if matchesCurrent(account, currentID) {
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
		if matchesCurrent(account, currentID) {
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

func DisconnectedNames(catalogID string, currentID string, tried map[string]bool) []string {
	entries, err := Entries(catalogID)
	if err != nil {
		return nil
	}
	names := []string{}
	for _, account := range entries {
		if matchesCurrent(account, currentID) {
			continue
		}
		if tried[normalizeID(account.ID)] || tried[normalizeID(account.Name)] {
			continue
		}
		if signedIn, _ := agentaccounts.State(catalogID, account); signedIn {
			continue
		}
		name := strings.TrimSpace(account.Name)
		if name == "" {
			name = account.ID
		}
		names = append(names, name)
	}
	return names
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

func Resolve(catalogID string, arg string) (agentaccounts.Account, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return agentaccounts.Account{}, false
	}
	if agentaccounts.IsSistema(arg) {
		account, err := agentaccounts.DefaultAccount(catalogID)
		return account, err == nil
	}
	entries, err := Entries(catalogID)
	if err != nil {
		return agentaccounts.Account{}, false
	}
	slug := agentaccounts.Slug(arg)
	for _, account := range entries {
		if strings.EqualFold(account.ID, arg) || strings.EqualFold(account.Name, arg) || (slug != "" && strings.EqualFold(account.ID, slug)) {
			return account, true
		}
	}
	return agentaccounts.Account{}, false
}

func normalizeID(id string) string {
	if agentaccounts.IsSistema(id) {
		return "sistema"
	}
	return strings.ToLower(strings.TrimSpace(id))
}
