package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type sessionRenamePrompt struct{}

func (m model) openSessionRenamePrompt() model {
	if m.sessionStore == nil {
		return m.appendSessionRenameError(i18n.T(i18n.KeyTUISessionRenameStorageUnavailable))
	}
	m.clearComposer()
	title := m.activeSession.Title
	if m.activeSession.SessionID == "" {
		title = m.pendingSessionTitle
	}
	m.input.SetValue(title)
	m.input.CursorEnd()
	m.renamePrompt = &sessionRenamePrompt{}
	return m
}

func (m model) handleSessionRenameKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		m.renamePrompt = nil
		m.clearComposer()
		return m, nil
	case keyIs(msg, tea.KeyEnter):
		title := m.input.Value()
		m.renamePrompt = nil
		m.clearComposer()
		return m.renameActiveSession(title), nil
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
}

func (m model) renameActiveSession(title string) model {
	title = cutRunes(strings.TrimSpace(title), tuiSessionTitleLimit)
	if title == "" {
		return m.appendSessionRenameError(i18n.T(i18n.KeyTUISessionRenameEmptyName))
	}
	if m.sessionStore == nil {
		return m.appendSessionRenameError(i18n.T(i18n.KeyTUISessionRenameStorageUnavailable))
	}
	if m.activeSession.SessionID == "" {
		m.pendingSessionTitle = title
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.KeyTUISessionRenamedTo, title),
		})
		return m
	}
	updated, err := m.sessionStore.UpdateTitle(m.activeSession.SessionID, title)
	if err != nil {
		return m.appendSessionRenameError(err.Error())
	}
	m.activeSession.Title = updated.Title
	if m.titledSessions == nil {
		m.titledSessions = map[string]bool{}
	}
	m.titledSessions[updated.SessionID] = true
	m.transcript = reduceTranscript(m.transcript, transcriptAction{
		kind: actionAppendSystem,
		text: i18n.T(i18n.KeyTUISessionRenamedTo, updated.Title),
	})
	m = m.syncPeerIdentity()
	return m
}

func (m model) appendSessionRenameError(detail string) model {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{
		kind: actionAppendError,
		text: i18n.T(i18n.KeyTUISessionRenameFailed, strings.TrimSuffix(strings.TrimSpace(detail), ".")),
	})
	return m
}

func (m model) sessionRenamePromptView(width int) string {
	if width <= 0 {
		width = defaultStartupWidth
	}
	input := m.input
	input.Prompt = "> "
	input.Placeholder = i18n.T(i18n.KeyTUISessionRenamePlaceholder)
	innerWidth := maxInt(1, width-4)
	line := renderComposerInput(
		input,
		composerState{text: input.Value(), cursor: input.Position()},
		innerWidth,
		m.composerCursorVisible,
		composerSelectionState{},
		nil,
		composerDimRange{},
	)
	lines := append(strings.Split(line, "\n"),
		qgTheme.line.Render(strings.Repeat("─", innerWidth)),
		qgTheme.faint.Render(i18n.T(i18n.KeyTUISessionRenameFooter)),
	)
	return styledBlockFillTitle(width, i18n.T(i18n.KeyTUISessionRenameTitle), lines, qgTheme.lineStrong, lipgloss.NewStyle())
}
