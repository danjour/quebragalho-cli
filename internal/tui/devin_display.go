package tui

import (
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"strings"
)

func isDevinProviderID(id string) bool {
	return strings.EqualFold(strings.TrimSpace(id), "devin-agent")
}

func stripDevinLevelSuffix(display string) string {
	trimmed := strings.TrimSpace(display)
	if trimmed == "" {
		return display
	}
	lower := strings.ToLower(trimmed)
	for _, suffix := range []string{"-xhigh", "-medium", "-low", "-high", "-max"} {
		if strings.HasSuffix(lower, suffix) && len(trimmed) > len(suffix) {
			cut := strings.TrimSpace(trimmed[:len(trimmed)-len(suffix)])
			if cut != "" {
				return cut
			}
		}
	}
	for _, suffix := range []string{" xhigh", " medium", " low", " high", " max"} {
		if strings.HasSuffix(lower, suffix) && len(trimmed) > len(suffix) {
			cut := trimmed[:len(trimmed)-len(suffix)]
			if strings.TrimSpace(cut) != "" {
				return cut
			}
		}
	}
	return trimmed
}

func devinDisplayModel(providerID, raw string, siblings []string) string {
	if !isDevinProviderID(providerID) {
		return raw
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	short := stripDevinLevelSuffix(trimmed)
	if short == trimmed {
		return raw
	}
	for _, sibling := range siblings {
		other := strings.TrimSpace(sibling)
		if other == "" || other == trimmed {
			continue
		}
		if stripDevinLevelSuffix(other) == short {
			return raw
		}
	}
	return short
}

func (m model) devinActiveProviderID() (string, bool) {
	descriptor, ok := m.activeProviderDescriptor()
	if !ok || descriptor.Agent == nil {
		return "", false
	}
	if !isDevinProviderID(descriptor.ID) {
		return "", false
	}
	return descriptor.ID, true
}

func (m model) devinSiblingRawsForActive() []string {
	var out []string
	for _, live := range m.liveModelsForProfile(m.providerProfile, m.providerName) {
		if id := strings.TrimSpace(live.ID); id != "" {
			out = append(out, id)
		}
		if name := strings.TrimSpace(live.Name); name != "" {
			out = append(out, name)
		}
	}
	if current := strings.TrimSpace(m.agentCurrentModelID()); current != "" {
		out = append(out, current)
		if name := strings.TrimSpace(m.discoveredModelName(current)); name != "" {
			out = append(out, name)
		}
	}
	if id := strings.TrimSpace(m.modelName); id != "" {
		out = append(out, id)
		if name := strings.TrimSpace(m.discoveredModelName(id)); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (m model) displayModelID(raw string) string {
	providerID, ok := m.devinActiveProviderID()
	if !ok {
		return raw
	}
	return devinDisplayModel(providerID, raw, m.devinSiblingRawsForActive())
}

func (m model) displayModelForProfile(profileName, raw string) string {
	name := strings.TrimSpace(profileName)
	if name == "" {
		return m.displayModelID(raw)
	}
	profile, ok := m.savedProviderByName(name)
	if !ok && m.isActiveProfileName(name) {
		return m.displayModelID(raw)
	}
	if !ok {
		return raw
	}
	descriptor, hasDescriptor := m.descriptorForProfile(profile)
	if !hasDescriptor || descriptor.Agent == nil || !isDevinProviderID(descriptor.ID) {
		return raw
	}
	siblings := []string{}
	for _, live := range m.liveModelsForProfile(profile, name) {
		if id := strings.TrimSpace(live.ID); id != "" {
			siblings = append(siblings, id)
		}
		if lname := strings.TrimSpace(live.Name); lname != "" {
			siblings = append(siblings, lname)
		}
	}
	siblings = append(siblings, strings.TrimSpace(raw))
	return devinDisplayModel(descriptor.ID, raw, siblings)
}

func (m model) devinProviderForItem(item pickerItem) (string, bool) {
	if isDevinProviderID(item.Provider) {
		return "devin-agent", true
	}
	if owner := strings.TrimSpace(item.OwnerProvider); owner != "" {
		if profile, ok := m.savedProviderByName(owner); ok {
			if descriptor, hasDescriptor := m.descriptorForProfile(profile); hasDescriptor && descriptor.Agent != nil && isDevinProviderID(descriptor.ID) {
				return descriptor.ID, true
			}
		}
		if descriptor, ok := m.activeProviderDescriptor(); ok && descriptor.Agent != nil && isDevinProviderID(descriptor.ID) {
			if m.isActiveProfileName(owner) {
				return descriptor.ID, true
			}
		}
	}
	return "", false
}

func parseDevinFusionLabel(label string) (string, string, bool) {
	trimmed := strings.TrimSpace(label)
	if !strings.HasPrefix(trimmed, "Fusion (") || !strings.HasSuffix(trimmed, ")") {
		return "", "", false
	}
	inner := strings.TrimSpace(trimmed[len("Fusion (") : len(trimmed)-1])
	parts := strings.Split(inner, " + ")
	if len(parts) != 2 {
		return "", "", false
	}
	lead := strings.TrimSpace(parts[0])
	sidekick := strings.TrimSpace(parts[1])
	if lead == "" || sidekick == "" {
		return "", "", false
	}
	return lead, sidekick, true
}

func stripDevinFusionLeadLevel(lead string) string {
	trimmed := strings.TrimSpace(lead)
	if strings.HasSuffix(strings.ToLower(trimmed), " thinking") {
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-len(" thinking")])
	}
	return stripDevinLevelSuffix(trimmed)
}

func isDevinFusionItem(item pickerItem) bool {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.Value)), "fusion-") {
		return false
	}
	_, _, ok := parseDevinFusionLabel(item.Label)
	return ok
}

