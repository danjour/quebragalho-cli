package tui

import (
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
