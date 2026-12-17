package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/accountswitch"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

const accountAutoContinueInstruction = "Your previous reply was cut off when the account reached its usage limit. Continue exactly where it stopped, without repeating what was already written or redoing finished steps."

type accountAutoTurn struct {
	err         error
	limit       bool
	produced    bool
	userText    string
	wasRetry    bool
	partialText string
}

type accountAutoSwitchMsg struct {
	seq            int
	stage          int
	catalogID      string
	currentID      string
	currentName    string
	threshold      int
	snapshot       providerquota.Snapshot
	snapshotOK     bool
	hit            accountswitch.Hit
	hasHit         bool
	fromLimit      bool
	produced       bool
	wasRetry       bool
	retryText      string
	partialText    string
	chosen         agentaccounts.Account
	found          bool
	earliestReset  time.Time
	profileAccount string
	profileModel   string
	authMethod     string
	profileName    string
}

func (m model) accountAutoSwitchThreshold() int {
	return accountswitch.Threshold(m.accountAutoSwitch)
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
			return m.applyAccountAutoSwitchMsg(msg)
		}
		if turn.limit && msg.stage == 1 {
			m.accountAutoSwitchChecking = false
		} else {
			return m.applyAccountAutoSwitchMsg(msg)
		}
	}
	_, isACP := m.provider.(*acpagent.Provider)
	if m.accountAutoSwitchChecking {
		if turn.limit || (turn.err == nil && isACP) {
			msg := accountAutoSwitchMsg{
				seq: m.accountAutoSwitchSeq, stage: 3, catalogID: catalogID,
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
			}
			deferred := msg
			m.accountAutoSwitchDeferred = &deferred
		}
		return m, nil
	}
	if turn.limit {
		m.accountAutoSwitchChecking = true
		m.accountAutoSwitchSeq++
		msg := accountAutoSwitchMsg{
			seq: m.accountAutoSwitchSeq, stage: 2, catalogID: catalogID,
			currentID: m.currentAccountID(), currentName: m.accountAutoCurrentName(catalogID),
			threshold: threshold, fromLimit: true, produced: turn.produced, wasRetry: turn.wasRetry,
			profileAccount: strings.TrimSpace(m.providerProfile.Account),
			profileModel:   strings.TrimSpace(m.providerProfile.Model),
			authMethod:     strings.TrimSpace(m.providerProfile.AgentAuthMethod),
			profileName:    strings.TrimSpace(m.providerProfile.Name),
		}
		msg.retryText = turn.userText
		msg.partialText = turn.partialText
		return m, m.accountAutoSwitchStage2Cmd(msg)
	}
	if turn.err != nil || !isACP {
		return m, nil
	}
	m.accountAutoSwitchChecking = true
	m.accountAutoSwitchSeq++
	msg := accountAutoSwitchMsg{
		seq: m.accountAutoSwitchSeq, stage: 1, catalogID: catalogID,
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
		chosen, found, earliest := accountswitch.Next(parent, catalogID, msg.currentID, threshold, func(ctx context.Context, account agentaccounts.Account) (providerquota.Snapshot, error) {
			spec, err := acpagent.SpecFor(descriptor, authMethod)
			if err != nil {
				return providerquota.Snapshot{}, err
			}
			options := acpagent.Options{Spec: spec, Model: modelID, Account: account.ID}
			if descriptor.Agent != nil && len(descriptor.Agent.UsageArgs) > 0 && strings.TrimSpace(descriptor.Agent.UsageFormat) != "" {
				return acpagent.QuotaFromCommand(ctx, options, append([]string(nil), descriptor.Agent.UsageArgs...), strings.TrimSpace(descriptor.Agent.UsageFormat))
			}
			return acpagent.QuotaFromACP(ctx, options)
		})
		out.chosen = chosen
		out.found = found
		out.earliestReset = earliest
		return out
	}
}

