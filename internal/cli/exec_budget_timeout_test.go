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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
)

func TestParseExecTimeoutAndBudgetFlags(t *testing.T) {
	validCases := []struct {
		name        string
		args        []string
		wantTimeout time.Duration
		wantUSD     float64
		wantBRL     float64
	}{
		{
			name:        "timeout seconds",
			args:        []string{"--timeout", "30s", "hello"},
			wantTimeout: 30 * time.Second,
		},
		{
			name:        "timeout minutes",
			args:        []string{"--timeout=2m", "hello"},
			wantTimeout: 2 * time.Minute,
		},
		{
			name:        "timeout hours and minutes",
			args:        []string{"--timeout", "1h30m", "hello"},
			wantTimeout: 90 * time.Minute,
		},
		{
			name:        "timeout days",
			args:        []string{"--timeout", "1d", "hello"},
			wantTimeout: 24 * time.Hour,
		},
		{
			name:        "timeout compound days",
			args:        []string{"--timeout=2d12h", "hello"},
			wantTimeout: 60 * time.Hour,
		},
		{
			name:    "budget usd space",
			args:    []string{"--max-budget-usd", "0.50", "hello"},
			wantUSD: 0.50,
		},
		{
			name:    "budget usd inline",
			args:    []string{"--max-budget-usd=1.25", "hello"},
			wantUSD: 1.25,
		},
		{
			name:    "budget brl space",
			args:    []string{"--max-budget-brl", "5.5", "hello"},
			wantBRL: 5.5,
		},
		{
			name:    "budget brl inline",
			args:    []string{"--max-budget-brl=10", "hello"},
			wantBRL: 10,
		},
		{
			name:        "all flags combined",
			args:        []string{"--timeout", "45s", "--max-budget-usd=2.5", "--max-budget-brl", "12.5", "hello"},
			wantTimeout: 45 * time.Second,
			wantUSD:     2.5,
			wantBRL:     12.5,
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			opts, help, err := parseExecArgs(tc.args)
			if err != nil {
				t.Fatalf("parseExecArgs(%v) unexpected error: %v", tc.args, err)
			}
			if help {
				t.Fatalf("parseExecArgs(%v) help = true, want false", tc.args)
			}
			if opts.timeout != tc.wantTimeout {
				t.Fatalf("timeout = %v, want %v", opts.timeout, tc.wantTimeout)
			}
			if opts.maxBudgetUSD != tc.wantUSD {
				t.Fatalf("maxBudgetUSD = %v, want %v", opts.maxBudgetUSD, tc.wantUSD)
			}
			if opts.maxBudgetBRL != tc.wantBRL {
				t.Fatalf("maxBudgetBRL = %v, want %v", opts.maxBudgetBRL, tc.wantBRL)
			}
		})
	}

	invalidCases := []struct {
		name string
		args []string
		want string
	}{
		{name: "timeout zero", args: []string{"--timeout", "0", "hello"}, want: "invalid --timeout"},
		{name: "timeout zero seconds", args: []string{"--timeout=0s", "hello"}, want: "invalid --timeout"},
		{name: "timeout negative", args: []string{"--timeout", "-5s", "hello"}, want: "invalid --timeout"},
		{name: "timeout negative inline", args: []string{"--timeout=-5s", "hello"}, want: "invalid --timeout"},
		{name: "timeout negative days", args: []string{"--timeout=-1d", "hello"}, want: "invalid --timeout"},
		{name: "timeout invalid text", args: []string{"--timeout", "abc", "hello"}, want: "invalid --timeout"},
		{name: "timeout missing value", args: []string{"--timeout"}, want: "--timeout requires a value"},
		{name: "timeout inline empty", args: []string{"--timeout=", "hello"}, want: "--timeout requires a value"},
		{name: "timeout followed by flag", args: []string{"--timeout", "--model", "m", "hello"}, want: "--timeout requires a value"},
		{name: "usd zero", args: []string{"--max-budget-usd", "0", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd negative", args: []string{"--max-budget-usd", "-1", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd nan", args: []string{"--max-budget-usd", "NaN", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd inf", args: []string{"--max-budget-usd=Inf", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd neg inf", args: []string{"--max-budget-usd", "-Inf", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd invalid text", args: []string{"--max-budget-usd", "abc", "hello"}, want: "invalid --max-budget-usd"},
		{name: "usd missing value", args: []string{"--max-budget-usd"}, want: "--max-budget-usd requires a value"},
		{name: "usd inline empty", args: []string{"--max-budget-usd=", "hello"}, want: "--max-budget-usd requires a value"},
		{name: "brl zero", args: []string{"--max-budget-brl", "0", "hello"}, want: "invalid --max-budget-brl"},
		{name: "brl negative", args: []string{"--max-budget-brl=-1", "hello"}, want: "invalid --max-budget-brl"},
		{name: "brl nan", args: []string{"--max-budget-brl=NaN", "hello"}, want: "invalid --max-budget-brl"},
		{name: "brl invalid text", args: []string{"--max-budget-brl", "abc", "hello"}, want: "invalid --max-budget-brl"},
		{name: "brl missing value", args: []string{"--max-budget-brl"}, want: "--max-budget-brl requires a value"},
		{name: "brl inline empty", args: []string{"--max-budget-brl=", "hello"}, want: "--max-budget-brl requires a value"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := parseExecArgs(tc.args)
			if err == nil {
				t.Fatalf("parseExecArgs(%v) succeeded, want error containing %q", tc.args, tc.want)
			}
			var usageErr execUsageError
			if !errors.As(err, &usageErr) {
				t.Fatalf("parseExecArgs(%v) error type = %T, want execUsageError", tc.args, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseExecArgs(%v) error = %q, want substring %q", tc.args, err.Error(), tc.want)
			}
		})
	}
}

type blockingTimeoutProvider struct{}

func (blockingTimeoutProvider) StreamCompletion(ctx context.Context, _ qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	ch := make(chan qgruntime.StreamEvent)
	go func() {
		defer close(ch)
		<-ctx.Done()
	}()
	return ch, nil
}

func TestRunExecTimeoutStopsAndReturnsIncomplete(t *testing.T) {
	for _, format := range []string{"text", "json", "stream-json"} {
		t.Run(format, func(t *testing.T) {
			cwd := t.TempDir()
			t.Setenv("XDG_DATA_HOME", t.TempDir())

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			start := time.Now()
			code := runWithDeps([]string{
				"exec",
				"--timeout", "80ms",
				"--output-format", format,
				"do something slow",
			}, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
					return execResolvedConfig(), nil
				},
				newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
					return blockingTimeoutProvider{}, nil
				},
			})
			elapsed := time.Since(start)

			if code != exitIncomplete {
				t.Fatalf("exitCode = %d, want %d (stdout=%q stderr=%q)", code, exitIncomplete, stdout.String(), stderr.String())
			}
			if elapsed > 5*time.Second {
				t.Fatalf("timeout took too long: %v", elapsed)
			}

			switch format {
			case "text":
				if !strings.Contains(stderr.String(), "Execution timed out after 80ms") {
					t.Fatalf("stderr = %q, want timeout message", stderr.String())
				}
			case "json":
				lines := budgetTestLines(stdout.String())
				foundError := false
				foundDone := false
				for _, line := range lines {
					var payload map[string]any
					if err := json.Unmarshal([]byte(line), &payload); err != nil {
						t.Fatalf("decode json line %q: %v", line, err)
					}
					if payload["type"] == "error" && payload["code"] == "timeout" && strings.Contains(payload["message"].(string), "Execution timed out after 80ms") {
						foundError = true
					}
					if payload["type"] == "done" && int(payload["exit_code"].(float64)) == exitIncomplete {
						foundDone = true
					}
				}
				if !foundError || !foundDone {
					t.Fatalf("expected timeout error and done(4) in json output, got:\n%s", stdout.String())
				}
			case "stream-json":
				lines := budgetTestLines(stdout.String())
				foundError := false
				foundEnd := false
				for _, line := range lines {
					var ev streamjson.Event
					if err := json.Unmarshal([]byte(line), &ev); err != nil {
						t.Fatalf("decode stream-json line %q: %v", line, err)
					}
					if ev.Type == streamjson.EventError && ev.Code == "timeout" && strings.Contains(ev.Message, "Execution timed out after 80ms") {
						foundError = true
					}
					if ev.Type == streamjson.EventRunEnd && ev.Status == "incomplete" && ev.ExitCode != nil && *ev.ExitCode == exitIncomplete {
						foundEnd = true
					}
				}
				if !foundError || !foundEnd {
					t.Fatalf("expected timeout error and run_end(incomplete, 4) in stream-json output, got:\n%s", stdout.String())
				}
			}
		})
	}
}

