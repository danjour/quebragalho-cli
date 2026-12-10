package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func prepareSkillWireModel(t *testing.T, m model) (model, *fakeProvider) {
	t.Helper()
	provider := &fakeProvider{events: []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: "ok"},
		{Type: qgruntime.StreamEventDone},
	}}
	m.provider = provider
	if m.providerName == "" {
		m.providerName = "openai"
	}
	if m.modelName == "" {
		m.modelName = "gpt-4.1"
	}
	if m.registry == nil {
		m.registry = tools.NewRegistry()
	}
	store := testSessionStore(t)
	m.sessionStore = store
	m.snapshotWriter = newContinuationWriter(store.Continuations())
	return m, provider
}

func finishSkillRun(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected skill submission to start an agent run")
	}
	updated, _ := m.Update(execCmd(cmd))
	return updated.(model)
}

func finishOptionalSkillRun(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		return m
	}
	return finishSkillRun(t, m, cmd)
}

func acceptTypeEnterCommand(t *testing.T, m model, text string) (model, tea.Cmd) {
	t.Helper()
	for _, r := range text {
		updated, _ := m.Update(testKeyText(string(r)))
		m = updated.(model)
	}
	updated, cmd := m.Update(testKey(tea.KeyEnter))
	return updated.(model), cmd
}

func lastWireUserPrompt(t *testing.T, provider *fakeProvider) string {
	t.Helper()
	if len(provider.requests) == 0 {
		t.Fatal("expected a provider request")
	}
	messages := provider.requests[len(provider.requests)-1].Messages
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == qgruntime.MessageRoleUser {
			return messages[index].Content
		}
	}
	t.Fatalf("provider request has no user message: %#v", messages)
	return ""
}

func submitInputWithWire(t *testing.T, m model, input string) (model, string) {
	t.Helper()
	m, provider := prepareSkillWireModel(t, m)
	m.input.SetValue(input)
	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := finishSkillRun(t, updated.(model), cmd)
	return next, lastWireUserPrompt(t, provider)
}

func acceptTypeEnterWithWire(t *testing.T, m model, text string) (model, string) {
	t.Helper()
	next, wire, _ := acceptTypeEnterWithWireProvider(t, m, text)
	return next, wire
}

func acceptTypeEnterWithWireProvider(t *testing.T, m model, text string) (model, string, *fakeProvider) {
	t.Helper()
	m, provider := prepareSkillWireModel(t, m)
	for _, r := range text {
		updated, _ := m.Update(testKeyText(string(r)))
		m = updated.(model)
	}
	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := finishSkillRun(t, updated.(model), cmd)
	return next, lastWireUserPrompt(t, provider), provider
}

func handleSkillCommandWithWire(t *testing.T, m model, input string) (model, string, bool) {
	t.Helper()
	m, provider := prepareSkillWireModel(t, m)
	next, cmd, handled := m.handleSkillCommand(input)
	if !handled {
		return next, "", false
	}
	next = finishSkillRun(t, next, cmd)
	return next, lastWireUserPrompt(t, provider), true
}

func TestSkillInvocationTranscriptShowsTypedLine(t *testing.T) {
	installed := []skills.Skill{
		{Name: "alpha", Content: "ALPHA-BODY-SENTINEL."},
		{Name: "beta", Content: "BETA-BODY-SENTINEL."},
	}
	cases := []string{
		"/alpha use sua skill e abra o chrome",
		"please /alpha review and /beta then /alpha again",
		"/alpha",
	}
	for _, typed := range cases {
		t.Run(typed, func(t *testing.T) {
			m := newSkillTestModel(t, installed...)
			next := submitInput(t, m, typed)
			row, ok := findTranscriptRow(next.transcript, rowUser)
			if !ok {
				t.Fatalf("missing user row: %#v", next.transcript)
			}
			if row.text != typed {
				t.Fatalf("user row = %q, want exactly what was typed %q", row.text, typed)
			}
			if strings.Contains(row.text, "BODY-SENTINEL") {
				t.Fatalf("skill body leaked into the user row: %q", row.text)
			}
			rendered := plainRender(t, next.renderRow(row, 100, buildRowContext(next.transcript)))
			if !strings.Contains(rendered, typed) {
				t.Fatalf("rendered transcript = %q, want typed line %q", rendered, typed)
			}
			if strings.Contains(rendered, "BODY-SENTINEL") {
				t.Fatalf("skill body leaked into the rendered transcript: %q", rendered)
			}
		})
	}
}

