package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/accountswitch"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

const accountAutoContinueInstruction = accountswitch.ContinueInstruction

type accountAutoTurn struct {
	err         error
	limit       bool
	produced    bool
	userText    string
	wasRetry    bool
	partialText string
	tried       map[string]bool
	probation   *accountAutoProbation
}

type accountAutoProbation struct {
	catalogID     string
	candidateID   string
	candidateName string
	prevID        string
	prevName      string
	preventive    bool
	limitErr      string
	tried         map[string]bool
	runID         int
}

type accountAutoSwitchMsg struct {
	seq               int
	stage             int
	sessionID         string
	tried             map[string]bool
	catalogID         string
	currentID         string
	currentName       string
	threshold         int
	snapshot          providerquota.Snapshot
	snapshotOK        bool
	hit               accountswitch.Hit
	hasHit            bool
	fromLimit         bool
	produced          bool
	wasRetry          bool
	retryText         string
	partialText       string
	chosen            agentaccounts.Account
	found             bool
	earliestReset     time.Time
	profileAccount    string
	profileModel      string
	authMethod        string
	profileName       string
	limitErr          string
	fallback          bool
	fallbackCandidate string
	probationRunID    int
}

func (m model) accountAutoSwitchThreshold() int {
	return accountswitch.Threshold(m.accountAutoSwitch)
}

func accountAutoTriedFor(turn accountAutoTurn, currentID string) map[string]bool {
	tried := map[string]bool{}
	for key, value := range turn.tried {
		if value {
			tried[key] = true
		}
	}
	if strings.TrimSpace(currentID) != "" {
		tried[normalizeAutoAccountID(currentID)] = true
	}
	return tried
}

func accountAutoTriedWithChosen(msg accountAutoSwitchMsg) map[string]bool {
	tried := map[string]bool{}
	for key, value := range msg.tried {
		if value {
			tried[key] = true
		}
	}
	if strings.TrimSpace(msg.currentID) != "" {
		tried[normalizeAutoAccountID(msg.currentID)] = true
	}
	if strings.TrimSpace(msg.chosen.ID) != "" {
		tried[normalizeAutoAccountID(msg.chosen.ID)] = true
	}
	if strings.TrimSpace(msg.chosen.Name) != "" {
		tried[normalizeAutoAccountID(msg.chosen.Name)] = true
	}
	return tried
}

func accountAutoProbationFor(msg accountAutoSwitchMsg, runID int) *accountAutoProbation {
	if msg.fallback {
		return nil
	}
	return &accountAutoProbation{
		catalogID: msg.catalogID, candidateID: msg.chosen.ID, candidateName: displayValue(msg.chosen.Name, msg.chosen.ID),
		prevID: msg.currentID, prevName: msg.currentName,
		preventive: !msg.fromLimit && accountswitch.PreventiveHit(msg.hit, msg.threshold),
		limitErr:   msg.limitErr, tried: accountAutoTriedWithChosen(msg), runID: runID,
	}
}

func (m model) accountAutoProbationReturn(turn accountAutoTurn) (model, tea.Cmd) {
	probation := turn.probation
	prev := agentaccounts.Account{ID: probation.prevID, Name: probation.prevName}
	next, cmd := m.applyAccountSwitchQuiet(probation.catalogID, prev)
	if normalizeAutoAccountID(next.currentAccountID()) != normalizeAutoAccountID(probation.prevID) {
		next.accountAutoSwitchResumePending = false
		queued, queueCmd := next.launchQueuedAfterAutoSwitch()
		return queued, tea.Batch(cmd, queueCmd)
	}
	next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T(i18n.FinalAccountCandidateFailedBack, probation.candidateName, probation.prevName)})
	if strings.TrimSpace(turn.userText) == "" {
		queued, queueCmd := next.launchQueuedAfterAutoSwitch()
		return queued, tea.Batch(cmd, queueCmd)
	}
	next = next.requeueStrandedInterleaves()
	retryModel, retryCmd := next.launchPrompt(turn.userText)
	retryModel.accountAutoSwitchTried = probation.tried
	if retryModel.pending {
		retryModel.accountSwitchRetryRunID = retryModel.activeRunID
	}
	queued, queueCmd := retryModel.launchQueuedAfterAutoSwitch()
	return queued, tea.Batch(cmd, retryCmd, queueCmd)
}

