package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func predictionEvents(t *testing.T, messages ...[2]string) []sessions.Event {
	t.Helper()
	events := make([]sessions.Event, 0, len(messages))
	for _, message := range messages {
		payload, err := json.Marshal(map[string]any{"role": message[0], "content": message[1]})
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, sessions.Event{Type: sessions.EventMessage, Payload: payload})
	}
	return events
}

func predictionModel(t *testing.T, reply string) (model, *fakeProvider) {
	t.Helper()
	provider := &fakeProvider{events: []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: reply},
		{Type: qgruntime.StreamEventDone},
	}}
	m := newModel(context.Background(), Options{Provider: provider})
	m.composerPredictionsEnabled = true
	m.activeSession.SessionID = "s1"
	m.runID = 3
	m.sessionEvents = predictionEvents(t,
		[2]string{"user", "corrige o teste do parser"},
		[2]string{"assistant", "Corrigi e os testes passaram. Quer que eu abra o PR?"},
	)
	return m, provider
}

func showPrediction(t *testing.T, m model) model {
	t.Helper()
	m, cmd := m.maybeRequestComposerPrediction()
	if cmd == nil {
		t.Fatal("eligible idle turn should request a prediction")
	}
	msg, ok := cmd().(composerPredictionMsg)
	if !ok {
		t.Fatalf("command returned %T, want composerPredictionMsg", msg)
	}
	m, _ = m.handleComposerPrediction(msg)
	return m
}

func pressPredictionKey(t *testing.T, m model, code rune) model {
	t.Helper()
	updated, _ := m.Update(testKey(code))
	return updated.(model)
}