func (m model) applyAccountAutoSwitchMsg(msg accountAutoSwitchMsg) (model, tea.Cmd) {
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
			return m, m.accountAutoSwitchStage2Cmd(stashed)
		}
		if stashed.fromLimit {
			msg.fromLimit = true
			msg.produced = stashed.produced
			msg.wasRetry = stashed.wasRetry
			msg.retryText = stashed.retryText
			msg.partialText = stashed.partialText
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
			return m, nil
		}
		msg.hit = hit
		msg.hasHit = true
		msg.stage = 2
		key := accountAutoSwitchNoticeKey(msg)
		if m.accountAutoSwitchNotified == nil {
			m.accountAutoSwitchNotified = map[string]bool{}
		}
		if m.accountAutoSwitchNotified[key] {
			return m, nil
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
	if !msg.found {
		text := m.accountAutoSwitchNoAccountText(msg)
		if text != "" {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		}
		return m, nil
	}
	catalogID := msg.catalogID
	next, cmd := m.applyAccountSwitchQuiet(catalogID, msg.chosen)
	if normalizeAutoAccountID(next.currentAccountID()) != normalizeAutoAccountID(msg.chosen.ID) {
		return next, cmd
	}
	chosenName := displayValue(msg.chosen.Name, msg.chosen.ID)
	if msg.fromLimit && (strings.TrimSpace(msg.partialText) != "" || msg.produced) {
		window := "de uso"
		if msg.hasHit {
			window = accountAutoWindowText(msg.hit)
		}
		text := fmt.Sprintf("A conta %s atingiu o limite %s; continuei na conta %s.", msg.currentName, window, chosenName)
		next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return next.launchAccountAutoContinue(msg, cmd)
	}
	if msg.fromLimit && strings.TrimSpace(msg.retryText) != "" {
		window := "de uso"
		if msg.hasHit {
			window = accountAutoWindowText(msg.hit)
		}
		text := fmt.Sprintf("A conta %s atingiu o limite %s; continuei na conta %s.", msg.currentName, window, chosenName)
		next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		retryModel, retryCmd := next.launchPrompt(msg.retryText)
		if retryModel.pending {
			retryModel.accountSwitchRetryRunID = retryModel.activeRunID
		}
		return retryModel, tea.Batch(cmd, retryCmd)
	}
	var text string
	if msg.fromLimit {
		text = fmt.Sprintf("Troquei para %s; mande a próxima mensagem para continuar.", chosenName)
	} else if msg.hasHit {
		text = fmt.Sprintf("A conta %s chegou a %d%% do limite %s; troquei para %s.", msg.currentName, int(math.Round(msg.hit.Percent)), accountAutoWindowText(msg.hit), chosenName)
	} else {
		text = fmt.Sprintf("Troquei para %s; a próxima mensagem usa essa conta.", chosenName)
	}
	next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return next, cmd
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
	runCtx, cancel := context.WithCancel(parent)
	m = m.beginRun(cancel)
	m.accountSwitchRetryRunID = m.activeRunID
	m.accountSwitchContinuePartial = msg.partialText
	m.accountSwitchContinueStartSeq = m.activeSession.EventCount
	cmd := m.runAgentWithOptions(m.activeRunID, runCtx, accountAutoContinueInstruction, nil, tuiAgentRunOptions{continuation: msgs})
	return m, tea.Batch(switchCmd, cmd, m.spinner.Tick)
}

