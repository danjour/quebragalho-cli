package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"time"
)

func (m model) handleDoctorCommandResult(msg doctorCommandResultMsg) (tea.Model, tea.Cmd) {
	if msg.id == 0 || msg.id == m.doctorCommandSeq {
		m.doctorInFlight = false
		m.doctorFrame = 0
		m = m.setDoctorStatusRow(msg.text, "")
	}
	return m, nil
}

func (m model) handleSandboxSetupCommandResult(msg sandboxSetupCommandResultMsg) (tea.Model, tea.Cmd) {
	if msg.id == 0 || msg.id == m.sandboxSetupSeq {
		m.sandboxSetupInFlight = false
		m = m.setSandboxSetupStatusRow(sandboxSetupResultText(msg.result))
	}
	return m, nil
}

func (m model) handlePRState(msg prStateMsg) (tea.Model, tea.Cmd) {
	m.prState = msg.state
	if strings.TrimSpace(msg.branch) != "" {
		m.gitBranch = strings.TrimSpace(msg.branch)
	}
	return m, nil
}

func (m model) handlePRWatcherStarted(msg prWatcherStartedMsg) (tea.Model, tea.Cmd) {
	if msg.stop == nil {
		return m, nil
	}
	if m.prWatcherStop != nil {
		m.prWatcherStop()
	}
	m.prWatcherStop = msg.stop
	return m, nil
}

func (m model) handleBashResult(msg bashResultMsg) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: msg.output})
	return m, nil
}

func (m model) handleStatuslineTick(msg statuslineTickMsg) (tea.Model, tea.Cmd) {
	cmd, err := m.statusTransition(StatusEvTick, statusArgs{gen: msg.gen})
	if err != nil {
		return m, nil
	}
	if !m.statuslineCommandActive() {
		return m, nil
	}
	refresh := time.Duration(m.statuslineCfg.EffectiveRefreshMs()) * time.Millisecond
	delay := refresh
	if !m.statuslineCmdStartedAt.IsZero() {
		if remaining := refresh - m.now().Sub(m.statuslineCmdStartedAt); remaining > 0 && remaining < delay {
			delay = remaining
		}
	}
	return m, batchCommands(cmd, statuslineTickCmdAfter(delay, m.statuslineTickGen))
}
