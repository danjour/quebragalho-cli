package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerconnect"
)

const (
	providerPanelMaxWidth   = 92
	providerPanelMinWidth   = 56
	providerPanelMaxVisible = 10
)

func (m model) providerPanelOverlay(width int) string {
	state := m.providerPanel
	if state == nil {
		return ""
	}
	if width <= 0 {
		width = defaultStartupWidth
	}
	overlayWidth := minInt(width, providerPanelMaxWidth)
	if overlayWidth < providerPanelMinWidth {
		overlayWidth = width
	}
	inner := maxInt(1, overlayWidth-4)
	title := i18n.T("tui.final.providerView.connectTitle")
	var lines []string
	var footer string
	switch state.step {
	case providerStepManage:
		title = i18n.T("tui.final.provider.title")
		lines, footer = m.providerManageLines(inner)
	case providerStepChoose:
		lines, footer = state.chooseLines(inner)
	case providerStepInstallConfirm:
		lines, footer = state.installConfirmLines(inner)
	case providerStepBaseURL, providerStepKey, providerStepModel:
		lines, footer = state.inputLines(inner)
	case providerStepKeyWait:
		detail := i18n.T("tui.final.providerView.validating")
		if state.option.Agent {
			detail = i18n.T("tui.final.providerView.checkingClient")
		}
		lines = []string{
			qgTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.connecting", state.option.Name)),
			qgTheme.faint.Render(detail),
		}
		footer = i18n.T("tui.final.providerView.cancel")
	}
	if state.err != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(state.err, inner, qgTheme.red)...)
	}
	lines = append(lines,
		qgTheme.line.Render(strings.Repeat("─", inner)),
		fillPaletteLine(qgTheme.faint.Render(footer), inner, transparentSurface),
	)
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, title, lines, qgTheme.lineStrong, lipgloss.NewStyle()), width)
}

func providerWrappedLines(text string, width int, style lipgloss.Style) []string {
	wrapped := wrapPlainText(text, width)
	lines := make([]string, 0, len(wrapped))
	for _, line := range wrapped {
		lines = append(lines, style.Render(line))
	}
	return lines
}

func renderProviderPanelRow(width int, selected bool, label string, badge string, right string) string {
	surface := transparentSurface
	marker := surface(qgTheme.faintest).Render("  ")
	if selected {
		surface = qgTheme.onSel
		marker = surface(qgTheme.accent).Render("› ")
	}
	left := marker + surface(qgTheme.ink).Render(label)
	if badge != "" {
		left += surface(qgTheme.accent).Render(" · " + badge)
	}
	line := left
	if right != "" {
		rendered := surface(qgTheme.faint).Render(right)
		gap := width - lipgloss.Width(left) - lipgloss.Width(rendered)
		line += surface(qgTheme.ink).Render(strings.Repeat(" ", maxInt(1, gap))) + rendered
	}
	return fillPaletteLine(line, width, surface)
}

func providerOptionMethods(option providerconnect.Option) string {
	parts := []string{}
	if option.APIKey {
		parts = append(parts, i18n.T("tui.final.provider.methodAPIKey"))
	}
	if option.Agent {
		parts = append(parts, i18n.T("tui.final.provider.methodAccount"))
	}
	if option.CustomBaseURL {
		parts = append(parts, i18n.T("tui.final.providerView.ownURL"))
	}
	return strings.Join(parts, " · ")
}

func providerOptionDetail(option providerconnect.Option) (string, lipgloss.Style) {
	return "", qgTheme.faint
}

func renderProviderSearchLine(query string, width int) string {
	prompt := qgTheme.userPrompt.Render(i18n.T("tui.final.providerView.searchPrompt"))
	if strings.TrimSpace(query) == "" {
		return fitStyledLine(prompt+qgTheme.faint.Render(i18n.T("tui.final.providerView.searchPlaceholder")), width)
	}
	return fitStyledLine(prompt+qgTheme.ink.Render(query), width)
}

