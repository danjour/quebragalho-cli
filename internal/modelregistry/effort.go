package modelregistry

import "strings"

type EffortModel struct {
	ID        string
	Provider  ProviderKind
	Reasoning bool
	Declared  []ReasoningEffort
	Default   ReasoningEffort
	API       []ReasoningEffort
}

func defaultQGReasoningEfforts() []ReasoningEffort {
	return []ReasoningEffort{ReasoningEffortLow, ReasoningEffortMedium, ReasoningEffortHigh, ReasoningEffortXHigh, ReasoningEffortMax}
}

func EffortModelFromEntry(entry ModelEntry) EffortModel {
	return EffortModel{
		ID:        entry.ID,
		Provider:  entry.Provider,
		Reasoning: entry.Supports(ModelCapabilityReasoning),
		Declared:  entry.ReasoningEfforts,
		Default:   entry.DefaultReasoningEffort,
	}
}

func (registry Registry) EffortModel(id string, provider ProviderKind) (EffortModel, bool) {
	if entry, ok := registry.Resolve(id); ok {
		model := EffortModelFromEntry(entry)
		model.Provider = provider
		return model, true
	}
	return EffortModel{ID: strings.TrimSpace(id), Provider: provider}, false
}

func (model EffortModel) WithAPI(reasoning bool, levels []string) EffortModel {
	model.Reasoning = model.Reasoning || reasoning
	if levels == nil {
		return model
	}
	model.API = []ReasoningEffort{}
	for _, raw := range levels {
		effort := ReasoningEffort(strings.ToLower(strings.TrimSpace(raw)))
		if effort == ReasoningEffortNone || !ValidReasoningEffort(effort) || containsEffort(model.API, effort) {
			continue
		}
		model.API = append(model.API, effort)
	}
	return model
}

func (model EffortModel) Offered() []ReasoningEffort {
	switch {
	case model.API != nil:
		return append([]ReasoningEffort{}, model.API...)
	case len(model.Declared) > 0:
		return append([]ReasoningEffort{}, model.Declared...)
	case model.Provider != ProviderQG:
		return nil
	}
	if efforts := reasoningEffortsForModelName(model.ID); len(efforts) > 0 {
		return efforts
	}
	if model.Reasoning {
		return defaultQGReasoningEfforts()
	}
	return nil
}

func (model EffortModel) Effective(requested ReasoningEffort) ReasoningEffort {
	if requested == ReasoningEffortNone {
		return requested
	}
	offered := model.Offered()
	switch {
	case len(offered) == 0:
		return ReasoningEffortNone
	case containsEffort(offered, requested):
		return requested
	case containsEffort(offered, model.Default):
		return model.Default
	default:
		return offered[0]
	}
}

func containsEffort(efforts []ReasoningEffort, want ReasoningEffort) bool {
	for _, effort := range efforts {
		if effort == want {
			return true
		}
	}
	return false
}
