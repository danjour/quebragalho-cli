package tui

import (
	"context"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

const (
	mcpManagerOverlayMaxWidth = 168
	mcpManagerOverlayMinWidth = 58
	mcpManagerMaxVisible      = 12
)

type mcpManagerState struct {
	selected int
	scroll   listScroll
	query    string
}

type mcpManagerItemKind int

const (
	mcpManagerItemServer mcpManagerItemKind = iota
	mcpManagerItemMarketplace
	mcpManagerItemAddRemote
	mcpManagerItemAddStdio
	mcpManagerItemList
)

type mcpManagerItem struct {
	Kind           mcpManagerItemKind
	Name           string
	Label          string
	Meta           string
	Detail         string
	InstallCommand string
}

type mcpMarketplaceEntry struct {
	ID             string
	Name           string
	Meta           string
	InstallCommand string
	Tags           []string
}

func mcpMarketplaceDescription(entry mcpMarketplaceEntry) string {
	return i18n.T(i18n.Key("tui.mcp.market." + entry.ID + ".description"))
}

var mcpMarketplaceCatalog = []mcpMarketplaceEntry{
	{
		ID:             "filesystem",
		Name:           "Filesystem",
		Meta:           "stdio · official · files",
		InstallCommand: "/mcp add filesystem -- npx -y @modelcontextprotocol/server-filesystem .",
		Tags:           []string{"files", "local", "official", "workspace"},
	},
	{
		ID:             "memory",
		Name:           "Memory",
		Meta:           "stdio · official · memory",
		InstallCommand: "/mcp add memory -- npx -y @modelcontextprotocol/server-memory",
		Tags:           []string{"memory", "knowledge", "official"},
	},
	{
		ID:             "fetch",
		Name:           "Fetch",
		Meta:           "stdio · official · web",
		InstallCommand: "/mcp add fetch -- npx -y @modelcontextprotocol/server-fetch",
		Tags:           []string{"web", "fetch", "official"},
	},
	{
		ID:             "sequential-thinking",
		Name:           "Sequential Thinking",
		Meta:           "stdio · official · reasoning",
		InstallCommand: "/mcp add sequential-thinking -- npx -y @modelcontextprotocol/server-sequential-thinking",
		Tags:           []string{"reasoning", "planning", "official"},
	},
	{
		ID:             "context7",
		Name:           "Context7",
		Meta:           "http · docs · remote",
		InstallCommand: "/mcp add context7 --url https://mcp.context7.com/mcp",
		Tags:           []string{"docs", "libraries", "context7", "remote"},
	},
	{
		ID:             "playwright",
		Name:           "Playwright",
		Meta:           "stdio · browser · @playwright/mcp",
		InstallCommand: "/mcp add playwright -- npx -y @playwright/mcp",
		Tags:           []string{"browser", "automation", "testing", "playwright"},
	},
}

func (m model) openMCPManager() model {
	m.refreshMCPViewState()
	m.mcpManager = &mcpManagerState{}
	m.clearSuggestions()
	return m
}

func (m model) handleMCPManagerKey(msg tea.KeyMsg) (model, tea.Cmd) {
	if m.mcpManager == nil {
		return m, nil
	}
	switch {
	case keyIs(msg, tea.KeyEsc):
		m.mcpManager = nil
	case keyIs(msg, tea.KeyUp):
		m.moveMCPManager(-1)
	case keyIs(msg, tea.KeyDown) || keyIs(msg, tea.KeyTab):
		m.moveMCPManager(1)
	case keyIs(msg, tea.KeyEnter):
		return m.chooseMCPManagerItem()
	case keyBackspace(msg) || keyIs(msg, tea.KeyDelete):
		m.deleteMCPManagerQueryRune()
	case keyCtrl(msg, 'u'):
		m.mcpManager.query = ""
		m.mcpManager.selected = 0
		m.mcpManager.scroll.unpin()
	case keyText(msg) != "":
		if !keyAlt(msg) {
			m.appendMCPManagerQuery(keyRunes(msg))
			return m, nil
		}
		switch strings.ToLower(keyText(msg)) {
		case "a":
			return m.openMCPAddWizard("http"), nil
		case "s":
			return m.openMCPAddWizard("stdio"), nil
		case "l":
			return m.runMCPManagerCommand([]string{"list"})
		case "c":
			if item, ok := m.currentMCPManagerItem(); ok && item.Kind == mcpManagerItemServer {
				return m.runMCPReconnect(item.Name)
			}
		case "d":
			if item, ok := m.currentMCPManagerItem(); ok && item.Kind == mcpManagerItemServer {
				return m.runMCPManagerCommand([]string{"disable", item.Name})
			}
		case "e":
			if item, ok := m.currentMCPManagerItem(); ok && item.Kind == mcpManagerItemServer {
				return m.runMCPManagerCommand([]string{"enable", item.Name})
			}
		case "r":
			if item, ok := m.currentMCPManagerItem(); ok && item.Kind == mcpManagerItemServer {
				return m.runMCPManagerCommand([]string{"remove", item.Name})
			}
		case "o":
			if item, ok := m.currentMCPManagerItem(); ok && item.Kind == mcpManagerItemServer {
				return m.runMCPManagerCommand([]string{"oauth", "login", item.Name})
			}
		}
	}
	return m, nil
}

func (m *model) appendMCPManagerQuery(runes []rune) {
	if m.mcpManager == nil {
		return
	}
	for _, r := range runes {
		if r == '\t' || r == '\n' || r == '\r' || unicode.IsControl(r) {
			continue
		}
		m.mcpManager.query += string(r)
	}
	m.mcpManager.selected = 0
	m.mcpManager.scroll.unpin()
}

func (m *model) deleteMCPManagerQueryRune() {
	if m.mcpManager == nil || m.mcpManager.query == "" {
		return
	}
	runes := []rune(m.mcpManager.query)
	m.mcpManager.query = string(runes[:len(runes)-1])
	m.mcpManager.selected = 0
	m.mcpManager.scroll.unpin()
}

func (m *model) moveMCPManager(delta int) {
	if m.mcpManager == nil {
		return
	}
	m.mcpManager.scroll.unpin()
	count := len(m.mcpManagerItems())
	if count == 0 {
		m.mcpManager.selected = 0
		return
	}
	m.mcpManager.selected = ((m.mcpManager.selected+delta)%count + count) % count
}

func (m model) chooseMCPManagerItem() (model, tea.Cmd) {
	item, ok := m.currentMCPManagerItem()
	if !ok {
		return m, nil
	}
	switch item.Kind {
	case mcpManagerItemServer:
		return m.runMCPReconnect(item.Name)
	case mcpManagerItemMarketplace:
		return m.prefillMCPManagerCommand(item.InstallCommand), nil
	case mcpManagerItemAddRemote:
		return m.openMCPAddWizard("http"), nil
	case mcpManagerItemAddStdio:
		return m.openMCPAddWizard("stdio"), nil
	case mcpManagerItemList:
		return m.runMCPManagerCommand([]string{"list"})
	default:
		return m, nil
	}
}

func (m model) prefillMCPManagerCommand(command string) model {
	m.mcpManager = nil
	m.input.SetValue(command)
	m.input.SetCursor(len([]rune(command)))
	m.resetComposerFromInput()
	m.clearSuggestions()
	return m
}

func (m model) runMCPManagerCommand(args []string) (model, tea.Cmd) {
	request := mcpCommandRequest{origin: mcpCommandOriginManager, args: append([]string{}, args...)}
	if m.mcpManager != nil {
		request.managerSelected = m.mcpManager.selected
		request.managerQuery = m.mcpManager.query
	}
	return m.startMCPCommand(request)
}

func (m model) runMCPReconnect(name string) (model, tea.Cmd) {
	reconnect := m.mcpReconnect
	if reconnect == nil {
		return m.runMCPManagerCommand([]string{"check", name})
	}
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return m, func() tea.Msg {
		return mcpReconnectResultMsg{server: name, err: reconnect(ctx, name)}
	}
}

func (m model) currentMCPManagerItem() (mcpManagerItem, bool) {
	if m.mcpManager == nil {
		return mcpManagerItem{}, false
	}
	items := m.mcpManagerItems()
	if len(items) == 0 {
		return mcpManagerItem{}, false
	}
	m.mcpManager.selected = clampInt(m.mcpManager.selected, 0, len(items)-1)
	return items[m.mcpManager.selected], true
}

func (m model) mcpManagerItems() []mcpManagerItem {
	state := m.mcpViewState()
	query := ""
	if m.mcpManager != nil {
		query = strings.ToLower(strings.TrimSpace(m.mcpManager.query))
	}
	installed := make(map[string]bool, len(state.Servers))
	items := make([]mcpManagerItem, 0, len(state.Servers)+len(mcpMarketplaceCatalog)+3)
	for _, server := range state.Servers {
		name := displayValue(strings.TrimSpace(server.Name), i18n.T("tui.mcp.noName"))
		installed[strings.ToLower(name)] = true
		item := mcpManagerItem{
			Kind:   mcpManagerItemServer,
			Name:   name,
			Label:  name,
			Meta:   mcpManagerServerMeta(server),
			Detail: strings.Join([]string{name, server.Transport, server.State, server.Auth, server.Target}, " "),
		}
		if mcpManagerItemMatches(item, query) {
			items = append(items, item)
		}
	}
	for _, entry := range mcpMarketplaceCatalog {
		if installed[strings.ToLower(entry.ID)] {
			continue
		}
		item := mcpMarketplaceItem(entry)
		if mcpManagerItemMatches(item, query) {
			items = append(items, item)
		}
	}
	for _, item := range []mcpManagerItem{
		{Kind: mcpManagerItemAddRemote, Name: "custom-remote", Label: i18n.T("tui.mcp.wizard.title"), Meta: "qg mcp add <name> --url <url>", Detail: "custom remote http sse url"},
		{Kind: mcpManagerItemAddStdio, Name: "custom-stdio", Label: i18n.T("tui.mcp.manager.addStdio"), Meta: "qg mcp add <name> -- <command> [args...]", Detail: "custom local stdio command"},
		{Kind: mcpManagerItemList, Name: "list", Label: i18n.T("tui.mcp.manager.listConfigured"), Meta: "qg mcp list", Detail: "configured installed servers"},
	} {
		if mcpManagerItemMatches(item, query) {
			items = append(items, item)
		}
	}
	return items
}

func mcpManagerFirstItemRow(state MCPViewState) int {
	baseRow := 4
	if len(state.Servers) == 0 {
		baseRow++
	}
	return baseRow
}

func mcpMarketplaceItem(entry mcpMarketplaceEntry) mcpManagerItem {
	return mcpManagerItem{
		Kind:           mcpManagerItemMarketplace,
		Name:           entry.ID,
		Label:          entry.Name,
		Meta:           entry.Meta,
		Detail:         strings.Join(append([]string{mcpMarketplaceDescription(entry), entry.InstallCommand}, entry.Tags...), " "),
		InstallCommand: entry.InstallCommand,
	}
}

func mcpManagerItemMatches(item mcpManagerItem, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{item.Name, item.Label, item.Meta, item.Detail, item.InstallCommand}, " "))
	return strings.Contains(haystack, query)
}

