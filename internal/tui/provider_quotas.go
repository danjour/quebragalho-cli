package tui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

type providerQuotaEntry struct {
	CatalogID string
	Name      string
	Loading   bool
	Snapshot  *providerquota.Snapshot
	Err       string
	NoInfo    bool
}

type providerQuotasResult struct {
	picker  *commandPicker
	entries []providerQuotaEntry
}

type officialClientRef struct {
	Descriptor providercatalog.Descriptor
	Profile    config.ProviderProfile
}

func (m model) connectedOfficialRefs() []officialClientRef {
	seen := map[string]bool{}
	refs := []officialClientRef{}
	add := func(profile config.ProviderProfile) {
		descriptor, ok := m.descriptorForProfile(profile)
		if !ok || descriptor.Agent == nil {
			return
		}
		id := strings.TrimSpace(descriptor.ID)
		if id == "" || seen[strings.ToLower(id)] {
			return
		}
		seen[strings.ToLower(id)] = true
		refs = append(refs, officialClientRef{Descriptor: descriptor, Profile: profile})
	}
	if config.HasProviderProfile(m.providerProfile) && !m.activeProviderDisconnected {
		add(m.providerProfile)
	}
	for _, profile := range m.savedProviders {
		add(profile)
	}
	order := map[string]int{}
	for i, id := range providercatalog.OfficialOrder() {
		order[providercatalog.NormalizeID(id)] = i
	}
	for i := range refs {
		if _, ok := order[providercatalog.NormalizeID(refs[i].Descriptor.ID)]; !ok {
			order[providercatalog.NormalizeID(refs[i].Descriptor.ID)] = 1000 + i
		}
	}
	for i := 1; i < len(refs); i++ {
		for j := i; j > 0; j-- {
			ai := order[providercatalog.NormalizeID(refs[j-1].Descriptor.ID)]
			bi := order[providercatalog.NormalizeID(refs[j].Descriptor.ID)]
			if bi < ai {
				refs[j-1], refs[j] = refs[j], refs[j-1]
			} else {
				break
			}
		}
	}
	return refs
}

func (m model) fetchProviderQuotasCmd() tea.Cmd {
	p := m.picker
	refs := m.connectedOfficialRefs()
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		entries := make([]providerQuotaEntry, len(refs))
		var wg sync.WaitGroup
		for i, ref := range refs {
			wg.Add(1)
			go func(i int, ref officialClientRef) {
				defer wg.Done()
				entry := providerQuotaEntry{CatalogID: ref.Descriptor.ID, Name: ref.Descriptor.Name}
				agent := ref.Descriptor.Agent
				if agent != nil && len(agent.UsageArgs) > 0 && strings.TrimSpace(agent.UsageFormat) != "" {
					spec, err := acpagent.SpecFor(ref.Descriptor, ref.Profile.AgentAuthMethod)
					if err != nil {
						entry.NoInfo = true
						entries[i] = entry
						return
					}
					ctx, cancel := context.WithTimeout(parent, 8*time.Second)
					defer cancel()
					snap, err := acpagent.QuotaFromCommand(ctx, acpagent.Options{Spec: spec}, append([]string{}, agent.UsageArgs...), strings.TrimSpace(agent.UsageFormat))
					if err != nil {
						entry.NoInfo = true
					} else {
						c := snap
						entry.Snapshot = &c
					}
					entries[i] = entry
					return
				}
				spec, err := acpagent.SpecFor(ref.Descriptor, ref.Profile.AgentAuthMethod)
				if err != nil {
					entry.NoInfo = true
					entries[i] = entry
					return
				}
				ctx, cancel := context.WithTimeout(parent, 8*time.Second)
				defer cancel()
				snap, err := acpagent.QuotaFromACP(ctx, acpagent.Options{Spec: spec, Model: strings.TrimSpace(ref.Profile.Model)})
				if err != nil {
					if errors.Is(err, acpagent.ErrQuotaUnsupported) {
						entry.NoInfo = true
					} else {
						var loginErr *acpagent.LoginRequiredError
						if errors.As(err, &loginErr) {
							entry.NoInfo = true
						} else {
							msg := stripControls(strings.TrimSpace(err.Error()), false)
							if strings.Contains(msg, "-32601") {
								entry.NoInfo = true
							} else {
								entry.Err = truncateRunes(msg, 140)
							}
						}
					}
					entries[i] = entry
					return
				}
				c := snap
				entry.Snapshot = &c
				entries[i] = entry
			}(i, ref)
		}
		wg.Wait()
		return providerQuotasResult{picker: p, entries: entries}
	}
}

