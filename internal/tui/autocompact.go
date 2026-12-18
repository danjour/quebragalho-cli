package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
)

func (m model) handleAutoCompactCommand(arg string) (model, tea.Cmd) {
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" {
		return m.openAutoCompactPrompt(), nil
	}
	if strings.EqualFold(trimmed, "status") {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: m.autoCompactStatusText()})
		return m, nil
	}
	limit, err := config.ParseAutoCompactLimit(trimmed)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T(i18n.KeyTUIAutoCompactUsage)})
		return m, nil
	}
	var notice string
	m, notice, err = m.applyAutoCompactLimit(limit)
	if err != nil {
		return m.appendSystemNotice(notice), nil
	}
	return m.showTransientNoticeInline(notice, transientNoticeSuccess), nil
}

func (m model) applyAutoCompactLimit(limit int) (model, string, error) {
	m.autoCompactLimit = limit
	text := i18n.T(i18n.KeyTUIAutoCompactApplied, m.autoCompactSummary())
	if m.pending {
		text += i18n.T(i18n.KeyTUIAutoCompactNextMessageSuffix)
	}
	if strings.TrimSpace(m.userConfigPath) == "" {
		return m, text, nil
	}
	if _, err := config.SetAutoCompactLimit(m.userConfigPath, limit); err != nil {
		return m, text + i18n.T(i18n.KeyTUIAutoCompactSaveFailedSuffix, err.Error()), err
	}
	return m, text, nil
}

func (m model) autoCompactSummaryParts() (value string, note string) {
	window := modelregistry.AgentContextWindow(m.modelContextWindow(m.modelName))
	effective := agent.AutoCompactThreshold(window, m.autoCompactLimit)
	switch {
	case m.autoCompactLimit < 0:
		return i18n.T(i18n.KeyTUIAutoCompactOff), i18n.T(i18n.KeyTUIAutoCompactOffNote)
	case m.autoCompactLimit == 0:
		return i18n.T(i18n.KeyTUIAutoCompactAuto), i18n.T(i18n.KeyTUIAutoCompactAutoNote, strings.ToLower(formatContextWindow(effective)))
	case effective == m.autoCompactLimit:
		return config.FormatAutoCompactLimit(m.autoCompactLimit) + " tokens", ""
	default:
		return config.FormatAutoCompactLimit(m.autoCompactLimit) + " tokens", i18n.T(i18n.KeyTUIAutoCompactModelNote, strings.ToLower(formatContextWindow(effective)), strings.ToLower(formatContextWindow(window)))
	}
}

func (m model) autoCompactSummary() string {
	value, note := m.autoCompactSummaryParts()
	if note == "" {
		return value
	}
	return value + " (" + note + ")"
}

func (m model) autoCompactStatusText() string {
	return i18n.T(i18n.KeyTUIAutoCompactStatus, m.autoCompactSummary())
}

const autoCompactStep = 50_000
const autoCompactStepMax = 2_000_000

const autoCompactPromptMaxRunes = 12

func autoCompactLowLimitLine1Text() string { return i18n.T("tui.final.autocompact.low1") }

func autoCompactLowLimitLine2Text() string { return i18n.T("tui.final.autocompact.low2") }

type autoCompactPromptState struct {
	input string
	err   string // shown under the input after a rejected Enter; cleared by any edit
}

func (m model) openAutoCompactPrompt() model {
	input := ""
	if m.autoCompactLimit > 0 {
		input = config.FormatAutoCompactLimit(m.autoCompactLimit)
	}
	m.autoCompactPrompt = &autoCompactPromptState{input: input}
	m.clearSuggestions()
	return m
}

func (m model) closeAutoCompactPromptDismiss() (model, tea.Cmd) {
	m.autoCompactPrompt = nil
	return m.showTransientNoticeInline(i18n.T(i18n.KeyTUIAutoCompactNothingChanged), transientNoticeInfo), nil
}

func stepAutoCompactLimit(current int, up bool) int {
	if up {
		stepped := (current/autoCompactStep + 1) * autoCompactStep
		if stepped < autoCompactStep {
			stepped = autoCompactStep
		}
		if stepped > autoCompactStepMax {
			stepped = autoCompactStepMax
		}
		return stepped
	}
	stepped := ((current - 1) / autoCompactStep) * autoCompactStep
	if stepped < autoCompactStep {
		stepped = autoCompactStep
	}
	return stepped
}