func mcpManagerServerMeta(server MCPServerView) string {
	state := displayValue(strings.TrimSpace(server.State), i18n.T("tui.mcp.configured"))
	parts := []string{mcpManagerServerGlyph(server) + " " + state}
	if auth := strings.TrimSpace(server.Auth); auth != "" {
		parts = append(parts, auth)
	}
	if server.NeedsAuth {
		parts = append(parts, i18n.T("tui.mcp.needsAuth"))
	}
	if server.ToolCount > 0 {
		parts = append(parts, pluralCount(server.ToolCount, "tool"))
	}
	parts = append(parts, displayValue(strings.TrimSpace(server.Transport), i18n.T("tui.mcp.unknown")))
	if origin := strings.TrimSpace(server.Origin); origin != "" {
		parts = append(parts, i18n.T("tui.mcp.origin", origin))
	}
	return strings.Join(parts, " · ")
}

func mcpManagerServerGlyph(server MCPServerView) string {
	if strings.EqualFold(strings.TrimSpace(server.State), "disabled") || server.Status == "disabled" {
		return "○"
	}
	if server.NeedsAuth {
		return "⚠"
	}
	if server.Status == "failed" {
		return "✘"
	}
	return "✔"
}

func (m model) mcpManagerOverlay(width int) string {
	if m.mcpManager == nil {
		return ""
	}
	if width <= 0 {
		width = defaultStartupWidth
	}
	overlayWidth := minInt(width, mcpManagerOverlayMaxWidth)
	if overlayWidth < mcpManagerOverlayMinWidth {
		overlayWidth = width
	}
	innerWidth := maxInt(1, overlayWidth-4)
	items := m.mcpManagerItems()
	if len(items) > 0 {
		m.mcpManager.selected = clampInt(m.mcpManager.selected, 0, len(items)-1)
	}

	state := m.mcpViewState()
	lines := []string{
		fillPaletteLine(qgTheme.ink.Bold(true).Render(pluralCount(len(state.Servers), "server")), innerWidth, transparentSurface),
		fillPaletteLine(renderMCPManagerSearchLine(m.mcpManager.query, innerWidth), innerWidth, transparentSurface),
		qgTheme.accent.Bold(true).Render(i18n.T("tui.mcp.manager.userTitle")),
	}
	if len(state.Servers) == 0 {
		lines = append(lines, qgTheme.faint.Render(i18n.T("tui.mcp.manager.noneConfigured")))
	}
	itemLines, _ := m.renderMCPManagerItemLines(innerWidth, items)
	lines = append(lines, itemLines...)
	if detail := m.mcpManagerSelectionDetail(innerWidth); len(detail) > 0 {
		lines = append(lines, qgTheme.line.Render(strings.Repeat("─", innerWidth)))
		lines = append(lines, detail...)
	}
	lines = append(lines, qgTheme.line.Render(strings.Repeat("─", innerWidth)))
	lines = append(lines, fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.footer")), innerWidth, transparentSurface))
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, i18n.T("tui.mcp.manager.title"), lines, qgTheme.lineStrong, lipgloss.NewStyle()), width)
}

