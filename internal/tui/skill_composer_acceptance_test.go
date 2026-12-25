package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
)

func acceptSkillModel(t *testing.T, installed ...skills.Skill) model {
	t.Helper()
	isolateSkillTestEnv(t)
	infos := make([]agent.SkillInfo, 0, len(installed))
	for _, s := range installed {
		infos = append(infos, agent.SkillInfo{Name: s.Name, Description: s.Description})
	}
	return newModel(context.Background(), Options{
		Cwd:          t.TempDir(),
		LoadSkills:   func() []skills.Skill { return installed },
		AgentOptions: agent.Options{Skills: infos},
	})
}

func acceptTypeEnter(t *testing.T, m model, text string) model {
	t.Helper()
	for _, r := range text {
		updated, _ := m.Update(testKeyText(string(r)))
		m = updated.(model)
	}
	updated, _ := m.Update(testKey(tea.KeyEnter))
	return updated.(model)
}

func TestAcceptSkill_EnterOnSkillSuggestionInsertsWithoutSending(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{
		Name: "reviewer", Description: "reviews", Content: "BODY-SENTINEL review instructions.",
	})
	m, provider := prepareSkillWireModel(t, m)

	updated := m
	for _, r := range "/rev" {
		u, _ := updated.Update(testKeyText(string(r)))
		updated = u.(model)
	}
	if !updated.suggestionsActive() {
		t.Fatalf("palette should be open for /rev, got suggestions=%#v", updated.suggestions)
	}
	found := false
	for i, s := range updated.suggestions {
		if s.Name == "/reviewer" {
			updated.suggestionIdx = i
			found = true
		}
	}
	if !found {
		t.Fatalf("skill /reviewer should be suggested, got %#v", updated.suggestions)
	}
	u, cmd := updated.Update(testKey(tea.KeyEnter))
	next := finishOptionalSkillRun(t, u.(model), cmd)

	if got := next.composerValue(); got != "/reviewer " {
		t.Fatalf("Enter on a skill suggestion must insert \"/reviewer \" into the composer, got %q", got)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("Enter on a skill suggestion must NOT send; provider requests = %#v", provider.requests)
	}
}

func TestAcceptSkill_SecondSkillTokenInsertableMidText(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{
		Name: "reviewer", Content: "BODY-SENTINEL review instructions.",
	})
	m, provider := prepareSkillWireModel(t, m)

	updated := m
	for _, r := range "check this /rev" {
		u, _ := updated.Update(testKeyText(string(r)))
		updated = u.(model)
	}
	if !updated.suggestionsActive() {
		t.Fatalf("palette should open on a trailing /token mid-text (spec: skills em qualquer posição), got suggestions=%#v palette=%v",
			updated.suggestions, updated.commandPaletteOpen)
	}
	found := false
	for i, s := range updated.suggestions {
		if s.Name == "/reviewer" {
			updated.suggestionIdx = i
			found = true
		}
	}
	if !found {
		t.Fatalf("skill /reviewer should be suggested mid-text, got %#v", updated.suggestions)
	}
	u, cmd := updated.Update(testKey(tea.KeyEnter))
	next := finishOptionalSkillRun(t, u.(model), cmd)

	got := next.composerValue()
	if !strings.Contains(got, "check this ") || !strings.Contains(got, "/reviewer ") {
		t.Fatalf("mid-text insertion must keep prior text and add the skill token, got %q", got)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("insertion must not send; provider requests = %#v", provider.requests)
	}
}

func TestAcceptSkill_EnterWithoutMenuStillSubmits(t *testing.T) {
	m := acceptSkillModel(t)

	_, wire := acceptTypeEnterWithWire(t, m, "plain prompt MARKNOPALETTE")

	if !strings.Contains(wire, "MARKNOPALETTE") {
		t.Fatalf("Enter without an open menu must submit the prompt to the provider, got wire %q", wire)
	}
}

func TestAcceptSkill_BuiltinEnterBehaviorUnchanged(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "x"})
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "SEED-ROW"})

	updated := m
	for _, r := range "/clea" {
		u, _ := updated.Update(testKeyText(string(r)))
		updated = u.(model)
	}
	found := false
	for i, s := range updated.suggestions {
		if s.Name == "/clear" {
			updated.suggestionIdx = i
			found = true
		}
	}
	if !found {
		t.Fatalf("/clear should be suggested, got %#v", updated.suggestions)
	}
	u, _ := updated.Update(testKey(tea.KeyEnter))
	next := u.(model)

	if transcriptContains(next.transcript, "SEED-ROW") {
		t.Fatalf("Enter on builtin /clear must still execute it (spec: continua como hoje), got %#v", next.transcript)
	}
}

