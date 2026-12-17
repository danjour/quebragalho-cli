package acpagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

var agentWindowCache = struct {
	sync.Mutex
	windows  map[string]int
	resolved map[string]int
}{windows: map[string]int{}, resolved: map[string]int{}}

var agentWindowLoadOnce sync.Once

func agentWindowKey(providerID, modelID string) string {
	return strings.ToLower(strings.TrimSpace(providerID)) + "\x00" + strings.ToLower(strings.TrimSpace(modelID))
}

func agentWindowFilePath() string {
	dataHome, err := userdirs.DataHome(userdirs.MapEnvironment(nil), userdirs.DataModeXDGUnvalidated)
	if err != nil || strings.TrimSpace(dataHome) == "" {
		return ""
	}
	return filepath.Join(dataHome, "qg", "agent-context-windows.json")
}

func ensureAgentWindowCacheLoaded() {
	agentWindowLoadOnce.Do(func() {
		path := agentWindowFilePath()
		if path == "" {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		var stored map[string]int
		if err := json.Unmarshal(data, &stored); err != nil {
			return
		}
		if len(stored) == 0 {
			return
		}
		agentWindowCache.Lock()
		defer agentWindowCache.Unlock()
		for key, window := range stored {
			if window <= 0 || strings.TrimSpace(key) == "" {
				continue
			}
			if _, ok := agentWindowCache.windows[key]; !ok {
				agentWindowCache.windows[key] = window
			}
		}
	})
}

func persistAgentWindowCacheLocked() {
	path := agentWindowFilePath()
	if path == "" {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	data, err := json.Marshal(agentWindowCache.windows)
	if err != nil {
		return
	}
	_ = fsutil.WriteFileAtomically(path, data, 0o600)
}

func RememberAgentWindow(providerID, clientID, canonicalID string, window int) {
	if window <= 0 {
		return
	}
	ensureAgentWindowCacheLoaded()
	agentWindowCache.Lock()
	defer agentWindowCache.Unlock()
	changed := false
	for _, id := range []string{clientID, canonicalID} {
		if strings.TrimSpace(id) == "" {
			continue
		}
		key := agentWindowKey(providerID, id)
		if existing, ok := agentWindowCache.windows[key]; !ok || existing != window {
			agentWindowCache.windows[key] = window
			changed = true
		}
		stripped := stripModelKey(id)
		if stripped != "" && stripped != strings.ToLower(strings.TrimSpace(id)) {
			strippedKey := agentWindowKey(providerID, stripped)
			if existing, ok := agentWindowCache.windows[strippedKey]; !ok || existing != window {
				agentWindowCache.windows[strippedKey] = window
				changed = true
			}
		}
	}
	if changed {
		prefix := strings.ToLower(strings.TrimSpace(providerID)) + "\x00"
		for key := range agentWindowCache.resolved {
			if strings.HasPrefix(key, prefix) {
				delete(agentWindowCache.resolved, key)
			}
		}
		persistAgentWindowCacheLocked()
	}
}

func LookupAgentWindow(providerID, modelID string) (int, bool) {
	ensureAgentWindowCacheLoaded()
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

func agentWindowResolveKey(providerID, clientID, canonicalID string) string {
	return strings.ToLower(strings.TrimSpace(providerID)) + "\x00" + strings.ToLower(strings.TrimSpace(clientID)) + "\x00" + strings.ToLower(strings.TrimSpace(canonicalID))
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
	key := agentWindowResolveKey(providerID, clientID, canonicalID)
	agentWindowCache.Lock()
	if agentWindowCache.resolved == nil {
		agentWindowCache.resolved = map[string]int{}
	}
	cached, seen := agentWindowCache.resolved[key]
	agentWindowCache.Unlock()
	if seen {
		return cached
	}
	window := 0
	registry, err := modelregistry.DefaultRegistry()
	if err == nil {
		for _, id := range []string{canonicalID, clientID} {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if entry, ok := registry.Resolve(strings.TrimSpace(id)); ok && entry.ContextLimits.ContextWindow > 0 {
				window = entry.ContextLimits.ContextWindow
				break
			}
		}
		if window == 0 {
			window = fuzzyRegistryWindow(registry, clientID, canonicalID)
		}
	}
	agentWindowCache.Lock()
	if agentWindowCache.resolved == nil {
		agentWindowCache.resolved = map[string]int{}
	}
	agentWindowCache.resolved[key] = window
	agentWindowCache.Unlock()
	return window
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
			if stripped == want {
				if entry.ContextLimits.ContextWindow > 0 {
					return entry.ContextLimits.ContextWindow
				}
			}
		}
	}
	return 0
}
