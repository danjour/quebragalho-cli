package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/memory"
)

type memoryScopeView struct {
	Scope   memory.Scope `json:"scope"`
	Path    string       `json:"path"`
	Entries []string     `json:"entries"`
}

type memoryListPayload struct {
	User    *memoryScopeView `json:"user,omitempty"`
	Project *memoryScopeView `json:"project,omitempty"`
}

type memoryPathPayload struct {
	User    string `json:"user,omitempty"`
	Project string `json:"project,omitempty"`
}

func runMemory(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	switch command {
	case "help":
		if err := writeMemoryHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "list", "ls":
		return runMemoryList(args, stdout, stderr, deps)
	case "add":
		return runMemoryAdd(args, stdout, stderr, deps)
	case "rm", "remove", "delete":
		return runMemoryRemove(args, stdout, stderr, deps)
	case "clear":
		return runMemoryClear(args, stdout, stderr, deps)
	case "path":
		return runMemoryPath(args, stdout, stderr, deps)
	default:
		return writeExecUsageError(stderr, fmt.Sprintf("unknown memory command %q (use list, add, rm, clear, or path)", command))
	}
}

func cliMemoryStore(deps appDeps) memory.Store {
	if deps.memoryStore != nil {
		return deps.memoryStore()
	}
	return memory.Store{}
}

