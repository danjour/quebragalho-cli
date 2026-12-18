package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func (m model) mcpAddWizardOverlay(width int) string {
	if m.mcpAddWizard == nil {
		return ""
	}
	return m.mcpAddWizard.render(width)
}

func (wizard *mcpAddWizardState) render(width int) string {
	if wizard == nil {
		return ""
	}
	overlayWidth := mcpAddWizardOverlayWidth(width)
	innerWidth := maxInt(20, overlayWidth-4)
	lines := []string{
		qgTheme.faint.Render(mcpAddWizardStepLine(wizard.step)),
		qgTheme.line.Render(strings.Repeat("-", innerWidth)),
	}
	if wizard.err != "" {
		lines = append(lines, qgTheme.red.Render(i18n.T("tui.mcp.wizard.error", wizard.err)), "")
	}
	switch wizard.step {
	case mcpAddWizardStepName:
		lines = append(lines, wizard.renderNameStep(innerWidth)...)
	case mcpAddWizardStepType:
		lines = append(lines, wizard.renderTypeStep(innerWidth)...)
	case mcpAddWizardStepEndpoint:
		lines = append(lines, wizard.renderEndpointStep(innerWidth)...)
	case mcpAddWizardStepHeader:
		lines = append(lines, wizard.renderHeaderStep(innerWidth)...)
	case mcpAddWizardStepConfirm:
		lines = append(lines, wizard.renderConfirmStep(innerWidth)...)
	case mcpAddWizardStepResult:
		lines = append(lines, wizard.renderResultStep(innerWidth)...)
	}
	lines = append(lines,
		qgTheme.line.Render(strings.Repeat("-", innerWidth)),
		qgTheme.faint.Render(wizard.footer()),
	)
	block := styledBlockFillTitle(overlayWidth, i18n.T("tui.mcp.wizard.title"), lines, qgTheme.lineStrong, lipgloss.NewStyle())
	return centerRenderedBlock(block, width)
}

func (wizard *mcpAddWizardState) renderNameStep(width int) []string {
	value := displayValue(strings.TrimSpace(wizard.serverName), i18n.T("tui.mcp.wizard.step.name.prompt"))
	return []string{
		qgTheme.accent.Render(i18n.T("tui.mcp.wizard.step.name.label")),
		fitStyledLine(qgTheme.ink.Render("> "+value), width),
		qgTheme.faint.Render(i18n.T("tui.mcp.wizard.step.name.default", mcpAddWizardTypeLabel(mcpAddWizardTypes[clampInt(wizard.selectedType, 0, len(mcpAddWizardTypes)-1)].ID))),
		qgTheme.faint.Render(i18n.T("tui.mcp.wizard.step.name.hint")),
	}
}

func (wizard *mcpAddWizardState) renderTypeStep(width int) []string {
	lines := []string{qgTheme.accent.Render(i18n.T("tui.mcp.wizard.step.type.label"))}
	for index, item := range mcpAddWizardTypes {
		marker := "  "
		surface := transparentSurface
		if index == wizard.selectedType {
			marker = "> "
			surface = qgTheme.onSel
		}
		line := marker + mcpAddWizardTypeLabel(item.ID)
		if meta := mcpAddWizardTypeMeta(item.ID); meta != "" {
			line += "  " + meta
		}
		lines = append(lines, fillPaletteLine(surface(qgTheme.ink).Render(line), width, surface))
	}
	return lines
}

func (wizard *mcpAddWizardState) renderEndpointStep(width int) []string {
	title := i18n.T("tui.mcp.wizard.step.endpoint.url")
	placeholder := "https://example.com/mcp"
	if !wizard.isRemote() {
		title = i18n.T("tui.mcp.wizard.step.endpoint.command")
		placeholder = "npx -y @modelcontextprotocol/server-filesystem ."
	}
	value := displayValue(strings.TrimSpace(wizard.endpoint), placeholder)
	return []string{
		qgTheme.accent.Render(title),
		fitStyledLine(qgTheme.ink.Render("> "+value), width),
	}
}

func (wizard *mcpAddWizardState) renderHeaderStep(width int) []string {
	value := displayValue(strings.TrimSpace(wizard.headerInput), i18n.T("tui.mcp.wizard.step.header.prompt"))
	return []string{
		qgTheme.accent.Render(i18n.T("tui.mcp.wizard.step.header.label")),
		fitStyledLine(qgTheme.ink.Render("> "+redaction.RedactString(value, redaction.Options{})), width),
		qgTheme.faint.Render(i18n.T("tui.mcp.wizard.step.header.hint")),
	}
}

func (wizard *mcpAddWizardState) renderConfirmStep(width int) []string {
	lines := []string{
		qgTheme.accent.Render(i18n.T("tui.mcp.wizard.step.confirm.label")),
		i18n.T("tui.mcp.wizard.step.confirm.server", qgTheme.ink.Render(wizard.serverName)),
		i18n.T("tui.mcp.wizard.step.confirm.type", qgTheme.ink.Render(strings.ToUpper(wizard.serverType))),
	}
	if source := strings.TrimSpace(wizard.sourceLabel); source != "" {
		lines = append(lines, i18n.T("tui.mcp.wizard.step.confirm.source", qgTheme.ink.Render(source)))
	}
	if sourceURL := strings.TrimSpace(wizard.sourceURL); sourceURL != "" {
		lines = append(lines, "docs: "+qgTheme.ink.Render(redactMCPWizardDisplayValue(sourceURL)))
	}
	if wizard.isRemote() {
		lines = append(lines, "url: "+qgTheme.ink.Render(redactMCPWizardDisplayValue(wizard.endpoint)))
		if wizard.headerKey != "" {
			lines = append(lines, i18n.T("tui.mcp.wizard.step.confirm.header", qgTheme.ink.Render(wizard.headerKey+"=[REDACTED]")))
		}
	} else {
		lines = append(lines, i18n.T("tui.mcp.wizard.step.confirm.command", qgTheme.ink.Render(redactMCPWizardCommand(wizard.endpoint))))
	}
	if len(wizard.prerequisites) > 0 {
		lines = append(lines, "", qgTheme.accent.Render(i18n.T("tui.mcp.wizard.step.confirm.prereqs")))
		for _, item := range wizard.prerequisites {
			lines = append(lines, "  - "+qgTheme.ink.Render(item))
		}
	}
	lines = append(lines, "", qgTheme.faint.Render(i18n.T("tui.mcp.wizard.step.confirm.footer")))
	for index, line := range lines {
		lines[index] = fitStyledLine(line, width)
	}
	return lines
}

