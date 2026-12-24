package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
)

func isolateSkillTestEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}
}

func newSkillTestModel(t *testing.T, installed ...skills.Skill) model {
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

func submitInput(t *testing.T, m model, input string) model {
	t.Helper()
	m.input.SetValue(input)
	updated, _ := m.Update(testKey(tea.KeyEnter))
	return updated.(model)
}

func TestSkillCommandInvokesAndSubmits(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{
		Name:        "deploy-checks",
		Description: "Run the pre-deploy verification suite.",
		Content:     "Run every verification step and summarize failures.",
		Path:        "/skills/deploy-checks/SKILL.md",
	})

	next, wire := submitInputWithWire(t, m, "/deploy-checks ship v2 to production")

	if transcriptContains(next.transcript, "unknown command") {
		t.Fatalf("an installed skill must not be 'unknown', got %#v", next.transcript)
	}
	if !strings.Contains(wire, "Run every verification step and summarize failures.") {
		t.Fatalf("skill body should be inlined into the provider prompt, got %q", wire)
	}
	if !strings.Contains(wire, "ship v2 to production") {
		t.Fatalf("typed args should follow the skill body, got %q", wire)
	}
	if strings.Contains(wire, "/deploy-checks") {
		t.Fatalf("skill token should be stripped from the provider prompt, got %q", wire)
	}
}

func TestSkillCommandWithoutArgs(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review the diff for correctness."})

	_, wire := submitInputWithWire(t, m, "/reviewer")

	if !strings.Contains(wire, "Review the diff for correctness.") {
		t.Fatalf("bare skill invocation should submit the body, got %q", wire)
	}
	if !strings.Contains(wire, "ask for them first") {
		t.Fatalf("bare invocation should carry the clarify-first note, got %q", wire)
	}
}

func TestSkillCommandWithArgsHasNoClarifyNote(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review the diff."})

	_, wire := submitInputWithWire(t, m, "/reviewer PR 484 reconnect changes")

	if strings.Contains(wire, "ask for them first") {
		t.Fatalf("args invocation must not carry the clarify note, got %q", wire)
	}
}

func TestSkillCommandNameIsCaseInsensitive(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "Deploy-Checks", Content: "Check things."})

	_, wire := submitInputWithWire(t, m, "/deploy-checks")

	if !strings.Contains(wire, "Check things.") {
		t.Fatalf("uppercase frontmatter name should be invocable lowercased, got %q", wire)
	}
}

func TestUserCommandShadowsSkill(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "greet.md", "Say hello from the user command.")
	m := newModel(context.Background(), Options{
		Cwd:        root,
		LoadSkills: func() []skills.Skill { return []skills.Skill{{Name: "greet", Content: "Skill body must not run."}} },
	})

	next, wire := submitInputWithWire(t, m, "/greet")

	if !transcriptContains(next.transcript, "Say hello from the user command.") {
		t.Fatalf("user command should win the name collision, got %#v", next.transcript)
	}
	if !strings.Contains(wire, "Say hello from the user command.") {
		t.Fatalf("user command template should reach the provider prompt, got %q", wire)
	}
	if strings.Contains(wire, "Skill body must not run.") {
		t.Fatalf("shadowed skill must not run, got %q", wire)
	}
}

func TestSkillCommandEmptyBody(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "hollow", Path: "/skills/hollow/SKILL.md"})

	next := submitInput(t, m, "/hollow")

	if transcriptContains(next.transcript, "comando desconhecido") {
		t.Fatalf("an empty skill must not be 'unknown', got %#v", next.transcript)
	}
	if !transcriptContains(next.transcript, "corpo de SKILL.md vazio") {
		t.Fatalf("empty-body error should be surfaced, got %#v", next.transcript)
	}
}

func TestUnknownSlashStillUnknownWithSkillsInstalled(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review."})

	next := submitInput(t, m, "/definitelynotaskill")

	if !transcriptContains(next.transcript, "comando desconhecido") {
		t.Fatalf("non-matching name should still be unknown, got %#v", next.transcript)
	}
}

