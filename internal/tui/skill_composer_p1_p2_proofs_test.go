package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
)

func TestSondaPickerNonSlashableSkillStillExpands(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "has space", Content: "SPACE-SKILL-BODY."})

	got, _ := m.invokeSkillByName("has space")

	if !transcriptContains(got.transcript, "SPACE-SKILL-BODY.") {
		t.Fatalf("picker must expand the non-slashable skill body, got %#v", got.transcript)
	}
	if !transcriptContains(got.transcript, "ask for them first") {
		t.Fatalf("picker expansion must carry the bare-invocation note, got %#v", got.transcript)
	}
}

func TestSondaRetryUserCommandRedispatchesRaw(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "greet.md", "Say hello to $1.")
	m := newModel(context.Background(), Options{Cwd: root})

	m.loadSkills = func() []skills.Skill { return []skills.Skill{{Name: "reviewer", Content: "REVIEW-BODY."}} }
	m, provider := prepareSkillWireModel(t, m)
	m.input.SetValue("/greet /reviewer")
	updated0, cmd0 := m.Update(testKey(tea.KeyEnter))
	next := finishSkillRun(t, updated0.(model), cmd0)
	firstWire := lastWireUserPrompt(t, provider)
	if !transcriptContains(next.transcript, "Say hello to /reviewer.") {
		t.Fatalf("setup: user command should run, got %#v", next.transcript)
	}
	if strings.Contains(firstWire, "REVIEW-BODY") {
		t.Fatalf("setup: user-command args must stay literal on first dispatch, got wire %q", firstWire)
	}
	if next.lastPrompt != "/greet /reviewer" {
		t.Fatalf("lastPrompt must hold the RAW line, got %q", next.lastPrompt)
	}
	for i, cmd := range next.userCommands {
		if cmd.Name == "greet" {
			next.userCommands[i].Template = "NEWBODY hello to $1."
		}
	}
	updated, retryCmd := next.dispatchCommand(parseCommand("/retry"))
	retried := finishSkillRun(t, updated.(model), retryCmd)
	if !transcriptContains(retried.transcript, "NEWBODY hello to /reviewer.") {
		t.Fatalf("/retry display should show the re-expanded template, got %#v", retried.transcript)
	}
	retryWire := lastWireUserPrompt(t, provider)
	if !strings.Contains(retryWire, "NEWBODY hello to /reviewer.") {
		t.Fatalf("/retry must re-dispatch the raw line through handleUserCommand, got wire %q", retryWire)
	}
	if strings.Contains(retryWire, "REVIEW-BODY") {
		t.Fatalf("user-command args must stay literal across /retry, got wire %q", retryWire)
	}
}

func TestSondaQueuedMultiSkillDrainReexpandsAll(t *testing.T) {
	installed := []skills.Skill{
		{Name: "alpha", Content: "ALPHA-BODY."},
		{Name: "beta", Content: "BETA-BODY."},
	}
	infos := []agent.SkillInfo{{Name: "alpha"}, {Name: "beta"}}
	m := newModel(context.Background(), Options{
		Cwd:          t.TempDir(),
		LoadSkills:   func() []skills.Skill { return installed },
		AgentOptions: agent.Options{Skills: infos},
	})
	m.pending = true

	next := acceptTypeEnter(t, m, "check /alpha and /beta MARKDRAIN")
	if len(next.queuedMessages) != 1 {
		t.Fatalf("message should queue, got %v", next.queuedMessages)
	}
	drained, provider := prepareSkillWireModel(t, next)
	drained.pending = false
	out, cmd := drained.launchQueuedMessageIfReady()
	out = finishSkillRun(t, out, cmd)

	joined := lastWireUserPrompt(t, provider)
	ia := strings.Index(joined, "ALPHA-BODY.")
	ib := strings.Index(joined, "BETA-BODY.")
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("drained message must re-expand both skills in order, got %q", joined)
	}
	if !strings.Contains(joined, "MARKDRAIN") {
		t.Fatalf("user text must survive the drain, got %q", joined)
	}
	if strings.Contains(joined, "/alpha") || strings.Contains(joined, "/beta") {
		t.Fatalf("skill tokens must be stripped on drain, got %q", joined)
	}
	if row, ok := findTranscriptRow(out.transcript, rowUser); !ok || row.text != "check /alpha and /beta MARKDRAIN" {
		t.Fatalf("drained user row should show the raw queued text, got ok=%v row=%#v", ok, row)
	}
}