func quotaWindowLabel(window string) string {
	w := strings.ToUpper(strings.TrimSpace(window))
	switch w {
	case "PT5H":
		return "5 horas"
	case "P1D":
		return "Diário"
	case "P7D":
		return "Semanal"
	case "P30D", "P1M":
		return "Mensal"
	}
	if strings.HasPrefix(w, "PT") && strings.HasSuffix(w, "H") {
		num := strings.TrimSuffix(strings.TrimPrefix(w, "PT"), "H")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n > 0 {
			return fmt.Sprintf("%d horas", n)
		}
	}
	if strings.HasPrefix(w, "PT") && strings.HasSuffix(w, "M") {
		num := strings.TrimSuffix(strings.TrimPrefix(w, "PT"), "M")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n > 0 {
			return fmt.Sprintf("%d minutos", n)
		}
	}
	if strings.HasPrefix(w, "P") && strings.HasSuffix(w, "D") {
		num := strings.TrimSuffix(strings.TrimPrefix(w, "P"), "D")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n > 0 {
			if n == 1 {
				return "Diário"
			}
			if n == 7 {
				return "Semanal"
			}
			if n == 30 {
				return "Mensal"
			}
			return fmt.Sprintf("%d dias", n)
		}
	}
	if strings.HasPrefix(w, "P") && strings.HasSuffix(w, "W") {
		num := strings.TrimSuffix(strings.TrimPrefix(w, "P"), "W")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n > 0 {
			if n == 1 {
				return "Semanal"
			}
			return fmt.Sprintf("%d semanas", n)
		}
	}
	if strings.HasPrefix(w, "P") && strings.HasSuffix(w, "M") {
		num := strings.TrimSuffix(strings.TrimPrefix(w, "P"), "M")
		if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n > 0 {
			if n == 1 {
				return "Mensal"
			}
			return fmt.Sprintf("%d meses", n)
		}
	}
	return ""
}

func quotaPoolTitle(pool providerquota.Pool) string {
	if strings.EqualFold(strings.TrimSpace(pool.ID), "plan") {
		return "Plano"
	}
	if strings.EqualFold(strings.TrimSpace(pool.ID), "credits") {
		return "Créditos"
	}
	label := stripControls(strings.TrimSpace(pool.Label), false)
	if strings.EqualFold(strings.TrimSpace(label), "Gemini Models") {
		return "Modelos Gemini"
	}
	if strings.EqualFold(strings.TrimSpace(label), "Claude and GPT models") {
		return "Modelos Claude e GPT"
	}
	if trimmed := strings.TrimSpace(label); len(trimmed) > 7 && strings.EqualFold(trimmed[len(trimmed)-7:], " weekly") {
		if base := strings.TrimSpace(trimmed[:len(trimmed)-7]); base != "" {
			return base
		}
	}
	return label
}

func quotaWeekday(t time.Time) string {
	switch t.Weekday() {
	case time.Sunday:
		return "dom."
	case time.Monday:
		return "seg."
	case time.Tuesday:
		return "ter."
	case time.Wednesday:
		return "qua."
	case time.Thursday:
		return "qui."
	case time.Friday:
		return "sex."
	case time.Saturday:
		return "sáb."
	default:
		return ""
	}
}

func quotaResetText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	local := t.Local()
	if !local.After(now) {
		return ""
	}
	ny, nm, nd := now.Date()
	ly, lm, ld := local.Date()
	hm := local.Format("15:04")
	if ny == ly && nm == lm && nd == ld {
		return "Redefine às " + hm
	}
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	resetDay := time.Date(ly, lm, ld, 0, 0, 0, 0, local.Location())
	diff := int(resetDay.Sub(today).Hours() / 24)
	if diff >= 1 && diff <= 6 {
		return "Redefine " + quotaWeekday(local) + " " + hm
	}
	return "Redefine " + local.Format("02/01") + " " + hm
}

func quotaBarText(percent float64) string {
	p := int(math.Round(percent))
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	filled := int(math.Round(float64(p) * 20 / 100))
	if p > 0 && filled == 0 {
		filled = 1
	}
	if p < 100 && filled >= 20 {
		filled = 19
	}
	level := contextFillLevel(p).style()
	bar := level.Render(strings.Repeat("█", filled) + strings.Repeat("░", 20-filled))
	return bar
}

