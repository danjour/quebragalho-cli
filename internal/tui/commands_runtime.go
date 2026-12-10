package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func (m model) dispatchExitCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.loopActive() && m.loopLeavePrompt != commandExit {
		m.loopLeavePrompt = commandExit
		m = m.appendLoopSystem(m.loopFooterSummary() + " active — closing the session stops them. Run /exit again to confirm, or /loop stop all first.")
		return m, nil
	}
	m.loopLeavePrompt = commandEmpty
	if m.videoJobsActive() && !m.videoExitArmed {
		m.videoExitArmed = true
		count := len(m.videoJobs.Active())
		warning := fmt.Sprintf("%d vídeo(s) em andamento — sair cancela a geração e devolve a reserva. Rode /exit de novo para confirmar.", count)
		if m.videoJobs.Downloading() {
			warning = "Download de vídeo em curso — sair agora perde um vídeo já cobrado. Rode /exit de novo para confirmar."
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: warning,
		})
		return m, nil
	}
	m.videoExitArmed = false
	m.cancelRun()
	m.exiting = true
	if len(m.flushRunIDs) > 0 {
		return m, nil
	}
	return m.quit()
}

func (m model) dispatchPermissionsCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.permissionsText()})
	return m, nil
}

func (m model) dispatchPSCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if len(m.backgroundTerminalSessions()) == 0 {
		return m.showTransientNoticeInline("No background terminals running.", transientNoticeInfo), nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.backgroundTerminalsText()})
	return m, nil
}

func (m model) dispatchStopCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.stopBackgroundTerminalsText(command.text)})
	return m, nil
}

func (m model) dispatchAttachCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.attachTerminalCommand(command.text)
}

func (m model) dispatchSandboxSetupCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.startSandboxSetupCommand(command.text)
}

func (m model) dispatchContextCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.contextText()})
	return m, nil
}

func (m model) dispatchDebugCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.debugText()})
	return m, nil
}

func (m model) dispatchDoctorCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.startDoctorCommand(command.text)
}

func (m model) dispatchLogoutCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.pending || m.loopActive() {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: "/logout: stop the current run first."})
		return m, nil
	}
	if m.logout == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: "/logout is not available in this session."})
		return m, nil
	}
	summary, err := m.logout()
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: redaction.ErrorMessage(err, redaction.Options{})})
		return m, nil
	}
	m.farewell = summary.Message
	return m.dispatchCommand(parsedCommand{kind: commandExit})
}

func (m model) dispatchAddDirCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m = m.handleAddDirCommand(command.text)
	return m, nil
}