func TestAcceptSkill_SubmitExpandsAllSkillsInOrderWithDedup(t *testing.T) {
	m := acceptSkillModel(t,
		skills.Skill{Name: "alpha", Content: "ALPHA-BODY."},
		skills.Skill{Name: "beta", Content: "BETA-BODY."},
	)

	next, wire := acceptTypeEnterWithWire(t, m, "please /alpha review and /beta then /alpha again MARKORDER")

	joined := wire
	ia := strings.Index(joined, "ALPHA-BODY.")
	ib := strings.Index(joined, "BETA-BODY.")
	if ia < 0 || ib < 0 {
		t.Fatalf("both skill bodies must reach the provider prompt, got wire %q (transcript %#v)", wire, next.transcript)
	}
	if ia > ib {
		t.Fatalf("order must follow appearance (/alpha before /beta), got ...%q...", joined)
	}
	if strings.Count(joined, "ALPHA-BODY.") != 1 {
		t.Fatalf("duplicate /alpha must expand once (1st occurrence), got %d copies", strings.Count(joined, "ALPHA-BODY."))
	}
	if !strings.Contains(joined, "MARKORDER") {
		t.Fatalf("user text must survive, got %#v", next.transcript)
	}
	if strings.Contains(joined, "/alpha") || strings.Contains(joined, "/beta") {
		t.Fatalf("skill tokens must be stripped from the sent text, got %#v", next.transcript)
	}
}

func TestAcceptSkill_SkillTokensSeparatedByNewline(t *testing.T) {
	m := acceptSkillModel(t,
		skills.Skill{Name: "alpha", Content: "ALPHA-BODY."},
		skills.Skill{Name: "beta", Content: "BETA-BODY."},
	)
	m, provider := prepareSkillWireModel(t, m)
	m.setComposerState(composerState{text: "/alpha\n/beta do it MARKNL", cursor: len([]rune("/alpha\n/beta do it MARKNL"))})
	m.resetComposerFromInput()

	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := finishSkillRun(t, updated.(model), cmd)

	joined := lastWireUserPrompt(t, provider)
	if !strings.Contains(joined, "ALPHA-BODY.") || !strings.Contains(joined, "BETA-BODY.") {
		t.Fatalf("newline-separated skill tokens must both expand, got %#v", next.transcript)
	}
	if !strings.Contains(joined, "MARKNL") {
		t.Fatalf("user text must survive, got %#v", next.transcript)
	}
}

func TestAcceptSkill_OnlySkillTokensCarryBareInvocationNote(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m, provider := prepareSkillWireModel(t, m)

	mid, insertCmd := acceptTypeEnterCommand(t, m, "/reviewer")
	mid = finishOptionalSkillRun(t, mid, insertCmd)
	if len(provider.requests) != 0 {
		t.Fatalf("Enter on an exact skill match must insert, not send; provider requests = %#v", provider.requests)
	}
	if got := mid.composerValue(); got != "/reviewer " {
		t.Fatalf("1st Enter must leave \"/reviewer \" in the composer, got %q", got)
	}

	updated, cmd := mid.Update(testKey(tea.KeyEnter))
	finishSkillRun(t, updated.(model), cmd)
	wire := lastWireUserPrompt(t, provider)

	if !strings.Contains(wire, "REVIEW-BODY.") {
		t.Fatalf("skill body must be sent on the 2nd Enter, got %q", wire)
	}
	if !strings.Contains(wire, "ask for them first") {
		t.Fatalf("empty text after stripping tokens must carry the bare-invocation note, got %q", wire)
	}
}

func TestAcceptSkill_UnknownLeadingSlashStillWarns(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})

	m, provider := prepareSkillWireModel(t, m)
	next, cmd := acceptTypeEnterCommand(t, m, "/definitelynotaskill do things MARKUNK")
	next = finishOptionalSkillRun(t, next, cmd)

	if !transcriptContains(next.transcript, "comando desconhecido") {
		t.Fatalf("unknown leading token must warn, got %#v", next.transcript)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("unknown leading token must not reach the provider, got %#v", provider.requests)
	}
}