func (m model) accountAutoSwitchMsgStale(msg accountAutoSwitchMsg) bool {
	threshold := m.accountAutoSwitchThreshold()
	if strings.TrimSpace(msg.sessionID) != "" && msg.sessionID != m.activeSession.SessionID {
		return true
	}
	if msg.threshold != 0 && msg.threshold != threshold {
		return true
	}
	if strings.TrimSpace(msg.catalogID) != "" {
		if catalogID, ok := m.activeAccountCatalog(); ok && catalogID != msg.catalogID {
			return true
		}
	}
	if strings.TrimSpace(msg.currentID) != "" && normalizeAutoAccountID(msg.currentID) != normalizeAutoAccountID(m.currentAccountID()) {
		return true
	}
	if msg.seq != 0 && msg.seq != m.accountAutoSwitchSeq {
		return true
	}
	if msg.probationRunID != 0 && msg.probationRunID != m.runID {
		return true
	}
	return false
}

func (m model) launchQueuedAfterAutoSwitch() (model, tea.Cmd) {
	if m.pending || m.accountAutoSwitchResumePending {
		return m, nil
	}
	return m.launchQueuedMessageIfReady()
}

func (m model) accountAutoCurrentName(catalogID string) string {
	if name, ok := m.accountInUseName(catalogID); ok && strings.TrimSpace(name) != "" {
		return name
	}
	return m.currentAccountID()
}