func quotaFloatText(v float64) string {
	if math.Trunc(v) == v && math.Abs(v) < 1e12 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func quotaMeterLabel(meter providerquota.Meter) string {
	if label := quotaWindowLabel(meter.Window); label != "" {
		return label
	}
	if strings.TrimSpace(meter.Label) != "" {
		return stripControls(strings.TrimSpace(meter.Label), false)
	}
	if strings.TrimSpace(meter.Unit) != "" {
		if strings.EqualFold(strings.TrimSpace(meter.Unit), "credits") {
			return "Créditos"
		}
		return stripControls(strings.TrimSpace(meter.Unit), false)
	}
	if strings.TrimSpace(meter.ID) != "" {
		return stripControls(strings.TrimSpace(meter.ID), false)
	}
	return "Uso"
}

func (m model) providerQuotasLines() []string {
	p := m.picker
	if p == nil {
		return []string{"Consultando provedores…"}
	}
	if !p.providersReady {
		lines := []string{}
		for _, e := range p.providerQuotas {
			lines = append(lines, e.Name+": carregando…")
		}
		if len(lines) == 0 {
			return []string{"Consultando provedores…"}
		}
		return lines
	}
	if len(p.providerQuotas) == 0 {
		return []string{"Nenhum cliente oficial conectado."}
	}
	lines := []string{}
	for _, e := range p.providerQuotas {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if e.Loading {
			lines = append(lines, e.Name+": carregando…")
			continue
		}
		if e.NoInfo {
			lines = append(lines, e.Name+": não informa uso do plano.")
			continue
		}
		if strings.TrimSpace(e.Err) != "" {
			lines = append(lines, e.Name+": "+stripControls(strings.TrimSpace(e.Err), false))
			continue
		}
		if e.Snapshot == nil {
			lines = append(lines, e.Name+": não informa uso do plano.")
			continue
		}
		visible := []providerquota.Pool{}
		for _, pool := range e.Snapshot.Pools {
			if strings.EqualFold(strings.TrimSpace(pool.State), "unavailable") && len(pool.Meters) == 0 {
				continue
			}
			visible = append(visible, pool)
		}
		if len(visible) == 0 {
			lines = append(lines, e.Name+": não informa uso do plano.")
			continue
		}
		lines = append(lines, e.Name)
		for _, pool := range visible {
			title := quotaPoolTitle(pool)
			labels := make([]string, 0, len(pool.Meters))
			for _, meter := range pool.Meters {
				labels = append(labels, quotaMeterLabel(meter))
			}
			poolLines := []string{}
			if len(pool.Meters) == 0 {
				if title != "" {
					lines = append(lines, "  "+title)
				}
				continue
			}
			for i, meter := range pool.Meters {
				label := labels[i]
				if meter.Disabled {
					poolLines = append(poolLines, "  "+qgTheme.muted.Render(label+": não se aplica agora"))
					continue
				}
				if meter.UsedPercent != nil {
					pct := *meter.UsedPercent
					shown := int(math.Round(pct))
					bar := quotaBarText(pct)
					suffix := fmt.Sprintf("%d%% usado", shown)
					if reset := quotaResetText(meter.ResetsAt); reset != "" {
						suffix += " · " + reset
					}
					poolLines = append(poolLines, "  "+label+" "+bar+" "+suffix)
					continue
				}
				display := ""
				balance := 0.0
				hasBalance := false
				if meter.Remaining != nil {
					display = quotaFloatText(*meter.Remaining)
					balance = *meter.Remaining
					hasBalance = true
				} else if meter.Used != nil {
					display = quotaFloatText(*meter.Used)
					balance = *meter.Used
					hasBalance = true
				} else if meter.Limit != nil {
					display = quotaFloatText(*meter.Limit)
					balance = *meter.Limit
					hasBalance = true
				}
				value := display
				if hasBalance && balance == 0 && strings.EqualFold(strings.TrimSpace(pool.ID), "credits") {
					continue
				}
				if value == "" {
					if strings.TrimSpace(meter.Status) != "" {
						poolLines = append(poolLines, "  "+label+": "+stripControls(strings.TrimSpace(meter.Status), false))
					} else {
						poolLines = append(poolLines, "  "+label+": sem dados")
					}
					continue
				}
				poolLines = append(poolLines, "  "+label+": "+value)
			}
			if len(poolLines) == 0 {
				continue
			}
			if title != "" && (len(pool.Meters) != 1 || len(labels) != 1 || labels[0] != title) {
				lines = append(lines, "  "+title)
			}
			lines = append(lines, poolLines...)
		}
	}
	return lines
}