func renderMCPManagerSearchLine(query string, width int) string {
	query = strings.TrimSpace(query)
	prompt := qgTheme.userPrompt.Render(i18n.T("tui.mcp.manager.searchPrompt"))
	if query == "" {
		return fitStyledLine(prompt+qgTheme.faint.Render(i18n.T("tui.mcp.manager.searchPlaceholder")), width)
	}
	return fitStyledLine(prompt+qgTheme.ink.Render(query), width)
}

func (m model) renderMCPManagerItemLines(width int, items []mcpManagerItem) ([]string, []int) {
	if len(items) == 0 {
		return []string{fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.noActions")), width, transparentSurface)}, []int{-1}
	}
	maxVisible := minInt(mcpManagerMaxVisible, len(items))
	start := m.mcpManager.scroll.resolve(len(items), maxVisible, m.mcpManager.selected)
	visible := items[start : start+maxVisible]
	lines := make([]string, 0, len(visible))
	itemRows := make([]int, 0, len(visible))
	lastGroup := ""
	for offset, item := range visible {
		index := start + offset
		if group := mcpManagerItemGroup(item.Kind); group != "" && group != lastGroup {
			lines = append(lines, qgTheme.accent.Bold(true).Render(group))
			itemRows = append(itemRows, -1)
			lastGroup = group
		}
		surface := transparentSurface
		marker := surface(qgTheme.faintest).Render("  ")
		if index == m.mcpManager.selected {
			surface = qgTheme.onSel
			marker = surface(qgTheme.accent).Render("› ")
		}
		left := marker + surface(qgTheme.ink).Render(item.Label)
		right := ""
		if item.Meta != "" {
			right = surface(qgTheme.faint).Render(item.Meta)
		}
		gap := width - lipgloss.Width(left) - lipgloss.Width(right)
		line := left + surface(qgTheme.ink).Render(strings.Repeat(" ", maxInt(1, gap))) + right
		lines = append(lines, fillPaletteLine(line, width, surface))
		itemRows = append(itemRows, index)
	}
	return lines, itemRows
}

func mcpManagerItemGroup(kind mcpManagerItemKind) string {
	switch kind {
	case mcpManagerItemMarketplace:
		return "Marketplace"
	case mcpManagerItemAddRemote, mcpManagerItemAddStdio, mcpManagerItemList:
		return i18n.T("tui.mcp.actions")
	default:
		return ""
	}
}

func (m model) mcpManagerSelectionDetail(width int) []string {
	item, ok := m.currentMCPManagerItem()
	if !ok {
		return nil
	}
	switch item.Kind {
	case mcpManagerItemServer:
		server, ok := m.mcpManagerServer(item.Name)
		if !ok {
			return nil
		}
		state := m.mcpViewState()
		header := qgTheme.ink.Bold(true).Render(server.Name) + " " +
			qgTheme.faint.Render(server.Transport+" · "+server.State+" · "+i18n.T("tui.mcp.origin", displayValue(server.Origin, i18n.T("tui.mcp.origin.user"))))
		lines := []string{
			fillPaletteLine(header, width, transparentSurface),
		}
		if server.NeedsAuth {
			lines = append(lines, fitStyledLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.authWarning", server.Name)), width))
		}
		if target := strings.TrimSpace(server.Target); target != "" {
			lines = append(lines, fitStyledLine(qgTheme.faint.Render(target), width))
		}
		if toolNames := mcpManagerServerToolNames(state.Tools, server.Name, 6); len(toolNames) > 0 {
			lines = append(lines, fitStyledLine(qgTheme.faint.Render("tools: "+strings.Join(toolNames, ", ")), width))
		}
		disabled := strings.EqualFold(strings.TrimSpace(server.State), "disabled")
		actionsKey := "tui.mcp.manager.actionsEnabled"
		switch {
		case disabled && server.NeedsAuth:
			actionsKey = "tui.mcp.manager.actionsDisabledAuth"
		case disabled:
			actionsKey = "tui.mcp.manager.actionsDisabled"
		case server.NeedsAuth:
			actionsKey = "tui.mcp.manager.actionsEnabledAuth"
		}
		actions := i18n.T(i18n.Key(actionsKey))
		lines = append(lines, fillPaletteLine(qgTheme.faint.Render(actions), width, transparentSurface))
		return lines
	case mcpManagerItemMarketplace:
		lines := []string{
			fillPaletteLine(qgTheme.ink.Bold(true).Render(item.Label)+" "+qgTheme.faint.Render(item.Meta), width, transparentSurface),
		}
		if detail := firstMCPMarketplaceDetailLine(item); detail != "" {
			lines = append(lines, fitStyledLine(qgTheme.faint.Render(detail), width))
		}
		lines = append(lines, fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.fillEntry", item.InstallCommand)), width, transparentSurface))
		return lines
	case mcpManagerItemAddRemote:
		return []string{fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.fillRemote")), width, transparentSurface)}
	case mcpManagerItemAddStdio:
		return []string{fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.fillStdio")), width, transparentSurface)}
	case mcpManagerItemList:
		return []string{fillPaletteLine(qgTheme.faint.Render(i18n.T("tui.mcp.manager.fillList")), width, transparentSurface)}
	default:
		return nil
	}
}

func mcpManagerServerToolNames(views []MCPToolView, serverName string, max int) []string {
	names := []string{}
	for _, view := range views {
		if view.ServerName != serverName {
			continue
		}
		if name := strings.TrimSpace(view.Name); name != "" {
			names = append(names, name)
		}
		if len(names) >= max {
			break
		}
	}
	return names
}

func firstMCPMarketplaceDetailLine(item mcpManagerItem) string {
	detail := strings.TrimSpace(item.Detail)
	if detail == "" {
		return ""
	}
	if before, _, ok := strings.Cut(detail, " /mcp add "); ok {
		return strings.TrimSpace(before)
	}
	return detail
}

func (m model) mcpManagerServer(name string) (MCPServerView, bool) {
	for _, server := range m.mcpViewState().Servers {
		if server.Name == name {
			return server, true
		}
	}
	return MCPServerView{}, false
}