func (m model) accountAutoSwitchAtTurnEnd(turn accountAutoTurn) (model, tea.Cmd) {
	threshold := m.accountAutoSwitchThreshold()
	if threshold == 0 {
		return m, nil
	}
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		return m, nil
	}
	if m.pending {
		return m, nil
	}
	if m.accountAutoSwitchDeferred != nil {
		msg := *m.accountAutoSwitchDeferred
		if msg.stage == 3 {
			return m, nil
		}
		m.accountAutoSwitchDeferred = nil
		if msg.stage == 4 {
			m.accountAutoSwitchChecking = true
			m.accountAutoSwitchResumePending = msg.fromLimit
			m.accountAutoSwitchSeq++
			msg.seq = m.accountAutoSwitchSeq
			if msg.fromLimit {
				msg.stage = 2
				return m, m.accountAutoSwitchStage2Cmd(msg)
			}
			msg.stage = 1
			return m, m.accountAutoSwitchStage1Cmd(msg)
		}
		if turn.limit && msg.stage == 2 {
			msg.fromLimit = true
			msg.produced = turn.produced
			msg.wasRetry = turn.wasRetry
			msg.retryText = turn.userText
			msg.partialText = turn.partialText
			if turn.err != nil {
				msg.limitErr = turn.err.Error()
			}
			if msg.tried == nil {
				msg.tried = accountAutoTriedFor(turn, msg.currentID)
			}
			return m.applyAccountAutoSwitchMsg(msg)
		}
		if turn.limit && msg.stage == 1 {
			m.accountAutoSwitchChecking = false
		} else {
			return m.applyAccountAutoSwitchMsg(msg)
		}
	}
	if turn.err != nil && !turn.limit && !turn.produced && turn.probation != nil && !errors.Is(turn.err, context.Canceled) && !errors.Is(turn.err, context.DeadlineExceeded) {
		probation := turn.probation
		if probation.preventive {
			return m.accountAutoProbationReturn(turn)
		}
		m.accountAutoSwitchChecking = true
		m.accountAutoSwitchResumePending = true
		m.accountAutoSwitchSeq++
		msg := accountAutoSwitchMsg{
			seq: m.accountAutoSwitchSeq, stage: 2, sessionID: m.activeSession.SessionID, tried: probation.tried, catalogID: catalogID,
			currentID: probation.candidateID, currentName: probation.candidateName,
			threshold: threshold, fromLimit: true, produced: false, wasRetry: turn.wasRetry,
			profileAccount: strings.TrimSpace(m.providerProfile.Account),
			profileModel:   strings.TrimSpace(m.providerProfile.Model),
			authMethod:     strings.TrimSpace(m.providerProfile.AgentAuthMethod),
			profileName:    strings.TrimSpace(m.providerProfile.Name),
			limitErr:       probation.limitErr, fallback: true, fallbackCandidate: probation.candidateName, probationRunID: probation.runID,
		}
		msg.retryText = turn.userText
		msg.partialText = turn.partialText
		return m, m.accountAutoSwitchStage2Cmd(msg)
	}
	_, isACP := m.provider.(*acpagent.Provider)
	if m.accountAutoSwitchChecking {
		if turn.limit || (turn.err == nil && isACP) {
			msg := accountAutoSwitchMsg{
				seq: m.accountAutoSwitchSeq, stage: 3, sessionID: m.activeSession.SessionID, catalogID: catalogID,
				currentID: m.currentAccountID(), currentName: m.accountAutoCurrentName(catalogID),
				threshold:      threshold,
				profileAccount: strings.TrimSpace(m.providerProfile.Account),
				profileModel:   strings.TrimSpace(m.providerProfile.Model),
				authMethod:     strings.TrimSpace(m.providerProfile.AgentAuthMethod),
				profileName:    strings.TrimSpace(m.providerProfile.Name),
			}
			if turn.limit {
				msg.fromLimit = true
				msg.produced = turn.produced
				msg.wasRetry = turn.wasRetry
				msg.retryText = turn.userText
				msg.partialText = turn.partialText
				msg.tried = accountAutoTriedFor(turn, msg.currentID)
				m.accountAutoSwitchResumePending = true
				if turn.err != nil {
					msg.limitErr = turn.err.Error()
				}
			}
			deferred := msg
			m.accountAutoSwitchDeferred = &deferred
		}
		return m, nil
	}
	if turn.limit {
		m.accountAutoSwitchChecking = true
		m.accountAutoSwitchResumePending = true
		m.accountAutoSwitchSeq++
		msg := accountAutoSwitchMsg{
			seq: m.accountAutoSwitchSeq, stage: 2, sessionID: m.activeSession.SessionID, tried: accountAutoTriedFor(turn, m.currentAccountID()), catalogID: catalogID,
			currentID: m.currentAccountID(), currentName: m.accountAutoCurrentName(catalogID),
			threshold: threshold, fromLimit: true, produced: turn.produced, wasRetry: turn.wasRetry,
			profileAccount: strings.TrimSpace(m.providerProfile.Account),
			profileModel:   strings.TrimSpace(m.providerProfile.Model),
			authMethod:     strings.TrimSpace(m.providerProfile.AgentAuthMethod),
			profileName:    strings.TrimSpace(m.providerProfile.Name),
		}
		msg.retryText = turn.userText
		msg.partialText = turn.partialText
		if turn.err != nil {
			msg.limitErr = turn.err.Error()
		}
		return m, m.accountAutoSwitchStage2Cmd(msg)
	}
	if turn.err != nil || !isACP {
		return m, nil
	}
	m.accountAutoSwitchChecking = true
	m.accountAutoSwitchSeq++
	msg := accountAutoSwitchMsg{
		seq: m.accountAutoSwitchSeq, stage: 1, sessionID: m.activeSession.SessionID, catalogID: catalogID,
		currentID: m.currentAccountID(), currentName: m.accountAutoCurrentName(catalogID),
		threshold:      threshold,
		profileAccount: strings.TrimSpace(m.providerProfile.Account),
		profileModel:   strings.TrimSpace(m.providerProfile.Model),
		authMethod:     strings.TrimSpace(m.providerProfile.AgentAuthMethod),
		profileName:    strings.TrimSpace(m.providerProfile.Name),
	}
	return m, m.accountAutoSwitchStage1Cmd(msg)
}

func (m model) accountAutoSwitchStage1Cmd(msg accountAutoSwitchMsg) tea.Cmd {
	provider := m.provider
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		out := msg
		if p, ok := provider.(*acpagent.Provider); ok {
			ctx, cancel := context.WithTimeout(parent, 10*time.Second)
			snapshot, has := p.LatestQuota(ctx)
			cancel()
			out.snapshot = snapshot
			out.snapshotOK = has
		}
		return out
	}
}

