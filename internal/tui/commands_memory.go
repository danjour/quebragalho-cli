package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/memory"
)

func (m model) memoryStore() memory.Store {
	return memory.Store{ConfigDir: m.memoryConfigDir}
}

func (m model) dispatchMemoryCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	text := m.handleMemoryCommand(command.text)
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m, nil
}

func (m model) handleMemoryCommand(rawArgs string) string {
	trimmed := strings.TrimSpace(rawArgs)
	if trimmed == "" {
		return m.formatMemoryList(true, true)
	}
	subcommand, rest := splitFirstToken(trimmed)
	lower := strings.ToLower(subcommand)
	if strings.HasPrefix(lower, "-") {
		return m.handleMemoryList(trimmed)
	}
	switch lower {
	case "list", "ls":
		return m.handleMemoryList(rest)
	case "add":
		return m.handleMemoryAdd(rest)
	case "rm", "remove", "delete":
		return m.handleMemoryRemove(rest)
	case "clear":
		return m.handleMemoryClear(rest)
	case "path":
		return m.handleMemoryPath(rest)
	default:
		return i18n.T("tui.notice.memory.unknownSubcommand", subcommand, i18n.T("tui.notice.memory.usage"))
	}
}

func (m model) handleMemoryList(rest string) string {
	showUser := false
	showProject := false
	for _, token := range strings.Fields(rest) {
		switch token {
		case "--user":
			showUser = true
		case "--project":
			showProject = true
		default:
			return i18n.T("tui.notice.memory.unknownListArg", token)
		}
	}
	if !showUser && !showProject {
		showUser = true
		showProject = true
	}
	return m.formatMemoryList(showUser, showProject)
}

func (m model) formatMemoryList(showUser, showProject bool) string {
	store := m.memoryStore()
	var sections []string
	if showUser {
		sections = append(sections, formatMemoryScopeSection(store, memory.ScopeUser, m.cwd, i18n.T("tui.notice.memory.userScope")))
	}
	if showProject {
		sections = append(sections, formatMemoryScopeSection(store, memory.ScopeProject, m.cwd, i18n.T("tui.notice.memory.projectScope")))
	}
	return i18n.T("tui.notice.memory.title") + "\n" + strings.Join(sections, "\n\n")
}

func formatMemoryScopeSection(store memory.Store, scope memory.Scope, cwd, title string) string {
	path, err := store.Path(scope, cwd)
	if err != nil {
		return i18n.T("tui.notice.memory.scopeError", title, err)
	}
	entries, err := store.Entries(scope, cwd)
	if err != nil {
		return i18n.T("tui.notice.memory.scopePathError", title, path, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s):", title, path)
	if len(entries) == 0 {
		b.WriteString(i18n.T("tui.notice.memory.empty"))
		return b.String()
	}
	for i, entry := range entries {
		fmt.Fprintf(&b, "\n  %d. %s", i+1, entry)
	}
	return b.String()
}

func (m model) handleMemoryAdd(rest string) string {
	scope := memory.ScopeProject
	sawUser := false
	sawProject := false
	remaining := strings.TrimSpace(rest)
	for remaining != "" {
		token, tail := splitFirstToken(remaining)
		switch token {
		case "--user":
			sawUser = true
			scope = memory.ScopeUser
			remaining = tail
		case "--project":
			sawProject = true
			scope = memory.ScopeProject
			remaining = tail
		case "--":
			remaining = tail
			goto parsed
		default:
			if strings.HasPrefix(token, "-") {
				return i18n.T("tui.notice.memory.unknownAddFlag", token)
			}
			goto parsed
		}
	}
parsed:
	if sawUser && sawProject {
		return i18n.T("tui.notice.memory.bothScopes")
	}
	note := strings.TrimSpace(remaining)
	if note == "" {
		return i18n.T("tui.notice.memory.addUsage")
	}
	saved, err := m.memoryStore().Add(scope, m.cwd, note)
	if err != nil {
		return i18n.T("tui.notice.memory.errorLine", err)
	}
	if scope == memory.ScopeUser {
		return i18n.T("tui.notice.memory.addedUser", saved)
	}
	return i18n.T("tui.notice.memory.addedProject", saved)
}

func (m model) handleMemoryRemove(rest string) string {
	scope := memory.ScopeProject
	sawUser := false
	sawProject := false
	var positional []string
	for _, token := range strings.Fields(rest) {
		switch token {
		case "--user":
			sawUser = true
			scope = memory.ScopeUser
		case "--project":
			sawProject = true
			scope = memory.ScopeProject
		default:
			if strings.HasPrefix(token, "-") {
				return i18n.T("tui.notice.memory.unknownRmFlag", token)
			}
			positional = append(positional, token)
		}
	}
	if sawUser && sawProject {
		return i18n.T("tui.notice.memory.bothScopes")
	}
	if len(positional) != 1 {
		return i18n.T("tui.notice.memory.rmUsage")
	}
	index, err := strconv.Atoi(positional[0])
	if err != nil || index < 1 {
		return i18n.T("tui.notice.memory.invalidEntryNum", positional[0])
	}
	removed, err := m.memoryStore().Remove(scope, m.cwd, index)
	if err != nil {
		return i18n.T("tui.notice.memory.errorLine", err)
	}
	if scope == memory.ScopeUser {
		return i18n.T("tui.notice.memory.removedUser", index, removed)
	}
	return i18n.T("tui.notice.memory.removedProject", index, removed)
}

func (m model) handleMemoryClear(rest string) string {
	scope := memory.ScopeProject
	sawUser := false
	sawProject := false
	for _, token := range strings.Fields(rest) {
		switch token {
		case "--user":
			sawUser = true
			scope = memory.ScopeUser
		case "--project":
			sawProject = true
			scope = memory.ScopeProject
		default:
			return i18n.T("tui.notice.memory.unknownClearArg", token)
		}
	}
	if sawUser && sawProject {
		return i18n.T("tui.notice.memory.bothScopes")
	}
	if err := m.memoryStore().Clear(scope, m.cwd); err != nil {
		return i18n.T("tui.notice.memory.errorLine", err)
	}
	if scope == memory.ScopeUser {
		return i18n.T("tui.notice.memory.clearedUser")
	}
	return i18n.T("tui.notice.memory.clearedProject")
}

func (m model) handleMemoryPath(rest string) string {
	showUser := false
	showProject := false
	for _, token := range strings.Fields(rest) {
		switch token {
		case "--user":
			showUser = true
		case "--project":
			showProject = true
		default:
			return i18n.T("tui.notice.memory.unknownPathArg", token)
		}
	}
	if !showUser && !showProject {
		showUser = true
		showProject = true
	}
	store := m.memoryStore()
	lines := []string{i18n.T("tui.notice.memory.title")}
	if showUser {
		path, err := store.Path(memory.ScopeUser, m.cwd)
		if err != nil {
			lines = append(lines, i18n.T("tui.notice.memory.pathUserError", err))
		} else {
			lines = append(lines, i18n.T("tui.notice.memory.pathUser", path))
		}
	}
	if showProject {
		path, err := store.Path(memory.ScopeProject, m.cwd)
		if err != nil {
			lines = append(lines, i18n.T("tui.notice.memory.pathProjectError", err))
		} else {
			lines = append(lines, i18n.T("tui.notice.memory.pathProject", path))
		}
	}
	return strings.Join(lines, "\n")
}

func splitFirstToken(input string) (string, string) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", ""
	}
	idx := strings.IndexAny(trimmed, " \t\r\n")
	if idx < 0 {
		return trimmed, ""
	}
	return trimmed[:idx], strings.TrimSpace(trimmed[idx+1:])
}
