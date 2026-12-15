package oauth

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
)

type Flow string

const (
	FlowLoopback Flow = "loopback"
	FlowDevice   Flow = "device"
)

var providerNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func ValidateProviderName(name string) error {
	if !providerNamePattern.MatchString(name) {
		return fmt.Errorf("oauth: invalid provider name %q", name)
	}
	return nil
}

type Registry struct{}

func NewRegistry() *Registry { return &Registry{} }

func envKey(name, suffix string) string {
	up := strings.ToUpper(name)
	up = strings.NewReplacer("-", "_", ".", "_").Replace(up)
	return "QG_OAUTH_" + up + "_" + suffix
}

func (r *Registry) ResolveConfig(name string, env map[string]string) (Config, Flow, error) {
	if err := ValidateProviderName(name); err != nil {
		return Config{}, "", err
	}
	cfg := Config{
		ClientID:                    strings.TrimSpace(envstr.Value(env, envKey(name, "CLIENT_ID"))),
		ClientSecret:                strings.TrimSpace(envstr.Value(env, envKey(name, "CLIENT_SECRET"))),
		AuthorizationEndpoint:       strings.TrimSpace(envstr.Value(env, envKey(name, "AUTHORIZE_URL"))),
		TokenEndpoint:               strings.TrimSpace(envstr.Value(env, envKey(name, "TOKEN_URL"))),
		DeviceAuthorizationEndpoint: strings.TrimSpace(envstr.Value(env, envKey(name, "DEVICE_URL"))),
		IssuerURL:                   strings.TrimSpace(envstr.Value(env, envKey(name, "ISSUER_URL"))),
		Scopes:                      strings.Fields(envstr.Value(env, envKey(name, "SCOPES"))),
	}
	if cfg.ClientID == "" {
		return Config{}, "", fmt.Errorf("oauth: provider %q is not configured; set %s (and its endpoints or an issuer)", name, envKey(name, "CLIENT_ID"))
	}
	var flow Flow
	switch strings.ToLower(strings.TrimSpace(envstr.Value(env, envKey(name, "FLOW")))) {
	case "":
		flow = FlowLoopback
	case string(FlowLoopback):
		flow = FlowLoopback
	case string(FlowDevice):
		flow = FlowDevice
	default:
		return Config{}, "", fmt.Errorf("oauth: provider %q has invalid %s (want loopback or device)", name, envKey(name, "FLOW"))
	}
	if cfg.IssuerURL == "" && cfg.TokenEndpoint == "" {
		return Config{}, "", fmt.Errorf("oauth: provider %q needs %s or %s", name, envKey(name, "TOKEN_URL"), envKey(name, "ISSUER_URL"))
	}
	for _, ep := range []string{cfg.TokenEndpoint, cfg.AuthorizationEndpoint, cfg.DeviceAuthorizationEndpoint, cfg.IssuerURL} {
		if ep == "" {
			continue
		}
		if err := validateTokenEndpoint(ep); err != nil {
			return Config{}, "", err
		}
	}
	return cfg, flow, nil
}