func (m model) accountAutoSwitchStage2Cmd(msg accountAutoSwitchMsg) tea.Cmd {
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	catalogID := msg.catalogID
	threshold := msg.threshold
	authMethod := msg.authMethod
	modelID := msg.profileModel
	provider := m.provider
	return func() tea.Msg {
		out := msg
		descriptor, ok := providercatalog.Get(catalogID)
		if !ok {
			return out
		}
		if !out.hasHit && out.fromLimit {
			if p, isACP := provider.(*acpagent.Provider); isACP {
				ctx, cancel := context.WithTimeout(parent, 10*time.Second)
				snapshot, has := p.LatestQuota(ctx)
				cancel()
				if has {
					if hit, reached := accountswitch.Reached(snapshot, threshold); reached {
						out.hit = hit
						out.hasHit = true
					} else if hit, anyHit := accountswitch.Reached(snapshot, 98); anyHit {
						out.hit = hit
						out.hasHit = true
					}
				}
			}
		}
		chosen, found, earliest := accountswitch.NextExcluding(parent, catalogID, msg.currentID, threshold, func(ctx context.Context, account agentaccounts.Account) (providerquota.Snapshot, error) {
			spec, err := acpagent.SpecFor(descriptor, authMethod)
			if err != nil {
				return providerquota.Snapshot{}, err
			}
			options := acpagent.Options{Spec: spec, Model: modelID, Account: account.ID}
			if descriptor.Agent != nil && len(descriptor.Agent.UsageArgs) > 0 && strings.TrimSpace(descriptor.Agent.UsageFormat) != "" {
				return acpagent.QuotaFromCommand(ctx, options, append([]string(nil), descriptor.Agent.UsageArgs...), strings.TrimSpace(descriptor.Agent.UsageFormat))
			}
			return acpagent.QuotaFromACP(ctx, options)
		}, msg.tried)
		out.chosen = chosen
		out.found = found
		out.earliestReset = earliest
		return out
	}
}

func (m model) applyAccountAutoSwitchMsg(msg accountAutoSwitchMsg) (model, tea.Cmd) {
	if m.accountAutoSwitchMsgStale(msg) {
		if m.accountAutoSwitchDeferred != nil && m.accountAutoSwitchDeferred.seq == msg.seq {
			m.accountAutoSwitchDeferred = nil
		}
		m.accountAutoSwitchChecking = false
		m.accountAutoSwitchResumePending = false
		next, queueCmd := m.launchQueuedAfterAutoSwitch()
		return next, queueCmd
	}
	var turnMsg *accountAutoSwitchMsg
	if m.accountAutoSwitchDeferred != nil && m.accountAutoSwitchDeferred.stage == 3 && msg.seq == m.accountAutoSwitchDeferred.seq {
		stashed := *m.accountAutoSwitchDeferred
		m.accountAutoSwitchDeferred = nil
		turnMsg = &stashed
		if msg.stage == 1 && stashed.fromLimit {
			if m.pending {
				stashed.stage = 4
				deferred := stashed
				m.accountAutoSwitchDeferred = &deferred
				m.accountAutoSwitchChecking = true
				return m, nil
			}
			m.accountAutoSwitchSeq++
			stashed.seq = m.accountAutoSwitchSeq
			stashed.stage = 2
			m.accountAutoSwitchChecking = true
			m.accountAutoSwitchResumePending = true
			return m, m.accountAutoSwitchStage2Cmd(stashed)
		}
		if stashed.fromLimit {
			msg.fromLimit = true
			msg.produced = stashed.produced
			msg.wasRetry = stashed.wasRetry
			msg.retryText = stashed.retryText
			msg.partialText = stashed.partialText
			msg.limitErr = stashed.limitErr
			msg.fallback = stashed.fallback
			msg.fallbackCandidate = stashed.fallbackCandidate
			if stashed.probationRunID != 0 {
				msg.probationRunID = stashed.probationRunID
			}
			if msg.tried == nil {
				msg.tried = stashed.tried
			}
		}
	}
	if msg.seq != 0 && msg.seq != m.accountAutoSwitchSeq {
		return m, nil
	}
	if m.pending {
		deferred := msg
		m.accountAutoSwitchDeferred = &deferred
		m.accountAutoSwitchChecking = true
		return m, nil
	}
	m.accountAutoSwitchChecking = false
	if msg.stage == 1 {
		hit, reached := accountswitch.Reached(msg.snapshot, msg.threshold)
		if !msg.snapshotOK || !reached {
			if turnMsg != nil {
				m.accountAutoSwitchSeq++
				turnMsg.seq = m.accountAutoSwitchSeq
				turnMsg.stage = 1
				m.accountAutoSwitchChecking = true
				return m, m.accountAutoSwitchStage1Cmd(*turnMsg)
			}
			m.accountAutoSwitchResumePending = false
			next, queueCmd := m.launchQueuedAfterAutoSwitch()
			return next, queueCmd
		}
		msg.hit = hit
		msg.hasHit = true
		msg.stage = 2
		key := accountAutoSwitchNoticeKey(msg)
		if m.accountAutoSwitchNotified == nil {
			m.accountAutoSwitchNotified = map[string]bool{}
		}
		if m.accountAutoSwitchNotified[key] {
			m.accountAutoSwitchResumePending = false
			next, queueCmd := m.launchQueuedAfterAutoSwitch()
			return next, queueCmd
		}
		m.accountAutoSwitchNotified[key] = true
		m.accountAutoSwitchChecking = true
		return m, m.accountAutoSwitchStage2Cmd(msg)
	}
	return m.applyAccountAutoSwitchDecision(msg)
}

