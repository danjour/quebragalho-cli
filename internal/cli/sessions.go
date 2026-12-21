package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgcommands"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

type sessionCommandOptions struct {
	json           bool
	kind           sessions.SessionKind
	sequence       int
	eventID        string
	excludeTarget  bool
	preserveLast   int
	maxPromptChars int
	olderThan      time.Duration
	keepLast       int
	dryRun         bool
}

func runSessions(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command, remaining, options, help, err := parseSessionsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeSessionsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if err := validateSessionCommandFlags(command, options); err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	store := deps.newSessionStore()
	switch command {
	case "list":
		if len(remaining) != 0 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsListArgs))
		}
		return runSessionsList(store, options, stdout, stderr)
	case "children":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions children"))
		}
		return runSessionsChildren(store, remaining[0], options, stdout, stderr)
	case "lineage":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions lineage"))
		}
		return runSessionsLineage(store, remaining[0], options, stdout, stderr)
	case "tree":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions tree"))
		}
		return runSessionsTree(store, remaining[0], options, stdout, stderr)
	case "rewind-plan":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions rewind-plan"))
		}
		return runSessionsRewindPlan(store, remaining[0], options, stdout, stderr)
	case "rewind":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions rewind"))
		}
		return runSessionsRewind(store, remaining[0], options, stdout, stderr)
	case "compact-plan":
		if len(remaining) != 1 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions compact-plan"))
		}
		return runSessionsCompactPlan(store, remaining[0], options, stdout, stderr)
	case "rm", "delete", "remove":
		if len(remaining) == 0 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsNeedsID, "sessions rm"))
		}
		return runSessionsRm(store, remaining, options, stdout, stderr)
	case "prune":
		if len(remaining) != 0 {
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsPruneArgs))
		}
		return runSessionsPrune(store, options, stdout, stderr)
	default:
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsUnknown, command))
	}
}

