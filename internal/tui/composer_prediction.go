package tui

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

const (
	composerPredictionTimeout           = 15 * time.Second
	composerPredictionMaxRunes          = 500
	composerPredictionMaxMessages       = 12
	composerPredictionMaxContextRunes   = 8000
	composerPredictionMaxUserRunes      = 800
	composerPredictionMaxAssistantRunes = 2500
	composerPredictionSkipReply         = "NO_PREDICTION"
)

const composerPredictionSystemPrompt = "You predict the next message the user will send to their coding assistant. " +
	"Write it exactly as the user would type it: same language, tone, length and style as their earlier messages. " +
	"Usually it is a short follow-up such as an approval, a correction or the next request. " +
	"Reply with only that message: no quotes, labels, preamble or explanation. " +
	"If there is no likely next message, reply exactly " + composerPredictionSkipReply + "."

var errNoComposerPrediction = errors.New("model returned no usable prediction")

// composerPrediction is the suggested next user message, valid only for the
// session and run that produced it.
type composerPrediction struct {
	sessionID string
	runID     int
	text      string
}

type composerPredictionMsg struct {
	seq       int
	sessionID string
	runID     int
	modelID   string
	text      string
	usage     qgruntime.Usage
	usageSeen bool
	err       error
}

func clipComposerPredictionRunes(text string, limit int, keepTail bool) string {
	runes := []rune(text)
	if limit <= 0 {
		return ""
	}
	if len(runes) <= limit {
		return text
	}
	if keepTail {
		return "…" + string(runes[len(runes)-limit:])
	}
	return string(runes[:limit]) + "…"
}

// composerPredictionContext renders the latest user and assistant messages,
// oldest first. It returns "" unless the conversation ends with an answer.
func composerPredictionContext(events []sessions.Event) string {
	var turns []string
	used := 0
	for i := len(events) - 1; i >= 0 && len(turns) < composerPredictionMaxMessages && used < composerPredictionMaxContextRunes; i-- {
		event := events[i]
		if event.Type != sessions.EventMessage {
			continue
		}
		payload := sessionPayload(event)
		role := strings.ToLower(strings.TrimSpace(payloadString(payload, "role")))
		content := payloadString(payload, "content")
		label, limit, keepTail := "", 0, false
		switch role {
		case "user":
			if display := payloadString(payload, "displayContent"); display != "" {
				content = display
			}
			label, limit = "User", composerPredictionMaxUserRunes
		case "assistant":
			label, limit, keepTail = "Assistant", composerPredictionMaxAssistantRunes, true
		default:
			continue
		}
		content = strings.TrimSpace(content)
		if content == "" || agent.IsNoProgressStop(content) {
			continue
		}
		if len(turns) == 0 && role != "assistant" {
			return ""
		}
		content = clipComposerPredictionRunes(content, min(limit, composerPredictionMaxContextRunes-used), keepTail)
		used += utf8.RuneCountInString(content)
		turns = append(turns, label+": "+content)
	}
	for left, right := 0, len(turns)-1; left < right; left, right = left+1, right-1 {
		turns[left], turns[right] = turns[right], turns[left]
	}
	return strings.Join(turns, "\n\n")
}

func unwrapComposerPredictionQuotes(text string) string {
	for _, pair := range [][2]string{{`"`, `"`}, {"“", "”"}, {"`", "`"}} {
		inner, ok := strings.CutPrefix(text, pair[0])
		if !ok {
			continue
		}
		inner, ok = strings.CutSuffix(inner, pair[1])
		if !ok || strings.Contains(inner, pair[0]) || strings.Contains(inner, pair[1]) {
			continue
		}
		return strings.TrimSpace(inner)
	}
	return text
}

// parseComposerPrediction turns the model reply into one line of ghost text,
// or "" when the model declined or the reply is not a plausible message.
func parseComposerPrediction(raw string) string {
	text := strings.Join(strings.Fields(raw), " ")
	if len(text) >= len("user:") && strings.EqualFold(text[:len("user:")], "user:") {
		text = strings.TrimSpace(text[len("user:"):])
	}
	text = unwrapComposerPredictionQuotes(text)
	if text == "" || strings.Contains(text, composerPredictionSkipReply) || utf8.RuneCountInString(text) > composerPredictionMaxRunes {
		return ""
	}
	return text
}

