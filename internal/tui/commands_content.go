package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
)

func (m model) dispatchUsageCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.picker = &commandPicker{kind: pickerUsage, title: "Uso"}
	return m, nil
}

func (m model) dispatchHelpCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: helpText()})
	return m, nil
}

func (m model) dispatchToolsCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.toolsText()})
	return m, nil
}

func (m model) dispatchSkillsCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if picker := m.newSkillPicker(); picker != nil {
		m.picker = picker
		return m, nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.skillsText()})
	return m, nil
}

func (m model) dispatchMCPCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(command.text) == "" {
		return m.openMCPManager(), nil
	}
	return m.startMCPTranscriptCommand(command.text)
}

func (m model) dispatchImageCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	next, cmd := m.handleImageCommand(command.text)
	return next, cmd
}

func (m model) dispatchImagemCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleImagemCommand(command.text)
}

func (m model) dispatchVideoCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleVideoCommand(command.text)
}

func (m model) dispatchUnknownCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if next, cmd, handled := m.handleUserCommand(command.text, command.text); handled {
		return next, cmd
	}
	if next, cmd, handled := m.handleSkillCommand(command.text); handled {
		return next, cmd
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{
		kind: actionAppendError,
		text: "unknown command: " + command.text,
	})
	return m, nil
}

func (m model) dispatchBashCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	cmdText := strings.TrimSpace(command.text)
	if cmdText == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Usage: !<shell command>"})
		return m, nil
	}
	if m.permissionMode != agent.PermissionModeUnsafe {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "Shell escape (!) is disabled in " + string(m.permissionMode) + " mode — it bypasses the sandbox. Relaunch with --dangerously-skip-permissions to run shell commands directly.",
		})
		return m, nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "$ " + cmdText})
	return m, runBashEscape(m.cwd, cmdText)
}

func (m model) dispatchPromptCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if intent, ok := detectMCPSetupIntent(command.text); ok {
		return m.openMCPAddWizardFromIntent(intent), nil
	}
	return m.launchPrompt(command.text)
}