func parseSessionsArgs(args []string) (string, []string, sessionCommandOptions, bool, error) {
	options := sessionCommandOptions{}
	command := "list"
	commandExplicit := false
	remaining := []string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch arg {
		case "-h", "--help", "help":
			return command, remaining, options, true, nil
		case "--json":
			options.json = true
		case "--dry-run":
			options.dryRun = true
		case "--exclude-target":
			options.excludeTarget = true
		case "--kind":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return command, remaining, options, false, err
			}
			kind, err := parseSessionKindFlag(value)
			if err != nil {
				return command, remaining, options, false, err
			}
			options.kind = kind
			index = next
		default:
			switch {
			case strings.HasPrefix(arg, "--kind="):
				kind, err := parseSessionKindFlag(strings.TrimPrefix(arg, "--kind="))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.kind = kind
				continue
			case arg == "--sequence":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				sequence, err := parsePositiveIntFlag(arg, value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.sequence = sequence
				index = next
				continue
			case strings.HasPrefix(arg, "--sequence="):
				sequence, err := parsePositiveIntFlag("--sequence", strings.TrimSpace(strings.TrimPrefix(arg, "--sequence=")))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.sequence = sequence
				continue
			case arg == "--event":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				eventID, err := parseNonEmptySessionsFlag("--event", value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.eventID = eventID
				index = next
				continue
			case strings.HasPrefix(arg, "--event="):
				eventID, err := parseNonEmptySessionsFlag("--event", strings.TrimPrefix(arg, "--event="))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.eventID = eventID
				continue
			case arg == "--preserve-last":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				preserveLast, err := parsePositiveIntFlag(arg, value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.preserveLast = preserveLast
				index = next
				continue
			case strings.HasPrefix(arg, "--preserve-last="):
				preserveLast, err := parsePositiveIntFlag("--preserve-last", strings.TrimSpace(strings.TrimPrefix(arg, "--preserve-last=")))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.preserveLast = preserveLast
				continue
			case arg == "--older-than":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				olderThan, err := parseSessionsOlderThan(value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.olderThan = olderThan
				index = next
				continue
			case strings.HasPrefix(arg, "--older-than="):
				olderThan, err := parseSessionsOlderThan(strings.TrimPrefix(arg, "--older-than="))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.olderThan = olderThan
				continue
			case arg == "--keep":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				keepLast, err := parsePositiveIntFlag(arg, value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.keepLast = keepLast
				index = next
				continue
			case strings.HasPrefix(arg, "--keep="):
				keepLast, err := parsePositiveIntFlag("--keep", strings.TrimSpace(strings.TrimPrefix(arg, "--keep=")))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.keepLast = keepLast
				continue
			case arg == "--max-prompt-chars":
				value, next, err := nextFlagValue(args, index, arg)
				if err != nil {
					return command, remaining, options, false, err
				}
				maxPromptChars, err := parsePositiveIntFlag(arg, value)
				if err != nil {
					return command, remaining, options, false, err
				}
				options.maxPromptChars = maxPromptChars
				index = next
				continue
			case strings.HasPrefix(arg, "--max-prompt-chars="):
				maxPromptChars, err := parsePositiveIntFlag("--max-prompt-chars", strings.TrimSpace(strings.TrimPrefix(arg, "--max-prompt-chars=")))
				if err != nil {
					return command, remaining, options, false, err
				}
				options.maxPromptChars = maxPromptChars
				continue
			}
			if strings.HasPrefix(arg, "-") {
				return command, remaining, options, false, execUsageError{helpText(i18n.CLIErrorUnknownAreaFlag, "sessions", arg)}
			}
			if !commandExplicit && len(remaining) == 0 && isSessionsCommand(arg) {
				command = arg
				commandExplicit = true
				continue
			}
			if !commandExplicit && len(remaining) == 0 {
				return command, remaining, options, false, execUsageError{helpText(i18n.CLIErrorSessionsUnknown, arg)}
			}
			remaining = append(remaining, arg)
		}
	}
	return command, remaining, options, false, nil
}

func parseNonEmptySessionsFlag(flag string, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", execUsageError{helpText(i18n.CLIErrorFlagNeedsValue, flag)}
	}
	return trimmed, nil
}

func parseSessionKindFlag(value string) (sessions.SessionKind, error) {
	kind := sessions.SessionKind(strings.ToLower(strings.TrimSpace(value)))
	switch kind {
	case sessions.SessionKindFork, sessions.SessionKindChild, sessions.SessionKindSide, sessions.SessionKindSpecDraft, sessions.SessionKindSpecImpl:
		return kind, nil
	default:
		return "", execUsageError{helpText(i18n.CLIErrorSessionsKindInvalid, value)}
	}
}

func parseSessionsOlderThan(value string) (time.Duration, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, execUsageError{helpText(i18n.CLIErrorFlagNeedsValue, "--older-than")}
	}
	if len(trimmed) > 1 {
		suffix := trimmed[len(trimmed)-1]
		if suffix == 'd' || suffix == 'D' || suffix == 'w' || suffix == 'W' {
			number, err := strconv.ParseInt(trimmed[:len(trimmed)-1], 10, 64)
			if err != nil || number <= 0 {
				return 0, execUsageError{helpText(i18n.CLIErrorSessionsOlderThanInvalid, value)}
			}
			days := time.Duration(number) * 24 * time.Hour
			if suffix == 'w' || suffix == 'W' {
				days *= 7
			}
			return days, nil
		}
	}
	duration, err := time.ParseDuration(trimmed)
	if err != nil || duration <= 0 {
		return 0, execUsageError{helpText(i18n.CLIErrorSessionsOlderThanInvalid, value)}
	}
	return duration, nil
}

func isSessionsCommand(command string) bool {
	switch command {
	case "list", "children", "lineage", "tree", "rewind-plan", "rewind", "compact-plan", "rm", "delete", "remove", "prune":
		return true
	default:
		return false
	}
}

func validateSessionCommandFlags(command string, options sessionCommandOptions) error {
	if options.kind != "" && command != "list" && command != "prune" {
		return execUsageError{helpText(i18n.CLIErrorSessionsKindOnlyList)}
	}
	hasRewindFlag := options.sequence > 0 || strings.TrimSpace(options.eventID) != "" || options.excludeTarget
	if hasRewindFlag && command != "rewind-plan" && command != "rewind" {
		return execUsageError{helpText(i18n.CLIErrorSessionsRewindFlags)}
	}
	hasCompactionFlag := options.preserveLast > 0 || options.maxPromptChars > 0
	if hasCompactionFlag && command != "compact-plan" {
		return execUsageError{helpText(i18n.CLIErrorSessionsCompactFlags)}
	}
	hasPruneFlag := options.olderThan > 0 || options.keepLast > 0 || options.dryRun
	if hasPruneFlag && command != "prune" {
		return execUsageError{helpText(i18n.CLIErrorSessionsPruneFlags)}
	}
	return nil
}

func runSessionsList(store *sessions.Store, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	items, err := store.List()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	items = filterSessionsByKind(items, options.kind)
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(qgcommands.SessionSnapshots(items), redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatSessionSnapshotsList(qgcommands.SessionSnapshots(items))); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func filterSessionsByKind(items []sessions.Metadata, kind sessions.SessionKind) []sessions.Metadata {
	if kind == "" {
		return items
	}
	filtered := make([]sessions.Metadata, 0, len(items))
	for _, item := range items {
		if item.SessionKind == kind {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func runSessionsChildren(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	items, err := store.ListChildren(sessionID)
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(qgcommands.SessionSnapshots(items), redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatSessionSnapshotsList(qgcommands.SessionSnapshots(items))); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSessionsLineage(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	lineage, err := store.Lineage(sessionID)
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(qgcommands.SessionSnapshots(lineage), redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	ids := make([]string, 0, len(lineage))
	for _, session := range qgcommands.SessionSnapshots(lineage) {
		ids = append(ids, redact(session.SessionID))
	}
	if _, err := fmt.Fprintln(stdout, strings.Join(ids, " -> ")); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSessionsTree(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	tree, err := store.Tree(sessionID)
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(qgcommands.SessionTreeSnapshotFromNode(tree), redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprint(stdout, formatSessionSnapshotTree(qgcommands.SessionTreeSnapshotFromNode(tree))); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSessionsRewindPlan(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	plan, err := store.PlanRewind(sessionID, sessions.RewindOptions{
		TargetSequence: options.sequence,
		TargetEventID:  options.eventID,
		KeepTarget:     !options.excludeTarget,
	})
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(plan, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatRewindPlan(plan)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSessionsRewind(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	plan, err := store.PlanRewind(sessionID, sessions.RewindOptions{
		TargetSequence: options.sequence,
		TargetEventID:  options.eventID,
		KeepTarget:     !options.excludeTarget,
	})
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	session, err := store.Get(sessionID)
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if session == nil {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionNotFound, redact(sessionID)))
	}
	workspaceRoot := strings.TrimSpace(session.Cwd)
	if workspaceRoot == "" {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionNoCwd))
	}
	keepThrough := plan.TargetSequence
	if !plan.KeepTarget {
		keepThrough = plan.TargetSequence - 1
	}
	report, err := store.ApplyRewind(sessionID, workspaceRoot, keepThrough)
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(report, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputSessionsRewindDone,
		redact(sessionID), keepThrough, report.FilesRestored, report.FilesDeleted, len(report.Skipped))); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSessionsCompactPlan(store *sessions.Store, sessionID string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	plan, err := store.PlanCompaction(sessionID, sessions.CompactionOptions{
		PreserveLast:   options.preserveLast,
		MaxPromptChars: options.maxPromptChars,
	})
	if err != nil {
		return writeSessionCommandError(stderr, err)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(plan, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatCompactionPlan(plan)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func writeSessionCommandError(stderr io.Writer, err error) int {
	message := strings.TrimPrefix(err.Error(), "qg session")
	if message != err.Error() {
		message = "QG session" + message
	}
	if strings.Contains(message, "not found") || strings.Contains(message, "invalid qg session id") {
		return writeExecUsageError(stderr, formatSessionCommandError(message))
	}
	return writeAppError(stderr, message, exitCrash)
}

func formatSessionCommandError(message string) string {
	if rest, ok := strings.CutPrefix(message, "QG session not found: "); ok {
		return helpText(i18n.CLIErrorSessionNotFound, rest)
	}
	if rest, ok := strings.CutPrefix(message, "QG parent session not found: "); ok {
		return helpText(i18n.CLIErrorSessionParentNotFound, rest)
	}
	if rest, ok := strings.CutPrefix(message, "invalid qg session id "); ok {
		return helpText(i18n.CLIErrorSessionInvalidID, rest)
	}
	return message
}

func formatRewindPlan(plan sessions.RewindPlan) string {
	return strings.Join([]string{
		helpText(i18n.CLIOutputSessionsRewindTitle),
		helpText(i18n.CLIOutputSessionsLineSession, redact(plan.SessionID)),
		helpText(i18n.CLIOutputSessionsLineTarget, redact(plan.TargetEventID)),
		helpText(i18n.CLIOutputSessionsLineKept, plan.KeptCount),
		helpText(i18n.CLIOutputSessionsLineDropped, plan.DroppedCount),
	}, "\n")
}

func formatCompactionPlan(plan sessions.CompactionPlan) string {
	truncado := helpText(i18n.CLIOutputSessionsLineTruncatedNo)
	if plan.Truncated {
		truncado = helpText(i18n.CLIOutputSessionsLineTruncatedYes)
	}
	lines := []string{
		helpText(i18n.CLIOutputSessionsCompactTitle),
		helpText(i18n.CLIOutputSessionsLineSession, redact(plan.SessionID)),
		helpText(i18n.CLIOutputSessionsLineCompactable, plan.CompactableCount),
		helpText(i18n.CLIOutputSessionsLinePreserved, plan.PreservedCount),
		helpText(i18n.CLIOutputSessionsLinePromptChars, plan.PromptChars),
		truncado,
	}
	return strings.Join(lines, "\n")
}

func formatSessionSnapshotsList(items []qgcommands.SessionSnapshot) string {
	if len(items) == 0 {
		return helpText(i18n.CLIOutputSessionsNoneFound)
	}
	lines := []string{helpText(i18n.CLIOutputSessionsListTitle, len(items))}
	for _, session := range items {
		lines = append(lines, "  "+formatSessionSnapshotLine(session))
	}
	return strings.Join(lines, "\n")
}

func formatSessionSnapshotTree(node qgcommands.SessionTreeSnapshot) string {
	lines := []string{helpText(i18n.CLIOutputSessionsTreeTitle)}
	appendSessionSnapshotTree(&lines, node, "")
	return strings.Join(lines, "\n") + "\n"
}

func appendSessionSnapshotTree(lines *[]string, node qgcommands.SessionTreeSnapshot, prefix string) {
	*lines = append(*lines, prefix+formatSessionSnapshotLine(node.Session))
	for _, child := range node.Children {
		appendSessionSnapshotTree(lines, child, prefix+"  ")
	}
}

func formatSessionSnapshotLine(session qgcommands.SessionSnapshot) string {
	parts := []string{"- " + redact(session.SessionID)}
	if session.Kind != "" {
		parts = append(parts, "["+redact(session.Kind)+"]")
	}
	if session.Title != "" {
		parts = append(parts, redact(session.Title))
	}
	details := []string{}
	if session.AgentName != "" {
		details = append(details, "agent="+redact(session.AgentName))
	}
	if session.TaskID != "" {
		details = append(details, "task="+redact(session.TaskID))
	}
	if session.SpecStatus != "" {
		details = append(details, "spec="+redact(session.SpecStatus))
	}
	if session.SpecID != "" {
		details = append(details, "spec_id="+redact(session.SpecID))
	}
	if session.Tag != "" {
		details = append(details, "tag="+redact(session.Tag))
	}
	if session.Depth > 0 {
		details = append(details, fmt.Sprintf("depth=%d", session.Depth))
	}
	if session.ParentSessionID != "" {
		details = append(details, "parent="+redact(session.ParentSessionID))
	}
	if session.ModelID != "" {
		details = append(details, "model="+redact(session.ModelID))
	}
	if len(details) > 0 {
		parts = append(parts, "("+strings.Join(details, ", ")+")")
	}
	return strings.Join(parts, " ")
}

func redact(value string) string {
	return redaction.RedactString(value, redaction.Options{})
}

type sessionsRmFailure struct {
	SessionID string `json:"sessionId"`
	Error     string `json:"error"`
}

type sessionsRmReport struct {
	Deleted []string            `json:"deleted"`
	Errors  []sessionsRmFailure `json:"errors"`
}

func runSessionsRm(store *sessions.Store, ids []string, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	report := sessionsRmReport{Deleted: []string{}, Errors: []sessionsRmFailure{}}
	usageFailed := false
	otherFailed := false
	for _, sessionID := range ids {
		if err := store.Delete(sessionID); err != nil {
			message, usage := sessionDeleteFailureMessage(err, sessionID)
			if usage {
				usageFailed = true
			} else {
				otherFailed = true
			}
			report.Errors = append(report.Errors, sessionsRmFailure{SessionID: sessionID, Error: message})
			if !options.json {
				if _, writeErr := fmt.Fprintln(stderr, message); writeErr != nil {
					return exitCrash
				}
			}
			continue
		}
		report.Deleted = append(report.Deleted, sessionID)
		if !options.json {
			if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputSessionsRmDeleted, redact(sessionID))); err != nil {
				return exitCrash
			}
		}
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(report, redaction.Options{})); err != nil {
			return exitCrash
		}
	}
	switch {
	case otherFailed:
		return exitCrash
	case usageFailed:
		return exitUsage
	default:
		return exitSuccess
	}
}

func sessionDeleteFailureMessage(err error, sessionID string) (string, bool) {
	switch {
	case errors.Is(err, sessions.ErrSessionLocked):
		return helpText(i18n.CLIErrorSessionsRmLocked, redact(sessionID)), false
	case errors.Is(err, sessions.ErrSessionNotFound):
		return helpText(i18n.CLIErrorSessionNotFound, redact(sessionID)), true
	case strings.HasPrefix(err.Error(), "invalid qg session id"):
		return helpText(i18n.CLIErrorSessionInvalidID, redact(sessionID)), true
	default:
		return err.Error(), false
	}
}

func runSessionsPrune(store *sessions.Store, options sessionCommandOptions, stdout io.Writer, stderr io.Writer) int {
	if options.olderThan <= 0 && options.keepLast <= 0 {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorSessionsPruneNeedsCriteria))
	}
	result, err := store.Prune(sessions.PruneOptions{
		OlderThan: options.olderThan,
		Keep:      options.keepLast,
		Kind:      options.kind,
		DryRun:    options.dryRun,
	})
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(result, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	deletedCount := len(result.Deleted)
	if options.dryRun {
		if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputSessionsPruneDryRun, deletedCount, result.Kept, len(result.SkippedLocked))); err != nil {
			return exitCrash
		}
	} else {
		if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputSessionsPruneDone, deletedCount, result.Kept, len(result.SkippedLocked))); err != nil {
			return exitCrash
		}
	}
	if len(result.SkippedLocked) > 0 {
		ids := make([]string, 0, len(result.SkippedLocked))
		for _, sessionID := range result.SkippedLocked {
			ids = append(ids, redact(sessionID))
		}
		if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputSessionsPruneSkipped, strings.Join(ids, ", "))); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func writeSessionsHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpSessions))
	return err
}
