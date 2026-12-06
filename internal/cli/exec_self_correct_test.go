package cli

import (
	"bytes"
	"strings"
	"testing"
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

func TestExecMegaBrainPresetActivatesVerification(t *testing.T) {
	options, _, err := parseExecArgs([]string{"--mode", "mega-brain", "--model", "example", "--auto", "low", "--permission-mode", "ask", "prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if err := applyExecMode(&options); err != nil {
		t.Fatal(err)
	}
	if !options.megaBrain || !options.selfCorrect || options.model != "example" || options.autonomy != "low" || options.permissionMode != "ask" {
		t.Fatalf("unexpected Mega Brain options: %#v", options)
	}
}

func TestExecMegaBrainRejectsSpecMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"exec", "--mode", "mega-brain", "--use-spec", "prompt"}, &stdout, &stderr)
	if code != exitUsage || !strings.Contains(stderr.String(), "--mode mega-brain cannot be combined with --use-spec") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}
