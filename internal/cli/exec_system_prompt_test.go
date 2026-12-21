package cli

import (
	"bytes"
	"context"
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

type captureSystemPromptProvider struct {
	systemPrompt string
}

func (p *captureSystemPromptProvider) StreamCompletion(ctx context.Context, request qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	for _, msg := range request.Messages {
		if msg.Role == qgruntime.MessageRoleSystem {
			p.systemPrompt = msg.Content
			break
		}
	}
	ch := make(chan qgruntime.StreamEvent, 2)
	select {
	case <-ctx.Done():
		close(ch)
		return ch, ctx.Err()
	case ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: "ok"}:
	}
	ch <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

func TestParseExecSystemPromptFlags(t *testing.T) {
	t.Run("space forms and repeatable append", func(t *testing.T) {
		opts, help, err := parseExecArgs([]string{
			"--system-prompt", "Be strict.",
			"--append-system-prompt", "Rule one.",
			"--append-system-prompt", "Rule two.",
			"--append-system-prompt-file", "a.txt",
			"--append-system-prompt-file", "b.txt",
			"hello",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if help {
			t.Fatal("expected help=false")
		}
		if opts.systemPrompt != "Be strict." {
			t.Fatalf("systemPrompt = %q, want %q", opts.systemPrompt, "Be strict.")
		}
		if !slices.Equal(opts.appendSystemPrompts, []string{"Rule one.", "Rule two."}) {
			t.Fatalf("appendSystemPrompts = %v", opts.appendSystemPrompts)
		}
		if !slices.Equal(opts.appendSystemPromptFiles, []string{"a.txt", "b.txt"}) {
			t.Fatalf("appendSystemPromptFiles = %v", opts.appendSystemPromptFiles)
		}
	})

	t.Run("inline equals forms", func(t *testing.T) {
		opts, help, err := parseExecArgs([]string{
			"--system-prompt-file=core.md",
			"--append-system-prompt=Extra 1",
			"--append-system-prompt-file=extra.md",
			"hello",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if help {
			t.Fatal("expected help=false")
		}
		if opts.systemPromptFile != "core.md" {
			t.Fatalf("systemPromptFile = %q, want %q", opts.systemPromptFile, "core.md")
		}
		if !slices.Equal(opts.appendSystemPrompts, []string{"Extra 1"}) {
			t.Fatalf("appendSystemPrompts = %v", opts.appendSystemPrompts)
		}
		if !slices.Equal(opts.appendSystemPromptFiles, []string{"extra.md"}) {
			t.Fatalf("appendSystemPromptFiles = %v", opts.appendSystemPromptFiles)
		}
	})

	t.Run("conflict system-prompt and system-prompt-file", func(t *testing.T) {
		_, _, err := parseExecArgs([]string{
			"--system-prompt", "inline",
			"--system-prompt-file", "file.md",
			"hello",
		})
		var usageErr execUsageError
		if !errors.As(err, &usageErr) {
			t.Fatalf("expected execUsageError, got %T (%v)", err, err)
		}
		if !strings.Contains(err.Error(), "--system-prompt") || !strings.Contains(err.Error(), "--system-prompt-file") {
			t.Fatalf("unexpected conflict error: %q", err.Error())
		}
	})

	t.Run("missing or empty values", func(t *testing.T) {
		cases := [][]string{
			{"--system-prompt"},
			{"--system-prompt", "   ", "hello"},
			{"--system-prompt=", "hello"},
			{"--system-prompt=   ", "hello"},
			{"--system-prompt-file"},
			{"--system-prompt-file", "   ", "hello"},
			{"--system-prompt-file=", "hello"},
			{"--append-system-prompt"},
			{"--append-system-prompt", "", "hello"},
			{"--append-system-prompt=", "hello"},
			{"--append-system-prompt-file"},
			{"--append-system-prompt-file", "  ", "hello"},
			{"--append-system-prompt-file=", "hello"},
		}
		for _, args := range cases {
			_, _, err := parseExecArgs(args)
			var usageErr execUsageError
			if !errors.As(err, &usageErr) {
				t.Errorf("args %v: expected execUsageError, got %T (%v)", args, err, err)
			}
		}
	})
}

func TestResolveExecSystemPromptsFileErrors(t *testing.T) {
	dir := t.TempDir()
	emptyFile := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(emptyFile, []byte("  \n\t  "), 0o600); err != nil {
		t.Fatal(err)
	}
	oversizedFile := filepath.Join(dir, "huge.txt")
	if err := os.WriteFile(oversizedFile, bytes.Repeat([]byte("a"), maxExecSystemPromptFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		opts execOptions
		want string
	}{
		{
			name: "missing system-prompt-file",
			opts: execOptions{systemPromptFile: "missing.txt"},
			want: "file not found",
		},
		{
			name: "empty system-prompt-file",
			opts: execOptions{systemPromptFile: "empty.txt"},
			want: "file is empty",
		},
		{
			name: "missing append-system-prompt-file",
			opts: execOptions{appendSystemPromptFiles: []string{"missing.txt"}},
			want: "file not found",
		},
		{
			name: "empty append-system-prompt-file",
			opts: execOptions{appendSystemPromptFiles: []string{"empty.txt"}},
			want: "file is empty",
		},
		{
			name: "directory path",
			opts: execOptions{systemPromptFile: "subdir"},
			want: "is a directory",
		},
		{
			name: "oversized file",
			opts: execOptions{systemPromptFile: "huge.txt"},
			want: "exceeds",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := resolveExecSystemPrompts(tc.opts, dir)
			var usageErr execUsageError
			if !errors.As(err, &usageErr) {
				t.Fatalf("expected execUsageError, got %T (%v)", err, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestRunExecSystemPromptFileErrorsReturnExitUsage(t *testing.T) {
	cwd := t.TempDir()
	emptyPath := filepath.Join(cwd, "empty.md")
	if err := os.WriteFile(emptyPath, []byte("\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "nonexistent file",
			args: []string{"exec", "--system-prompt-file", "does-not-exist.md", "hello"},
			want: "file not found",
		},
		{
			name: "empty file",
			args: []string{"exec", "--append-system-prompt-file", "empty.md", "hello"},
			want: "file is empty",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runWithDeps(tc.args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
					return config.ResolvedConfig{}, errors.New("should fail before loadConfig")
				},
			})
			if code != exitUsage {
				t.Fatalf("exitCode = %d, want %d (stderr=%q)", code, exitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestRunExecSystemPromptEndToEnd(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "AGENTS.md"), []byte("Repo guideline: verify all changes.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "core.md"), []byte("File-based core system prompt."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "append1.md"), []byte("Appended rule from file one."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "append2.md"), []byte("Appended rule from file two."), 0o600); err != nil {
		t.Fatal(err)
	}

	runWithCapture := func(t *testing.T, args []string) string {
		t.Helper()
		provider := &captureSystemPromptProvider{}
		var stdout, stderr bytes.Buffer
		code := runWithDeps(args, &stdout, &stderr, appDeps{
			getwd: func() (string, error) { return cwd, nil },
			resolveConfig: func(_ string, _ config.Overrides) (config.ResolvedConfig, error) {
				return execResolvedConfig(), nil
			},
			newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
				return provider, nil
			},
		})
		if code != exitSuccess {
			t.Fatalf("exitCode = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if provider.systemPrompt == "" {
			t.Fatal("expected provider to receive a system prompt")
		}
		return provider.systemPrompt
	}

	t.Run("override via --system-prompt", func(t *testing.T) {
		got := runWithCapture(t, []string{
			"exec", "--no-completion-gate",
			"--system-prompt", "Inline custom core prompt.",
			"hello",
		})
		if !strings.HasPrefix(got, "Inline custom core prompt.") {
			t.Fatalf("expected system prompt to start with override, got:\n%s", got)
		}
		if !strings.Contains(got, "Repo guideline: verify all changes.") {
			t.Fatalf("expected AGENTS.md to remain in system prompt, got:\n%s", got)
		}
	})

	t.Run("override via --system-prompt-file and append", func(t *testing.T) {
		got := runWithCapture(t, []string{
			"exec", "--no-completion-gate",
			"--system-prompt-file", "core.md",
			"--append-system-prompt", "Inline append rule.",
			"--append-system-prompt-file", "append1.md",
			"--append-system-prompt-file=append2.md",
			"hello",
		})
		if !strings.HasPrefix(got, "File-based core system prompt.") {
			t.Fatalf("expected system prompt to start with file core prompt, got:\n%s", got)
		}
		wantAppend := "Inline append rule.\n\nAppended rule from file one.\n\nAppended rule from file two."
		if !strings.Contains(got, wantAppend) {
			t.Fatalf("expected joined append block %q in system prompt, got:\n%s", wantAppend, got)
		}
	})

	t.Run("append preserves default core prompt", func(t *testing.T) {
		got := runWithCapture(t, []string{
			"exec", "--no-completion-gate",
			"--append-system-prompt=Always reply concisely.",
			"hello",
		})
		if !strings.Contains(got, "Always reply concisely.") {
			t.Fatalf("expected appended prompt in system prompt, got:\n%s", got)
		}
		if !strings.Contains(got, "Repo guideline: verify all changes.") {
			t.Fatalf("expected AGENTS.md in system prompt, got:\n%s", got)
		}
	})
}

func TestExecSystemPromptFlagsInCompletionsAndHelpAllLocales(t *testing.T) {
	wantFlags := []string{
		"--system-prompt",
		"--system-prompt-file",
		"--append-system-prompt",
		"--append-system-prompt-file",
	}

	var bashOut, bashErr bytes.Buffer
	if code := runWithDeps([]string{"completions", "bash"}, &bashOut, &bashErr, appDeps{}); code != exitSuccess {
		t.Fatalf("completions bash exited %d: %s", code, bashErr.String())
	}
	for _, flag := range wantFlags {
		if !strings.Contains(bashOut.String(), flag) {
			t.Errorf("bash completions missing %q", flag)
		}
	}

	previous := i18n.Language()
	defer i18n.SetLanguage(previous)

	for _, lang := range []i18n.Lang{i18n.PTBR, i18n.EN, i18n.JA, i18n.KO, i18n.ZHCN} {
		i18n.SetLanguage(lang)
		var stdout, stderr bytes.Buffer
		if code := runWithDeps([]string{"exec", "--help"}, &stdout, &stderr, appDeps{}); code != exitSuccess {
			t.Fatalf("exec --help (%s) exited %d: %s", lang, code, stderr.String())
		}
		out := stdout.String()
		for _, flag := range wantFlags {
			if !strings.Contains(out, flag) {
				t.Errorf("exec --help (%s) missing %q", lang, flag)
			}
		}
		for _, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > 80 {
				t.Errorf("exec --help (%s) exceeds 80 cells (%d): %q", lang, w, line)
			}
		}
	}
}
