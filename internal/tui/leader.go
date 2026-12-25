package tui

import (
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

const leaderTimeout = 2 * time.Second

var leaderCommandByKey = map[rune]string{
	'm': "/model",
	'P': "/plan",
	'M': "/stt-model",
	'v': "/voice",
	'c': "/clear",
	'C': "/context",
	's': "/stop",
	'i': "/image",
	'r': "/resume",
	'u': "/rewind",
	't': "/tools",
	'R': "/retry",
}

type leaderExpiredMsg struct {
	seq int
}

func (m model) canArmLeader() bool {
	return m.noBlockingModal() && !m.transcriptDetailed && !m.subchat.active && !m.helpOverlay && !m.leaderHelpOverlay
}

func (m model) armLeader() (model, tea.Cmd) {
	m.leaderPending = true
	m.leaderSeq++
	seq := m.leaderSeq
	return m, tea.Tick(leaderTimeout, func(time.Time) tea.Msg {
		return leaderExpiredMsg{seq: seq}
	})
}

func (m model) clearLeader() model {
	m.leaderPending = false
	m.leaderSeq++
	return m
}

func (m model) handleLeaderKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keyCtrl(msg, 'x') {
		return m.clearLeader(), nil
	}
	if keyIs(msg, tea.KeyEsc) {
		return m.clearLeader(), nil
	}
	if keyCtrl(msg, 's') {
		m = m.clearLeader()
		return m.handleInterleaveEnter(msg)
	}
	if keyText(msg) == "?" && !keyAlt(msg) && !keyHasMod(msg, tea.ModCtrl) {
		m = m.clearLeader()
		m.leaderHelpOverlay = true
		return m, nil
	}
	key, ok := leaderSecondKey(msg)
	if !ok {
		return m.clearLeader(), nil
	}
	slash, mapped := leaderCommandByKey[key]
	if !mapped {
		return m.clearLeader(), nil
	}
	m = m.clearLeader()
	return m.executeSlash(slash)
}

func leaderHelpBindings() []keybinding {
	return []keybinding{
		{"Ctrl+X m", i18n.T("tui.notice.leader.model")},
		{"Ctrl+X P", i18n.T("tui.notice.leader.plan")},
		{"Ctrl+X M", i18n.T("tui.notice.leader.sttModel")},
		{"Ctrl+X v", i18n.T("tui.notice.leader.voice")},
		{"Ctrl+X c", i18n.T("tui.notice.leader.clear")},
		{"Ctrl+X C", i18n.T("tui.notice.leader.context")},
		{"Ctrl+X s", i18n.T("tui.notice.leader.stop")},
		{"Ctrl+X Ctrl+S", i18n.T("tui.notice.leader.sendNow")},
		{"Ctrl+X i", i18n.T("tui.notice.leader.image")},
		{"Ctrl+X r", i18n.T("tui.notice.leader.resume")},
		{"Ctrl+X u", i18n.T("tui.notice.leader.rewind")},
		{"Ctrl+X t", i18n.T("tui.notice.leader.tools")},
		{"Ctrl+X R", i18n.T("tui.notice.leader.retry")},
		{"Ctrl+X ?", i18n.T("tui.notice.leader.list")},
	}
}

func renderLeaderHelpLines(innerWidth int) []string {
	groups := []keybindingGroup{{
		title:    i18n.T("tui.notice.leader.groupTitle"),
		bindings: leaderHelpBindings(),
	}}
	keyColumn := keybindingKeyColumnWidth(groups)
	lines := make([]string, 0, 32)
	for index, group := range groups {
		if index > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, qgTheme.accent.Render(group.title))
		for _, binding := range group.bindings {
			lines = append(lines, formatKeybindingLine(binding, keyColumn, innerWidth))
		}
	}
	lines = append(lines, "")
	lines = append(lines, qgTheme.faint.Render(i18n.T("tui.notice.leader.footer")))
	return lines
}

func (m model) renderLeaderHelpOverlay(width int) string {
	overlayWidth := keybindingHelpOverlayWidth(width)
	lines := renderLeaderHelpLines(overlayWidth - 4)
	block := styledBlockFillTitle(overlayWidth, i18n.T("tui.final.leader.title"), lines, qgTheme.line, lipgloss.NewStyle())
	return centerRenderedBlock(block, width)
}

func leaderSecondKey(msg tea.KeyMsg) (rune, bool) {
	if keyHasMod(msg, tea.ModCtrl) || keyAlt(msg) {
		return 0, false
	}
	text := keyText(msg)
	if runes := []rune(text); len(runes) == 1 && unicode.IsLetter(runes[0]) {
		return runes[0], true
	}
	code := keyCode(msg)
	if code >= 'a' && code <= 'z' {
		if keyShift(msg) {
			return code - ('a' - 'A'), true
		}
		return code, true
	}
	if code >= 'A' && code <= 'Z' {
		return code, true
	}
	return 0, false
}