func TestAcceptSkill_UnknownMidTokenIsLiteralNoWarning(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})

	next, joined := acceptTypeEnterWithWire(t, m, "check /nosuch thing MARKMID")

	if transcriptContains(next.transcript, "unknown command") {
		t.Fatalf("mid-text unknown token must NOT warn, got %#v", next.transcript)
	}
	if !strings.Contains(joined, "/nosuch") || !strings.Contains(joined, "MARKMID") {
		t.Fatalf("mid-text unknown token must be sent literally, got %#v", next.transcript)
	}
}

func TestAcceptSkill_PathLikeSlashIsNotAToken(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "docs", Content: "DOCS-BODY."})

	next, wire := acceptTypeEnterWithWire(t, m, "read /docs/SKILL.md please MARKPATH")

	if transcriptContains(next.transcript, "unknown command") {
		t.Fatalf("path-like token must not warn, got %#v", next.transcript)
	}
	if strings.Contains(wire, "DOCS-BODY.") {
		t.Fatalf("path-like token must not expand the /docs skill, got %q", wire)
	}
	if !strings.Contains(wire, "MARKPATH") || !strings.Contains(wire, "/docs/SKILL.md") {
		t.Fatalf("message must still send literally, got %q", wire)
	}
}

func TestAcceptSkill_BuiltinFirstTokenWins(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "SEED-ROW"})

	m, provider := prepareSkillWireModel(t, m)
	mid, firstCmd := acceptTypeEnterCommand(t, m, "/clear /reviewer")
	mid = finishOptionalSkillRun(t, mid, firstCmd)
	if len(provider.requests) != 0 {
		t.Fatalf("builtin first token must not reach the provider on insert/execute, got %#v", provider.requests)
	}
	updated, secondCmd := mid.Update(testKey(tea.KeyEnter))
	next := finishOptionalSkillRun(t, updated.(model), secondCmd)

	if len(provider.requests) != 0 {
		t.Fatalf("builtin first token must not reach the provider, got %#v", provider.requests)
	}
	if transcriptContains(next.transcript, "SEED-ROW") {
		t.Fatalf("/clear should have run, got %#v", next.transcript)
	}
}

func TestAcceptSkill_UserCommandArgsDoNotExpandSkills(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "greet.md", "Say hello to $1.")
	m := newModel(context.Background(), Options{
		Cwd:        root,
		LoadSkills: func() []skills.Skill { return []skills.Skill{{Name: "reviewer", Content: "REVIEW-BODY."}} },
	})

	next, wire := submitInputWithWire(t, m, "/greet /reviewer")

	if strings.Contains(wire, "REVIEW-BODY.") {
		t.Fatalf("skill tokens inside user-command args must NOT expand, got %q", wire)
	}
	if !strings.Contains(wire, "Say hello to /reviewer.") {
		t.Fatalf("user command must receive the raw args, got %q", wire)
	}
	if !transcriptContains(next.transcript, "Say hello to /reviewer.") {
		t.Fatalf("user command display should keep the expanded template, got %#v", next.transcript)
	}
}

func TestAcceptSkill_SkillThenSpecialistMention(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.agentOptions.Specialists = []agent.SpecialistInfo{
		{Name: "explorer", WhenToUse: "explores"},
	}

	next, joined := acceptTypeEnterWithWire(t, m, "/reviewer @explorer MARKSPEC map the parser")

	if !strings.Contains(joined, "REVIEW-BODY.") {
		t.Fatalf("skill must expand, got %#v", next.transcript)
	}
	if !strings.Contains(joined, "Task tool") || !strings.Contains(joined, "explorer") {
		t.Fatalf("@specialist must expand over the post-skill text (Task delegation directive), got %#v", next.transcript)
	}
	if !strings.Contains(joined, "MARKSPEC") {
		t.Fatalf("user task must survive both expansions, got %#v", next.transcript)
	}
}

func TestAcceptSkill_SkillMessageKeepsAttachments(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.pendingImages = []qgruntime.ImageBlock{previewImageBlock(t)}

	next, wire := acceptTypeEnterWithWire(t, m, "/reviewer MARKATTACH look at this")

	if !strings.Contains(wire, "REVIEW-BODY.") {
		t.Fatalf("skill must expand, got %q", wire)
	}
	if len(next.lastImages) != 1 {
		t.Fatalf("attachment must ride the expanded prompt (como hoje), lastImages=%v", next.lastImages)
	}
}

