package tui

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func characterizationRenderModel(t *testing.T, altScreen bool) model {
	t.Helper()
	characterizationHermetic(t)
	oldProfile := lipgloss.Writer.Profile
	lipgloss.Writer.Profile = colorprofile.TrueColor
	t.Cleanup(func() {
		lipgloss.Writer.Profile = oldProfile
	})
	m := newModel(context.Background(), Options{Cwd: "workspace", ProviderName: "char-provider", ModelName: "char-model"})
	m.noColor = false
	m.width = 72
	m.height = 16
	m.altScreen = altScreen
	m.gitBranch = "main"
	now := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.transcript = initialTranscript()
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowUser, text: "inspect the workspace"})
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowReasoning, id: "reasoning_1", text: "first inspect, then answer"})
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowToolCall, id: "call_read", tool: "char_read", text: "tool call: char_read", arg: `{}`})
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowToolResult, id: "call_read", tool: "char_read", status: tools.StatusOK, text: "tool result: char_read ok workspace clean", detail: "workspace clean"})
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowAssistant, text: "workspace is clean", final: true, turnTools: 1})
	return m
}

func characterizeRenderLines(log *characterizationLog, label string, content string) {
	log.add("render %s bytes=%d lines=%d", label, len(content), len(strings.Split(content, "\n")))
	for index, line := range strings.Split(content, "\n") {
		log.add("render %s line=%02d value=%s", label, index, strconv.Quote(line))
	}
}

func TestTUIRenderCharacterization(t *testing.T) {
	log := newCharacterizationLog(t)
	for _, altScreen := range []bool{true, false} {
		m := characterizationRenderModel(t, altScreen)
		label := "inline"
		if altScreen {
			label = "alt-screen"
		}
		view := m.View()
		log.add("render %s alt_screen_flag=%t", label, view.AltScreen)
		characterizeRenderLines(log, label, plainRender(t, view))
	}
	assertCharacterizationGolden(t, "render-modes", log)
}
