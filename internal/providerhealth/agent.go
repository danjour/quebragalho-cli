package providerhealth

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

// agentTimeout covers starting an official client, which is usually a Node
// program that takes a few seconds to come up.
const agentTimeout = 30 * time.Second

// agentChecks health-checks a provider that signs in through an official
// client. There is no endpoint or key: the checks are that the client is
// installed and, with Connectivity, that it starts and is signed in.
func agentChecks(ctx context.Context, profile config.ProviderProfile, options Options) []Check {
	descriptor, ok := providercatalog.Get(profile.CatalogID)
	if !ok || descriptor.Agent == nil {
		return []Check{check("provider.auth", "Provider auth", StatusFail, CategoryConfig,
			fmt.Sprintf("Provider %s signs in through an official client, but %q is not one.", providerName(profile), profile.CatalogID), nil, profile)}
	}
	spec, err := acpagent.SpecFor(descriptor, profile.AgentAuthMethod)
	if err != nil {
		return []Check{check("provider.auth", "Provider auth", StatusFail, CategoryConfig, err.Error(), nil, profile)}
	}
	lookPath := options.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	details := map[string]any{"officialClient": descriptor.Name, "command": spec.Command}
	if _, err := lookPath(spec.Command); err != nil {
		return []Check{check("provider.auth", "Provider auth", StatusFail, CategoryConfig,
			fmt.Sprintf("%s is not installed: the command %q was not found. To install it: %s.", descriptor.Name, spec.Command, spec.InstallHint), details, profile)}
	}
	checks := []Check{check("provider.auth", "Provider auth", StatusPass, CategoryAuth,
		fmt.Sprintf("Provider %s signs in through %s; qg holds no credential for it.", providerName(profile), descriptor.Name), details, profile)}
	if !options.Connectivity {
		return checks
	}

	timeout := options.Timeout
	if timeout <= 0 {
		timeout = agentTimeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	probe := options.AgentProbe
	if probe == nil {
		probe = acpagent.Probe
	}
	if _, err := probe(probeCtx, acpagent.Options{Spec: spec, LookPath: lookPath, Account: profile.Account}, spec.AuthMethod); err != nil {
		return append(checks, agentProbeFailure(err, descriptor.Name, details, profile))
	}
	return append(checks, check("provider.connectivity", "Provider connectivity", StatusPass, CategoryConnectivity,
		fmt.Sprintf("%s started and is signed in.", descriptor.Name), details, profile))
}

func agentProbeFailure(err error, name string, details map[string]any, profile config.ProviderProfile) Check {
	var login *acpagent.LoginRequiredError
	switch {
	case errors.As(err, &login):
		return check("provider.connectivity", "Provider connectivity", StatusFail, CategoryAuth, err.Error(), details, profile)
	case errors.Is(err, context.DeadlineExceeded):
		return check("provider.connectivity", "Provider connectivity", StatusFail, CategoryTimeout,
			fmt.Sprintf("%s did not answer in time.", name), details, profile)
	default:
		return check("provider.connectivity", "Provider connectivity", StatusFail, CategoryConnectivity, err.Error(), details, profile)
	}
}
