package agent

import (
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"regexp"
)

const PrIdentityStaleMeta = "qg.pr_identity_stale"

var prMutatingCommandPattern = regexp.MustCompile(`(?i)\b(gh\s+pr\s+(create|close|merge|reopen|ready|edit)|glab\s+mr\s+(create|close|merge|reopen)|git\s+push)\b`)

func prMutatingShellCommand(toolName string, args map[string]any) bool {
	if !isShellCommandTool(toolName) {
		return false
	}
	command, ok := sandbox.ShellCommandFromArgsForTool(toolName, args)
	if !ok {
		return false
	}
	return prMutatingCommandPattern.MatchString(command)
}
