package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"strings"
)

func (m model) handleLoopTick(msg loopTickMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.loopSeq || len(m.loops) == 0 {
		m.loopTicking = false
		return m, nil
	}
	var fireCmd tea.Cmd
	m, fireCmd = m.fireDueLoopIfIdle()
	return m, tea.Batch(fireCmd, m.scheduleLoopTick())
}

func (m model) handleSubagentStopDone(msg subagentStopDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		delete(m.subagents.pendingStop, msg.key)
		m = m.showTransientNoticeInline(i18n.T(i18n.KeyTUINoticeStopSubagent, strings.TrimSpace(msg.err.Error())), transientNoticeWarning)
	}
	return m, nil
}
