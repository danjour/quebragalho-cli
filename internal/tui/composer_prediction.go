package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

const composerPredictionMaxRunes = 500

// composerPrediction is the suggested next user message, valid only for the
// session and run that produced it.
type composerPrediction struct {
	sessionID string
	runID     int
	text      string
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

// parseComposerPrediction turns the agent's suggestion into one line of ghost
// text, or "" when it is not a plausible message. A suggestion starting with
// "!" or "/" is dropped: Tab and Enter would run it as a shell or slash command.
func parseComposerPrediction(raw string) string {
	text := unwrapComposerPredictionQuotes(strings.TrimSpace(sanitizeComposerInput(strings.Join(strings.Fields(raw), " "))))
	if text == "" || strings.HasPrefix(text, "!") || strings.HasPrefix(text, "/") ||
		utf8.RuneCountInString(text) > composerPredictionMaxRunes {
		return ""
	}
	return text
}

// nextMessageStreamFilter hides the agent's next-message block from streamed
// text, holding back a tail that may still turn into one of its tags.
type nextMessageStreamFilter struct {
	held   string
	inside bool
}

func (f *nextMessageStreamFilter) write(delta string) string {
	text := f.held + delta
	f.held = ""
	var out strings.Builder
	for text != "" {
		tag := agent.NextMessageOpen
		if f.inside {
			tag = agent.NextMessageClose
		}
		index := strings.Index(text, tag)
		if index < 0 {
			keep := partialTagSuffix(text, tag)
			if !f.inside {
				out.WriteString(text[:len(text)-keep])
			}
			f.held = text[len(text)-keep:]
			break
		}
		if !f.inside {
			out.WriteString(text[:index])
		}
		text = text[index+len(tag):]
		f.inside = !f.inside
	}
	return out.String()
}

func partialTagSuffix(text, tag string) int {
	for n := min(len(text), len(tag)-1); n > 0; n-- {
		if strings.HasSuffix(text, tag[:n]) {
			return n
		}
	}
	return 0
}

// offerComposerPrediction shows the suggestion the finished answer carried,
// unless something else is about to use the composer.
func (m model) offerComposerPrediction(raw string) model {
	m = m.clearComposerPrediction()
	text := parseComposerPrediction(raw)
	if text == "" || !m.composerPredictionsEnabled || m.pending || m.exiting ||
		strings.TrimSpace(m.composerValue()) != "" || m.hasQueuedMessage() ||
		m.pendingAskUser != nil || m.pendingPermission != nil || m.pendingSpecReview != nil {
		return m
	}
	m.composerPrediction = composerPrediction{sessionID: m.activeSession.SessionID, runID: m.runID, text: text}
	return m
}

func (m model) clearComposerPrediction() model {
	m.composerPrediction = composerPrediction{}
	return m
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