func accountAutoSwitchNoticeKey(msg accountAutoSwitchMsg) string {
	reset := msg.hit.ResetsAt.Unix()
	return fmt.Sprintf("%s|%s|%d|%d", msg.catalogID, msg.currentID, reset, int(math.Round(msg.hit.Percent)))
}

func (m model) applyAccountAutoSwitchDecision(msg accountAutoSwitchMsg) (model, tea.Cmd) {
	m.accountAutoSwitchResumePending = false
	if !msg.found {
		m.accountAutoSwitchTried = nil
		if msg.fallback {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T(i18n.FinalAccountCandidateFailed, msg.fallbackCandidate)})
			if strings.TrimSpace(msg.limitErr) != "" {
				m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: msg.limitErr})
			}
		} else if text := m.accountAutoSwitchNoAccountText(msg); text != "" {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		}
		next, queueCmd := m.launchQueuedAfterAutoSwitch()
		return next, queueCmd
	}
	catalogID := msg.catalogID
	next, cmd := m.applyAccountSwitchQuiet(catalogID, msg.chosen)
	if normalizeAutoAccountID(next.currentAccountID()) != normalizeAutoAccountID(msg.chosen.ID) {
		next.accountAutoSwitchResumePending = false
		queued, queueCmd := next.launchQueuedAfterAutoSwitch()
		return queued, tea.Batch(cmd, queueCmd)
	}
	chosenName := displayValue(msg.chosen.Name, msg.chosen.ID)
	if msg.fromLimit && (strings.TrimSpace(msg.partialText) != "" || msg.produced) {
		window := i18n.T("tui.final.account.windowUsage")
		if msg.hasHit {
			window = accountAutoWindowText(msg.hit)
		}
		text := i18n.T("tui.final.account.limitContinued", msg.currentName, window, chosenName)
		if msg.fallback {
			text = i18n.T(i18n.FinalAccountCandidateSkipped, msg.fallbackCandidate, chosenName)
		}
		next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		continued, continueCmd := next.launchAccountAutoContinue(msg, cmd)
		continued.accountAutoProbation = accountAutoProbationFor(msg, continued.activeRunID)
		queued, queueCmd := continued.launchQueuedAfterAutoSwitch()
		return queued, tea.Batch(continueCmd, queueCmd)
	}
	if msg.fromLimit && strings.TrimSpace(msg.retryText) != "" {
		window := i18n.T("tui.final.account.windowUsage")
		if msg.hasHit {
			window = accountAutoWindowText(msg.hit)
		}
		text := i18n.T("tui.final.account.limitContinued", msg.currentName, window, chosenName)
		if msg.fallback {
			text = i18n.T(i18n.FinalAccountCandidateSkipped, msg.fallbackCandidate, chosenName)
		}
		next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		next = next.requeueStrandedInterleaves()
		retryModel, retryCmd := next.launchPrompt(msg.retryText)
		retryModel.accountAutoSwitchTried = accountAutoTriedWithChosen(msg)
		retryModel.accountAutoProbation = accountAutoProbationFor(msg, retryModel.activeRunID)
		if retryModel.pending {
			retryModel.accountSwitchRetryRunID = retryModel.activeRunID
		}
		queued, queueCmd := retryModel.launchQueuedAfterAutoSwitch()
		return queued, tea.Batch(cmd, retryCmd, queueCmd)
	}
	var text string
	if msg.fromLimit {
		text = i18n.T("tui.final.account.switchedSendNext", chosenName)
	} else if msg.hasHit && msg.hit.HasPct {
		text = i18n.T("tui.final.account.switchedPct", msg.currentName, int(math.Round(msg.hit.Percent)), accountAutoWindowText(msg.hit), chosenName)
	} else if msg.hasHit {
		text = i18n.T("tui.final.account.switchedLimit", msg.currentName, accountAutoWindowText(msg.hit), chosenName)
	} else {
		text = i18n.T("tui.final.account.switchedNextUses", chosenName)
	}
	if msg.fallback {
		text = i18n.T(i18n.FinalAccountCandidateSkipped, msg.fallbackCandidate, chosenName)
	}
	next.accountAutoProbation = accountAutoProbationFor(msg, 0)
	next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	queued, queueCmd := next.launchQueuedAfterAutoSwitch()
	return queued, tea.Batch(cmd, queueCmd)
}