func TestSkillSlashName(t *testing.T) {
	cases := map[string]string{
		"deploy-checks":  "deploy-checks",
		"Deploy-Checks":  "deploy-checks",
		"  pdf_tools  ":  "pdf_tools",
		"v2.migrate":     "v2.migrate",
		"has space":      "",
		"emoji✨":         "",
		"":               "",
		"slash/inside":   "",
		"tab\tseparated": "",
	}
	for in, want := range cases {
		if got := skillSlashName(in); got != want {
			t.Errorf("skillSlashName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSkillAppearsInAutocomplete(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "deploy-checks", Description: "Run the pre-deploy suite.", Content: "x"})

	got := m.matchCommandSuggestions("/dep")
	found := false
	for _, s := range got {
		if s.Name == "/deploy-checks" {
			found = true
			if s.Desc != "Run the pre-deploy suite. (skill)" {
				t.Fatalf("skill suggestion should be labeled, got %q", s.Desc)
			}
		}
	}
	if !found {
		t.Fatalf("skill /deploy-checks should appear for '/dep', got %#v", got)
	}
}

func TestShadowedSkillNotSuggested(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "deploy.md", "User deploy.")
	installed := []skills.Skill{
		{Name: "help", Content: "x"},
		{Name: "sessions", Content: "x"},
		{Name: "deploy", Content: "x"},
	}
	infos := make([]agent.SkillInfo, 0, len(installed))
	for _, s := range installed {
		infos = append(infos, agent.SkillInfo{Name: s.Name})
	}
	m := newModel(context.Background(), Options{
		Cwd:          root,
		LoadSkills:   func() []skills.Skill { return installed },
		AgentOptions: agent.Options{Skills: infos},
	})

	for _, token := range []string{"/hel", "/ses", "/dep"} {
		for _, s := range m.matchSkillSuggestions(token) {
			if s.Name == "/help" || s.Name == "/sessions" || s.Name == "/deploy" {
				t.Fatalf("shadowed skill advertised for %q: %#v", token, s)
			}
		}
	}
}

func TestSkillSuggestionEdgeCases(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "has space", Description: "not invocable", Content: "x"})

	if got := m.matchSkillSuggestions("/has"); len(got) != 0 {
		t.Fatalf("invalid slash-shape skill must not be suggested, got %#v", got)
	}
	if got := m.matchSkillSuggestions("/"); got != nil {
		t.Fatalf("bare '/' should not list skills, got %#v", got)
	}
}

func TestSkillsCommandResolves(t *testing.T) {
	command, ok := resolveCommand("/skills")
	if !ok || command.kind != commandSkills {
		t.Fatalf("resolveCommand(/skills) = %#v, %v", command, ok)
	}
}

func TestSkillsCommandOpensPicker(t *testing.T) {
	m := newSkillTestModel(t,
		skills.Skill{Name: "deploy-checks", Description: "Run the pre-deploy suite.", Content: "x"},
		skills.Skill{Name: "has space", Description: "tool-only skill", Content: "x"},
	)

	next := submitInput(t, m, "/skills")

	if next.picker == nil || next.picker.kind != pickerSkill {
		t.Fatalf("/skills should open the skill picker, got %#v", next.picker)
	}
	labels := map[string]string{}
	for _, item := range next.picker.items {
		labels[item.Label] = item.Value
	}
	if labels["/deploy-checks"] != "deploy-checks" {
		t.Fatalf("slash-invocable skill should show its slash form, got %#v", labels)
	}
	if labels["has space"] != "has space" {
		t.Fatalf("non-slash skill should be listed bare but selectable, got %#v", labels)
	}
}

func TestSkillPickerEnterFillsComposer(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review the diff for correctness."})

	next := submitInput(t, m, "/skills")
	if next.picker == nil {
		t.Fatal("picker should be open")
	}
	next, provider := prepareSkillWireModel(t, next)
	updated, insertCmd := next.Update(testKey(tea.KeyEnter))
	after := finishOptionalSkillRun(t, updated.(model), insertCmd)

	if after.picker != nil {
		t.Fatal("picker should close on Enter")
	}
	if got := after.input.Value(); got != "/reviewer " {
		t.Fatalf("composer should be filled with the invocation, got %q", got)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("skill must not run before the user submits, provider requests = %#v", provider.requests)
	}

	final, cmd := after.Update(testKey(tea.KeyEnter))
	done := finishSkillRun(t, final.(model), cmd)
	wire := lastWireUserPrompt(t, provider)
	if !strings.Contains(wire, "Review the diff for correctness.") {
		t.Fatalf("submitting the filled composer should run the skill, got %q (transcript %#v)", wire, done.transcript)
	}
}

func TestSkillPickerRunsBuiltinShadowedSkill(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "help", Description: "shadowed", Content: "Shadowed skill body."})

	next := submitInput(t, m, "/skills")
	if next.picker == nil {
		t.Fatal("picker should be open")
	}
	next, provider := prepareSkillWireModel(t, next)
	updated, cmd := next.Update(testKey(tea.KeyEnter))
	after := finishSkillRun(t, updated.(model), cmd)
	wire := lastWireUserPrompt(t, provider)
	if !strings.Contains(wire, "Shadowed skill body.") {
		t.Fatalf("picker must run the shadowed skill directly, got %q (transcript %#v)", wire, after.transcript)
	}
}

func TestSkillsCommandEmptyState(t *testing.T) {
	m := newModel(context.Background(), Options{Cwd: t.TempDir()})

	next := submitInput(t, m, "/skills")

	if !transcriptContains(next.transcript, "Nenhuma skill instalada.") {
		t.Fatalf("empty state should say no skills, got %#v", next.transcript)
	}
}

