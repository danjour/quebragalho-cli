package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type scriptedExecProvider struct {
	replies  []string
	requests []qgruntime.CompletionRequest
}

func (p *scriptedExecProvider) Name() string {
	return "scripted"
}

func (p *scriptedExecProvider) StreamCompletion(_ context.Context, req qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	idx := len(p.requests)
	p.requests = append(p.requests, req)
	reply := ""
	if idx < len(p.replies) {
		reply = p.replies[idx]
	} else if len(p.replies) > 0 {
		reply = p.replies[len(p.replies)-1]
	}
	ch := make(chan qgruntime.StreamEvent, 2)
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: reply}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

func TestParseExecArgsJSONSchemaFlags(t *testing.T) {
	opts, help, err := parseExecArgs([]string{"--json-schema", `{"type":"object"}`, "hello"})
	if err != nil || help {
		t.Fatalf("unexpected parse result: help=%v err=%v", help, err)
	}
	if opts.jsonSchema != `{"type":"object"}` {
		t.Fatalf("got jsonSchema=%q", opts.jsonSchema)
	}

	opts, help, err = parseExecArgs([]string{`--json-schema={"type":"string"}`, "hello"})
	if err != nil || help {
		t.Fatalf("unexpected inline parse result: help=%v err=%v", help, err)
	}
	if opts.jsonSchema != `{"type":"string"}` {
		t.Fatalf("got jsonSchema=%q", opts.jsonSchema)
	}

	opts, help, err = parseExecArgs([]string{"--json-schema-file", "schema.json", "hello"})
	if err != nil || help {
		t.Fatalf("unexpected file parse result: help=%v err=%v", help, err)
	}
	if opts.jsonSchemaFile != "schema.json" {
		t.Fatalf("got jsonSchemaFile=%q", opts.jsonSchemaFile)
	}

	opts, help, err = parseExecArgs([]string{"--json-schema-file=schema.json", "hello"})
	if err != nil || help {
		t.Fatalf("unexpected inline file parse result: help=%v err=%v", help, err)
	}
	if opts.jsonSchemaFile != "schema.json" {
		t.Fatalf("got jsonSchemaFile=%q", opts.jsonSchemaFile)
	}

	if _, _, err := parseExecArgs([]string{"--json-schema", `{"type":"object"}`, "--json-schema-file", "schema.json", "hello"}); err == nil {
		t.Fatal("expected mutually exclusive error")
	}
	for _, flag := range []string{`--json-schema={"type":"object"}`, "--json-schema-file=schema.json"} {
		if _, _, err := parseExecArgs([]string{"--use-spec", flag, "hello"}); err == nil || !strings.Contains(err.Error(), "--use-spec") {
			t.Fatalf("--use-spec with %s: err = %v, want usage error", flag, err)
		}
	}
	if _, _, err := parseExecArgs([]string{"--json-schema=", "hello"}); err == nil {
		t.Fatal("expected empty inline --json-schema error")
	}
	if _, _, err := parseExecArgs([]string{"--json-schema-file=", "hello"}); err == nil {
		t.Fatal("expected empty inline --json-schema-file error")
	}
}

func TestRunExecJSONSchemaValidationErrorsBeforeProvider(t *testing.T) {
	cwd := t.TempDir()
	badFile := filepath.Join(cwd, "bad.json")
	if err := os.WriteFile(badFile, []byte(`{"type":"not-a-type"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "invalid_inline_json",
			args: []string{"exec", "--json-schema", "{bad", "hello"},
			want: "invalid --json-schema",
		},
		{
			name: "invalid_inline_schema_type",
			args: []string{"exec", "--json-schema", `{"type":"bogus"}`, "hello"},
			want: "invalid --json-schema",
		},
		{
			name: "missing_schema_file",
			args: []string{"exec", "--json-schema-file", "missing.json", "hello"},
			want: "json schema file not found",
		},
		{
			name: "invalid_schema_file",
			args: []string{"exec", "--json-schema-file", "bad.json", "hello"},
			want: "invalid --json-schema-file",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			providerCalled := false
			code := runWithDeps(tc.args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
					return execResolvedConfig(), nil
				},
				newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
					providerCalled = true
					return nil, errors.New("should not be called")
				},
				selectSandboxBackend: availableSandboxBackendStub,
			})
			if code != exitUsage {
				t.Fatalf("expected exit code %d, got %d (stderr=%q)", exitUsage, code, stderr.String())
			}
			if providerCalled {
				t.Fatal("provider should not be constructed when schema is invalid")
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}

func TestRunExecJSONSchemaEndToEndPassAndRetry(t *testing.T) {
	isolateCLIUserState(t)
	cwd := t.TempDir()
	schema := `{"type":"object","properties":{"status":{"type":"string"},"count":{"type":"integer"}},"required":["status","count"],"additionalProperties":false}`
	provider := &scriptedExecProvider{
		replies: []string{
			`{"status":"ok","count":"wrong"}`,
			"```json\n{\"status\":\"ok\",\"count\":3}\n```",
		},
	}

	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--json-schema", schema, "return status"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			cfg := execResolvedConfig()
			cfg.MaxTurns = 6
			return cfg, nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return provider, nil
		},
		selectSandboxBackend: availableSandboxBackendStub,
	})
	if code != exitSuccess {
		t.Fatalf("expected exit %d, got %d (stderr=%q)", exitSuccess, code, stderr.String())
	}
	got := strings.TrimSpace(stdout.String())
	if got != `{"status":"ok","count":3}` {
		t.Fatalf("expected clean normalized JSON on stdout, got %q", got)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("stdout is not valid JSON: %v (%q)", err, got)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("expected 2 provider calls (1 initial + 1 retry), got %d", len(provider.requests))
	}
}