type multiTurnBudgetProvider struct {
	turns        *atomic.Int32
	usagePerTurn qgruntime.Usage
}

func (p multiTurnBudgetProvider) StreamCompletion(ctx context.Context, _ qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	turn := p.turns.Add(1)
	ch := make(chan qgruntime.StreamEvent, 8)
	callID := "call_" + string(rune('0'+turn))
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallStart, ToolCallID: callID, ToolName: "list_files"}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallDelta, ToolCallID: callID, ArgumentsFragment: `{}`}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventToolCallEnd, ToolCallID: callID}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventUsage, Usage: p.usagePerTurn}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

func TestRunExecMaxBudgetUSDStopsMultiTurnRun(t *testing.T) {
	for _, format := range []string{"text", "json", "stream-json"} {
		t.Run(format, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.WriteFile(filepath.Join(cwd, "note.txt"), []byte("ok"), 0o644); err != nil {
				t.Fatalf("write test file: %v", err)
			}
			t.Setenv("XDG_DATA_HOME", t.TempDir())

			var turns atomic.Int32
			provider := multiTurnBudgetProvider{
				turns: &turns,
				usagePerTurn: qgruntime.Usage{
					InputTokens:      100_000,
					PromptTokens:     100_000,
					OutputTokens:     10_000,
					CompletionTokens: 10_000,
				},
			}

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			code := runWithDeps([]string{
				"exec",
				"--max-turns", "5",
				"--max-budget-usd", "0.50",
				"--output-format", format,
				"inspect workspace",
			}, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
					cfg := execResolvedConfig()
					cfg.MaxTurns = overrides.MaxTurns
					cfg.Provider.CatalogID = "openai"
					cfg.Provider.Model = "muse-wonder"
					return cfg, nil
				},
				newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
					return provider, nil
				},
			})

			if code != exitIncomplete {
				t.Fatalf("exitCode = %d, want %d (stdout=%q stderr=%q)", code, exitIncomplete, stdout.String(), stderr.String())
			}
			if got := turns.Load(); got != 2 {
				t.Fatalf("provider turns = %d, want 2 (turn 1 = $0.36 < $0.50, turn 2 = $0.72 >= $0.50)", got)
			}

			switch format {
			case "text":
				if !strings.Contains(stderr.String(), "budget limit reached") || !strings.Contains(stderr.String(), "USD") {
					t.Fatalf("stderr = %q, want USD budget exceeded message", stderr.String())
				}
			case "json":
				lines := budgetTestLines(stdout.String())
				foundError := false
				foundDone := false
				for _, line := range lines {
					var payload map[string]any
					if err := json.Unmarshal([]byte(line), &payload); err != nil {
						t.Fatalf("decode json line %q: %v", line, err)
					}
					if payload["type"] == "error" && payload["code"] == "budget_exceeded" && strings.Contains(payload["message"].(string), "budget limit reached") {
						foundError = true
					}
					if payload["type"] == "done" && int(payload["exit_code"].(float64)) == exitIncomplete {
						foundDone = true
					}
				}
				if !foundError || !foundDone {
					t.Fatalf("expected budget_exceeded error and done(4) in json output, got:\n%s", stdout.String())
				}
			case "stream-json":
				lines := budgetTestLines(stdout.String())
				foundError := false
				foundEnd := false
				for _, line := range lines {
					var ev streamjson.Event
					if err := json.Unmarshal([]byte(line), &ev); err != nil {
						t.Fatalf("decode stream-json line %q: %v", line, err)
					}
					if ev.Type == streamjson.EventError && ev.Code == "budget_exceeded" && strings.Contains(ev.Message, "budget limit reached") {
						foundError = true
					}
					if ev.Type == streamjson.EventRunEnd && ev.Status == "incomplete" && ev.ExitCode != nil && *ev.ExitCode == exitIncomplete {
						foundEnd = true
					}
				}
				if !foundError || !foundEnd {
					t.Fatalf("expected budget_exceeded error and run_end(incomplete, 4) in stream-json output, got:\n%s", stdout.String())
				}
			}
		})
	}
}

