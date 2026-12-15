package providerhealth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

func agentProfile() config.ProviderProfile {
	return config.ProviderProfile{
		Name: "g", CatalogID: "gemini-agent", ProviderKind: config.ProviderKindACPAgent,
		AuthMethod: config.AuthMethodAgent, Model: "default",
	}
}

func installed(string) (string, error)    { return "/usr/bin/gemini", nil }
func notInstalled(string) (string, error) { return "", errors.New("not found") }

func neverProbed(t *testing.T) func(context.Context, acpagent.Options, string) (acpagent.ProbeResult, error) {
	return func(context.Context, acpagent.Options, string) (acpagent.ProbeResult, error) {
		t.Error("the client was started without a connectivity check")
		return acpagent.ProbeResult{}, nil
	}
}

func TestAnOfficialClientNeedsNoCredentialAndIsNotStartedWithoutConnectivity(t *testing.T) {
	result := Probe(context.Background(), Options{Profile: agentProfile(), LookPath: installed, AgentProbe: neverProbed(t)})
	if result.Status != StatusPass {
		t.Fatalf("result = %+v", result)
	}
	auth := result.Check("provider.auth")
	if auth == nil || auth.Status != StatusPass || !strings.Contains(auth.Message, "qg holds no credential") {
		t.Fatalf("auth check = %+v", auth)
	}
	if result.Check("provider.connectivity") != nil {
		t.Fatalf("connectivity was checked without being asked: %+v", result.Checks)
	}
}

func TestAMissingOfficialClientFailsWithTheInstallHint(t *testing.T) {
	result := Probe(context.Background(), Options{Profile: agentProfile(), LookPath: notInstalled, AgentProbe: neverProbed(t), Connectivity: true})
	auth := result.Check("provider.auth")
	if result.Status != StatusFail || auth == nil || auth.Category != CategoryConfig || !strings.Contains(auth.Message, "npm install") {
		t.Fatalf("result = %+v", result)
	}
}

func TestConnectivityStartsTheClientAndReportsALoginItNeeds(t *testing.T) {
	var probed acpagent.Options
	signedIn := Probe(context.Background(), Options{
		Profile: agentProfile(), LookPath: installed, Connectivity: true,
		AgentProbe: func(_ context.Context, options acpagent.Options, _ string) (acpagent.ProbeResult, error) {
			probed = options
			return acpagent.ProbeResult{}, nil
		},
	})
	if signedIn.Status != StatusPass || probed.Command != "gemini" {
		t.Fatalf("signed-in client: %+v (probed %+v)", signedIn, probed)
	}

	loginErr := &acpagent.LoginRequiredError{Spec: acpagent.Spec{Name: "Gemini", LoginHint: "sign in with gemini"}}
	signedOut := Probe(context.Background(), Options{
		Profile: agentProfile(), LookPath: installed, Connectivity: true,
		AgentProbe: func(context.Context, acpagent.Options, string) (acpagent.ProbeResult, error) {
			return acpagent.ProbeResult{}, loginErr
		},
	})
	connectivity := signedOut.Check("provider.connectivity")
	if signedOut.Status != StatusFail || connectivity == nil || connectivity.Category != CategoryAuth || !strings.Contains(connectivity.Message, "sign in with gemini") {
		t.Fatalf("signed-out client: %+v", signedOut)
	}

	slow := Probe(context.Background(), Options{
		Profile: agentProfile(), LookPath: installed, Connectivity: true,
		AgentProbe: func(context.Context, acpagent.Options, string) (acpagent.ProbeResult, error) {
			return acpagent.ProbeResult{}, context.DeadlineExceeded
		},
	})
	if timeout := slow.Check("provider.connectivity"); timeout == nil || timeout.Category != CategoryTimeout {
		t.Fatalf("slow client: %+v", slow)
	}
}
