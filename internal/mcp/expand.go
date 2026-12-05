package mcp

import (
	"os"
	"regexp"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

var mcpEnvRefPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)

func ExpandServerEnv(raw config.MCPServerConfig) (config.MCPServerConfig, []string, map[string]string) {
	var missing []string
	secrets := make(map[string]string)
	seen := make(map[string]bool)
	expand := func(value string) string {
		if !strings.Contains(value, "${") {
			return value
		}
		return mcpEnvRefPattern.ReplaceAllStringFunc(value, func(match string) string {
			inner := match[2 : len(match)-1]
			name, def, hasDefault := strings.Cut(inner, ":-")
			if value, ok := os.LookupEnv(name); ok {
				if value != "" {
					secrets[name] = value
				}
				return value
			}
			if hasDefault {
				return def
			}
			if !seen[name] {
				seen[name] = true
				missing = append(missing, name)
			}
			return ""
		})
	}
	expanded := raw
	expanded.Command = expand(raw.Command)
	if raw.Args != nil {
		expanded.Args = make([]string, len(raw.Args))
		for index, arg := range raw.Args {
			expanded.Args[index] = expand(arg)
		}
	}
	if raw.Env != nil {
		expanded.Env = make(map[string]string, len(raw.Env))
		for key, value := range raw.Env {
			expanded.Env[key] = expand(value)
		}
	}
	expanded.URL = expand(raw.URL)
	if raw.Headers != nil {
		expanded.Headers = make(map[string]string, len(raw.Headers))
		for key, value := range raw.Headers {
			expanded.Headers[key] = expand(value)
		}
	}
	return expanded, missing, secrets
}

func (server Server) WithExpandedEnv() (Server, []string) {
	raw := config.MCPServerConfig{
		Command: server.Command,
		Args:    server.Args,
		Env:     server.Env,
		URL:     server.URL,
		Headers: server.Headers,
	}
	expanded, missing, secrets := ExpandServerEnv(raw)
	server.Command = expanded.Command
	server.Args = expanded.Args
	server.Env = expanded.Env
	server.URL = expanded.URL
	server.Headers = expanded.Headers
	server.Secrets = secrets
	return server, missing
}

func MissingEnvError(serverName string, names []string) string {
	return "Servidor MCP " + serverName + " usa variável(is) de ambiente não definida(s): " +
		strings.Join(names, ", ") + " (defina no ambiente ou use ${VAR:-padrão})"
}
