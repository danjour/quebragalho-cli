package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"strings"
)

func (m model) handleSnapshotWriteFailed(msg snapshotWriteFailedMsg) (tea.Model, tea.Cmd) {
	m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, text: i18n.T(i18n.KeyTUINoticeSnapshotWriteFailed)})
	return m, nil
}

func (m model) handleCompactResult(msg compactResultMsg) (tea.Model, tea.Cmd) {
	if !m.compactInFlight {
		return m, nil
	}
	m.compactInFlight = false
	m.compactFrame = 0
	m.lastCompactResult = nil
	m.lastCompactError = ""
	if msg.err != nil {
		m.lastCompactError = msg.err.Error()
		text, cardState := m.compactText(true)
		m = m.setCompactStatusRow(text, cardState)
		return m.launchParkedSendNowAfterCompaction()
	}
	if msg.hasSessionSnapshot {
		m.activeSession = msg.activeSession
		m.sessionEvents = append([]sessions.Event{}, msg.sessionEvents...)
		m.transcript = append([]transcriptRow{}, msg.transcript...)
		m.resetFlushFrontier(i18n.T(i18n.KeyTUISessionMarkerCompacted))
		m = m.rewriteSnapshotFromEvents()
	} else {
		m.continuation = turnContinuation{}
		if m.sessionStore != nil && m.activeSession.SessionID != "" {
			_ = m.sessionStore.InvalidateContinuation(m.activeSession.SessionID)
		}
	}
	m.meterLive = false
	if msg.result.Compacted {
		m.cacheCompactedPending = true
		m.postCompactTokens = compactedContextTokens(m.continuation.messages, m.sessionEvents, msg.result.AfterTokens)
		m.hasPostCompactTokens = m.postCompactTokens > 0
	}
	m.lastCompactResult = &msg.result
	if msg.hasCompactionUsage && msg.compactionUsage.TotalTokens() > 0 {
		var goalChanged bool
		m, goalChanged = m.recordCompactionUsage(msg.compactionModel, msg.compactionUsage)
		if goalChanged && msg.hasSessionSnapshot {
			m = m.rewriteSnapshotFromEvents()
		}
	}
	text, cardState := m.compactText(true)
	m = m.setCompactStatusRow(text, cardState)
	return m.launchParkedSendNowAfterCompaction()
}

func (m model) handlePlanStepExplanation(msg planStepExplanationMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.planDetailGen {
		return m, nil
	}
	if m.stepExplanation == nil {
		m.stepExplanation = map[string]string{}
	}
	text := strings.TrimSpace(msg.text)
	if msg.err != nil {
		text = ""
	}
	m.stepExplanation[msg.key] = text
	if m.planDetailOpen && m.planDetailStep == msg.stepIndex &&
		msg.stepIndex >= 0 && msg.stepIndex < len(m.plan.steps) &&
		planStepExplanationKey(m.plan.steps[msg.stepIndex]) == msg.key {
		m.transcript = dropTranscriptRowsByID(m.transcript, planStepDetailRowID)
		m.transcript = m.appendPlanStepCard(msg.stepIndex, text, false)
	}
	return m, nil
}
