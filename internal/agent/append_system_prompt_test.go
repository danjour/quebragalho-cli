package agent

import (
	"slices"
	"strings"
	"testing"
)

func TestAppendSystemPromptPlacedBeforeConfirmationPolicy(t *testing.T) {
	cwd := t.TempDir()
	writeSystemPromptTestFile(t, cwd, "AGENTS.md", "Project rule: always run go test.\n")

	const appended = "Extra operator instructions: answer in bullet points."
	prompt := buildSystemPrompt(Options{
		Cwd:                cwd,
		ResponseStyle:      "concise",
		AppendSystemPrompt: appended,
	})

	if !strings.Contains(prompt, strings.TrimSpace(coreSystemPrompt)) {
		t.Fatal("expected core system prompt to remain present when AppendSystemPrompt is set")
	}
	if !strings.Contains(prompt, "Project rule: always run go test.") {
		t.Fatal("expected AGENTS.md project guidelines to remain present when AppendSystemPrompt is set")
	}
	styleIdx := strings.Index(prompt, "Response style: concise")
	appendIdx := strings.Index(prompt, appended)
	policyText := strings.TrimSpace(confirmationPolicy)
	policyIdx := strings.Index(prompt, policyText)

	if styleIdx < 0 {
		t.Fatal("expected response style directive in prompt")
	}
	if appendIdx < 0 {
		t.Fatalf("expected AppendSystemPrompt %q in prompt", appended)
	}
	if policyIdx < 0 {
		t.Fatal("expected confirmationPolicy in prompt")
	}
	if styleIdx >= appendIdx || appendIdx >= policyIdx {
		t.Fatalf("unexpected section order: style=%d append=%d policy=%d", styleIdx, appendIdx, policyIdx)
	}
}

func TestAppendSystemPromptEmptyMatchesDefaultByteForByte(t *testing.T) {
	cwd := t.TempDir()
	writeSystemPromptTestFile(t, cwd, "AGENTS.md", "Keep diffs minimal.\n")

	base := buildSystemPromptParts(Options{Cwd: cwd, ResponseStyle: "concise"})
	empty := buildSystemPromptParts(Options{Cwd: cwd, ResponseStyle: "concise", AppendSystemPrompt: ""})
	whitespace := buildSystemPromptParts(Options{Cwd: cwd, ResponseStyle: "concise", AppendSystemPrompt: "   \n\t  "})

	if base.prompt != empty.prompt {
		t.Fatalf("empty AppendSystemPrompt changed prompt output")
	}
	if !slices.Equal(base.sections, empty.sections) {
		t.Fatalf("empty AppendSystemPrompt changed sections: %v vs %v", base.sections, empty.sections)
	}
	if base.prompt != whitespace.prompt {
		t.Fatalf("whitespace AppendSystemPrompt changed prompt output")
	}
	if !slices.Equal(base.sections, whitespace.sections) {
		t.Fatalf("whitespace AppendSystemPrompt changed sections: %v vs %v", base.sections, whitespace.sections)
	}
}

func TestSystemPromptOverrideCombinesWithAppendSystemPrompt(t *testing.T) {
	const customCore = "Custom core persona for automated review."
	const appended = "Output strictly valid JSON."

	prompt := buildSystemPrompt(Options{
		SystemPrompt:       customCore,
		AppendSystemPrompt: appended,
	})

	if !strings.HasPrefix(prompt, customCore) {
		t.Fatalf("expected prompt to start with custom core prompt, got prefix: %q", prompt[:min(len(prompt), 80)])
	}
	if strings.Contains(prompt, strings.TrimSpace(coreSystemPrompt)) {
		t.Fatal("expected default core system prompt to be replaced")
	}
	appendIdx := strings.Index(prompt, appended)
	policyIdx := strings.Index(prompt, strings.TrimSpace(confirmationPolicy))
	if appendIdx < 0 || policyIdx < 0 || appendIdx >= policyIdx {
		t.Fatalf("expected appended section before confirmationPolicy: append=%d policy=%d", appendIdx, policyIdx)
	}
}