func TestExecBudgetTrackerBRLEnforcementAndConcurrency(t *testing.T) {
	pricing := readyPricing(map[string]qgaccount.ModelInfo{
		"kimi-k3": {
			ID:         "kimi-k3",
			PricingBRL: qgaccount.ModelPricing{Currency: "BRL", Input: "2", Output: "10"},
			Pricing:    qgaccount.ModelPricing{Currency: "USD", Input: "0.4", Output: "2"},
		},
	})
	tracker := newExecBudgetTracker(0, 0.50, pricing)
	usage := agent.Usage{InputTokens: 100_000, PromptTokens: 100_000, OutputTokens: 10_000, CompletionTokens: 10_000}

	if err := tracker.record("kimi-k3", usage); err != nil {
		t.Fatalf("first record unexpected error: %v", err)
	}
	err := tracker.record("kimi-k3", usage)
	if err == nil {
		t.Fatal("second record expected BRL budgetExceededError, got nil")
	}
	var budgetErr budgetExceededError
	if !errors.As(err, &budgetErr) {
		t.Fatalf("error type = %T, want budgetExceededError", err)
	}
	if budgetErr.Currency != "BRL" || budgetErr.Limit != 0.50 || budgetErr.Spent < 0.5999 || budgetErr.Spent > 0.6001 {
		t.Fatalf("budgetErr = %+v, want BRL spent ~0.60 limit 0.50", budgetErr)
	}
	if !strings.Contains(budgetErr.Error(), "R$0.6000 BRL >= R$0.5000 BRL") {
		t.Fatalf("budgetErr.Error() = %q", budgetErr.Error())
	}

	concurrentTracker := newExecBudgetTracker(0, 10.0, pricing)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = concurrentTracker.record("kimi-k3", usage)
		}()
	}
	wg.Wait()
	if concurrentTracker.spentBRL < 2.39 || concurrentTracker.spentBRL > 2.41 {
		t.Fatalf("concurrent spentBRL = %v, want ~2.40", concurrentTracker.spentBRL)
	}
}

