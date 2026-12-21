package tui

import (
	"strings"
	"unicode"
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
//
// It mirrors the strict final-answer parse: text is held from a
// NextMessageOpen at the start of a line only while it can still become that
// final closed block. Non-whitespace after the closing tag, a step that
// ends without a valid final block, or a run that ends without one releases
// everything held, so a citation of the tag in the prose stays visible. A
// tag in the middle of a line is never held.
type nextMessageStreamFilter struct {
	held    string
	state   nextMessageStreamState
	prev    byte
	hasPrev bool
}

type nextMessageStreamState int

const (
	nextMessageNormal nextMessageStreamState = iota
	nextMessageCandidate
	nextMessageClosed
)

func (f *nextMessageStreamFilter) write(delta string) string {
	pending := f.held + delta
	f.held = ""
	var out strings.Builder
	emit := func(text string) {
		if text == "" {
			return
		}
		out.WriteString(text)
		f.prev = text[len(text)-1]
		f.hasPrev = true
	}
	for pending != "" {
		switch f.state {
		case nextMessageCandidate:
			// pending always begins with the opening tag that entered this state.
			closeIndex := strings.Index(pending, agent.NextMessageClose)
			if closeIndex < 0 {
				f.held = pending
				pending = ""
				break
			}
			end := closeIndex + len(agent.NextMessageClose)
			// Like SplitNextMessage, the last opening tag on its own line
			// is the block: release everything before it (including an
			// earlier would-be block, now plain text) and stay a candidate
			// from there, so the stream hides exactly what the final parse
			// removes.
			if lastOpen := strings.LastIndex(pending[:closeIndex], agent.NextMessageOpen); lastOpen > 0 && pending[lastOpen-1] == '\n' {
				emit(pending[:lastOpen])
				pending = pending[lastOpen:]
				continue
			}
			content := pending[len(agent.NextMessageOpen):closeIndex]
			if strings.Contains(content, agent.NextMessageOpen) {
				// A nested opening tag not on its own line can never be the
				// one strict block.
				emit(pending[:end])
				pending = pending[end:]
				f.state = nextMessageNormal
				continue
			}
			f.held = pending[:end]
			pending = pending[end:]
			f.state = nextMessageClosed
		case nextMessageClosed:
			index := indexOfNonSpace(pending)
			if index < 0 {
				f.held += pending
				pending = ""
				break
			}
			// Trailing prose after the closing tag: the block was a citation.
			emit(f.held + pending[:index])
			f.held = ""
			pending = pending[index:]
			f.state = nextMessageNormal
		default:
			index := strings.Index(pending, agent.NextMessageOpen)
			if index < 0 {
				keep := partialTagSuffix(pending, agent.NextMessageOpen)
				emit(pending[:len(pending)-keep])
				f.held = pending[len(pending)-keep:]
				pending = ""
				break
			}
			atLineStart := false
			if index > 0 {
				atLineStart = pending[index-1] == '\n'
			} else {
				atLineStart = !f.hasPrev || f.prev == '\n'
			}
			if !atLineStart {
				emitEnd := index + len(agent.NextMessageOpen)
				emit(pending[:emitEnd])
				pending = pending[emitEnd:]
				continue
			}
			emit(pending[:index])
			pending = pending[index:]
			f.state = nextMessageCandidate
		}
	}
	return out.String()
}

func indexOfNonSpace(text string) int {
	for index, r := range text {
		if !unicode.IsSpace(r) {
			return index
		}
	}
	return -1
}

// reset drops everything held without emitting it. A retry that discards its
// output must not let the discarded attempt's tail leak into the next one.
func (f *nextMessageStreamFilter) reset() {
	f.held = ""
	f.state = nextMessageNormal
	f.prev = 0
	f.hasPrev = false
}

// endStep releases everything held and starts a fresh segment, so the
// held text becomes ordinary answer text visible to the user.
func (f *nextMessageStreamFilter) endStep() string {
	held := f.held
	f.reset()
	return held
}

// finish settles the filter at a step boundary, before the next request
// or at the end of a run, except a candidate that closed and saw only
// whitespace after it: that one is the valid final block the caller strips,
// so it stays hidden (and is dropped, as stored history strips it).
func (f *nextMessageStreamFilter) finish() string {
	if f.state == nextMessageClosed {
		f.reset()
		return ""
	}
	return f.endStep()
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
