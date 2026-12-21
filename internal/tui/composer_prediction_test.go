package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func predictionModel(t *testing.T) model {
	t.Helper()
	m := newModel(context.Background(), Options{Provider: &fakeProvider{}})
	m.composerPredictionsEnabled = true
	m.activeSession.SessionID = "s1"
	m.runID = 3
	return m
}

func showPrediction(t *testing.T, m model, raw string) model {
	t.Helper()
	m = m.offerComposerPrediction(raw)
	if m.composerPrediction.text == "" {
		t.Fatalf("suggestion %q was not offered", raw)
	}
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
		`"a" e "b"`:            `"a" e "b"`,
		"!git push --force":    "",
		`"!rm -rf ."`:          "",
		"/clear":               "",
		"   ":                  "",
		strings.Repeat("a", composerPredictionMaxRunes+1): "",
	}
	for raw, want := range cases {
		if got := parseComposerPrediction(raw); got != want {
			t.Errorf("parseComposerPrediction(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNextMessageStreamFilterHidesTheBlockAtEverySplit(t *testing.T) {
	stream := "Pronto, use <b>.\n\n<next_message>abre o PR</next_message>"
	want := "Pronto, use <b>.\n\n"
	for cut := 0; cut <= len(stream); cut++ {
		var f nextMessageStreamFilter
		if got := f.write(stream[:cut]) + f.write(stream[cut:]); got != want {
			t.Fatalf("split at %d: got %q, want %q", cut, got, want)
		}
	}
	var f nextMessageStreamFilter
	var got strings.Builder
	for _, r := range stream {
		got.WriteString(f.write(string(r)))
	}
	if got.String() != want {
		t.Fatalf("rune by rune: got %q, want %q", got.String(), want)
	}
	if flushed := f.finish(); flushed != "" {
		t.Fatalf("finish after a valid final block released %q", flushed)
	}

	// A tag cited mid-sentence, or followed by more prose, is ordinary text:
	// everything held must come back out unchanged.
	for _, cited := range []string{
		"Ver <next_message>exemplo</next_message> aqui.\nFim.",
		"Pronto.\n<next_message>abre o PR</next_message> depois disso.",
	} {
		var cf nextMessageStreamFilter
		var visible strings.Builder
		for _, r := range cited {
			visible.WriteString(cf.write(string(r)))
		}
		visible.WriteString(cf.finish())
		if visible.String() != cited {
			t.Fatalf("cited tag altered the stream: got %q, want %q", visible.String(), cited)
		}
	}

	// An unclosed candidate at the end of the run is released by finish; a
	// step boundary settles with finish semantics too, dropping even a
	// closed candidate (as the stored history strips it); reset drops it.
	var uf nextMessageStreamFilter
	if got := uf.write("Pronto.\n<next_message>abre o PR") + uf.finish(); got != "Pronto.\n<next_message>abre o PR" {
		t.Fatalf("unclosed candidate: got %q", got)
	}
	var sf nextMessageStreamFilter
	_ = sf.write("Pronto.\n<next_message>abre o PR</next_message>")
	if got := sf.finish(); got != "" {
		t.Fatalf("finish at a step boundary released a closed block %q", got)
	}

	// A second opening on its own line supersedes the first candidate: the
	// earlier block becomes plain text and only the last one is hidden,
	// mirroring SplitNextMessage.
	var nf nextMessageStreamFilter
	if got := nf.write("<next_message>exemplo\n<next_message>abre o PR</next_message>") + nf.finish(); got != "<next_message>exemplo\n" {
		t.Fatalf("second opening on its own line: got %q", got)
	}
	var rf nextMessageStreamFilter
	_ = rf.write("Pronto.\n<next_mess")
	rf.reset()
	if got := rf.write("de novo") + rf.finish(); got != "de novo" {
		t.Fatalf("after reset: got %q", got)
	}
}

func TestFinishedTurnOffersTheAgentSuggestionOnlyWhenIdle(t *testing.T) {
	done := agentResponseMsg{runID: 3, rows: []transcriptRow{{kind: rowAssistant, text: "pronto", final: true}}, nextMessage: "pode abrir o PR"}
	for _, tc := range []struct {
		name string
		msg  agentResponseMsg
		edit func(*model)
		want bool
	}{
		{name: "success", msg: done, want: true},
		{name: "error", msg: agentResponseMsg{runID: 3, err: context.DeadlineExceeded, nextMessage: "pode"}, want: false},
		{name: "no suggestion", msg: agentResponseMsg{runID: 3}, want: false},
		{name: "shell command", msg: agentResponseMsg{runID: 3, nextMessage: "!git push --force"}, want: false},
		{name: "disabled", msg: done, edit: func(m *model) { m.composerPredictionsEnabled = false }, want: false},
		{name: "draft", msg: done, edit: func(m *model) { m.input.SetValue("já estou escrevendo") }, want: false},
		{name: "spec review", msg: done, edit: func(m *model) { m.pendingSpecReview = &pendingSpecReviewPrompt{} }, want: false},
		{name: "account switch", msg: done, edit: func(m *model) { m.accountAutoSwitchResumePending = true }, want: false},
		{name: "loop iteration", msg: done, edit: func(m *model) { m.activeLoopID = "loop-1" }, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := predictionModel(t)
			m.pending = true
			m.activeRunID = 3
			if tc.edit != nil {
				tc.edit(&m)
			}
			updated, _ := m.Update(tc.msg)
			if got := updated.(model).composerPrediction.text != ""; got != tc.want {
				t.Fatalf("suggestion offered = %v, want %v", got, tc.want)
			}
		})
	}

	waiting := predictionModel(t)
	waiting.pendingAskUser = &pendingAskUserPrompt{}
	if waiting.offerComposerPrediction("pode").composerPrediction.text != "" {
		t.Fatal("a pending ask_user prompt owns the composer")
	}
}

func TestComposerPredictionGhostAcceptsWithTabOrRightWithoutSending(t *testing.T) {
	acceptCacheTrueColor(t)
	m := showPrediction(t, predictionModel(t), `"pode abrir o PR"`)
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
		if next.composerValue() != "pode abrir o PR" || next.pending {
			t.Fatalf("key %v: composer=%q pending=%v", key, next.composerValue(), next.pending)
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

func TestComposerSelectionKeepsHiddenPredictionFromBeingInserted(t *testing.T) {
	m := typeRunes(t, showPrediction(t, predictionModel(t), "pode abrir o PR"), "pode")
	m.composerSelection = composerSelectionState{active: true, anchor: 0, cursor: 4}
	if _, ok := m.visibleComposerPrediction(); ok {
		t.Fatal("selection must hide the ghost")
	}
	for _, key := range []rune{tea.KeyTab, tea.KeyRight} {
		if got := pressPredictionKey(t, m, key).composerValue(); got != "pode" {
			t.Fatalf("key %v inserted the hidden prediction: %q", key, got)
		}
	}
}

func TestComposerPredictionScopedToSessionAndRun(t *testing.T) {
	m := showPrediction(t, predictionModel(t), "pode")
	other := m
	other.activeSession.SessionID = "s2"
	if _, ok := other.visibleComposerPrediction(); ok {
		t.Fatal("a prediction must not leak into another session")
	}
	if running := m.beginRun(func() {}); running.composerPrediction.text != "" {
		t.Fatal("starting a run must drop the prediction")
	}
}

func TestLeavingBTWCarriesPredictionPreferenceToParent(t *testing.T) {
	m := newBTWTestModel(t)
	m.composerPredictionsEnabled = true
	m.composerPrediction = composerPrediction{sessionID: m.activeSession.SessionID, runID: m.runID, text: "pode abrir o PR"}
	side, _ := m.handleBTWCommand("")
	if _, ok := side.visibleComposerPrediction(); ok {
		t.Fatal("the BTW conversation must not show the parent's prediction")
	}
	side.composerPredictionsEnabled = false
	parent, _ := side.leaveBTW()
	if parent.composerPredictionsEnabled || parent.composerPrediction.text != "" {
		t.Fatalf("disabling inside /btw must reach the parent: enabled=%v prediction=%q", parent.composerPredictionsEnabled, parent.composerPrediction.text)
	}
}

func TestComposerPositionAtVisualCellFollowsPredictionViewport(t *testing.T) {
	m := predictionModel(t)
	draft := strings.Repeat("a", 32)
	m.composer = composerState{text: draft, cursor: 32}
	m.composerActive = true
	m.composerPrediction = composerPrediction{
		sessionID: m.activeSession.SessionID,
		runID:     m.runID,
		text:      draft + strings.Repeat("b", 8),
	}
	if _, ok := m.visibleComposerPrediction(); !ok {
		t.Fatal("prediction must be visible for this test")
	}
	// Ghost text wraps to 5 lines at width 10; the viewport scrolls one line
	// so the first drawn cell is rune 8 of the draft, not rune 0.
	pos, ok := m.composerPositionAtVisualCell(2, 0, 10)
	if !ok {
		t.Fatal("click on the first visible line must resolve")
	}
	if pos != 8 {
		t.Fatalf("first visible cell = %d, want 8 (the prediction scrolled the viewport one line)", pos)
	}
	// The last visible line is ghost-only text: the click must clamp to the
	// typed draft, never select prediction characters.
	pos, ok = m.composerPositionAtVisualCell(2, 3, 10)
	if !ok {
		t.Fatal("click on the last visible line must resolve")
	}
	if pos != 32 {
		t.Fatalf("click on prediction text = %d, want 32 (clamped to the draft)", pos)
	}
}
