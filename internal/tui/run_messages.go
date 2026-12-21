package tui

import (
	"math/big"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/errhint"
	"github.com/quebragalho-dev/quebragalho-cli/internal/notify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/usage"
)

func (m model) handleInteractiveExecStart(msg interactiveExecStartMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.terminalAutoAttach = &terminalAutoAttachState{
		runID:    msg.runID,
		known:    msg.known,
		deadline: m.now().Add(terminalAutoAttachTimeout),
	}
	return m, terminalAutoAttachTickCmd(msg.runID)
}

func (m model) handleToolCallStreamStart(msg toolCallStreamStartMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	cmd, _ := m.streamTransition(StreamEvToolStart, streamArgs{toolID: msg.id, toolName: msg.name})
	return m, cmd
}

func (m model) handleToolCallStreamDelta(msg toolCallStreamDeltaMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	cmd, err := m.streamTransition(StreamEvToolDelta, streamArgs{toolID: msg.id, fragment: msg.fragment})
	if err != nil {
		return m, nil
	}
	return m, cmd
}

func (m model) handleAgentText(msg agentTextMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	ev := StreamEvText
	if strings.Contains(msg.delta, "\n") && !m.streamClearDisabled && m.streamClearThrottled() {
		ev = StreamEvClearThrottle
	}
	cmd, _ := m.streamTransition(ev, streamArgs{delta: msg.delta})
	return m, cmd
}

func (m model) handleAgentReasoning(msg agentReasoningMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	cmd, _ := m.streamTransition(StreamEvReasoning, streamArgs{delta: msg.delta})
	return m, cmd
}

func (m model) handleAgentRetryWait(msg agentRetryWaitMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.retryWait = &retryWaitState{
		attempt:  msg.attempt,
		max:      msg.max,
		summary:  msg.summary,
		deadline: m.now().Add(msg.wait),
	}
	if msg.discarded {
		_, _ = m.streamTransition(StreamEvRetryDiscard, streamArgs{})
	}
	return m, nil
}

func (m model) handleAgentRetryClear(msg agentRetryClearMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.retryWait = nil
	return m, nil
}

func (m model) handlePermissionRequest(msg permissionRequestMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		if msg.decide != nil {
			msg.decide(agent.PermissionDecision{Action: agent.PermissionDecisionCancel, Reason: "run superseded"})
		}
		return m, nil
	}
	if msg.request.Action != agent.PermissionActionPrompt {
		if msg.decide != nil {
			msg.decide(autoResolvedPermissionDecision(msg.request.Action))
		}
		return m, nil
	}
	promptEvent := permissionEventFromRequest(msg.request)
	promptRow := permissionTranscriptRow(promptEvent)
	if promptEvent.Block == nil {
		promptRow.detail = ""
	} else {
		promptRow.detail = permissionBlockDetail(promptEvent)
	}
	promptRow.runID = msg.runID
	m.transcript = appendTranscriptRow(m.transcript, promptRow)
	if m.promptPhase() != PromptNone {
		_ = m.promptTransition(PromptEvReplacePermission, promptArgs{permReq: &msg.request, permDecide: msg.decide})
		return m, nil
	}
	_ = m.promptTransition(PromptEvOpenPermission, promptArgs{permReq: &msg.request, permDecide: msg.decide})
	return m, nil
}

func (m model) handleAskUserRequest(msg askUserRequestMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		if msg.answer != nil {
			msg.answer(nil, false)
		}
		return m, nil
	}
	if len(msg.request.Questions) == 0 {
		m.transcript = appendTranscriptRow(m.transcript, askUserTranscriptRow(msg.request))
		if msg.answer != nil {
			msg.answer([]string{}, false)
		}
		return m, nil
	}
	m.transcript = appendTranscriptRow(m.transcript, askUserTranscriptRow(msg.request))
	if m.promptPhase() != PromptNone {
		_ = m.promptTransition(PromptEvReplaceAskUser, promptArgs{askReq: &msg.request, askAnswer: msg.answer, askStates: newAskUserStates(msg.request.Questions)})
		m.clearComposer()
		m.clearSuggestions()
		return m, nil
	}
	_ = m.promptTransition(PromptEvOpenAskUser, promptArgs{askReq: &msg.request, askAnswer: msg.answer, askStates: newAskUserStates(msg.request.Questions)})
	m.clearComposer()
	m.clearSuggestions()
	return m, nil
}

