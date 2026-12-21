package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func (m model) dispatchClearCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.pending || m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "A run is in progress. Press Esc to cancel it first, then " + command.name + "."})
		return m, nil
	}
	return m.startNewSession(), nil
}

func (m model) dispatchBTWCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleBTWCommand(command.text)
}

func (m model) dispatchAgoraCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleAgoraCommand(command.text)
}

func (m model) dispatchLoopCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleLoopCommand(command.text)
}

func (m model) dispatchGoalCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleGoalCommand(command.text)
}

func (m model) dispatchSearchCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.searchText(command.text)})
	return m, nil
}

func (m model) dispatchResumeCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T("tui.final.resume.busy"),
		})
		return m, nil
	}
	if strings.TrimSpace(command.text) == "" {
		if next, ok := m.openSessionPicker(); ok {
			return next, nil
		}
	}
	text := ""
	m, text = m.handleResumeCommand(command.text)
	if strings.HasPrefix(text, sessionsCardsPrefix) {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{
			kind: rowSystem,
			tool: "sessions",
			text: strings.TrimPrefix(text, sessionsCardsPrefix),
		})
	} else if text != "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	}
	return m, nil
}

func (m model) dispatchRenameCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if title := strings.TrimSpace(command.text); title != "" {
		return m.renameActiveSession(title), nil
	}
	return m.openSessionRenamePrompt(), nil
}

func (m model) dispatchForkCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleForkCommand(command.text)
}

func (m model) handleForkCommand(title string) (model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkBusy),
		})
		return m, nil
	}
	if m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkCompacting),
		})
		return m, nil
	}
	if m.btw.active {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkBTW),
		})
		return m, nil
	}
	parentID := strings.TrimSpace(m.activeSession.SessionID)
	if m.sessionStore == nil || parentID == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkNoSession),
		})
		return m, nil
	}
	if m.snapshotWriter != nil {
		m.snapshotWriter.Flush(2 * time.Second)
	}
	trimmedTitle := strings.TrimSpace(title)
	fork, err := m.sessionStore.Fork(parentID, sessions.ForkInput{
		Title:            trimmedTitle,
		Cwd:              m.cwd,
		ModelID:          m.modelName,
		Provider:         m.providerName,
		ProviderName:     m.providerIdentityName(),
		ProviderAccounts: m.sessionProviderAccountsSnapshot(),
		ReasoningEffort:  string(m.reasoningEffort),
	})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkFailed, err.Error()),
		})
		return m, nil
	}
	next, errText := m.handleResumeCommand(fork.SessionID)
	if errText != "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T(i18n.KeyTUISessionForkFailed, errText),
		})
		return m, nil
	}
	if trimmedTitle != "" {
		if next.titledSessions == nil {
			next.titledSessions = map[string]bool{}
		}
		next.titledSessions[fork.SessionID] = true
	}
	next.transcript = reduceTranscript(next.transcript, transcriptAction{
		kind: actionAppendSystem,
		text: i18n.T(i18n.KeyTUISessionForkSuccess, fork.SessionID, parentID),
	})
	return next, nil
}

func (m model) dispatchSpecCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleSpecCommand(command.text)
}

func (m model) dispatchInitCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleInitCommand()
}

func (m model) dispatchCompactCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	text := ""
	var compactCmd tea.Cmd
	m, text, compactCmd = m.handleCompactCommand(command.text)
	m = m.setCompactStatusRow(text)
	return m, compactCmd
}

func (m model) dispatchTranscriptCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.toggleDetailedTranscript(), nil
}

func (m model) dispatchRewindCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	text := ""
	m, text = m.handleRewindCommand(command.text)
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m, nil
}

func (m model) dispatchAutoCompactCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleAutoCompactCommand(command.text)
}

func (m model) dispatchRetryCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.exiting {
		return m, nil
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Retry\ncannot retry while a run is in progress."})
		return m, nil
	}
	if m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "Retry\nstatus: warning\nCompaction is running. Retry once it finishes.",
		})
		return m, nil
	}
	if strings.TrimSpace(m.lastPrompt) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Retry\nno previous prompt to resend."})
		return m, nil
	}
	m.pendingImages = m.lastImages
	m.pendingImageLabels = m.lastImageLabels
	m.pendingImageOrigins = m.lastImageOrigins
	m.pendingImageTemps = make([]string, len(m.pendingImages))
	m.pendingDocuments = m.lastDocuments
	m.pendingVideoInfos = m.lastVideos
	thumbCmd := m.refreshPendingImageThumbnail()
	return m.retryLastPrompt(thumbCmd)
}

func (m model) dispatchEditCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(m.lastPrompt) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Edit\nno previous prompt to recall."})
		return m, nil
	}
	m.pendingImages = m.lastImages
	m.pendingImageLabels = m.lastImageLabels
	m.pendingImageOrigins = m.lastImageOrigins
	m.pendingImageTemps = make([]string, len(m.pendingImages))
	m.pendingDocuments = m.lastDocuments
	m.pendingVideoInfos = m.lastVideos
	thumbCmd := m.refreshPendingImageThumbnail()
	m.input.SetValue(m.lastPrompt)
	return m, thumbCmd
}

func (m model) dispatchCopyCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	text := m.lastAssistantAnswer()
	if strings.TrimSpace(text) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Copy\nno answer to copy yet."})
		return m, nil
	}
	return m, copyTranscriptSelectionCmd(text)
}

func (m model) dispatchExportCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.handleExportCommand(command.text)})
	return m, nil
}