func TestParseComposerPrediction(t *testing.T) {
	cases := map[string]string{
		"  pode abrir\n o PR ": "pode abrir o PR",
		`"roda os testes"`:     "roda os testes",
		"“faz o merge”":        "faz o merge",
		"`git push`":           "git push",
		"User: manda ver":      "manda ver",
		`"a" e "b"`:            `"a" e "b"`,
		"NO_PREDICTION":        "",
		"`NO_PREDICTION`":      "",
		"   ":                  "",
		strings.Repeat("a", composerPredictionMaxRunes+1): "",
	}
	for raw, want := range cases {
		if got := parseComposerPrediction(raw); got != want {
			t.Errorf("parseComposerPrediction(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestComposerPredictionContextNeedsAnswerAndKeepsItsEnding(t *testing.T) {
	unanswered := predictionEvents(t, [2]string{"assistant", "oi"}, [2]string{"user", "faz X"})
	if got := composerPredictionContext(unanswered); got != "" {
		t.Fatalf("conversation ending in a user message must not be predicted, got %q", got)
	}

	answer := strings.Repeat("x", composerPredictionMaxAssistantRunes) + " Quer que eu abra o PR?"
	got := composerPredictionContext(predictionEvents(t, [2]string{"user", "faz X"}, [2]string{"assistant", answer}))
	if !strings.HasPrefix(got, "User: faz X\n\nAssistant: …") || !strings.HasSuffix(got, "Quer que eu abra o PR?") {
		t.Fatalf("long answers must keep their closing question:\n%.120q", got)
	}
}

func TestComposerPredictionRequestRunsOnlyWhenIdleAndEnabled(t *testing.T) {
	cases := []struct {
		name string
		edit func(*model)
	}{
		{name: "disabled", edit: func(m *model) { m.composerPredictionsEnabled = false }},
		{name: "draft", edit: func(m *model) { m.input.SetValue("já estou escrevendo") }},
		{name: "run started", edit: func(m *model) { m.pending = true }},
		{name: "ask_user", edit: func(m *model) { m.pendingAskUser = &pendingAskUserPrompt{} }},
		{name: "no answer", edit: func(m *model) { m.sessionEvents = predictionEvents(t, [2]string{"user", "oi"}) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, provider := predictionModel(t, "pode")
			tc.edit(&m)
			if _, cmd := m.maybeRequestComposerPrediction(); cmd != nil {
				t.Fatal("ineligible state started a prediction request")
			}
			if len(provider.requests) != 0 {
				t.Fatal("provider must not be called")
			}
		})
	}

	m, provider := predictionModel(t, "pode")
	m, cmd := m.maybeRequestComposerPrediction()
	if cmd == nil || m.composerPredictionCancel == nil {
		t.Fatal("eligible state should start a cancellable request")
	}
	if len(provider.requests) != 0 {
		t.Fatal("provider work must stay inside the returned command")
	}
	cmd()
	request := provider.requests[0]
	if len(request.Messages) != 2 || len(request.Tools) != 0 ||
		!strings.Contains(request.Messages[0].Content, composerPredictionSkipReply) ||
		!strings.Contains(request.Messages[1].Content, "Assistant: Corrigi e os testes passaram. Quer que eu abra o PR?") {
		t.Fatalf("unexpected prediction request: %#v", request)
	}
}

func TestSuccessfulTurnRequestsPredictionAndErrorDoesNot(t *testing.T) {
	done := agentResponseMsg{runID: 3, rows: []transcriptRow{{kind: rowAssistant, text: "pronto", final: true}}}
	for _, tc := range []struct {
		name string
		msg  agentResponseMsg
		edit func(*model)
		want bool
	}{
		{name: "success", msg: done, want: true},
		{name: "error", msg: agentResponseMsg{runID: 3, err: context.DeadlineExceeded}, want: false},
		{name: "loop iteration", msg: done, edit: func(m *model) { m.activeLoopID = "loop-1" }, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := predictionModel(t, "pode")
			m.pending = true
			m.activeRunID = 3
			if tc.edit != nil {
				tc.edit(&m)
			}
			updated, _ := m.Update(tc.msg)
			if got := updated.(model).composerPredictionCancel != nil; got != tc.want {
				t.Fatalf("prediction requested = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestComposerPredictionGhostAcceptsWithTabOrRightWithoutSending(t *testing.T) {
	acceptCacheTrueColor(t)
	m, provider := predictionModel(t, `"pode abrir o PR"`)
	m = showPrediction(t, m)
	if got := plainRender(t, m.composerLine(80)); !strings.Contains(got, "pode abrir o PR") {
		t.Fatalf("ghost text missing from composer: %q", got)
	}

	typed := typeRunes(t, m, "pode")
	if _, ok := typed.visibleComposerPrediction(); !ok {
		t.Fatal("ghost must stay while the draft is a prefix of the prediction")
	}
	typed.composerCursorVisible = true
	line := typed.composerLine(80)
	if !strings.Contains(line, qgTheme.ink.Inline(true).Render("pode")) || !strings.Contains(line, qgTheme.faint.Inline(true).Render("abrir o PR")) {
		t.Fatalf("draft must render as ink and the rest of the prediction dimmed, got %q", line)
	}
	for _, key := range []rune{tea.KeyTab, tea.KeyRight} {
		next := pressPredictionKey(t, typed, key)
		if next.composerValue() != "pode abrir o PR" || next.pending || len(provider.requests) != 1 {
			t.Fatalf("key %v: composer=%q pending=%v requests=%d", key, next.composerValue(), next.pending, len(provider.requests))
		}
	}

	diverged := typeRunes(t, m, "não")
	if _, ok := diverged.visibleComposerPrediction(); ok {
		t.Fatal("ghost must hide once the draft diverges")
	}
	if got := pressPredictionKey(t, diverged, tea.KeyRight).composerValue(); got != "não" {
		t.Fatalf("Right without a ghost must keep the draft, got %q", got)
	}
}

func TestComposerPredictionDroppedWhenStale(t *testing.T) {
	m, _ := predictionModel(t, "pode")
	m, cmd := m.maybeRequestComposerPrediction()
	msg := cmd().(composerPredictionMsg)

	if next, _ := m.cancelComposerPrediction().handleComposerPrediction(msg); next.composerPrediction.text != "" {
		t.Fatal("a cancelled request must not publish its prediction")
	}
	newRun := m
	newRun.runID++
	if next, _ := newRun.handleComposerPrediction(msg); next.composerPrediction.text != "" {
		t.Fatal("a prediction from an older run must be dropped")
	}

	shown, _ := m.handleComposerPrediction(msg)
	shown.activeSession.SessionID = "s2"
	if _, ok := shown.visibleComposerPrediction(); ok {
		t.Fatal("a prediction must not leak into another session")
	}

	ctx, cancel := context.WithCancel(context.Background())
	running := m
	running.composerPredictionCancel = cancel
	running = running.beginRun(func() {})
	if ctx.Err() == nil || running.composerPredictionCancel != nil || running.composerPrediction.text != "" {
		t.Fatal("starting a run must cancel the in-flight prediction")
	}
}

func TestBTWRoutesParentPredictionToHiddenParent(t *testing.T) {
	m := newBTWTestModel(t)
	m.runID = 7
	m.composerPredictionsEnabled = true
	side, _ := m.handleBTWCommand("")

	msg := composerPredictionMsg{seq: side.btw.parent.composerPredictionSeq, sessionID: m.activeSession.SessionID, runID: 7, text: "pode abrir o PR"}
	routed, _, ok := side.routeBTWParentMessage(msg)
	if !ok {
		t.Fatal("parent prediction was not routed to the hidden parent")
	}
	if routed.composerPrediction.text != "" || routed.btw.parent.composerPrediction.text != "pode abrir o PR" {
		t.Fatalf("prediction landed on the wrong session: side=%q parent=%q", routed.composerPrediction.text, routed.btw.parent.composerPrediction.text)
	}
}

func TestComposerPredictionUsageCountsWithoutReplacingContextMeter(t *testing.T) {
	m := batchThreeLiveModel(t)
	m, _ = m.recordUsageEvent(m.modelName, qgruntime.Usage{InputTokens: 12}, transcriptRow{})
	before := m.usageTracker.Summary().RecordCount

	stale := composerPredictionMsg{seq: m.composerPredictionSeq + 1, modelID: m.modelName, usage: qgruntime.Usage{InputTokens: 300, OutputTokens: 5}, usageSeen: true}
	m, _ = m.handleComposerPrediction(stale)
	if got := m.usageTracker.Summary().RecordCount; got != before+1 {
		t.Fatalf("prediction usage must be recorded even when stale: records %d -> %d", before, got)
	}
	if m.lastUsage.TotalTokens != 12 {
		t.Fatalf("prediction usage replaced the context meter: %+v", m.lastUsage)
	}
}