func (state *providerPanelState) chooseLines(inner int) ([]string, string) {
	options := state.filteredOptions()
	lines := []string{
		qgTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.choose")),
		renderProviderSearchLine(state.query, inner),
	}
	if len(options) == 0 {
		lines = append(lines, qgTheme.faint.Render(i18n.T("tui.final.providerView.noneFound")))
	} else {
		state.choice = clampInt(state.choice, 0, len(options)-1)
		visible := minInt(providerPanelMaxVisible, len(options))
		start := selectableListStart(len(options), visible, state.choice)
		for index := start; index < start+visible; index++ {
			option := options[index]
			badge := ""
			if option.Recommended {
				badge = i18n.T("tui.final.providerView.recommended")
			}
			right := providerOptionMethods(option)
			if option.Agent {
				st := providerconnect.StateMissing
				if state.agentStates != nil {
					if s, ok := state.agentStates[option.CatalogID]; ok {
						st = s
					}
				}
				right = agentStateLabel(st)
			}
			lines = append(lines, renderProviderPanelRow(inner, index == state.choice, option.Name, badge, right))
		}
		if more := len(options) - (start + visible); more > 0 {
			lines = append(lines, qgTheme.faint.Render(i18n.T("tui.final.providerView.more", strconv.Itoa(more))))
		}
		if detail, style := providerOptionDetail(options[state.choice]); detail != "" {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(detail, inner, style)...)
		}
	}
	footer := i18n.T("tui.final.providerView.footerChoose")
	if state.fromManage {
		footer = i18n.T("tui.final.providerView.footerBack")
	}
	return lines, footer
}

func (state *providerPanelState) installConfirmLines(inner int) ([]string, string) {
	lines := []string{
		qgTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.installQuestion", state.installOption.Name)),
	}
	lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.willRun"), inner, qgTheme.faint)...)
	lines = append(lines, providerWrappedLines(state.installCommand, inner, qgTheme.ink)...)
	lines = append(lines, "")
	lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.outputTerminal"), inner, qgTheme.faint)...)
	return lines, i18n.T("tui.final.providerView.footerInstall")
}

func providerInputTail(value string, width int) string {
	if lipgloss.Width(value) <= width {
		return value
	}
	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > width {
		runes = runes[1:]
	}
	return "…" + string(runes)
}

func (state *providerPanelState) inputLines(inner int) ([]string, string) {
	lines := []string{}
	if state.fallback != "" {
		lines = append(lines, providerWrappedLines(state.fallback, inner, qgTheme.amber)...)
		lines = append(lines, "")
	}
	var intro, prompt, value, placeholder, note string
	switch state.step {
	case providerStepBaseURL:
		intro = i18n.T("tui.final.providerView.baseURLIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.baseURLPrompt")
		value = state.baseURL
		placeholder = firstNonEmptyString(state.option.DefaultBaseURL, i18n.T("tui.final.providerView.exampleURL"))
	case providerStepModel:
		intro = i18n.T("tui.final.providerView.modelIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.modelPrompt")
		value = state.modelID
		placeholder = i18n.T("tui.final.providerView.modelPlaceholder")
	default:
		intro = i18n.T("tui.final.providerView.keyIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.keyPrompt")
		value = maskedProviderWizardKey(state.key)
		placeholder = i18n.T("tui.final.providerView.keyPlaceholder")
		note = i18n.T("tui.final.providerView.keyNote")
	}
	lines = append(lines, providerWrappedLines(intro, inner, qgTheme.ink)...)
	promptText := qgTheme.userPrompt.Render(prompt)
	available := maxInt(1, inner-lipgloss.Width(promptText)-1)
	input := promptText + qgTheme.accent.Render("▌") + qgTheme.faint.Render(placeholder)
	if value != "" {
		input = promptText + qgTheme.ink.Render(providerInputTail(value, available)) + qgTheme.accent.Render("▌")
	}
	lines = append(lines, "", fitStyledLine(input, inner))
	if note != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(note, inner, qgTheme.faint)...)
	}
	footer := i18n.T("tui.final.providerView.footerConnect")
	if state.step == providerStepBaseURL && state.option.APIKey {
		footer = i18n.T("tui.final.providerView.footerContinue")
	}
	return lines, footer
}

