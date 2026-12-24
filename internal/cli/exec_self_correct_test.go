package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
)

func TestParseExecSelfCorrectFlag(t *testing.T) {
	t.Run("absent defaults to false", func(t *testing.T) {
		options, help, err := parseExecArgs([]string{"hello"})
		if err != nil {
			t.Fatalf("parseExecArgs returned error: %v", err)
		}
		if help {
			t.Fatal("help = true, want false")
		}
		if options.selfCorrect {
			t.Fatal("selfCorrect = true, want false by default")
		}
	})

	t.Run("flag sets true", func(t *testing.T) {
		options, _, err := parseExecArgs([]string{"--self-correct", "hello"})
		if err != nil {
			t.Fatalf("parseExecArgs returned error: %v", err)
		}
		if !options.selfCorrect {
			t.Fatal("selfCorrect = false, want true")
		}
		if strings.Join(options.promptParts, " ") != "hello" {
			t.Fatalf("promptParts = %#v, want [hello]", options.promptParts)
		}
	})

	t.Run("flag rejects an inline value", func(t *testing.T) {
		_, _, err := parseExecArgs([]string{"--self-correct=yes", "hello"})
		if err == nil {
			t.Fatal("expected an error for --self-correct=yes, got nil")
		}
	})

	t.Run("rejects combination with --use-spec", func(t *testing.T) {
		_, _, err := parseExecArgs([]string{"--use-spec", "--self-correct", "hello"})
		if err == nil {
			t.Fatal("expected an error for --use-spec with --self-correct, got nil")
		}
		if !strings.Contains(err.Error(), "--self-correct") || !strings.Contains(err.Error(), "--use-spec") {
			t.Fatalf("error should name both flags, got %q", err.Error())
		}
	})
}

func TestRunExecHelpDocumentsSelfCorrect(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := Run([]string{"exec", "--help"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "--self-correct") {
		t.Fatalf("expected exec help to document --self-correct, got %q", stdout.String())
	}
}

func writePassingGoWorkspace(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"go.mod":    "module example.com/passingworkspace\n\ngo 1.20\n",
		"sample.go": "package sample\n",
		"notes.txt": "changed\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func TestExecMegaBrainPresetSurfacesPassedWorkspaceChecks(t *testing.T) {
	root := t.TempDir()
	writePassingGoWorkspace(t, root)

	for _, tc := range []struct {
		name         string
		args         []string
		wantEvidence bool
	}{
		{name: "mega-brain", args: []string{"--mode", "mega-brain", "prompt"}, wantEvidence: true},
		{name: "self-correct without mega-brain", args: []string{"--self-correct", "prompt"}, wantEvidence: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options, _, err := parseExecArgs(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if err := applyExecMode(&options); err != nil {
				t.Fatal(err)
			}
			corrector, _, _, cleanup := newExecSelfCorrector(options, root)
			t.Cleanup(cleanup)
			if corrector == nil {
				t.Fatal("newExecSelfCorrector returned nil")
			}

			feedback, outcome := corrector.AfterEdit(context.Background(), []string{"notes.txt"})
			if outcome != agent.OutcomePassed {
				t.Fatalf("AfterEdit outcome = %q, want %q; feedback=%q", outcome, agent.OutcomePassed, feedback)
			}
			containsEvidence := strings.HasPrefix(feedback, "Workspace checks passed")
			if containsEvidence != tc.wantEvidence {
				t.Fatalf("passed-check evidence present = %v, want %v; feedback=%q", containsEvidence, tc.wantEvidence, feedback)
			}
		})
	}
}

func TestExecMegaBrainRejectsSpecMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"exec", "--mode", "mega-brain", "--use-spec", "prompt"}, &stdout, &stderr)
	if code != exitUsage || !strings.Contains(stderr.String(), "--mode mega-brain cannot be combined with --use-spec") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}