func TestAcceptSkill_SkillMessageQueuesRawDuringTurn(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.pending = true

	next := acceptTypeEnter(t, m, "/reviewer MARKQUEUE check this")

	if len(next.queuedMessages) != 1 {
		t.Fatalf("skill message during a turn must queue exactly once, got %v", next.queuedMessages)
	}
	if !strings.Contains(next.queuedMessages[0], "/reviewer") {
		t.Fatalf("queue must hold the RAW text (re-expanded on drain), got %q", next.queuedMessages[0])
	}
	if strings.Contains(next.queuedMessages[0], "REVIEW-BODY.") {
		t.Fatalf("queue must not hold the pre-expanded body, got %q", next.queuedMessages[0])
	}
	if next.interleave != nil && len(next.interleave.snapshot()) > 0 {
		t.Fatalf("skill message must never interleave, got %v", next.interleave.snapshot())
	}
}

func TestAcceptSkill_CtrlEnterOnSkillMessageDoesNotInterleave(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.pending = true
	m.input.SetValue("/reviewer MARKCTRL go")

	updated, _ := m.handleInterleaveEnter(testKey(tea.KeyEnter))
	next := updated.(model)

	if next.interleave != nil && len(next.interleave.snapshot()) > 0 {
		t.Fatalf("skill message must not interleave via Ctrl+Enter, got %v", next.interleave.snapshot())
	}
	if len(next.queuedMessages) != 1 || !strings.Contains(next.queuedMessages[0], "/reviewer") {
		t.Fatalf("skill message must land raw on the FIFO, got %v", next.queuedMessages)
	}
}

func TestAcceptSkill_RetryReexpandsFromRawText(t *testing.T) {
	body := "REVIEW-BODY-V1."
	installed := []skills.Skill{{Name: "reviewer", Content: body}}
	m := acceptSkillModel(t, installed...)

	next, firstWire, provider := acceptTypeEnterWithWireProvider(t, m, "/reviewer MARKRETRY")
	if !strings.Contains(firstWire, "REVIEW-BODY-V1.") {
		t.Fatalf("setup: skill should have run with V1, got %q", firstWire)
	}
	installed[0].Content = "REVIEW-BODY-V2."
	next.loadSkills = func() []skills.Skill { return installed }

	updated, cmd := next.dispatchCommand(parseCommand("/retry"))
	retried := finishSkillRun(t, updated.(model), cmd)

	joined := lastWireUserPrompt(t, provider)
	if !strings.Contains(joined, "REVIEW-BODY-V2.") {
		t.Fatalf("/retry must re-expand from the raw text (V2 body), got %q (transcript %#v)", joined, retried.transcript)
	}
	if strings.Contains(joined, "REVIEW-BODY-V1.") {
		t.Fatalf("/retry resent the stale expanded prompt, got %q", joined)
	}
}

func TestAcceptSkill_ArrowUpRecallsRawSkillText(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})

	next, wire := acceptTypeEnterWithWire(t, m, "/reviewer MARKUP check this")
	if !strings.Contains(wire, "REVIEW-BODY.") {
		t.Fatalf("setup: skill should have run, got wire %q", wire)
	}

	recalled := next.recallHistory(-1)
	got := recalled.composerValue()
	if !strings.Contains(got, "/reviewer") || !strings.Contains(got, "MARKUP") {
		t.Fatalf("↑ must recall the raw typed text, got %q", got)
	}
	if strings.Contains(got, "REVIEW-BODY.") {
		t.Fatalf("↑ must never recall the expanded skill body, got %q", got)
	}
}

func TestAcceptSkill_KnownSkillTokensHighlightedInComposer(t *testing.T) {
	m := acceptSkillModel(t, skills.Skill{Name: "reviewer", Content: "REVIEW-BODY."})
	m.input.SetValue("/reviewer MARKHI there")
	m.input.CursorEnd()
	m.resetComposerFromInput()

	rendered := stripToANSIContainingLines(m, "/reviewer")
	if len(rendered) == 0 {
		t.Fatalf("composer render must style the known skill token with the command color, none found")
	}
	if got := m.input.Position(); got != len([]rune("/reviewer MARKHI there")) {
		t.Fatalf("highlighting must not move the cursor, got %d", got)
	}
}

func stripToANSIContainingLines(m model, token string) []string {
	view := m.View().Content
	var out []string
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, token) && strings.Contains(line, "\x1b[") {
			out = append(out, line)
		}
	}
	return out
}