func TestSkillInvocationQueuedWhileRunPending(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review the diff."})
	m.pending = true

	next, _, handled := m.handleSkillCommand("/reviewer focus on tests")
	if !handled {
		t.Fatal("skill must be handled even while a run is pending")
	}
	if len(next.queuedMessages) != 1 {
		t.Fatalf("skill message should queue exactly once, got %v", next.queuedMessages)
	}
	queued := next.queuedMessages[0]
	if !strings.Contains(queued, "/reviewer") || !strings.Contains(queued, "focus on tests") {
		t.Fatalf("queued prompt should carry the raw line, got %q", queued)
	}
	if strings.Contains(queued, "Review the diff.") {
		t.Fatalf("queued prompt must not hold the pre-expanded body, got %q", queued)
	}
}

func TestSkillInvocationDroppedWhileExiting(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review."})
	m.exiting = true

	next, cmd, handled := m.handleSkillCommand("/reviewer")
	if !handled || cmd != nil || len(next.queuedMessages) > 0 {
		t.Fatalf("exiting must swallow the invocation: handled=%v cmd=%v queued=%v", handled, cmd, next.queuedMessages)
	}
}

func TestSkillInvocationWarnsDuringCompaction(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "reviewer", Content: "Review."})
	m.compactInFlight = true

	next, _, handled := m.handleSkillCommand("/reviewer")
	if !handled {
		t.Fatal("skill must be handled during compaction")
	}
	if !transcriptContains(next.transcript, "Compactação em andamento") {
		t.Fatalf("compaction warning expected, got %#v", next.transcript)
	}
	if got := next.input.Value(); got != "/reviewer" {
		t.Fatalf("typed invocation should be restored into the composer, got %q", got)
	}
}

func TestUserCommandQueuedWhileRunPending(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "greet.md", "Say hello to $1.")
	m := newModel(context.Background(), Options{Cwd: root})
	m.pending = true

	next, _, handled := m.handleUserCommand("/greet world", "/greet world")
	if !handled {
		t.Fatal("user command must be handled while pending")
	}
	if len(next.queuedMessages) != 1 || next.queuedMessages[0] != "/greet world" {
		t.Fatalf("user command should queue raw, got %v", next.queuedMessages)
	}
}

func TestUserCommandQueuedArgsNeverExpandSkillsOnDrain(t *testing.T) {
	root := t.TempDir()
	writeUserCommand(t, root, "greet.md", "Say hello to $1.")
	m := newModel(context.Background(), Options{
		Cwd:          root,
		LoadSkills:   func() []skills.Skill { return []skills.Skill{{Name: "reviewer", Content: "REVIEW-BODY."}} },
		AgentOptions: agent.Options{Skills: []agent.SkillInfo{{Name: "reviewer", Description: "d"}}},
	})
	m.pending = true

	next, _, handled := m.handleUserCommand("/greet /reviewer", "/greet /reviewer")
	if !handled {
		t.Fatal("user command must be handled while pending")
	}
	if len(next.queuedMessages) != 1 || next.queuedMessages[0] != "/greet /reviewer" {
		t.Fatalf("user command should queue raw, got %v", next.queuedMessages)
	}
	drained, provider := prepareSkillWireModel(t, next)
	drained.pending = false
	out, cmd := drained.launchQueuedMessageIfReady()
	out = finishSkillRun(t, out, cmd)
	wire := lastWireUserPrompt(t, provider)
	if strings.Contains(wire, "REVIEW-BODY.") {
		t.Fatalf("skill tokens inside user-command args must NOT expand on drain, got %q", wire)
	}
	if !strings.Contains(wire, "Say hello to /reviewer.") {
		t.Fatalf("user command should re-resolve on drain, got %q", wire)
	}
	if !transcriptContains(out.transcript, "Say hello to /reviewer.") {
		t.Fatalf("user command display should keep the expanded template, got %#v", out.transcript)
	}
}

func TestCaseCollidingSkillsAdvertisedOnce(t *testing.T) {
	m := newSkillTestModel(t,
		skills.Skill{Name: "Deploy", Description: "wins", Content: "a"},
		skills.Skill{Name: "deploy", Description: "loses", Content: "b"},
	)

	rows := 0
	for _, s := range m.matchSkillSuggestions("/dep") {
		if s.Name == "/deploy" {
			rows++
			if !strings.Contains(s.Desc, "wins") {
				t.Fatalf("advertised row must describe the skill dispatch runs, got %q", s.Desc)
			}
		}
	}
	if rows != 1 {
		t.Fatalf("case-colliding skills must yield exactly one /deploy row, got %d", rows)
	}
}

func TestSkillPaletteReadsThroughLoader(t *testing.T) {
	installed := []skills.Skill{}
	m := newModel(context.Background(), Options{
		Cwd:        t.TempDir(),
		LoadSkills: func() []skills.Skill { return installed },
	})
	if got := m.matchSkillSuggestions("/lat"); len(got) != 0 {
		t.Fatalf("no skills installed yet, got %#v", got)
	}
	installed = append(installed, skills.Skill{Name: "late-arrival", Description: "installed mid-session", Content: "x"})
	got := m.matchSkillSuggestions("/lat")
	if len(got) != 1 || got[0].Name != "/late-arrival" {
		t.Fatalf("mid-session skill should appear via the loader, got %#v", got)
	}
}
