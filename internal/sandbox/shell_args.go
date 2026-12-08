package sandbox

import "strings"

var ShellCommandArgKeys = []string{"cmd", "command", "script", "shell"}

var ShellWorkdirArgKeys = []string{"workdir", "cwd", "dir", "directory"}

var bashCommandArgKeys = []string{"command", "cmd", "script", "shell"}

var bashWorkdirArgKeys = []string{"cwd"}

func shellCommandKeysForTool(toolName string) []string {
	if toolName == "bash" {
		return bashCommandArgKeys
	}
	return ShellCommandArgKeys
}

func shellWorkdirKeysForTool(toolName string) []string {
	if toolName == "bash" {
		return bashWorkdirArgKeys
	}
	return ShellWorkdirArgKeys
}

func firstPresentStringArg(args map[string]any, keys []string) (string, bool) {
	for _, key := range keys {
		value, ok := args[key]
		if !ok || value == nil {
			continue
		}
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		return text, true
	}
	return "", false
}

func ShellCommandFromArgs(args map[string]any) (string, bool) {
	return firstPresentStringArg(args, ShellCommandArgKeys)
}

func ShellWorkdirFromArgs(args map[string]any) (string, bool) {
	return firstPresentStringArg(args, ShellWorkdirArgKeys)
}

func ShellCommandFromArgsForTool(toolName string, args map[string]any) (string, bool) {
	return firstPresentStringArg(args, shellCommandKeysForTool(toolName))
}

func ShellWorkdirFromArgsForTool(toolName string, args map[string]any) (string, bool) {
	return firstPresentStringArg(args, shellWorkdirKeysForTool(toolName))
}

func conflictingAliasValues(args map[string]any, keys []string) bool {
	seen := ""
	found := false
	for _, key := range keys {
		value, ok := args[key]
		if !ok || value == nil {
			continue
		}
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		if found && text != seen {
			return true
		}
		seen = text
		found = true
	}
	return false
}

func ShellCommandAliasesConflict(args map[string]any) bool {
	return conflictingAliasValues(args, ShellCommandArgKeys)
}

func ShellWorkdirAliasesConflict(args map[string]any) bool {
	return conflictingAliasValues(args, ShellWorkdirArgKeys)
}

func ShellAliasesConflictForTool(toolName string, args map[string]any) bool {
	if conflictingAliasValues(args, shellCommandKeysForTool(toolName)) {
		return true
	}
	if toolName == "bash" {
		return conflictingAliasValues(args, ShellWorkdirArgKeys)
	}
	return conflictingAliasValues(args, shellWorkdirKeysForTool(toolName))
}

func ShellCommandKeysForToolName(toolName string) []string {
	return append([]string(nil), shellCommandKeysForTool(toolName)...)
}
