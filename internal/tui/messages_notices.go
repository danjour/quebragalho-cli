package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/updatenotice"
	"time"
)

func (m model) handleUpdateCheck(msg updateCheckMsg) (tea.Model, tea.Cmd) {
	cfg := updatenotice.Config{}
	if m.updateNotice != nil {
		cfg = *m.updateNotice
	}
	m.updateAvailable = updatenotice.PromptVersion(cfg, msg.state)
	return m, scheduleUpdateCheck()
}

func (m model) handleUpdateCheckTick(msg updateCheckTickMsg) (tea.Model, tea.Cmd) {
	if !m.updateCheckEnabled() {
		return m, nil
	}
	return m, m.updateCheckCmd()
}

func (m model) handleTranscriptCopied(msg transcriptCopiedMsg) (tea.Model, tea.Cmd) {
	m.copyStatusSeq++
	if msg.err != nil {
		m.copyStatus = i18n.T(i18n.KeyTUINoticeCopyFailed)
	} else {
		m.transcriptSelection = transcriptSelectionState{}
		m.copyStatus = i18n.T(i18n.KeyTUINoticeCopied)
	}
	seq := m.copyStatusSeq
	return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return transcriptCopyStatusExpiredMsg{seq: seq}
	})
}

func (m model) handleTranscriptCopyStatusExpired(msg transcriptCopyStatusExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.copyStatusSeq {
		m.copyStatus = ""
	}
	return m, nil
}

func (m model) handleTransientNoticeExpired(msg transientNoticeExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.transientNoticeSeq {
		m.transientNotice = transientNotice{}
	}
	return m, nil
}

func (m model) handleExitConfirmExpired(msg exitConfirmExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.exitConfirmSeq {
		m.exitConfirmActive = false
	}
	return m, nil
}

func (m model) handleCancelConfirmExpired(msg cancelConfirmExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.cancelConfirmSeq {
		m.cancelConfirmActive = false
	}
	return m, nil
}

func (m model) handleClearConfirmExpired(msg clearConfirmExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.clearConfirmSeq {
		m.clearConfirmActive = false
	}
	return m, nil
}

func (m model) handleSendNowDrainTimeout(msg sendNowDrainTimeoutMsg) (tea.Model, tea.Cmd) {
	if !m.drainSendNowTimeout(msg.seq) {
		return m, nil
	}
	next, cmd := m.launchPendingSendNow(false)
	return next, cmd
}

func (m model) handleLeaderExpired(msg leaderExpiredMsg) (tea.Model, tea.Cmd) {
	if msg.seq == m.leaderSeq {
		m.leaderPending = false
	}
	return m, nil
}

func (m model) handleDragEdgeScrollTick(msg dragEdgeScrollTickMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.edgeScrollSeq || m.edgeScrollDelta == 0 || !m.transcriptSelection.active {
		return m, nil
	}
	m = m.dragToEdgeScroll(m.edgeScrollDelta, m.edgeScrollMouseX)
	return m, dragEdgeScrollTickCmd(m.edgeScrollSeq)
}

func (m model) handleUsageAccountResult(msg usageAccountResult) (tea.Model, tea.Cmd) {
	if m.picker != nil && m.picker == msg.picker {
		m.picker.accountLoading = false
		m.picker.account = &msg
	}
	return m, nil
}

func (m model) handleProviderQuotasResult(msg providerQuotasResult) (tea.Model, tea.Cmd) {
	if m.picker != nil && m.picker == msg.picker {
		m.picker.providersLoading = false
		m.picker.providersReady = true
		if len(msg.entries) > 0 {
			m.picker.providerQuotas = append([]providerQuotaEntry{}, msg.entries...)
		}
	}
	return m, nil
}

func (m model) handleProviderQuotaEntryResult(msg providerQuotaEntryResult) (tea.Model, tea.Cmd) {
	if m.picker != nil && m.picker == msg.picker {
		for i := range m.picker.providerQuotas {
			if strings.EqualFold(strings.TrimSpace(m.picker.providerQuotas[i].CatalogID), strings.TrimSpace(msg.entry.CatalogID)) {
				m.picker.providerQuotas[i] = msg.entry
				break
			}
		}
		ready := true
		for _, entry := range m.picker.providerQuotas {
			if entry.Loading {
				ready = false
				break
			}
		}
		m.picker.providersReady = ready
		if ready {
			m.picker.providersLoading = false
		}
	}
	return m, nil
}