func TestRunExecJSONSchemaFileAndJSONOutput(t *testing.T) {
	isolateCLIUserState(t)
	cwd := t.TempDir()
	schemaPath := filepath.Join(cwd, "out.schema.json")
	if err := os.WriteFile(schemaPath, []byte(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := &scriptedExecProvider{replies: []string{`{"ok":true}`}}

	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "-o", "json", "--json-schema-file", "out.schema.json", "check"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			cfg := execResolvedConfig()
			cfg.MaxTurns = 4
			return cfg, nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return provider, nil
		},
		selectSandboxBackend: availableSandboxBackendStub,
	})
	if code != exitSuccess {
		t.Fatalf("expected exit %d, got %d (stderr=%q)", exitSuccess, code, stderr.String())
	}
	events := decodeJSONLines(t, stdout.String())
	final := findJSONEvent(t, events, "final")
	if final["text"] != `{"ok":true}` {
		t.Fatalf("unexpected final event: %#v", final)
	}
}

func TestRunExecJSONSchemaExhaustedRetriesExitsIncomplete(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			isolateCLIUserState(t)
			cwd := t.TempDir()
			schema := `{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`
			provider := &scriptedExecProvider{
				replies: []string{`not json`, `{"ok":"nope"}`, `{"ok":123}`},
			}

			var stdout, stderr bytes.Buffer
			code := runWithDeps([]string{"exec", "-o", format, "--json-schema", schema, "check"}, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
					cfg := execResolvedConfig()
					cfg.MaxTurns = 6
					return cfg, nil
				},
				newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
					return provider, nil
				},
				selectSandboxBackend: availableSandboxBackendStub,
			})
			if code != exitIncomplete {
				t.Fatalf("expected exitIncomplete (%d), got %d (stdout=%q stderr=%q)", exitIncomplete, code, stdout.String(), stderr.String())
			}
			if format == "json" {
				events := decodeJSONLines(t, stdout.String())
				errEvent := findJSONEvent(t, events, "error")
				if errEvent["code"] != "incomplete" || !strings.Contains(errEvent["message"].(string), "output did not match json schema") {
					t.Fatalf("unexpected error event: %#v", errEvent)
				}
				doneEvent := findJSONEvent(t, events, "done")
				if int(doneEvent["exit_code"].(float64)) != exitIncomplete {
					t.Fatalf("unexpected done event: %#v", doneEvent)
				}
			} else {
				if !strings.Contains(stderr.String(), "output did not match json schema") {
					t.Fatalf("expected schema error on stderr, got %q", stderr.String())
				}
				if stdout.Len() != 0 {
					t.Fatalf("rejected answer reached stdout: %q", stdout.String())
				}
			}
		})
	}
}

func TestExecCompletionsAndHelpIncludeJSONSchemaFlags(t *testing.T) {
	contexts := completionContexts(completionRoot)
	var execCandidates []string
	for _, ctx := range contexts {
		if ctx.path == "exec" {
			execCandidates = ctx.candidates
			break
		}
	}
	for _, flag := range []string{"--json-schema", "--json-schema-file"} {
		if !slices.Contains(execCandidates, flag) {
			t.Fatalf("expected exec completions to include %q, got %v", flag, execCandidates)
		}
	}

	prev := i18n.Language()
	defer i18n.SetLanguage(prev)
	for _, loc := range []i18n.Lang{i18n.PTBR, i18n.EN, i18n.JA, i18n.KO, i18n.ZHCN} {
		i18n.SetLanguage(loc)
		text := i18n.T(i18n.CLIHelpExec)
		for _, want := range []string{"--json-schema", "--json-schema-file"} {
			if !strings.Contains(text, want) {
				t.Fatalf("locale %s CLIHelpExec missing %q", loc, want)
			}
		}
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			if !strings.Contains(line, "--json-schema") {
				continue
			}
			if w := lipgloss.Width(line); w > 80 {
				t.Fatalf("locale %s CLIHelpExec line exceeds 80 cells (%d): %q", loc, w, line)
			}
			for j := i + 1; j < len(lines) && strings.HasPrefix(lines[j], "                                     "); j++ {
				if w := lipgloss.Width(lines[j]); w > 80 {
					t.Fatalf("locale %s CLIHelpExec continuation line exceeds 80 cells (%d): %q", loc, w, lines[j])
				}
			}
		}
	}
}