func TestStartExecBudgetPricingNonQGRegistryFallback(t *testing.T) {
	profile := config.ProviderProfile{
		Name:      "openai",
		CatalogID: "openai",
		Model:     "muse-wonder",
	}
	if pricing := startExecPricing(context.Background(), profile, nil); pricing != nil {
		t.Fatalf("startExecPricing for non-QG = %v, want nil", pricing)
	}
	budgetPricing := startExecBudgetPricing(context.Background(), profile, nil)
	if budgetPricing == nil {
		t.Fatal("startExecBudgetPricing for non-QG = nil, want static registry pricing")
	}
	brl, usd := budgetPricing.cost("muse-wonder", agent.Usage{InputTokens: 1_000_000, OutputTokens: 100_000})
	if brl != nil {
		t.Fatalf("non-QG brl = %v, want nil", *brl)
	}
	if usd == nil || *usd < 3.5999 || *usd > 3.6001 {
		t.Fatalf("non-QG muse-wonder usd = %v, want 3.60", usd)
	}
}

func TestExecBudgetTimeoutCompletionsAndHelpWidthAllLocales(t *testing.T) {
	var execFlags []string
	for _, child := range completionRoot.children {
		if slices.Contains(child.names, "exec") {
			execFlags = child.flags
			break
		}
	}
	for _, flag := range []string{"--timeout", "--max-budget-usd", "--max-budget-brl"} {
		if !slices.Contains(execFlags, flag) {
			t.Fatalf("exec completions missing %q", flag)
		}
	}

	previous := i18n.Language()
	defer i18n.SetLanguage(previous)
	for _, lang := range []i18n.Lang{i18n.PTBR, i18n.EN, i18n.JA, i18n.KO, i18n.ZHCN} {
		i18n.SetLanguage(lang)
		text := i18n.T(i18n.CLIHelpExec)
		for _, flag := range []string{"--timeout", "--max-budget-usd", "--max-budget-brl"} {
			if !strings.Contains(text, flag) {
				t.Fatalf("CLIHelpExec (%s) missing %q", lang, flag)
			}
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "--timeout") || strings.Contains(line, "--max-budget-usd") || strings.Contains(line, "--max-budget-brl") {
				if w := lipgloss.Width(line); w > 80 {
					t.Errorf("CLIHelpExec (%s) exceeds 80 cells (%d): %q", lang, w, line)
				}
			}
		}
	}
}

func budgetTestLines(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