func (p *autoCompactPromptState) current() int {
	limit, err := config.ParseAutoCompactLimit(p.input)
	if err != nil || limit <= 0 {
		return 0
	}
	return limit
}

func (p *autoCompactPromptState) appendInput(text string) {
	runes := []rune(p.input + text)
	if len(runes) > autoCompactPromptMaxRunes {
		runes = runes[:autoCompactPromptMaxRunes]
	}
	p.input = string(runes)
	p.err = ""
}

func (m model) handleAutoCompactPromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.autoCompactPrompt
	switch {
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		return m.closeAutoCompactPromptDismiss()
	case keyIs(msg, tea.KeyEnter):
		trimmed := strings.TrimSpace(p.input)
		if trimmed == "" {
			return m.closeAutoCompactPromptDismiss()
		}
		limit, err := config.ParseAutoCompactLimit(trimmed)
		if err != nil {
			p.err = i18n.T(i18n.KeyTUIAutoCompactInvalid)
			return m, nil
		}
		var notice string
		m, notice, err = m.applyAutoCompactLimit(limit)
		m.autoCompactPrompt = nil
		if err != nil {
			return m.appendSystemNotice(notice), nil
		}
		return m.showTransientNoticeInline(notice, transientNoticeSuccess), nil
	case keyIs(msg, tea.KeyUp), keyIs(msg, tea.KeyRight):
		p.input = config.FormatAutoCompactLimit(stepAutoCompactLimit(p.current(), true))
		p.err = ""
		return m, nil
	case keyIs(msg, tea.KeyDown), keyIs(msg, tea.KeyLeft):
		p.input = config.FormatAutoCompactLimit(stepAutoCompactLimit(p.current(), false))
		p.err = ""
		return m, nil
	case keyBackspace(msg):
		if r := []rune(p.input); len(r) > 0 {
			p.input = string(r[:len(r)-1])
		}
		p.err = ""
		return m, nil
	case keyCtrl(msg, 'u'):
		p.input = ""
		p.err = ""
		return m, nil
	default:
		if keyPrintable(msg) {
			p.appendInput(keyText(msg))
		}
		return m, nil
	}
}

func (m model) autoCompactPromptOverlay(width int) string {
	if m.autoCompactPrompt == nil {
		return ""
	}
	p := m.autoCompactPrompt
	overlayWidth := minInt(width, pickerOverlayMaxWidth)
	if overlayWidth < pickerOverlayMinWidth {
		overlayWidth = width
	}
	value := qgTheme.accent.Render("▌") + qgTheme.faint.Render("400k")
	if p.input != "" {
		value = qgTheme.ink.Render(p.input) + qgTheme.accent.Render("▌")
	}
	input := qgTheme.userPrompt.Render(i18n.T("tui.final.autocompact.prompt")) + value
	lines := []string{
		qgTheme.ink.Render(i18n.T("tui.final.autocompact.line1")),
		qgTheme.ink.Render(i18n.T("tui.final.autocompact.line2")),
		qgTheme.ink.Render(i18n.T("tui.final.autocompact.line3")),
		qgTheme.ink.Render(i18n.T("tui.final.autocompact.example")),
		"",
	}
	current, note := m.autoCompactSummaryParts()
	lines = append(lines, qgTheme.ink.Render(i18n.T("tui.final.autocompact.current", current)))
	if note != "" {
		lines = append(lines, qgTheme.faint.Render("("+note+")"))
	}
	lines = append(lines, "", input)
	if p.err != "" {
		lines = append(lines, qgTheme.red.Render(p.err), "")
	} else if limit := p.current(); limit >= config.MinAutoCompactLimit && limit < autoCompactStep {
		lines = append(lines,
			qgTheme.amber.Render(autoCompactLowLimitLine1Text()),
			qgTheme.amber.Render(autoCompactLowLimitLine2Text()),
			"",
		)
	} else {
		lines = append(lines, "")
	}
	lines = append(lines,
		qgTheme.faint.Render(i18n.T("tui.final.autocompact.footerStep")),
		qgTheme.faint.Render(i18n.T("tui.final.autocompact.footerSave")),
	)
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, "Auto-compact", lines, qgTheme.lineStrong, lipgloss.NewStyle()), width)
}
