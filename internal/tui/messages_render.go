package tui

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

func (m model) handleComposerBlink(msg composerBlinkMsg) (tea.Model, tea.Cmd) {
	if !m.composerBlinkTicking || msg.seq != m.composerBlinkSeq {
		return m, nil
	}
	switch {
	case !m.terminalFocused:
		m.composerCursorVisible = false
		m.composerBlinkTicking = false
		return m, nil
	case m.now().Sub(m.lastCharTime) < composerTypingIdleThreshold:
		m.composerCursorVisible = true
		m.composerBlinkIdleTicks = 0
	default:
		m.composerBlinkIdleTicks++
		if m.composerBlinkIdleTicks >= composerBlinkIdleTicksBeforeSettle {
			m.composerCursorVisible = true
			m.composerBlinkTicking = false
			return m, nil
		}
		m.composerCursorVisible = !m.composerCursorVisible
	}
	return m, composerBlinkCmd(m.composerBlinkSeq)
}

func (m model) handleBackgroundColor(msg tea.BackgroundColorMsg) (tea.Model, tea.Cmd) {
	m.hasDarkBg = msg.IsDark()
	applyTheme(m.themeMode, m.hasDarkBg)
	return m, nil
}

func (m model) handleSpinnerTick(msg spinner.TickMsg) (tea.Model, tea.Cmd) {
	m.stampSwarmDone()
	m.housekeepSubagents(m.now())
	if m.subchat.active {
		if row, ok := m.subchatPanelRow(); ok && row.state == subagentRunning {
			m.subchat.pollReload(m.sessionStore, m.now())
		}
	}
	if !m.pending && !m.compactInFlight && !m.doctorInFlight && m.accountLogin == nil {
		if m.sidebarHasAgents() && !m.reducedMotion {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			m.spinnerPhase++
			m.spinnerTicking = true
			return m, cmd
		}
		if m.subagentsPanelVisible() {
			m.spinnerTicking = true
			return m, subagentTickCmd()
		}
		m.spinnerTicking = false
		return m, nil
	}
	m.spinnerTicking = true
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	if !m.reducedMotion {
		m.spinnerPhase++
	}
	if m.compactInFlight {
		if !m.reducedMotion {
			m.compactFrame++
		}
		text, cardState := m.compactText(true)
		m = m.setCompactStatusRow(text, cardState)
	}
	if m.doctorInFlight {
		if !m.reducedMotion {
			m.doctorFrame++
		}
		m = m.setDoctorStatusRow(m.doctorConnectivityRunningText(), doctorCardStateRunning)
	}
	return m, cmd
}

func (m model) handleStreamingFadeTick(msg streamingFadeTickMsg) (tea.Model, tea.Cmd) {
	if !m.fadeActive {
		return m, nil
	}
	return m, streamingFadeTick()
}

func (m model) handleStreamClearFlush(msg streamClearFlushMsg) (tea.Model, tea.Cmd) {
	cmd, _ := m.streamTransition(StreamEvClearFlush, streamArgs{})
	return m, cmd
}