func collapseDevinFusionItems(items []pickerItem, currentValues []string) []pickerItem {
	fusionAt := map[int]bool{}
	combos := []pickerItem{}
	firstAt := -1
	for index, item := range items {
		if !isDevinFusionItem(item) {
			continue
		}
		if firstAt < 0 {
			firstAt = index
		}
		fusionAt[index] = true
		combos = append(combos, item)
	}
	if len(combos) == 0 {
		return items
	}
	chosen := combos[0]
	for _, current := range currentValues {
		current = strings.TrimSpace(current)
		if current == "" {
			continue
		}
		matched := false
		for _, combo := range combos {
			if strings.EqualFold(strings.TrimSpace(combo.Value), current) {
				chosen = combo
				matched = true
				break
			}
		}
		if matched {
			break
		}
	}
	lead, sidekick, _ := parseDevinFusionLabel(chosen.Label)
	collapsed := chosen
	collapsed.Label = "Fusion (" + stripDevinFusionLeadLevel(lead) + " + " + sidekick + ")"
	collapsed.fusionItems = append([]pickerItem{}, combos...)
	out := make([]pickerItem, 0, len(items)-len(combos)+1)
	for index, item := range items {
		if index == firstAt {
			out = append(out, collapsed)
			continue
		}
		if fusionAt[index] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (m model) devinFusionCurrentValues(source modelPickerSource) []string {
	values := []string{}
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			return
		}
		seen[strings.ToLower(value)] = true
		values = append(values, value)
	}
	addFromMap := func(key string) {
		if current, ok := m.agentCurrentModelByProvider[key]; ok {
			add(current)
		}
	}
	if source.active {
		add(m.modelName)
		add(m.agentCurrentModelID())
		addFromMap(source.key)
		return values
	}
	add(source.profile.Model)
	addFromMap(source.key)
	addFromMap(source.profile.Name)
	addFromMap(source.profile.CatalogID)
	return values
}