func (m model) handleAgentResponse(msg agentResponseMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		if flushSessionID, flushing := m.flushRunIDs[msg.runID]; flushing {
			delete(m.flushRunIDs, msg.runID)
			liveUsageCount := m.liveUsageCounts[msg.runID]
			for index, event := range msg.usageEvents {
				if index < liveUsageCount || flushSessionID != m.activeSession.SessionID {
					continue
				}
				var usageRows []transcriptRow
				m, usageRows = m.recordUsageEvent(msg.usageModelIDAt(index), event, msg.usageReceiptAt(index))
				for _, row := range usageRows {
					m.transcript = appendTranscriptRow(m.transcript, row)
				}
			}
			delete(m.liveUsageCounts, msg.runID)
			var flushRows []transcriptRow
			events := flushableSessionEvents(tailSessionEvents(msg))
			if flushSessionID == m.activeSession.SessionID {
				m.sessionEvents = append(m.sessionEvents, msg.flushedEvents...)
				m.foldFlushedSessionMetadata(msg.flushedEvents)
				m, flushRows = m.appendSessionEvents(events)
				if msg.goalAware {
					cancelledTokens := 0
					for _, ev := range msg.usageEvents {
						if normalized, _, normErr := usage.Normalize(ev); normErr == nil {
							cancelledTokens += normalized.TotalTokens
						}
					}
					if cancelledTokens > 0 {
						m, _ = m.accountGoalTokens(cancelledTokens)
					}
				}
			} else {
				flushRows = m.appendSessionEventsTo(flushSessionID, events)
			}
			for _, row := range flushRows {
				m.transcript = appendTranscriptRow(m.transcript, row)
			}
			m.transcript = appendTranscriptRowsDedup(m.transcript, msg.rows)
			continuationStored := false
			if msg.continuation != nil &&
				msg.continuation.sessionID == m.activeSession.SessionID &&
				flushSessionID == m.activeSession.SessionID &&
				len(msg.continuation.messages) > 0 &&
				msg.continuation.runID > m.continuation.runID {
				m.continuation = *msg.continuation
				continuationStored = true
				if msg.hasPostCompactTokens {
					m.postCompactTokens = msg.postCompactTokens
					m.hasPostCompactTokens = m.postCompactTokens > 0
					m.meterLive = false
				}
				if m.snapshotWriter != nil {
					m.snapshotWriter.Queue(buildContinuationSnapshot(msg.continuation.sessionID, msg.continuation.modelID, m.providerName, string(m.reasoningEffort), msg.continuation.goalKey, m.activeSession.EventCount, msg.continuation.messages, msg.continuation.loadedTools), msg.continuation.runID)
				}
			}
			if m.exiting && len(m.flushRunIDs) == 0 {
				m.pendingSendNow = nil
				return m.quit()
			}
			if next, sendNowCmd := m.launchPendingSendNow(continuationStored); sendNowCmd != nil {
				return next, sendNowCmd
			}
			return m, nil
		}
		return m, nil
	}
	m.pending = false
	autoTurnProduced := strings.TrimSpace(m.streamingTextString()) != "" || strings.Contains(m.streamingReasoningString(), "→ ") || msg.turnTools > 0
	for _, row := range msg.rows {
		if row.kind == rowAssistant || row.kind == rowToolCall || row.kind == rowToolResult || row.kind == rowSpecialist || (row.kind == rowReasoning && strings.Contains(row.text, "→ ")) {
			autoTurnProduced = true
		}
	}
	autoTurnUserText := m.lastPrompt
	if strings.TrimSpace(autoTurnUserText) == "" {
		autoTurnUserText = m.lastHumanPrompt
	}
	autoTurnWasRetry := msg.runID != 0 && m.accountSwitchRetryRunID == msg.runID
	var autoTurnTried map[string]bool
	if autoTurnWasRetry {
		autoTurnTried = m.accountAutoSwitchTried
	}
	var autoTurnProbation *accountAutoProbation
	if m.accountAutoProbation != nil && msg.runID != 0 && m.accountAutoProbation.runID == msg.runID && normalizeAutoAccountID(m.currentAccountID()) == normalizeAutoAccountID(m.accountAutoProbation.candidateID) {
		probationSnapshot := *m.accountAutoProbation
		autoTurnProbation = &probationSnapshot
	}
	m.accountAutoProbation = nil
	autoContinueOrigPartial := m.accountSwitchContinuePartial
	autoContinueStartSeq := m.accountSwitchContinueStartSeq
	autoTurnPartial := strings.TrimRight(m.streamingTextString(), "\n")
	if strings.TrimSpace(autoTurnPartial) == "" {
		var partialBuilder strings.Builder
		for _, row := range msg.rows {
			if row.kind == rowAssistant {
				partialBuilder.WriteString(row.text)
			}
		}
		autoTurnPartial = partialBuilder.String()
	}
	if autoTurnWasRetry {
		m.accountSwitchRetryRunID = 0
		m.accountAutoSwitchTried = nil
		m.accountSwitchContinuePartial = ""
		m.accountSwitchContinueStartSeq = 0
		autoTurnPartial = autoContinueOrigPartial + autoTurnPartial
	}
	autoTurnLimit := msg.err != nil && acpagent.IsUsageLimitText(msg.err.Error())
	m.subagents.settleRun(m.now())
	m = m.disarmCancelConfirmation()
	if m.runCancel != nil {
		m.runCancel()
	}
	m.runCancel = nil
	m.activeRunID = 0
	m.terminalAutoAttach = nil
	m.plan.frozenAt = m.now()
	if msg.err == nil && msg.specReview == nil &&
		m.pendingAskUser == nil && m.pendingPermission == nil {
		m.plan.completeRemaining(m.now())
	}
	_ = m.promptTransition(PromptEvSettleEnd, promptArgs{})
	liveUsageCount := m.liveUsageCounts[msg.runID]
	for index, event := range msg.usageEvents {
		if index < liveUsageCount {
			continue
		}
		var usageRows []transcriptRow
		m, usageRows = m.recordUsageEvent(msg.usageModelIDAt(index), event, msg.usageReceiptAt(index))
		for _, row := range usageRows {
			m.transcript = appendTranscriptRow(m.transcript, row)
		}
	}
	delete(m.liveUsageCounts, msg.runID)
	if msg.hasPostCompactTokens {
		m.postCompactTokens = msg.postCompactTokens
		m.hasPostCompactTokens = m.postCompactTokens > 0
		m.meterLive = false
	}
	var sessionRows []transcriptRow
	m.sessionEvents = append(m.sessionEvents, msg.flushedEvents...)
	m.foldFlushedSessionMetadata(msg.flushedEvents)
	m, sessionRows = m.appendSessionEvents(tailSessionEvents(msg))
	for _, row := range sessionRows {
		m.transcript = appendTranscriptRow(m.transcript, row)
	}
	if msg.err == nil && autoTurnWasRetry && strings.TrimSpace(autoContinueOrigPartial) != "" {
		for i := len(msg.rows) - 1; i >= 0; i-- {
			if msg.rows[i].kind == rowAssistant && msg.rows[i].final {
				msg.rows[i].text = autoContinueOrigPartial + msg.rows[i].text
				break
			}
		}
		for i := len(m.transcript) - 1; i >= 0; i-- {
			if m.transcript[i].kind == rowAssistant && strings.TrimSpace(m.transcript[i].text) == strings.TrimSpace(autoContinueOrigPartial) {
				m.transcript = append(m.transcript[:i], m.transcript[i+1:]...)
				m.flushed = max(0, m.flushed-1)
				m.altScreenSettledWidth = 0
				break
			}
		}
	}
	for _, row := range msg.rows {
		if row.kind == rowReasoning {
			m.streamingReasoning = nil
			m.streamingReasoningExpanded = false
		}
		m.transcript = appendTranscriptRow(m.transcript, row)
	}
	if msg.persistErr != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: i18n.T(i18n.KeyTUISessionWriteFailed, msg.persistErr.Error())})
	}
	if msg.err != nil {
		if row, ok := reasoningTranscriptRow("", msg.runID, m.streamingReasoningString()); ok {
			m.transcript = appendTranscriptRow(m.transcript, row)
		}
		if text := strings.TrimRight(m.streamingTextString(), "\n"); strings.TrimSpace(text) != "" {
			m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowAssistant, text: text})
		}
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{
			kind:        rowError,
			text:        msg.err.Error(),
			hint:        errhint.TUIHint(msg.err),
			final:       true,
			turnTools:   msg.turnTools,
			turnElapsed: msg.turnElapsed,
		})
	}
	if msg.continuation != nil && msg.continuation.sessionID != "" && msg.continuation.sessionID == m.activeSession.SessionID && len(msg.continuation.messages) > 0 {
		cont := *msg.continuation
		if msg.err == nil && autoTurnWasRetry && strings.TrimSpace(autoContinueOrigPartial) != "" {
			m, cont.messages = m.accountAutoMergeContinue(cont.messages, autoContinueOrigPartial, autoContinueStartSeq)
		}
		m.continuation = cont
		if m.snapshotWriter != nil {
			m.snapshotWriter.Queue(buildContinuationSnapshot(msg.continuation.sessionID, msg.continuation.modelID, m.providerName, string(m.reasoningEffort), msg.continuation.goalKey, m.activeSession.EventCount, cont.messages, cont.loadedTools), msg.continuation.runID)
		}
	}
	if m.runCompletionWarning != nil {
		if notice := strings.TrimSpace(m.runCompletionWarning()); notice != "" {
			m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, text: notice})
		}
	}
	pendingClearCmd, _ := m.streamTransition(StreamEvEnd, streamArgs{})
	m.clearTurnTransient()
	if msg.goalAware {
		m = m.reconcileGoalAfterRun(msg.usageEvents, msg.err)
	}
	if msg.turnElapsed > 0 {
		m.turnLatencySum += msg.turnElapsed
		m.turnLatencyCount++
	}
	if msg.ttft > 0 {
		m.turnTTFTSum += msg.ttft
		m.turnTTFTCount++
	}
	if msg.specReview != nil {
		m = m.activateSpecReview(*msg.specReview)
	}
	if m.notifier != nil {
		m.notifier.Notify(notify.Completion, notify.DefaultMessage(notify.Completion))
	}
	var titleCmd, recapCmd tea.Cmd
	if msg.err == nil {
		m, titleCmd = m.maybeAutoTitleActiveSession()
		var finalAnswer string
		for _, row := range msg.rows {
			if row.kind == rowAssistant && row.final {
				finalAnswer = row.text
			}
		}
		m, recapCmd = m.maybeScheduleIdleRecap(msg.runID, finalAnswer)
	}
	var sweepCmd tea.Cmd
	m, sweepCmd = m.maybeGitSweep()
	var loopTickCmd tea.Cmd
	loopIteration := m.activeLoopID != ""
	if loopID := m.activeLoopID; loopID != "" {
		m.activeLoopID = ""
		loopFinalAnswer := ""
		for _, row := range msg.rows {
			if row.kind == rowAssistant && row.final {
				loopFinalAnswer = row.text
			}
		}
		m = m.advanceLoop(loopID, loopFinalAnswer, msg.err)
		m, loopTickCmd = m.ensureLoopTick()
	}
	var autoSwitchCmd tea.Cmd
	m, autoSwitchCmd = m.accountAutoSwitchAtTurnEnd(accountAutoTurn{err: msg.err, limit: autoTurnLimit, produced: autoTurnProduced, userText: autoTurnUserText, wasRetry: autoTurnWasRetry, partialText: autoTurnPartial, tried: autoTurnTried, probation: autoTurnProbation})
	hadQueuedMessage := len(m.queuedMessages) > 0 ||
		(m.interleave != nil && m.interleave.pendingCount() > 0)
	holdForResume := m.accountAutoSwitchResumePending
	next, queuedCmd := m.launchQueuedMessageIfReady()
	var peerCmd tea.Cmd
	if queuedCmd == nil && !holdForResume {
		next, peerCmd = next.launchQueuedPeerIfReady()
	}
	var peerApprovalCmd tea.Cmd
	if queuedCmd == nil && peerCmd == nil && !holdForResume {
		next, peerApprovalCmd = next.openNextPeerApproval()
	}
	var goalCmd tea.Cmd
	if msg.goalAware && !holdForResume && !hadQueuedMessage && peerCmd == nil && next.pendingPermission == nil && msg.specReview == nil {
		next, goalCmd = next.launchGoalContinuationIfReady()
	}
	var predictionCmd tea.Cmd
	if msg.err == nil && !loopIteration {
		next, predictionCmd = next.maybeRequestComposerPrediction()
	}
	prRefreshCmd := next.prRefreshCmd()
	return next, tea.Batch(pendingClearCmd, titleCmd, recapCmd, sweepCmd, queuedCmd, peerCmd, peerApprovalCmd, loopTickCmd, goalCmd, prRefreshCmd, autoSwitchCmd, predictionCmd)
}