func runMemoryList(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	showUser := false
	showProject := false
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeMemoryHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		case "--user":
			showUser = true
		case "--project":
			showProject = true
		default:
			return writeExecUsageError(stderr, fmt.Sprintf("unknown argument %q for memory list", arg))
		}
	}
	if !showUser && !showProject {
		showUser = true
		showProject = true
	}
	cwd, err := deps.getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	store := cliMemoryStore(deps)
	var payload memoryListPayload
	if showUser {
		view, err := loadMemoryScopeView(store, memory.ScopeUser, cwd)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
			return exitCrash
		}
		payload.User = &view
	}
	if showProject {
		view, err := loadMemoryScopeView(store, memory.ScopeProject, cwd)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
			return exitCrash
		}
		payload.Project = &view
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, payload); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatCLIMemoryList(payload)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runMemoryAdd(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	sawUser := false
	sawProject := false
	scope := memory.ScopeProject
	stopFlags := false
	var positional []string
	for _, arg := range args {
		if !stopFlags {
			switch strings.TrimSpace(arg) {
			case "-h", "--help":
				if err := writeMemoryHelp(stdout); err != nil {
					return exitCrash
				}
				return exitSuccess
			case "--json":
				jsonOutput = true
				continue
			case "--user":
				sawUser = true
				scope = memory.ScopeUser
				continue
			case "--project":
				sawProject = true
				scope = memory.ScopeProject
				continue
			case "--":
				stopFlags = true
				continue
			default:
				if strings.HasPrefix(arg, "-") {
					return writeExecUsageError(stderr, fmt.Sprintf("unknown flag %q for memory add", arg))
				}
			}
		}
		positional = append(positional, arg)
	}
	if sawUser && sawProject {
		return writeExecUsageError(stderr, "cannot specify both --user and --project")
	}
	note := strings.TrimSpace(strings.Join(positional, " "))
	if note == "" {
		return writeExecUsageError(stderr, "usage: qg memory add [--user] <note>")
	}
	cwd, err := deps.getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	store := cliMemoryStore(deps)
	saved, err := store.Add(scope, cwd, note)
	if err != nil {
		if errors.Is(err, memory.ErrEmptyNote) || errors.Is(err, memory.ErrNoteTooLong) {
			return writeExecUsageError(stderr, err.Error())
		}
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	path, err := store.Path(scope, cwd)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"scope": scope,
			"path":  path,
			"entry": saved,
		}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "Added to %s memory: %s\n", scope, saved); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runMemoryRemove(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	sawUser := false
	sawProject := false
	scope := memory.ScopeProject
	var positional []string
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeMemoryHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		case "--user":
			sawUser = true
			scope = memory.ScopeUser
		case "--project":
			sawProject = true
			scope = memory.ScopeProject
		default:
			if strings.HasPrefix(arg, "-") {
				return writeExecUsageError(stderr, fmt.Sprintf("unknown flag %q for memory rm", arg))
			}
			positional = append(positional, arg)
		}
	}
	if sawUser && sawProject {
		return writeExecUsageError(stderr, "cannot specify both --user and --project")
	}
	if len(positional) != 1 {
		return writeExecUsageError(stderr, "usage: qg memory rm [--user] <n>")
	}
	index, err := strconv.Atoi(positional[0])
	if err != nil || index < 1 {
		return writeExecUsageError(stderr, fmt.Sprintf("invalid entry number %q (expected positive integer)", positional[0]))
	}
	cwd, err := deps.getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	store := cliMemoryStore(deps)
	removed, err := store.Remove(scope, cwd, index)
	if err != nil {
		if errors.Is(err, memory.ErrIndexOutOfRange) {
			return writeExecUsageError(stderr, err.Error())
		}
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	path, err := store.Path(scope, cwd)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"scope":   scope,
			"path":    path,
			"index":   index,
			"removed": removed,
		}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "Removed #%d from %s memory: %s\n", index, scope, removed); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runMemoryClear(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	sawUser := false
	sawProject := false
	scope := memory.ScopeProject
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeMemoryHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		case "--user":
			sawUser = true
			scope = memory.ScopeUser
		case "--project":
			sawProject = true
			scope = memory.ScopeProject
		default:
			return writeExecUsageError(stderr, fmt.Sprintf("unknown argument %q for memory clear", arg))
		}
	}
	if sawUser && sawProject {
		return writeExecUsageError(stderr, "cannot specify both --user and --project")
	}
	cwd, err := deps.getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	store := cliMemoryStore(deps)
	if err := store.Clear(scope, cwd); err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	path, err := store.Path(scope, cwd)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"scope":   scope,
			"path":    path,
			"cleared": true,
		}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "Cleared %s memory (%s)\n", scope, path); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runMemoryPath(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	showUser := false
	showProject := false
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeMemoryHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		case "--user":
			showUser = true
		case "--project":
			showProject = true
		default:
			return writeExecUsageError(stderr, fmt.Sprintf("unknown argument %q for memory path", arg))
		}
	}
	if !showUser && !showProject {
		showUser = true
		showProject = true
	}
	cwd, err := deps.getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
		return exitCrash
	}
	store := cliMemoryStore(deps)
	var payload memoryPathPayload
	if showUser {
		path, err := store.Path(memory.ScopeUser, cwd)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
			return exitCrash
		}
		payload.User = path
	}
	if showProject {
		path, err := store.Path(memory.ScopeProject, cwd)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "[qg] memory_error: %s\n", err)
			return exitCrash
		}
		payload.Project = path
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, payload); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	var lines []string
	if payload.User != "" {
		lines = append(lines, "user: "+payload.User)
	}
	if payload.Project != "" {
		lines = append(lines, "project: "+payload.Project)
	}
	if _, err := fmt.Fprintln(stdout, strings.Join(lines, "\n")); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func loadMemoryScopeView(store memory.Store, scope memory.Scope, cwd string) (memoryScopeView, error) {
	path, err := store.Path(scope, cwd)
	if err != nil {
		return memoryScopeView{}, err
	}
	entries, err := store.Entries(scope, cwd)
	if err != nil {
		return memoryScopeView{}, err
	}
	if entries == nil {
		entries = []string{}
	}
	return memoryScopeView{
		Scope:   scope,
		Path:    path,
		Entries: entries,
	}, nil
}

func formatCLIMemoryList(payload memoryListPayload) string {
	var sections []string
	if payload.User != nil {
		sections = append(sections, formatCLIMemorySection("User memory", *payload.User))
	}
	if payload.Project != nil {
		sections = append(sections, formatCLIMemorySection("Project memory", *payload.Project))
	}
	return strings.Join(sections, "\n\n")
}

func formatCLIMemorySection(title string, view memoryScopeView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s):", title, view.Path)
	if len(view.Entries) == 0 {
		b.WriteString("\n  (empty)")
		return b.String()
	}
	for i, entry := range view.Entries {
		fmt.Fprintf(&b, "\n  %d. %s", i+1, entry)
	}
	return b.String()
}

func writeMemoryHelp(w io.Writer) error {
	_, err := fmt.Fprintln(w, helpText(i18n.CLIHelpMemory))
	return err
}