func padProviderCell(value string, width int) string {
	if lipgloss.Width(value) > width {
		return truncateDisplayWidth(value, width)
	}
	return value + strings.Repeat(" ", width-lipgloss.Width(value))
}

func providerStateStyle(state providerconnect.State) lipgloss.Style {
	switch state {
	case providerconnect.StateConnected:
		return qgTheme.green
	case providerconnect.StateInstalled:
		return qgTheme.amber
	case providerconnect.StateExpired:
		return qgTheme.amber
	case providerconnect.StateBindingError:
		return qgTheme.red
	default:
		return qgTheme.faint
	}
}

func (m model) providerManageLines(inner int) ([]string, string) {
	state := m.providerPanel
	lines := []string{}
	footer := i18n.T("tui.final.providerView.footerManage")
	switch {
	case state.loading:
		lines = append(lines, qgTheme.faint.Render(i18n.T("tui.final.providerView.loading")))
		footer = i18n.T("tui.final.providerView.footerConnectClose")
	case len(state.rows) == 0:
		lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.noneConnected"), inner, qgTheme.faint)...)
		footer = i18n.T("tui.final.providerView.footerConnectClose")
	default:
		state.rowIndex = clampInt(state.rowIndex, 0, len(state.rows)-1)
		nameWidth := 0
		for _, row := range state.rows {
			nameWidth = maxInt(nameWidth, lipgloss.Width(providerStatusLabel(row)))
		}
		nameWidth = minInt(nameWidth, 24)
		visible := minInt(providerPanelMaxVisible, len(state.rows))
		start := selectableListStart(len(state.rows), visible, state.rowIndex)
		for index := start; index < start+visible; index++ {
			lines = append(lines, m.renderProviderStatusRow(inner, index == state.rowIndex, state.rows[index], nameWidth))
		}
		if more := len(state.rows) - (start + visible); more > 0 {
			lines = append(lines, qgTheme.faint.Render(i18n.T("tui.final.providerView.more", strconv.Itoa(more))))
		}
		if row, ok := state.currentRow(); ok && strings.TrimSpace(row.Detail) != "" {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(row.Detail, inner, qgTheme.faint)...)
		}
	}
	if state.confirming {
		if row, ok := state.currentRow(); ok {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.disconnectQuestion", providerStatusLabel(row)), inner, qgTheme.red)...)
		}
		footer = i18n.T("tui.final.providerView.footerDisconnect")
	}
	if state.status != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(state.status, inner, qgTheme.accent)...)
	}
	return lines, footer
}

func (m model) renderProviderStatusRow(width int, selected bool, row providerconnect.ProviderStatus, nameWidth int) string {
	surface := transparentSurface
	marker := surface(qgTheme.faintest).Render("  ")
	if selected {
		surface = qgTheme.onSel
		marker = surface(qgTheme.accent).Render("› ")
	}
	separator := surface(qgTheme.faint).Render(" · ")
	segments := []string{
		surface(qgTheme.faint).Render(providerMethodLabel(row.Method)),
		surface(providerStateStyle(row.State)).Render(providerStateLabel(row.State)),
	}
	if model := strings.TrimSpace(row.Model); model != "" {
		segments = append(segments, surface(qgTheme.faint).Render(model))
	}
	line := marker + surface(qgTheme.ink).Render(padProviderCell(providerStatusLabel(row), nameWidth)) + surface(qgTheme.ink).Render("  ") + strings.Join(segments, separator)
	if m.isActiveProfileName(row.Name) && !m.activeProviderDisconnected {
		line += surface(qgTheme.accent).Render(i18n.T("tui.final.providerView.active"))
	}
	return fillPaletteLine(line, width, surface)
}
