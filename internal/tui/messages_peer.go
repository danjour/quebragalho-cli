package tui

import (
	tea "charm.land/bubbletea/v2"
)

func (m model) handlePeerMessageMsg(msg peerMessageMsg) (tea.Model, tea.Cmd) {
	admitted := m.canAcceptPeerMessage(msg.message)
	if msg.admit != nil {
		msg.admit <- admitted
	}
	if !admitted {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: "Dropped peer message because the inbound queue is full."})
		return m, nil
	}
	return m.handlePeerMessage(msg.message)
}

func (m model) handlePeerReceiptError(msg peerReceiptErrorMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: "peer receipt: " + msg.err.Error()})
	}
	return m, nil
}

func (m model) handlePeerRuntimeError(msg peerRuntimeErrorMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: "peer messaging unavailable: " + msg.err.Error()})
	}
	return m, nil
}