func (m model) accountAutoMergeContinue(messages []qgruntime.Message, partial string, startSeq int) (model, []qgruntime.Message) {
	if len(messages) < 3 || strings.TrimSpace(partial) == "" {
		return m, messages
	}
	tail := messages[len(messages)-3:]
	if tail[0].Role != qgruntime.MessageRoleAssistant || tail[0].Content != partial || tail[1].Role != qgruntime.MessageRoleUser || tail[1].Content != accountAutoContinueInstruction || tail[2].Role != qgruntime.MessageRoleAssistant {
		return m, messages
	}
	newText := tail[2].Content
	if strings.TrimSpace(newText) == "" {
		return m, messages
	}
	merged := partial + newText
	out := append([]qgruntime.Message(nil), messages[:len(messages)-3]...)
	out = append(out, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: merged})
	if m.sessionStore != nil && m.activeSession.SessionID != "" {
		findSeq := func(events []sessions.Event) int {
			if startSeq > 0 {
				for _, ev := range events {
					if ev.Type != sessions.EventMessage || ev.Sequence <= startSeq {
						continue
					}
					var payload struct {
						Role string `json:"role"`
					}
					if json.Unmarshal(ev.Payload, &payload) == nil && payload.Role == "assistant" {
						return ev.Sequence
					}
				}
				return 0
			}
			for i := len(events) - 1; i >= 0; i-- {
				ev := events[i]
				if ev.Type != sessions.EventMessage {
					continue
				}
				var payload struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				}
				if json.Unmarshal(ev.Payload, &payload) == nil && payload.Role == "assistant" && payload.Content == newText {
					return ev.Sequence
				}
			}
			return 0
		}
		appendMerged := func(filter func(sessions.Event) bool) {
			if ev, err := m.sessionStore.AppendEvent(m.activeSession.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]any{"role": "assistant", "content": merged}}); err == nil {
				kept := make([]sessions.Event, 0, len(m.sessionEvents)+1)
				for _, existing := range m.sessionEvents {
					if filter(existing) {
						kept = append(kept, existing)
					}
				}
				m.sessionEvents = append(kept, ev)
				m.activeSession.EventCount = ev.Sequence
				m.activeSession.UpdatedAt = ev.CreatedAt
				m.activeSession.LastEventType = ev.Type
			}
		}
		seq := findSeq(m.sessionEvents)
		if seq == 0 {
			if diskEvents, err := m.sessionStore.ReadEvents(m.activeSession.SessionID); err == nil {
				if diskSeq := findSeq(diskEvents); diskSeq > 0 {
					seq = diskSeq
					m.sessionEvents = diskEvents
				}
			}
		}
		if seq > 0 {
			if m.sessionStore.TruncateEvents(m.activeSession.SessionID, seq-1) == nil {
				appendMerged(func(existing sessions.Event) bool { return existing.Sequence < seq })
			}
		} else if startSeq > 0 {
			if m.sessionStore.TruncateEvents(m.activeSession.SessionID, startSeq) == nil {
				appendMerged(func(existing sessions.Event) bool { return existing.Sequence <= startSeq })
			}
		} else {
			appendMerged(func(existing sessions.Event) bool { return true })
		}
	}
	return m, out
}

func (m model) accountAutoSwitchNoAccountText(msg accountAutoSwitchMsg) string {
	reset := msg.earliestReset
	if msg.hasHit && !msg.hit.ResetsAt.IsZero() && (reset.IsZero() || msg.hit.ResetsAt.Before(reset)) {
		reset = msg.hit.ResetsAt
	}
	volta := ""
	if !reset.IsZero() {
		volta = " Volta " + acpagent.FormatLimitResetPT(reset) + "."
	}
	if msg.hasHit {
		return fmt.Sprintf("A conta %s chegou a %d%% do limite %s e não há outra conta disponível.%s", msg.currentName, int(math.Round(msg.hit.Percent)), accountAutoWindowText(msg.hit), volta)
	}
	if msg.fromLimit {
		return fmt.Sprintf("A conta %s atingiu o limite e não há outra conta disponível.%s", msg.currentName, volta)
	}
	return ""
}

func accountAutoWindowText(hit accountswitch.Hit) string {
	switch strings.ToUpper(strings.TrimSpace(hit.Window)) {
	case "P7D", "P1W":
		return "semanal"
	case "PT5H":
		return "de 5 horas"
	case "P1D":
		return "diário"
	case "P30D", "P1M":
		return "mensal"
	}
	if hit.Meter.Window != "" {
		if label := quotaWindowLabel(hit.Meter.Window); label != "" {
			return strings.ToLower(label)
		}
	}
	if strings.TrimSpace(hit.Meter.Label) != "" {
		return strings.ToLower(strings.TrimSpace(hit.Meter.Label))
	}
	return "de uso"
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
		return "Ao chegar em 98%"
	case "100":
		return "Ao chegar em 100%"
	default:
		return "Desligada"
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
