package tui

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	brandTitleGlyph    = "✦"
	brandTitleName     = "qg"
	brandTitleFullName = "quebragalho"

	windowTitleWaitGlyph     = "◈"
	windowTitleReducedBusy   = "●"
	windowTitleMaxRunes      = 72
	windowTitleSpinnerStride = 12
)

var windowTitleBusyGlyphs = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m model) windowTitle() string {
	prefix := m.windowTitleGlyph() + " " + brandTitleName
	// Bubble Tea logs terminal output, including OSC 2, when tracing.
	if os.Getenv("TEA_TRACE") != "" {
		return prefix
	}
	session := m.windowTitleSession()
	workspace := windowTitleWorkspace(m.cwd)

	parts := make([]string, 0, 3)
	parts = append(parts, prefix)
	if session != "" {
		parts = append(parts, session)
	}
	if workspace != "" && !strings.EqualFold(workspace, session) {
		parts = append(parts, workspace)
	}
	return truncateWindowTitle(strings.Join(parts, " · "), windowTitleMaxRunes)
}

func (m model) windowTitleGlyph() string {
	if m.promptPhase() != PromptNone {
		return windowTitleWaitGlyph
	}
	if m.pending || m.compactInFlight || m.doctorInFlight {
		if m.reducedMotion {
			return windowTitleReducedBusy
		}
		phase := m.spinnerPhase
		if phase < 0 {
			phase = 0
		}
		return windowTitleBusyGlyphs[(phase/windowTitleSpinnerStride)%len(windowTitleBusyGlyphs)]
	}
	return brandTitleGlyph
}

func (m model) windowTitleSession() string {
	if title := sanitizeWindowTitleText(m.activeSession.Title); title != "" {
		return title
	}
	return sanitizeWindowTitleText(m.pendingSessionTitle)
}

func windowTitleWorkspace(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	cleaned := filepath.Clean(cwd)
	base := filepath.Base(cleaned)
	if base == "" || base == "." || base == ".." || base == "/" || base == `\` {
		return ""
	}
	return sanitizeWindowTitleText(base)
}

func sanitizeWindowTitleText(raw string) string {
	if raw == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '\x1b' {
			i = ansiSequenceEnd(raw, i)
			continue
		}
		if raw[i] >= 0x80 && raw[i] <= 0x9f {
			i = ansiPayloadEnd(raw, i+1, raw[i]-0x40)
			continue
		}
		r, size := utf8.DecodeRuneInString(raw[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		i += size
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == ' ':
			b.WriteByte(' ')
		case r >= '\u0080' && r <= '\u009f':
			// C1 controls have an equivalent two-byte ESC form.
			i = ansiPayloadEnd(raw, i, byte(r-0x40))
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func truncateWindowTitle(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	if limit == 1 {
		return "…"
	}
	runes := []rune(text)
	trimmed := strings.TrimRight(string(runes[:limit-1]), " ·")
	if trimmed == "" {
		return string(runes[:limit-1]) + "…"
	}
	return trimmed + "…"
}
