package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func (m model) handlePeerMessageMsg(msg peerMessageMsg) (tea.Model, tea.Cmd) {
	admitted := m.canAcceptPeerMessage(msg.message)
	if msg.admit != nil {
		msg.admit <- admitted
	}
	if !admitted {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: i18n.T("tui.notice.peer.queueFull")})
		return m, nil
	}
	return m.handlePeerMessage(msg.message)
}

func (m model) handlePeerReceiptError(msg peerReceiptErrorMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: i18n.T("tui.notice.peer.receiptErr", msg.err.Error())})
	}
	return m, nil
}

func (m model) handlePeerRuntimeError(msg peerRuntimeErrorMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: i18n.T("tui.notice.peer.unavailable", msg.err.Error())})
	}
	return m, nil
}