func (m model) launchAccountAutoContinue(msg accountAutoSwitchMsg, switchCmd tea.Cmd) (model, tea.Cmd) {
	msgs := []qgruntime.Message(nil)
	if c, ok := m.validContinuation(); ok {
		msgs = append(msgs, c.messages...)
	} else if rebuilt, c, ok := m.rebuiltContinuation(); ok {
		m = rebuilt
		msgs = append(msgs, c.messages...)
	}
	if len(msgs) == 0 && strings.TrimSpace(msg.retryText) != "" {
		msgs = []qgruntime.Message{{Role: qgruntime.MessageRoleUser, Content: msg.retryText}}
	}
	if strings.TrimSpace(msg.partialText) != "" {
		msgs = append(msgs, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: msg.partialText})
	}
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	m = m.requeueStrandedInterleaves()
	runCtx, cancel := context.WithCancel(parent)
	m = m.beginRun(cancel)
	m.accountAutoSwitchTried = accountAutoTriedWithChosen(msg)
	m.accountSwitchRetryRunID = m.activeRunID
	m.accountSwitchContinuePartial = msg.partialText
	m.accountSwitchContinueStartSeq = m.activeSession.EventCount
	cmd := m.runAgentWithOptions(m.activeRunID, runCtx, accountAutoContinueInstruction, nil, tuiAgentRunOptions{continuation: msgs})
	return m, tea.Batch(switchCmd, cmd, m.spinner.Tick)
}

func accountAutoConcatVisible(a, b string) string {
	return accountswitch.ConcatVisible(a, b)
}

// stripNextMessageBlock removes a strict final next-message block from an
// assistant continuation message when one is present (e.g. frozen by an
// older build, before the turn history started storing stripped text).
// Saved session events hold the stripped text: merging and looking events
// up must use the stripped form, or the lookup never matches and a raw
// block could get saved back.
func stripNextMessageBlock(content string) string {
	clean, _ := agent.SplitNextMessage(content)
	return clean
}

