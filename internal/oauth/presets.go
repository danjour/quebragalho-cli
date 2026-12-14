package oauth

import (
	"os"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/envbool"
	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
)

func envWithPresetsAllowed(base map[string]string) map[string]string {
	env := make(map[string]string, len(base)+1)
	if base == nil {
		for _, kv := range os.Environ() {
			if eq := strings.IndexByte(kv, '='); eq > 0 {
				env[kv[:eq]] = kv[eq+1:]
			}
		}
	} else {
		for k, v := range base {
			env[k] = v
		}
	}
	env["QG_OAUTH_ALLOW_PRESETS"] = "1"
	return env
}

type providerPreset struct {
	ClientID                    string
	ClientSecret                string
	AuthorizationEndpoint       string
	TokenEndpoint               string
	DeviceAuthorizationEndpoint string
	IssuerURL                   string
	Scopes                      []string
	Flow                        Flow
	ExtraAuthParams             map[string]string
	Redirect                    LoopbackRedirect
}

var builtinOAuthPresets = map[string]providerPreset{
	"huggingface": {
		AuthorizationEndpoint:       "https://huggingface.co/oauth/authorize",
		TokenEndpoint:               "https://huggingface.co/oauth/token",
		DeviceAuthorizationEndpoint: "https://huggingface.co/oauth/device",
		IssuerURL:                   "https://huggingface.co",
		Scopes:                      []string{"openid", "profile", "email", "inference-api"},
		Flow:                        FlowDevice,
	},
}

func lookupOAuthPreset(name string) (providerPreset, bool) {
	preset, ok := builtinOAuthPresets[strings.ToLower(strings.TrimSpace(name))]
	return preset, ok
}

func presetsAllowed(env map[string]string) bool {
	return envbool.Parse(envstr.Value(env, "QG_OAUTH_ALLOW_PRESETS"), false)
}

func scopesOrPreset(envScopes string, preset []string) []string {
	if fields := strings.Fields(envScopes); len(fields) > 0 {
		return fields
	}
	return append([]string(nil), preset...)
}