func TestSkillInvocationSessionTitleUsesTypedLine(t *testing.T) {
	installed := []skills.Skill{{Name: "alpha", Content: "TITLE-BODY-SENTINEL."}}
	m := newSkillTestModel(t, installed...)
	m, _ = prepareSkillWireModel(t, m)
	typed := "/alpha faça X"
	m.input.SetValue(typed)

	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := finishSkillRun(t, updated.(model), cmd)

	wantTitle := tuiSessionTitle(typed)
	if next.activeSession.Title != wantTitle {
		t.Fatalf("initial session title = %q, want typed title %q", next.activeSession.Title, wantTitle)
	}
	if strings.Contains(next.activeSession.Title, "TITLE-BODY-SENTINEL.") {
		t.Fatalf("skill body leaked into the initial session title: %q", next.activeSession.Title)
	}
	events, err := testSessionStoreOf(next).ReadEvents(next.activeSession.SessionID)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	if !sessionTitleIsAuto(next.activeSession.Title, events) {
		t.Fatalf("typed first-message title %q must still count as automatic", next.activeSession.Title)
	}
	digest := sessionTitleDigest(events)
	if !strings.Contains(digest, "User: "+typed) {
		t.Fatalf("title digest missing the typed line %q: %q", typed, digest)
	}
	if strings.Contains(digest, "TITLE-BODY-SENTINEL.") {
		t.Fatalf("skill body leaked into the title digest: %q", digest)
	}
}

func TestSkillInvocationWireAndResumeKeepExpandedContentSeparate(t *testing.T) {
	isolateSkillTestEnv(t)
	store := testSessionStore(t)
	provider := &fakeProvider{events: []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: "ok"},
		{Type: qgruntime.StreamEventDone},
	}}
	body := "Use desktop_snapshot e desktop_action. Regras: SKILL-BODY-SENTINEL."
	installed := []skills.Skill{{Name: "computer-use", Content: body}}
	m := newModel(context.Background(), Options{
		Cwd:          t.TempDir(),
		ProviderName: "openai",
		ModelName:    "gpt-4.1",
		Provider:     provider,
		Registry:     tools.NewRegistry(),
		SessionStore: store,
		LoadSkills:   func() []skills.Skill { return installed },
		AgentOptions: agent.Options{Skills: []agent.SkillInfo{{Name: "computer-use"}}},
	})
	m.desktopControlEnabled = true
	typed := "/computer-use use sua skill e abra o chrome no youtube"
	m.input.SetValue(typed)

	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	if cmd == nil {
		t.Fatal("expected skill submission to start an agent run")
	}
	updated, _ = next.Update(execCmd(cmd))
	next = updated.(model)

	if len(provider.requests) != 1 {
		t.Fatalf("expected one provider request, got %d", len(provider.requests))
	}
	wire := lastWireUserPrompt(t, provider)
	if !strings.Contains(wire, "SKILL-BODY-SENTINEL.") || !strings.Contains(wire, "use sua skill e abra o chrome no youtube") {
		t.Fatalf("model wire lost the skill body or user text: %q", wire)
	}
	if strings.Contains(wire, "/computer-use") {
		t.Fatalf("model wire should keep the expanded form without the skill token: %q", wire)
	}

	events, err := store.ReadEvents(next.activeSession.SessionID)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	var userPayload map[string]any
	for _, event := range events {
		if event.Type != sessions.EventMessage {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			t.Fatalf("decode event payload: %v", err)
		}
		if payload["role"] == "user" {
			userPayload = payload
			break
		}
	}
	if userPayload == nil {
		t.Fatalf("missing persisted user message in %#v", events)
	}
	content, _ := userPayload["content"].(string)
	if !strings.Contains(content, "SKILL-BODY-SENTINEL.") {
		t.Fatalf("persisted model content lost the skill body: %#v", userPayload)
	}
	if got := userPayload["displayContent"]; got != typed {
		t.Fatalf("persisted displayContent = %#v, want typed line %q", got, typed)
	}

	resumeModel := newModel(context.Background(), Options{SessionStore: store})
	resumeModel.input.SetValue("/resume " + next.activeSession.SessionID)
	resumeUpdated, resumeCmd := resumeModel.Update(testKey(tea.KeyEnter))
	resumed := resumeUpdated.(model)
	if resumeCmd != nil {
		t.Fatal("expected /resume to hydrate synchronously")
	}
	row, ok := findTranscriptRow(resumed.transcript, rowUser)
	if !ok {
		t.Fatalf("resumed transcript missing user row: %#v", resumed.transcript)
	}
	if row.text != typed {
		t.Fatalf("resumed user row = %q, want exactly what was typed %q", row.text, typed)
	}
	if strings.Contains(row.text, "SKILL-BODY-SENTINEL.") {
		t.Fatalf("skill body leaked into the resumed user row: %q", row.text)
	}
	rendered := plainRender(t, resumed.renderRow(row, 100, buildRowContext(resumed.transcript)))
	if !strings.Contains(rendered, typed) {
		t.Fatalf("rendered resumed transcript = %q, want typed line %q", rendered, typed)
	}
	if strings.Contains(rendered, "SKILL-BODY-SENTINEL.") {
		t.Fatalf("skill body leaked into the rendered resumed transcript: %q", rendered)
	}
}