func (wizard *mcpAddWizardState) renderResultStep(width int) []string {
	result := wizard.result
	title := result.Title
	if title == "" {
		title = i18n.T("tui.mcp.wizard.result.problemTitle")
	}
	state := displayValue(result.State, i18n.T("tui.mcp.wizard.result.notSaved"))
	transport := mcpAddWizardTypeLabel("http")
	if !wizard.isRemote() {
		transport = mcpAddWizardTypeLabel("stdio")
	} else if wizard.serverType == "sse" {
		transport = mcpAddWizardTypeLabel("sse")
	}
	lines := []string{
		qgTheme.accent.Render(title),
		qgTheme.ink.Bold(true).Render(displayValue(wizard.serverName, i18n.T("tui.mcp.noName"))) + "  " + qgTheme.faint.Render(state),
		qgTheme.faint.Render(transport),
	}
	if result.Message != "" {
		lines = append(lines, fitStyledLine(qgTheme.red.Render(result.Message), width))
	}
	if !result.Saved {
		lines = append(lines, qgTheme.faint.Render(i18n.T("tui.mcp.wizard.result.noneSaved")))
	} else {
		lines = append(lines, i18n.T("tui.mcp.wizard.result.toolsFound", maxInt(0, result.ToolCount)))
	}
	lines = append(lines, "")
	for index, action := range wizard.resultActionLabels() {
		marker := "  "
		if index == clampInt(wizard.resultSelected, 0, len(wizard.resultActionLabels())-1) {
			marker = "> "
		}
		lines = append(lines, marker+action)
	}
	for index, line := range lines {
		lines[index] = fitStyledLine(line, width)
	}
	return lines
}

func redactMCPWizardDisplayValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if looksLikeMCPDisplayURLValue(value) {
		return redactMCPDisplayURL(value)
	}
	return redaction.RedactString(value, redaction.Options{})
}

func redactMCPWizardCommand(value string) string {
	parts, err := splitMCPCommandArgs(value)
	if err != nil || len(parts) == 0 {
		return redactMCPWizardDisplayValue(value)
	}
	redacted := make([]string, 0, len(parts))
	head := strings.TrimSpace(parts[0])
	if looksLikeMCPDisplayURLValue(head) {
		head = redactMCPDisplayURL(head)
	} else {
		head = redaction.RedactString(head, redaction.Options{})
	}
	redacted = append(redacted, head)
	redacted = append(redacted, redactedCommandArgs(parts[1:])...)
	return strings.Join(redacted, " ")
}

func (wizard *mcpAddWizardState) resultActionLabels() []string {
	switch {
	case wizard == nil:
		return nil
	case wizard.result.Connected:
		return []string{i18n.T("tui.mcp.wizard.action.use"), i18n.T("tui.mcp.wizard.action.manage"), i18n.T("tui.mcp.wizard.action.edit"), i18n.T("tui.mcp.wizard.action.disable")}
	case wizard.result.Saved:
		return []string{i18n.T("tui.mcp.wizard.action.retry"), i18n.T("tui.mcp.wizard.action.edit"), i18n.T("tui.mcp.wizard.action.disable"), i18n.T("tui.mcp.wizard.action.remove")}
	default:
		return []string{i18n.T("tui.mcp.wizard.action.editUrl"), i18n.T("tui.mcp.wizard.action.saveDisabled"), i18n.T("tui.mcp.wizard.action.discard")}
	}
}

func (wizard *mcpAddWizardState) footer() string {
	switch wizard.step {
	case mcpAddWizardStepType:
		return i18n.T("tui.mcp.wizard.footer.type")
	case mcpAddWizardStepResult:
		return i18n.T("tui.mcp.wizard.footer.result")
	default:
		return i18n.T("tui.mcp.wizard.footer.default")
	}
}

func mcpAddWizardOverlayWidth(width int) int {
	if width <= 0 {
		return mcpAddWizardMaxWidth
	}
	target := minInt(width, mcpAddWizardMaxWidth)
	if target < mcpAddWizardMinWidth {
		return width
	}
	return target
}

func mcpAddWizardStepLine(step mcpAddWizardStep) string {
	steps := []struct {
		step  mcpAddWizardStep
		label string
	}{
		{mcpAddWizardStepName, i18n.T("tui.mcp.wizard.progress.1")},
		{mcpAddWizardStepType, i18n.T("tui.mcp.wizard.progress.2")},
		{mcpAddWizardStepEndpoint, i18n.T("tui.mcp.wizard.progress.3")},
		{mcpAddWizardStepHeader, i18n.T("tui.mcp.wizard.progress.4")},
		{mcpAddWizardStepConfirm, i18n.T("tui.mcp.wizard.progress.5")},
	}
	parts := make([]string, 0, len(steps))
	for _, item := range steps {
		if item.step == step {
			parts = append(parts, "["+item.label+"]")
		} else {
			parts = append(parts, item.label)
		}
	}
	return strings.Join(parts, "  ")
}