func normalizeAccountAutoContinueChain(messages []qgruntime.Message) ([]qgruntime.Message, string, bool) {
	out := append([]qgruntime.Message(nil), messages...)
	for i := range out {
		if out[i].Role == qgruntime.MessageRoleAssistant {
			out[i].Content = stripNextMessageBlock(out[i].Content)
		}
	}
	firstPartial := ""
	collapsed := false
	for {
		prefixCollapsed := false
		for i := 0; i+1 < len(out); i++ {
			if out[i].Role != qgruntime.MessageRoleAssistant || out[i+1].Role != qgruntime.MessageRoleAssistant || out[i].Content == "" || out[i+1].Content == "" {
				continue
			}
			if !strings.HasPrefix(out[i+1].Content, out[i].Content) && !strings.HasPrefix(out[i].Content, out[i+1].Content) {
				continue
			}
			if firstPartial == "" {
				firstPartial = out[i].Content
			}
			keep := out[i+1]
			if len(out[i].Content) > len(out[i+1].Content) {
				keep = out[i]
			}
			next := append([]qgruntime.Message(nil), out[:i]...)
			next = append(next, keep)
			next = append(next, out[i+2:]...)
			out = next
			collapsed = true
			prefixCollapsed = true
			break
		}
		if prefixCollapsed {
			continue
		}
		index := -1
		for i := 0; i+2 < len(out); i++ {
			if out[i].Role == qgruntime.MessageRoleAssistant && out[i+1].Role == qgruntime.MessageRoleUser && out[i+1].Content == accountAutoContinueInstruction && out[i+2].Role == qgruntime.MessageRoleAssistant {
				index = i
				break
			}
		}
		if index < 0 {
			break
		}
		if firstPartial == "" {
			firstPartial = out[index].Content
		}
		merged := accountAutoConcatVisible(out[index].Content, out[index+2].Content)
		next := append([]qgruntime.Message(nil), out[:index]...)
		next = append(next, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: merged})
		next = append(next, out[index+3:]...)
		out = next
		collapsed = true
	}
	return out, firstPartial, collapsed
}

func (m model) accountAutoMergeContinue(messages []qgruntime.Message, partial string, startSeq int) (model, []qgruntime.Message) {
	if len(messages) < 3 || strings.TrimSpace(partial) == "" {
		return m, messages
	}
	out, firstPartial, collapsed := normalizeAccountAutoContinueChain(messages)
	if !collapsed {
		return m, messages
	}
	merged := ""
	for _, message := range out {
		if message.Role == qgruntime.MessageRoleAssistant {
			merged = message.Content
		}
	}
	if strings.TrimSpace(merged) == "" {
		return m, messages
	}
	newText := stripNextMessageBlock(messages[len(messages)-1].Content)
	if m.sessionStore != nil && m.activeSession.SessionID != "" {
		findAssistantSeq := func(events []sessions.Event, content string, afterSeq int) int {
			for _, ev := range events {
				if ev.Type != sessions.EventMessage || ev.Sequence <= afterSeq {
					continue
				}
				var payload struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				}
				if json.Unmarshal(ev.Payload, &payload) == nil && payload.Role == "assistant" && payload.Content == content {
					return ev.Sequence
				}
			}
			return 0
		}
		keepThrough := -1
		if seq := findAssistantSeq(m.sessionEvents, firstPartial, 0); seq > 0 {
			keepThrough = seq - 1
		} else if seq := findAssistantSeq(m.sessionEvents, newText, startSeq); seq > 0 {
			keepThrough = seq - 1
		} else if diskEvents, err := m.sessionStore.ReadEvents(m.activeSession.SessionID); err == nil {
			if seq := findAssistantSeq(diskEvents, firstPartial, 0); seq > 0 {
				m.sessionEvents = diskEvents
				keepThrough = seq - 1
			} else if seq := findAssistantSeq(diskEvents, newText, startSeq); seq > 0 {
				m.sessionEvents = diskEvents
				keepThrough = seq - 1
			}
		}
		if keepThrough < 0 && startSeq > 0 {
			keepThrough = startSeq
		}
		if keepThrough >= 0 {
			appended, err := m.sessionStore.ReplaceTailEvents(m.activeSession.SessionID, keepThrough, []sessions.AppendEventInput{{Type: sessions.EventMessage, Payload: map[string]any{"role": "assistant", "content": merged}}})
			if err != nil {
				m = m.appendSystemNotice(i18n.T("tui.final.account.mergeFail", err.Error()))
			} else {
				kept := make([]sessions.Event, 0, len(m.sessionEvents)+len(appended))
				for _, existing := range m.sessionEvents {
					if existing.Sequence <= keepThrough {
						kept = append(kept, existing)
					}
				}
				m.sessionEvents = append(kept, appended...)
				if len(appended) > 0 {
					last := appended[len(appended)-1]
					m.activeSession.EventCount = last.Sequence
					m.activeSession.UpdatedAt = last.CreatedAt
					m.activeSession.LastEventType = last.Type
				}
			}
		}
	}
	return m, out
}

