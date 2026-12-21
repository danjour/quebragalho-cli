package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/memory"
)

const memoryCommandUsage = "usage: /memory [list|add|rm|clear|path] [--user] ..."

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
		return fmt.Sprintf("Memory\nunknown subcommand %q\n%s", subcommand, memoryCommandUsage)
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
			return fmt.Sprintf("Memory\nunknown argument %q\nusage: /memory list [--user|--project]", token)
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
		sections = append(sections, formatMemoryScopeSection(store, memory.ScopeUser, m.cwd, "User memory"))
	}
	if showProject {
		sections = append(sections, formatMemoryScopeSection(store, memory.ScopeProject, m.cwd, "Project memory"))
	}
	return "Memory\n" + strings.Join(sections, "\n\n")
}

func formatMemoryScopeSection(store memory.Store, scope memory.Scope, cwd, title string) string {
	path, err := store.Path(scope, cwd)
	if err != nil {
		return fmt.Sprintf("%s: error: %v", title, err)
	}
	entries, err := store.Entries(scope, cwd)
	if err != nil {
		return fmt.Sprintf("%s (%s): error: %v", title, path, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s):", title, path)
	if len(entries) == 0 {
		b.WriteString("\n  (empty)")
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
				return fmt.Sprintf("Memory\nunknown flag %q\nusage: /memory add [--user] <note>", token)
			}
			goto parsed
		}
	}
parsed:
	if sawUser && sawProject {
		return "Memory\ncannot specify both --user and --project"
	}
	note := strings.TrimSpace(remaining)
	if note == "" {
		return "Memory\nusage: /memory add [--user] <note>"
	}
	saved, err := m.memoryStore().Add(scope, m.cwd, note)
	if err != nil {
		return fmt.Sprintf("Memory\nerror: %v", err)
	}
	return fmt.Sprintf("Memory\nAdded to %s memory: %s", scope, saved)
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
				return fmt.Sprintf("Memory\nunknown flag %q\nusage: /memory rm [--user] <n>", token)
			}
			positional = append(positional, token)
		}
	}
	if sawUser && sawProject {
		return "Memory\ncannot specify both --user and --project"
	}
	if len(positional) != 1 {
		return "Memory\nusage: /memory rm [--user] <n>"
	}
	index, err := strconv.Atoi(positional[0])
	if err != nil || index < 1 {
		return fmt.Sprintf("Memory\ninvalid entry number %q (expected positive integer)", positional[0])
	}
	removed, err := m.memoryStore().Remove(scope, m.cwd, index)
	if err != nil {
		return fmt.Sprintf("Memory\nerror: %v", err)
	}
	return fmt.Sprintf("Memory\nRemoved #%d from %s memory: %s", index, scope, removed)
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
			return fmt.Sprintf("Memory\nunknown argument %q\nusage: /memory clear [--user]", token)
		}
	}
	if sawUser && sawProject {
		return "Memory\ncannot specify both --user and --project"
	}
	if err := m.memoryStore().Clear(scope, m.cwd); err != nil {
		return fmt.Sprintf("Memory\nerror: %v", err)
	}
	return fmt.Sprintf("Memory\nCleared %s memory.", scope)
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
			return fmt.Sprintf("Memory\nunknown argument %q\nusage: /memory path [--user|--project]", token)
		}
	}
	if !showUser && !showProject {
		showUser = true
		showProject = true
	}
	store := m.memoryStore()
	lines := []string{"Memory"}
	if showUser {
		path, err := store.Path(memory.ScopeUser, m.cwd)
		if err != nil {
			lines = append(lines, fmt.Sprintf("user: error: %v", err))
		} else {
			lines = append(lines, "user: "+path)
		}
	}
	if showProject {
		path, err := store.Path(memory.ScopeProject, m.cwd)
		if err != nil {
			lines = append(lines, fmt.Sprintf("project: error: %v", err))
		} else {
			lines = append(lines, "project: "+path)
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
