package cli

import "testing"

func TestParseExecArgsNoCompletionGate(t *testing.T) {
	options, _, err := parseExecArgs([]string{"--prompt", "hi", "--no-completion-gate"})
	if err != nil {
		t.Fatalf("parseExecArgs: %v", err)
	}
	if !options.noCompletionGate {
		t.Fatal("--no-completion-gate must set noCompletionGate")
	}

	options, _, err = parseExecArgs([]string{"--prompt", "hi"})
	if err != nil {
		t.Fatalf("parseExecArgs: %v", err)
	}
	if options.noCompletionGate {
		t.Fatal("noCompletionGate must default to false (gate on)")
	}
}

func TestParseExecArgsNoCompletionGateRejectsUseSpec(t *testing.T) {
	if _, _, err := parseExecArgs([]string{"--prompt", "hi", "--use-spec", "--no-completion-gate"}); err == nil {
		t.Fatal("--no-completion-gate with --use-spec must error")
	}
}
