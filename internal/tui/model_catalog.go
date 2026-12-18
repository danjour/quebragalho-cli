package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

func (m model) modelListText() string {
	registry := m.modelCatalog
	activeID := activeModelID(registry, m.modelName)
	models := registry.List(modelregistry.ListOptions{})
	qgModels := make([]modelregistry.ModelEntry, 0, len(models))
	for _, entry := range models {
		if !entry.ConversationUsable() {
			continue
		}
		if entry.Provider == modelregistry.ProviderQG {
			qgModels = append(qgModels, entry)
		}
	}
	models = qgModels
	sort.SliceStable(models, func(i, j int) bool {
		return models[i].ID < models[j].ID
	})
	modelLines := []string{}
	for _, model := range models {
		marker := " "
		if activeID != "" && model.ID == activeID {
			marker = "*"
		}
		modelLines = append(modelLines, fmt.Sprintf("%s %s (%s) - %s", marker, model.ID, model.Provider, model.DisplayName))
	}
	sections := []commandSection{
		{
			Title: i18n.T("tui.final.catalog.active"),
			Lines: []string{
				i18n.T("tui.final.catalog.activeModel", displayValue(m.displayModelID(m.modelName), i18n.T("tui.final.modelView.none"))),
				i18n.T("tui.final.catalog.providerLine", displayValue(m.providerName, i18n.T("tui.final.modelView.none"))),
				i18n.T("tui.final.catalog.levelLine", effortDisplayLabel(m.effortDisplay())),
			},
		},
		{
			Title: i18n.T("tui.final.catalog.available"),
			Lines: modelLines,
		},
	}
	hints := []string{i18n.T("tui.final.catalog.hint")}
	otherLines := []string{}
	for _, item := range m.secondaryModelPickerItems() {
		otherLines = append(otherLines, "  "+item.OwnerProvider+"/"+item.Value+" - "+pickerGroupLabel(item.Group))
	}
	if len(otherLines) > 0 {
		sections = append(sections, commandSection{Title: i18n.T("tui.final.catalog.otherProviders"), Lines: otherLines})
		hints = append(hints, i18n.T("tui.final.catalog.hintProvider"))
	}
	return renderCommandOutput(commandOutput{
		Title:    i18n.T("tui.final.catalog.title"),
		Status:   commandStatusOK,
		Sections: sections,
		Hints:    hints,
	})
}

func (m model) modelContextWindow(modelName string) int {
	trimmed := strings.TrimSpace(modelName)
	if trimmed == "" {
		return 0
	}
	if entry, ok := m.modelCatalog.Resolve(trimmed); ok && entry.ContextLimits.ContextWindow > 0 {
		return entry.ContextLimits.ContextWindow
	}
	if window := discoveredContextWindow(m.discoveredModelsForActiveProvider(), trimmed); window > 0 {
		return window
	}
	for _, models := range m.modelPickerLiveByProvider {
		if window := discoveredContextWindow(models, trimmed); window > 0 {
			return window
		}
	}
	if descriptor, ok := m.activeProviderDescriptor(); ok && descriptor.Agent != nil {
		if window := m.agentModelWindow(trimmed); window > 0 {
			return window
		}
	}
	return 0
}

func (m model) agentModelWindow(modelName string) int {
	trimmed := strings.TrimSpace(modelName)
	if trimmed == "" {
		return 0
	}
	descriptor, ok := m.activeProviderDescriptor()
	if !ok || descriptor.Agent == nil {
		return 0
	}
	providerID := strings.TrimSpace(m.providerProfile.CatalogID)
	if providerID == "" {
		providerID = strings.TrimSpace(descriptor.ID)
	}
	candidates := []string{trimmed}
	if current := strings.TrimSpace(m.agentCurrentModelID()); current != "" && !strings.EqualFold(current, trimmed) {
		candidates = append(candidates, current)
	}
	if receipt := strings.TrimSpace(m.lastUsageReceipt.meta["model"]); receipt != "" {
		found := false
		for _, candidate := range candidates {
			if strings.EqualFold(candidate, receipt) {
				found = true
				break
			}
		}
		if !found {
			candidates = append(candidates, receipt)
		}
	}
	for _, candidate := range candidates {
		if window, ok := acpagent.LookupAgentWindow(providerID, candidate); ok && window > 0 {
			return window
		}
	}
	canonical := ""
	if current := strings.TrimSpace(m.agentCurrentModelID()); current != "" && !strings.EqualFold(current, trimmed) {
		canonical = current
	}
	if receipt := strings.TrimSpace(m.lastUsageReceipt.meta["model"]); receipt != "" && !strings.EqualFold(receipt, trimmed) && !strings.EqualFold(receipt, canonical) {
		if canonical == "" {
			canonical = receipt
		}
	}
	if window := acpagent.ResolveAgentWindow(providerID, trimmed, canonical); window > 0 {
		return window
	}
	for _, candidate := range candidates {
		if candidate == trimmed {
			continue
		}
		if window := acpagent.ResolveAgentWindow(providerID, candidate, trimmed); window > 0 {
			return window
		}
	}
	return 0
}

func discoveredContextWindow(models []providermodeldiscovery.Model, name string) int {
	for _, dm := range models {
		if strings.EqualFold(strings.TrimSpace(dm.ID), name) && dm.ContextWindow > 0 {
			return dm.ContextWindow
		}
	}
	return 0
}

func activeModelID(registry modelregistry.Registry, modelName string) string {
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return ""
	}
	if model, ok := registry.Get(modelName); ok {
		return model.ID
	}
	return strings.ToLower(modelName)
}
