package config

import (
	"reflect"
	"strings"
)

func DefaultMCPServers() map[string]MCPServerConfig {
	return map[string]MCPServerConfig{
		"exa": {
			Type: "http",
			URL:  "https://mcp.exa.ai/mcp",
		},
	}
}

func IsDefaultMCPServer(name string) bool {
	_, ok := DefaultMCPServers()[strings.TrimSpace(name)]
	return ok
}

func IsUnconfiguredDefault(name string, server MCPServerConfig) bool {
	def, ok := DefaultMCPServers()[strings.TrimSpace(name)]
	return ok && !server.configured && reflect.DeepEqual(def, server)
}

type retiredDefaultMCPServer struct {
	successor string
	shipped   MCPServerConfig
}

var retiredDefaultMCPServers = map[string]retiredDefaultMCPServer{
	"firecrawl": {
		successor: "exa",
		shipped: MCPServerConfig{
			Type: "http",
			URL:  "https://mcp.firecrawl.dev/v2/mcp",
		},
	},
}

func migrateRetiredDefaultMCPServers(cfg *MCPConfig) {
	for name, retired := range retiredDefaultMCPServers {
		entry, ok := cfg.Servers[name]
		if !ok {
			continue
		}
		if inheritsRetiredTransport(entry) {
			entry = mergeMCPServer(retired.shipped, entry, true)
			cfg.Servers[name] = entry
		}
		if !entry.disabledSet || !entry.Disabled {
			continue
		}
		replacement, ok := cfg.Servers[retired.successor]
		if !ok || replacement.configured {
			continue
		}
		replacement.Disabled = true
		replacement.disabledSet = true
		cfg.Servers[retired.successor] = replacement
	}
}

func inheritsRetiredTransport(entry MCPServerConfig) bool {
	return strings.TrimSpace(entry.Type) == "" &&
		strings.TrimSpace(entry.URL) == "" &&
		strings.TrimSpace(entry.Command) == "" &&
		len(entry.Args) == 0
}