func (m model) handlePlanUpdate(msg planUpdateMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.plan.updateFromItems(msg.items, m.now())
	return m, nil
}

func (m model) handleAgentUsageProgress(msg agentUsageProgressMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	if _, _, err := usage.Normalize(msg.usage); err != nil {
		m.streamUsage = qgruntime.Usage{}
	} else {
		m.streamUsage = msg.usage
		if msg.usage.EffectiveOutputTokens() > 0 {
			m.muteStreamLive()
		}
		if rate := usageRate(msg.usage); rate != "" {
			m.lastCompletedRate = rate
		}
	}
	return m, nil
}

func (m model) handleAgentCompactionContext(msg agentCompactionContextMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	if msg.tokens > 0 {
		m.postCompactTokens = msg.tokens
		m.hasPostCompactTokens = true
		m.meterLive = false
	}
	return m, nil
}

func (m model) handleAgentUsage(msg agentUsageMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	if rate := strings.TrimSpace(msg.receipt.meta["rate"]); rate != "" {
		m.lastCompletedRate = rate
	}
	var usageRows []transcriptRow
	m, usageRows = m.recordUsageEvent(msg.modelID, msg.usage, msg.receipt)
	if m.liveUsageCounts == nil {
		m.liveUsageCounts = map[int]int{}
	}
	m.liveUsageCounts[msg.runID]++
	for _, row := range usageRows {
		m.transcript = appendTranscriptRow(m.transcript, row)
	}
	return m, nil
}

