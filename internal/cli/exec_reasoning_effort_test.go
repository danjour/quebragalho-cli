package cli

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
)

const effortTestModels = `{"data":[
	{"id":"kimi-k3","capabilities":{"reasoning":true}},
	{"id":"glm-5.2","capabilities":{"reasoning":true}},
	{"id":"claude-opus-5.5","capabilities":{"reasoning":true}}
]}`

func TestRunExecSendsTheReasoningEffortThePolicyOffers(t *testing.T) {
	qg := config.ProviderProfile{Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "http://qg.test/v1", APIKey: "sk-test"}
	custom := config.ProviderProfile{Name: "local", ProviderKind: config.ProviderKindOpenAICompatible, BaseURL: "http://local.test/v1", APIKey: "sk-test"}
	cases := []struct {
		name       string
		profile    config.ProviderProfile
		model      string
		models     string
		args       []string
		want       string
		wantNotice string
	}{
		{"alias empty live offer", qg, "muse-spark", `{"data":[{"id":"muse-spark-1.3-contributor","reasoning_efforts":[]}]}`, []string{"-r", "high"}, "", "does not support reasoning effort"},
		{"low", qg, "kimi-k3", effortTestModels, []string{"-r", "low"}, "low", ""},
		{"max with -r", qg, "kimi-k3", effortTestModels, []string{"-r", "max"}, "max", ""},
		{"max with --reasoning-effort value", qg, "kimi-k3", effortTestModels, []string{"--reasoning-effort", "max"}, "max", ""},
		{"max with --reasoning-effort=value", qg, "kimi-k3", effortTestModels, []string{"--reasoning-effort=max"}, "max", ""},
		{"auto omits the field", qg, "glm-5.2", effortTestModels, []string{"-r", "auto"}, "", ""},
		{"none omits the field", qg, "kimi-k3", effortTestModels, []string{"-r", "none"}, "", ""},
		{"none with --reasoning-effort omits the field", qg, "glm-5.2", effortTestModels, []string{"--reasoning-effort", "NONE"}, "", ""},
		{"registry entry without reasoning", qg, "jev-1.13", effortTestModels, []string{"-r", "high"}, "", "does not support reasoning effort"},
		{"live-only id", qg, "claude-opus-5.5", effortTestModels, []string{"-r", "max"}, "max", ""},
		{"levels from the api", qg, "kimi-k3", `{"data":[{"id":"kimi-k3","capabilities":{"reasoning":true},"reasoning_efforts":["low","high"]}]}`, []string{"-r", "max"}, "low", `reasoning effort "max" is not supported by kimi-k3; using low instead`},
		{"api default replaces a level it does not offer", qg, "live-default", `{"data":[{"id":"live-default","reasoning":true,"reasoning_efforts":["low","high"],"default_reasoning_level":"high"}]}`, []string{"-r", "max"}, "high", `reasoning effort "max" is not supported by live-default; using high instead`},
		{"api default outside the offer falls back to the first level", qg, "live-default", `{"data":[{"id":"live-default","reasoning":true,"reasoning_efforts":["low","high"],"default_reasoning_level":"max"}]}`, []string{"-r", "medium"}, "low", "using low instead"},
		{"api says the model takes no level", qg, "kimi-k3", `{"data":[{"id":"kimi-k3","capabilities":{"reasoning":true},"reasoning_efforts":[]}]}`, []string{"-r", "max"}, "", "does not support reasoning effort"},
		{"api level the registry lacks", qg, "glm-5.2", `{"data":[{"id":"glm-5.2","capabilities":{"reasoning":true},"reasoning_efforts":["max"]}]}`, []string{"-r", "max"}, "max", ""},
		{"unlisted qg id with a name rule", qg, "deepseek-v4.1-flash-1214", effortTestModels, []string{"-r", "medium"}, "low", "using low instead"},
		{"other provider forwards an unknown model as-is", custom, "deepseek-local", "", []string{"-r", "medium"}, "medium", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := tc.profile
			profile.Model = tc.model
			transport, stderr, code := runExecThroughTransport(t, profile, tc.models, tc.args...)
			if code != exitSuccess {
				t.Fatalf("exit = %d, stderr %q", code, stderr)
			}
			bodies := transport.Bodies()
			if len(bodies) == 0 {
				t.Fatalf("no chat request reached the transport; stderr %q", stderr)
			}
			for _, body := range bodies {
				got, present := body["reasoning_effort"]
				t.Logf("reasoning_effort=%v present=%v", got, present)
				if tc.want == "" && present {
					t.Fatalf("reasoning_effort = %v, want the field omitted", got)
				}
				if tc.want != "" && got != tc.want {
					t.Fatalf("reasoning_effort = %v, want %q", got, tc.want)
				}
			}
			if tc.wantNotice == "" && strings.Contains(stderr, "reasoning effort") {
				t.Fatalf("unexpected effort notice %q", stderr)
			}
			if !strings.Contains(stderr, tc.wantNotice) {
				t.Fatalf("stderr %q, want notice %q", stderr, tc.wantNotice)
			}
		})
	}
}

func TestParseExecRejectsUnknownReasoningEffortInEverySpelling(t *testing.T) {
	for _, args := range [][]string{
		{"-r", "turbo", "hi"},
		{"--reasoning-effort", "turbo", "hi"},
		{"--reasoning-effort=turbo", "hi"},
	} {
		if _, _, err := parseExecArgs(args); err == nil || !strings.Contains(err.Error(), "turbo") {
			t.Fatalf("parseExecArgs(%q) error = %v, want it to reject turbo", args, err)
		}
	}
	for _, args := range [][]string{
		{"-r", "XHIGH", "hi"},
		{"--reasoning-effort", "max", "hi"},
		{"--reasoning-effort=auto", "hi"},
	} {
		if _, _, err := parseExecArgs(args); err != nil {
			t.Fatalf("parseExecArgs(%q) error = %v", args, err)
		}
	}
}

func runExecThroughTransport(t *testing.T, profile config.ProviderProfile, models string, args ...string) (*testutil.ChatTransport, string, int) {
	t.Helper()
	transport := &testutil.ChatTransport{Models: models}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runWithDeps(append([]string{"exec", "--cwd", cwd}, append(args, "hi")...), &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{ActiveProvider: profile.Name, Provider: profile, MaxTurns: 1}, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return providers.New(profile, providers.Options{HTTPClient: &http.Client{Transport: transport}})
		},
		selectSandboxBackend: availableSandboxBackendStub,
	})
	return transport, stderr.String(), code
}