func (m model) accountAutoSwitchNoAccountText(msg accountAutoSwitchMsg) string {
	if !msg.fromLimit && accountswitch.PreventiveHit(msg.hit, msg.threshold) {
		name := msg.currentName
		if strings.TrimSpace(name) == "" {
			name = accountswitch.DisplayName(msg.catalogID, msg.currentID)
		}
		if names := accountswitch.DisconnectedNames(msg.catalogID, msg.currentID, msg.tried); len(names) > 0 {
			return i18n.T(i18n.FinalAccountPreventiveOffline, name, strings.Join(names, ", "))
		}
		return i18n.T(i18n.FinalAccountPreventiveNoSwitch, name)
	}
	reset := msg.earliestReset
	if msg.hasHit && !msg.hit.ResetsAt.IsZero() && (reset.IsZero() || msg.hit.ResetsAt.Before(reset)) {
		reset = msg.hit.ResetsAt
	}
	volta := ""
	if !reset.IsZero() {
		volta = i18n.T("tui.final.account.volta", acpagent.FormatLimitReset(reset))
	}
	if msg.hasHit && msg.hit.HasPct {
		return i18n.T("tui.final.account.noAccountPct", msg.currentName, int(math.Round(msg.hit.Percent)), accountAutoWindowText(msg.hit), volta)
	}
	if msg.hasHit {
		return i18n.T("tui.final.account.noAccountLimit", msg.currentName, accountAutoWindowText(msg.hit), volta)
	}
	if msg.fromLimit {
		return i18n.T("tui.final.account.noAccountFromLimit", msg.currentName, volta)
	}
	return ""
}

func accountAutoWindowText(hit accountswitch.Hit) string {
	switch strings.ToUpper(strings.TrimSpace(hit.Window)) {
	case "P7D", "P1W":
		return i18n.T("tui.final.account.windowWeekly")
	case "PT5H":
		return i18n.T("tui.final.account.window5h")
	case "P1D":
		return i18n.T("tui.final.account.windowDaily")
	case "P30D", "P1M":
		return i18n.T("tui.final.account.windowMonthly")
	}
	if hit.Meter.Window != "" {
		if label := quotaWindowLabel(hit.Meter.Window); label != "" {
			return strings.ToLower(label)
		}
	}
	if strings.TrimSpace(hit.Meter.Label) != "" {
		return strings.ToLower(strings.TrimSpace(hit.Meter.Label))
	}
	return i18n.T("tui.final.account.windowUsage")
}

func normalizeAutoAccountID(id string) string {
	if agentaccounts.IsSistema(id) {
		return "sistema"
	}
	return strings.ToLower(strings.TrimSpace(id))
}

func (m model) configAccountAutoSwitchValue() string {
	switch config.NormalizeAccountAutoSwitch(m.accountAutoSwitch) {
	case "98":
		return i18n.T("tui.final.account.at98")
	case "100":
		return i18n.T("tui.final.account.at100")
	default:
		return i18n.T("tui.final.account.off")
	}
}

func nextAccountAutoSwitch(current string) string {
	switch config.NormalizeAccountAutoSwitch(current) {
	case "":
		return "98"
	case "98":
		return "100"
	default:
		return ""
	}
}

func (m model) persistAccountAutoSwitch() error {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return nil
	}
	_, err := config.SetAccountAutoSwitch(m.userConfigPath, m.accountAutoSwitch)
	return err
}