func openDevinFusionLeadPicker(main *commandPicker, item pickerItem) *commandPicker {
	currentLead := ""
	if lead, _, ok := parseDevinFusionLabel(item.Label); ok {
		currentLead = stripDevinFusionLeadLevel(lead)
	}
	leads := []string{}
	seen := map[string]bool{}
	selected := 0
	for _, combo := range item.fusionItems {
		leadRaw, _, ok := parseDevinFusionLabel(combo.Label)
		if !ok {
			continue
		}
		lead := stripDevinFusionLeadLevel(leadRaw)
		key := strings.ToLower(lead)
		if seen[key] {
			continue
		}
		seen[key] = true
		if strings.EqualFold(lead, currentLead) {
			selected = len(leads)
		}
		leads = append(leads, lead)
	}
	if len(leads) == 0 {
		return main
	}
	items := make([]pickerItem, 0, len(leads))
	for _, lead := range leads {
		items = append(items, pickerItem{Group: item.Group, Label: lead, Value: lead, Provider: item.Provider, OwnerProvider: item.OwnerProvider, fusionItems: item.fusionItems})
	}
	return &commandPicker{kind: pickerModel, title: i18n.T("tui.final.devin.fusionLead"), items: items, allItems: append([]pickerItem{}, items...), selected: selected, panel: main.panel, resume: main, effort: main.effort, fusionStep: 1}
}

func openDevinFusionHelperPicker(leadPicker *commandPicker, leadItem pickerItem) *commandPicker {
	currentSidekick := ""
	if leadPicker.resume != nil {
		if mainItem, ok := leadPicker.resume.current(); ok {
			if _, sidekick, ok := parseDevinFusionLabel(mainItem.Label); ok {
				currentSidekick = sidekick
			}
		}
	}
	items := []pickerItem{}
	seen := map[string]bool{}
	selected := 0
	for _, combo := range leadItem.fusionItems {
		leadRaw, sidekick, ok := parseDevinFusionLabel(combo.Label)
		if !ok || !strings.EqualFold(stripDevinFusionLeadLevel(leadRaw), leadItem.Label) {
			continue
		}
		key := strings.ToLower(sidekick)
		if seen[key] {
			continue
		}
		seen[key] = true
		if strings.EqualFold(sidekick, currentSidekick) {
			selected = len(items)
		}
		item := combo
		item.Label = sidekick
		item.fusionItems = nil
		items = append(items, item)
	}
	if len(items) == 0 {
		return leadPicker
	}
	return &commandPicker{kind: pickerModel, title: i18n.T("tui.final.devin.fusionHelper"), items: items, allItems: append([]pickerItem{}, items...), selected: selected, panel: leadPicker.panel, resume: leadPicker, effort: leadPicker.effort, fusionStep: 2}
}

func (m model) advanceDevinFusionPicker() (model, bool) {
	picker := m.picker
	if picker == nil || picker.kind != pickerModel {
		return m, false
	}
	if picker.fusionStep == 1 {
		item, ok := picker.current()
		if !ok || len(item.fusionItems) == 0 {
			return m, false
		}
		next := openDevinFusionHelperPicker(picker, item)
		if next == picker {
			return m, false
		}
		m.picker = next
		return m, true
	}
	if picker.fusionStep != 0 {
		return m, false
	}
	item, ok := picker.current()
	if !ok || len(item.fusionItems) == 0 {
		return m, false
	}
	next := openDevinFusionLeadPicker(picker, item)
	if next == picker {
		return m, false
	}
	m.picker = next
	return m, true
}

func (m model) normalizeDevinPickerLabels(items []pickerItem) []pickerItem {
	devinIndexes := []int{}
	siblings := []string{}
	for index, item := range items {
		if _, ok := m.devinProviderForItem(item); !ok {
			continue
		}
		if strings.TrimSpace(item.Label) == "" {
			continue
		}
		devinIndexes = append(devinIndexes, index)
		siblings = append(siblings, strings.TrimSpace(item.Label))
	}
	if len(devinIndexes) == 0 {
		return items
	}
	out := append([]pickerItem{}, items...)
	for _, index := range devinIndexes {
		providerID, ok := m.devinProviderForItem(items[index])
		if !ok {
			continue
		}
		raw := strings.TrimSpace(items[index].Label)
		out[index].Label = devinDisplayModel(providerID, raw, siblings)
	}
	return out
}