func (m model) handleSpecialistStart(msg specialistStartMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.specialists.start(msg.name, msg.description, msg.childSessionID, m.now())
	m.subagents.upsertStart(msg.childSessionID, msg.name, msg.description, false, msg.background, msg.runID, m.now())
	return m, nil
}

func (m model) handleSpecialistComplete(msg specialistCompleteMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	followsOpen := m.subchatFollowsToolCall(msg.toolCallID)
	m.specialists.complete(msg.toolCallID, msg.status, 0, msg.errorMsg, m.now())
	m.subagents.completeToolCall(msg.toolCallID, msg.childSessionID, msg.status == specialistCompleted, msg.errorMsg, m.now())
	if index := m.subagents.indexBySession(msg.childSessionID, msg.toolCallID); index >= 0 {
		m.refreshSubagentUsage(&m.subagents.rows[index])
	}
	if msg.childSessionID != "" && msg.childSessionID != msg.toolCallID {
		m.specialists.reconcileSessionID(msg.toolCallID, msg.childSessionID)
	}
	if info, ok := m.specialists.getBySessionID(msg.childSessionID); ok {
		if info.childSessionID == "" {
			info.childSessionID = msg.toolCallID
		}
		cardRow := transcriptRow{
			kind:           rowSpecialist,
			runID:          msg.runID,
			specialistInfo: &info,
		}
		m.transcript = appendTranscriptRow(m.transcript, cardRow)
	}
	if followsOpen {
		m.subchat.reload(m.sessionStore)
	}
	return m, nil
}

