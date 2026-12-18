package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

type devinModelPricesMsg struct {
	prices map[string]acpagent.DevinModelPrice
	err    error
}

func (m model) devinModelPricesCmd() tea.Cmd {
	if m.devinPricesLoading {
		return nil
	}
	if m.devinPricesLoaded && (m.devinPricesLoadedAt.IsZero() || time.Since(m.devinPricesLoadedAt) < modelPickerDiscoveryTTL) {
		return nil
	}
	spec, args, format, account, ok := m.devinModelsCommand()
	if !ok {
		return nil
	}
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	cwd := m.cwd
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 10*time.Second)
		defer cancel()
		options := acpagent.Options{Spec: spec, Cwd: cwd, Account: account}
		prices, err := acpagent.ModelsFromCommand(ctx, options, args, format)
		if err != nil {
			return devinModelPricesMsg{err: err}
		}
		displays := make(map[string]acpagent.DevinModelPrice, len(prices))
		for key, price := range prices {
			displays[strings.ToLower(strings.TrimSpace(key))] = price
		}
		return devinModelPricesMsg{prices: displays}
	}
}

func (m model) devinModelsCommand() (acpagent.Spec, []string, string, string, bool) {
	for _, source := range m.modelPickerProviders() {
		descriptor, ok := m.descriptorForProfile(source.profile)
		if !ok || descriptor.Agent == nil {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(descriptor.ID), "devin-agent") {
			continue
		}
		if len(descriptor.Agent.ModelsArgs) == 0 || strings.TrimSpace(descriptor.Agent.ModelsFormat) == "" {
			return acpagent.Spec{}, nil, "", "", false
		}
		spec, err := acpagent.SpecFor(descriptor, source.profile.AgentAuthMethod)
		if err != nil {
			continue
		}
		return spec, append([]string{}, descriptor.Agent.ModelsArgs...), strings.TrimSpace(descriptor.Agent.ModelsFormat), source.profile.Account, true
	}
	return acpagent.Spec{}, nil, "", "", false
}

func (m model) applyDevinModelPrices(msg devinModelPricesMsg) model {
	m.devinPricesLoading = false
	if msg.err != nil {
		m.devinPricesLoaded = false
		m.devinPricesLoadedAt = time.Time{}
	} else {
		m.devinPricesLoaded = true
		m.devinPricesLoadedAt = time.Now()
	}
	if msg.err == nil && len(msg.prices) > 0 {
		if m.devinModelPrices == nil {
			m.devinModelPrices = map[string]acpagent.DevinModelPrice{}
		}
		for key, price := range msg.prices {
			m.devinModelPrices[strings.ToLower(strings.TrimSpace(key))] = price
		}
	} else if m.devinModelPrices == nil {
		m.devinModelPrices = map[string]acpagent.DevinModelPrice{}
	}
	if m.picker != nil && m.picker.kind == pickerModel {
		selected, _ := m.picker.current()
		query := m.picker.query
		effort := m.picker.effort
		searching := m.picker.searching
		m.picker = m.rebuiltModelPicker()
		if m.picker != nil {
			m.picker.query = query
			m.picker.effort = effort
			m.picker.searching = searching
			m.picker.applyQuery()
			m.selectPickerItem(selected)
		}
	}
	return m
}

func (m model) devinPriceFor(modelID string) (acpagent.DevinModelPrice, bool) {
	if len(m.devinModelPrices) == 0 {
		return acpagent.DevinModelPrice{}, false
	}
	price, ok := m.devinModelPrices[strings.ToLower(strings.TrimSpace(modelID))]
	if !ok {
		return acpagent.DevinModelPrice{}, false
	}
	return price, true
}

func (m model) applyDevinPriceToItem(descriptor providercatalog.Descriptor, item *pickerItem) {
	if !strings.EqualFold(strings.TrimSpace(descriptor.ID), "devin-agent") {
		return
	}
	price, ok := m.devinPriceFor(item.Value)
	if !ok {
		return
	}
	if price.Free {
		item.PriceIn = i18n.T("tui.final.devin.free")
		if strings.TrimSpace(item.Meta) == "" {
			item.Meta = i18n.T("tui.final.devin.free")
		} else {
			item.Meta = strings.TrimSpace(item.Meta) + " · " + i18n.T("tui.final.devin.free")
		}
		return
	}
	item.PriceIn = formatPalettePriceUSD(price.Input)
	item.PriceOut = formatPalettePriceUSD(price.Output)
	item.PriceCache = formatPalettePriceUSD(price.Cached)
	parts := []string{}
	if strings.TrimSpace(item.PriceIn) != "" {
		parts = append(parts, i18n.T("tui.final.devin.input", strings.TrimSpace(item.PriceIn)))
	}
	if strings.TrimSpace(item.PriceOut) != "" {
		parts = append(parts, i18n.T("tui.final.devin.output", strings.TrimSpace(item.PriceOut)))
	}
	if strings.TrimSpace(item.PriceCache) != "" {
		parts = append(parts, i18n.T("tui.final.devin.cache", strings.TrimSpace(item.PriceCache)))
	}
	if len(parts) > 0 {
		text := "USD/1M " + strings.Join(parts, " · ")
		if strings.TrimSpace(item.Meta) == "" {
			item.Meta = text
		} else {
			item.Meta = strings.TrimSpace(item.Meta) + " · " + text
		}
	}
}
