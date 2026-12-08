package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestRunExecHeadlessWithoutFlagNeverConsultsJudge(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	cwd := t.TempDir()
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := runWithDeps([]string{"exec", "--permission-mode", "ask", "--output-format", "stream-json", "run echo"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) {
			return cwd, nil
		},
		resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
			resolved := execResolvedConfig()
			resolved.Sandbox.DecisionModel = "jev-1.14"
			resolved.Sandbox.Enabled = sandboxDisabled()
			qg := config.ProviderProfile{Name: "qg", CatalogID: "qg", APIKey: "test-key"}
			resolved.Providers = append(resolved.Providers, qg)
			return resolved, nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return toolCallingExecProvider{
				toolCallID: "call_shell",
				toolName:   "exec_command",
				arguments:  `{"command":"echo hi"}`,
				answer:     "shell done",
			}, nil
		},
	})

	output := stdout.String()
	if strings.Contains(output, "judgeNote") || strings.Contains(output, "judgeModel") || strings.Contains(output, "judge_note") {
		t.Fatalf("judge artifacts in output without the flag: %s", output)
	}
	if strings.Contains(output, "liberado pelo juiz") {
		t.Fatalf("judge approval text without the flag: %s", output)
	}
	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr = %q stdout = %q", exitCode, stderr.String(), output)
	}
}

func sandboxDisabled() *bool {
	disabled := false
	return &disabled
}

func TestRunExecHeadlessWithoutFlagToolDoesNotExecute(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	cwd := t.TempDir()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	target := filepath.Join(cwd, "proof.txt")

	exitCode := runWithDeps([]string{"exec", "--permission-mode", "ask", "write the file"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) {
			return cwd, nil
		},
		resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
			resolved := execResolvedConfig()
			resolved.Sandbox.DecisionModel = "jev-1.14"
			resolved.Sandbox.Enabled = sandboxDisabled()
			qg := config.ProviderProfile{Name: "qg", CatalogID: "qg", APIKey: "test-key"}
			resolved.Providers = append(resolved.Providers, qg)
			return resolved, nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return toolCallingExecProvider{
				toolCallID: "call_write",
				toolName:   "exec_command",
				arguments:  `{"command":"touch proof.txt"}`,
				answer:     "write done",
			}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d stderr = %q", exitCode, stderr.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("command executed without approval: err = %v", err)
	}
	if strings.Contains(stderr.String(), "[juiz]") {
		t.Fatalf("judge line in human output without the flag: %q", stderr.String())
	}
}

func TestRunExecStreamParityWithoutFlag(t *testing.T) {
	t.Setenv("QG_API_KEY", "test-key")
	runOnce := func(decisionModel string) string {
		cwd := t.TempDir()
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := runWithDeps([]string{"exec", "--permission-mode", "ask", "--output-format", "stream-json", "run echo"}, &stdout, &stderr, appDeps{
			getwd: func() (string, error) {
				return cwd, nil
			},
			resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
				resolved := execResolvedConfig()
				resolved.Sandbox.DecisionModel = decisionModel
				resolved.Sandbox.Enabled = sandboxDisabled()
				qg := config.ProviderProfile{Name: "qg", CatalogID: "qg", APIKey: "test-key"}
				resolved.Providers = append(resolved.Providers, qg)
				return resolved, nil
			},
			newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
				return toolCallingExecProvider{
					toolCallID: "call_shell",
					toolName:   "exec_command",
					arguments:  `{"command":"echo hi"}`,
					answer:     "shell done",
				}, nil
			},
		})
		if exitCode != exitSuccess {
			t.Fatalf("exit = %d stderr = %q", exitCode, stderr.String())
		}
		return stdout.String()
	}

	withModel := runOnce("jev-1.14")
	withoutModel := runOnce("")
	for _, output := range []string{withModel, withoutModel} {
		for _, artifact := range []string{"judgeNote", "judgeModel", "judgeProbability", "judge_note", "judge_model", "liberado pelo juiz"} {
			if strings.Contains(output, artifact) {
				t.Fatalf("judge artifact %q in output: %s", artifact, output)
			}
		}
	}
	strip := func(output string) string {
		events := decodeJSONLines(t, output)
		out := make([]map[string]any, 0, len(events))
		for _, event := range events {
			delete(event, "runId")
			delete(event, "sessionId")
			delete(event, "id")
			delete(event, "cwd")
			out = append(out, event)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(raw)
	}
	if strip(withModel) != strip(withoutModel) {
		t.Fatalf("stream differs between configured and disabled judge without the flag:\n%s\n%s", strip(withModel), strip(withoutModel))
	}
}