func (m model) handleSpecialistProgress(msg specialistProgressMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.specialists.incrementToolCount(msg.toolCallID)
	m.specialists.setCurrentTool(msg.toolCallID, msg.toolName, msg.detail)
	detail := msg.toolName
	if strings.TrimSpace(msg.detail) != "" {
		detail = "↳ " + strings.TrimSpace(msg.detail)
	}
	m.subagents.setActivity(msg.toolCallID, detail)
	m.reloadOpenSubchat(msg.toolCallID)
	return m, nil
}

func (m model) handleSpecialistUsage(msg specialistUsageMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	var cost float64
	hasCost := false
	if info := m.apiModel(msg.modelID); info != nil {
		if amount, err := info.PricingBRL.Cost(qgruntime.Usage{InputTokens: int(msg.promptTokens), OutputTokens: int(msg.completionTokens)}); err == nil {
			cost, _ = new(big.Rat).Set(amount).Float64()
			hasCost = true
		}
	}
	m.subagents.setUsage(msg.toolCallID, msg.promptTokens, msg.completionTokens, msg.modelID, cost, hasCost)
	m.reloadOpenSubchat(msg.toolCallID)
	return m, nil
}

func (m model) handleAgentRow(msg agentRowMsg) (tea.Model, tea.Cmd) {
	if msg.runID != m.activeRunID {
		return m, nil
	}
	m.subagents.observeSwarmRow(msg.row, msg.runID, m.now())
	if msg.row.kind == rowReasoning {
		m.streamingReasoning = nil
		m.streamingReasoningExpanded = false
	}
	if msg.row.kind == rowToolCall {
		if row, ok := reasoningTranscriptRow("", msg.runID, m.streamingReasoningString()); ok {
			m.transcript = appendTranscriptRow(m.transcript, row)
			m.streamingReasoning = nil
			m.streamingReasoningExpanded = false
		}
		if text := strings.TrimRight(m.streamingTextString(), "\n"); strings.TrimSpace(text) != "" {
			m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowAssistant, text: text})
			m = m.captureStepNarration(text)
		}
		m.streamingText = nil
		m.clearStreamingToolCall()
	}
	beforeCollapse := len(m.transcript)
	m.transcript = collapseRepeatedStatusCard(m.transcript, msg.row)
	if removed := beforeCollapse - len(m.transcript); removed > 0 {
		m.flushed = max(0, m.flushed-removed)
		m.altScreenSettledWidth = 0
	}
	m.transcript = appendTranscriptRow(m.transcript, msg.row)
	m = m.captureStepWork(msg.row)
	if msg.row.kind == rowToolResult {
		if msg.row.meta[agent.PrIdentityStaleMeta] != "" {
			m.prService.InvalidatePRIdentity()
		}
		if isPlanCommandTool(msg.row.tool) {
			var sweep tea.Cmd
			m, sweep = m.maybeGitSweep()
			return m, tea.Batch(sweep, m.prRefreshCmd())
		}
		return m, m.prRefreshCmd()
	}
	return m, nil
}

func (m model) handleSwarmSessions(msg swarmSessionsMsg) (tea.Model, tea.Cmd) {
	if m.swarmSessionMap == nil {
		m.swarmSessionMap = map[string]string{}
	}
	for taskID, sessionID := range msg.sessions {
		if taskID != "" && sessionID != "" {
			m.swarmSessionMap[taskID] = sessionID
		}
	}
	m.subagents.setSwarmSessions(msg.sessions)
	return m, nil
}