func generateComposerPrediction(ctx context.Context, provider qgruntime.Provider, efforts []modelregistry.ReasoningEffort, conversation string) (string, qgruntime.Usage, bool, error) {
	var usage qgruntime.Usage
	if provider == nil {
		return "", usage, false, errors.New("no provider configured")
	}
	request := qgruntime.CompletionRequest{
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: composerPredictionSystemPrompt},
			{Role: qgruntime.MessageRoleUser, Content: "Conversation:\n\n" + conversation + "\n\nThe user's next message:"},
		},
		ReasoningEffort: titleReasoningEffort(efforts),
	}
	streamCtx, stop := context.WithCancel(ctx)
	defer stop()
	stream, err := provider.StreamCompletion(streamCtx, request)
	if err != nil {
		return "", usage, false, err
	}
	usageSeen := false
	streamed := 0
	collected := qgruntime.CollectStreamWithOptions(streamCtx, stream, qgruntime.CollectOptions{
		// CompletionRequest has no output cap; stop reading once the reply
		// can no longer fit after whitespace is collapsed.
		OnText: func(delta string) {
			streamed += utf8.RuneCountInString(delta)
			if streamed > 2*composerPredictionMaxRunes {
				stop()
			}
		},
		OnUsage: func(measured qgruntime.Usage) {
			usage, usageSeen = measured, true
		},
	})
	if collected.Error != "" {
		return "", usage, usageSeen, errors.New(collected.Error)
	}
	prediction := parseComposerPrediction(collected.Text)
	if prediction == "" {
		return "", usage, usageSeen, errNoComposerPrediction
	}
	return prediction, usage, usageSeen, nil
}

// maybeRequestComposerPrediction asks the active model for the user's next
// message once a turn has finished and nothing else is about to run.
func (m model) maybeRequestComposerPrediction() (model, tea.Cmd) {
	m = m.cancelComposerPrediction()
	if !m.composerPredictionsEnabled || m.provider == nil || m.pending || m.exiting ||
		strings.TrimSpace(m.composerValue()) != "" || m.hasQueuedMessage() ||
		m.pendingAskUser != nil || m.pendingPermission != nil {
		return m, nil
	}
	conversation := composerPredictionContext(m.sessionEvents)
	if conversation == "" {
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), composerPredictionTimeout)
	m.composerPredictionCancel = cancel
	seq := m.composerPredictionSeq
	sessionID := m.activeSession.SessionID
	runID := m.runID
	modelID := m.modelName
	provider := m.provider
	efforts := m.panelReasoningEfforts()
	return m, func() tea.Msg {
		defer cancel()
		text, usage, usageSeen, err := generateComposerPrediction(ctx, provider, efforts, conversation)
		return composerPredictionMsg{
			seq:       seq,
			sessionID: sessionID,
			runID:     runID,
			modelID:   modelID,
			text:      text,
			usage:     usage,
			usageSeen: usageSeen,
			err:       err,
		}
	}
}

func (m model) cancelComposerPrediction() model {
	m.composerPredictionSeq++
	if m.composerPredictionCancel != nil {
		m.composerPredictionCancel()
		m.composerPredictionCancel = nil
	}
	m.composerPrediction = composerPrediction{}
	return m
}

func (m model) handleComposerPrediction(msg composerPredictionMsg) (model, tea.Cmd) {
	if msg.usageSeen {
		// Billed even when stale. Summarizer marks a side request, so the
		// context meter and cache stats keep reflecting the main conversation.
		sideUsage := msg.usage
		sideUsage.Summarizer = true
		var rows []transcriptRow
		m, rows = m.recordUsageEvent(msg.modelID, sideUsage, transcriptRow{})
		for _, row := range rows {
			m.transcript = appendTranscriptRow(m.transcript, row)
		}
	}
	if msg.seq != m.composerPredictionSeq {
		return m, nil
	}
	m.composerPredictionCancel = nil
	if msg.err != nil || msg.text == "" || m.pending ||
		msg.sessionID != m.activeSession.SessionID || msg.runID != m.runID {
		return m, nil
	}
	m.composerPrediction = composerPrediction{sessionID: msg.sessionID, runID: msg.runID, text: msg.text}
	return m, nil
}

// visibleComposerPrediction returns the full prediction while the draft is a
// strict prefix of it, the cursor sits at the end and nothing else owns input.
func (m model) visibleComposerPrediction() (string, bool) {
	prediction := m.composerPrediction
	if prediction.text == "" || !m.composerPredictionsEnabled ||
		prediction.sessionID != m.activeSession.SessionID || prediction.runID != m.runID ||
		m.pending || !m.noBlockingModal() || m.suggestionsActive() || m.subchat.active ||
		m.transcriptDetailed || m.dictation.regionActive || m.hasQueuedMessage() ||
		len(m.composerPastePreviews) > 0 {
		return "", false
	}
	state := normalizeComposerState(m.currentComposerState())
	if _, _, selected := m.composerSelection.rangeFor(state); selected {
		return "", false
	}
	if state.cursor != utf8.RuneCountInString(state.text) || len(state.text) >= len(prediction.text) ||
		!strings.HasPrefix(prediction.text, state.text) {
		return "", false
	}
	return prediction.text, true
}

func (m model) composerPredictionShown() bool {
	_, ok := m.visibleComposerPrediction()
	return ok
}

// acceptComposerPrediction fills the composer with the prediction without
// sending it.
func (m model) acceptComposerPrediction() (model, bool) {
	text, ok := m.visibleComposerPrediction()
	if !ok {
		return m, false
	}
	m.setComposerState(composerState{text: text, cursor: utf8.RuneCountInString(text)})
	return m, true
}

func (m model) persistComposerPredictionsEnabled() error {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return nil
	}
	_, err := config.SetComposerPredictionsEnabled(m.userConfigPath, m.composerPredictionsEnabled)
	return err
}
