package acpagent

import (
	"strings"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
)

var agentWindowCache = struct {
	sync.Mutex
	windows map[string]int
}{windows: map[string]int{}}

func agentWindowKey(providerID, modelID string) string {
	return strings.ToLower(strings.TrimSpace(providerID)) + "\x00" + strings.ToLower(strings.TrimSpace(modelID))
}

func RememberAgentWindow(providerID, clientID, canonicalID string, window int) {
	if window <= 0 {
		return
	}
	agentWindowCache.Lock()
	defer agentWindowCache.Unlock()
	for _, id := range []string{clientID, canonicalID} {
		if strings.TrimSpace(id) == "" {
			continue
		}
		agentWindowCache.windows[agentWindowKey(providerID, id)] = window
		stripped := stripModelKey(id)
		if stripped != "" && stripped != strings.ToLower(strings.TrimSpace(id)) {
			agentWindowCache.windows[agentWindowKey(providerID, stripped)] = window
		}
	}
}

func LookupAgentWindow(providerID, modelID string) (int, bool) {
	agentWindowCache.Lock()
	defer agentWindowCache.Unlock()
	if window, ok := agentWindowCache.windows[agentWindowKey(providerID, modelID)]; ok && window > 0 {
		return window, true
	}
	stripped := stripModelKey(modelID)
	if stripped != "" {
		if window, ok := agentWindowCache.windows[agentWindowKey(providerID, stripped)]; ok && window > 0 {
			return window, true
		}
	}
	return 0, false
}

func stripModelKey(id string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(id)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func ResolveAgentWindow(providerID, clientID, canonicalID string) int {
	for _, id := range []string{clientID, canonicalID} {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if window, ok := LookupAgentWindow(providerID, id); ok {
			return window
		}
	}
	registry, err := modelregistry.DefaultRegistry()
	if err == nil {
		for _, id := range []string{canonicalID, clientID} {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if entry, ok := registry.Resolve(strings.TrimSpace(id)); ok && entry.ContextLimits.ContextWindow > 0 {
				return entry.ContextLimits.ContextWindow
			}
		}
		if window := fuzzyRegistryWindow(registry, clientID, canonicalID); window > 0 {
			return window
		}
	}
	return 0
}

func fuzzyRegistryWindow(registry modelregistry.Registry, clientID, canonicalID string) int {
	candidates := []string{}
	for _, id := range []string{canonicalID, clientID} {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		candidates = append(candidates, stripModelKey(trimmed))
	}
	if len(candidates) == 0 {
		return 0
	}
	for _, entry := range registry.List(modelregistry.ListOptions{}) {
		stripped := stripModelKey(entry.ID)
		if stripped == "" {
			continue
		}
		for _, want := range candidates {
			if want == "" {
				continue
			}
			if stripped == want || strings.Contains(stripped, want) {
				if entry.ContextLimits.ContextWindow > 0 {
					return entry.ContextLimits.ContextWindow
				}
			}
		}
	}
	return 0
}
