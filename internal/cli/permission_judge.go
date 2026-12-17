package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/permissionjudge"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func execPermissionJudge(options execOptions, resolved config.ResolvedConfig) agent.PermissionJudge {
	if !options.permissionJudge {
		return nil
	}
	return newPermissionJudge(resolved)
}

func newPermissionJudge(resolved config.ResolvedConfig) agent.PermissionJudge {
	return newPermissionJudgeForModel(resolved, resolved.Sandbox.DecisionModel)
}

func newPermissionJudgeForModel(resolved config.ResolvedConfig, model string) agent.PermissionJudge {
	model = strings.TrimSpace(model)
	if model == "" || config.ValidateSandboxDecisionModel(model) != nil {
		return nil
	}
	profile, ok := permissionJudgeQGProfile(resolved)
	if !ok {
		return nil
	}
	authed := discoveryCredentialProfile(profile)
	if strings.TrimSpace(authed.APIKey) == "" {
		return nil
	}
	account := qgaccount.NewClient(authed.APIKey)
	if baseURL := strings.TrimSpace(authed.BaseURL); baseURL != "" {
		account.BaseURL = baseURL
	}
	return permissionjudge.New(account, model)
}

func subagentAutoApproveRequest(ctx context.Context, request agent.PermissionRequest) (agent.PermissionDecision, error) {
	return subagentAutoApproveRequestInWorkspace(ctx, request, "")
}

func subagentAutoApproveRequestInWorkspace(_ context.Context, request agent.PermissionRequest, workspaceRoot string) (agent.PermissionDecision, error) {
	deny := agent.PermissionDecision{Action: agent.PermissionDecisionDeny, Reason: request.Reason}
	if request.Block != nil || request.SandboxEscalation || request.Risk.Level == sandbox.RiskCritical {
		return deny, nil
	}
	for _, category := range []string{"destructive", "network", "out_of_workspace", "path_escape", "symlink_traversal", "piped_installer", "unparseable_command"} {
		if sandbox.HasRiskCategory(request.Risk, category) {
			return deny, nil
		}
	}
	root := workspaceRoot
	if root == "" {
		if workdir, ok := sandbox.ShellWorkdirFromArgsForTool(request.ToolName, request.Args); ok {
			root = workdir
		}
	}
	if root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	base := root
	if workdir, ok := sandbox.ShellWorkdirFromArgsForTool(request.ToolName, request.Args); ok && workdir != "" {
		if filepath.IsAbs(workdir) {
			base = filepath.Clean(workdir)
		} else if root != "" {
			base = filepath.Join(root, workdir)
		}
	}
	switch request.ToolName {
	case "write_file", "edit_file", "apply_patch":
		if subagentFileArgsEscapeWorkspace(request, root, base) {
			return deny, nil
		}
	case "exec_command", "bash":
		if _, ok := request.Args["additional_permissions"]; ok {
			return deny, nil
		}
		if _, ok := request.Args["sandbox_permissions"]; ok {
			return deny, nil
		}
		command, _ := sandbox.ShellCommandFromArgsForTool(request.ToolName, request.Args)
		if sandbox.IsDestructiveShellCommand(command) || sandbox.IsPipedInstallerCommand(command) {
			return deny, nil
		}
		if subagentShellCommandBlocked(command, root, base) {
			return deny, nil
		}
	case "write_stdin":
		if _, ok := request.Args["additional_permissions"]; ok {
			return deny, nil
		}
		if _, ok := request.Args["sandbox_permissions"]; ok {
			return deny, nil
		}
		if raw, present := request.Args["chars"]; present && raw != nil {
			chars, isString := raw.(string)
			if !isString || (chars != "" && chars != "\x03") {
				return deny, nil
			}
		}
	default:
		return deny, nil
	}
	return agent.PermissionDecision{Action: agent.PermissionDecisionAllow, Reason: "subagent-auto-approve"}, nil
}

type subagentField struct {
	text    string
	dynamic bool
}

var subagentWrapperPrograms = map[string]bool{
	"env": true, "command": true, "nice": true, "timeout": true, "nohup": true,
	"time": true, "stdbuf": true, "setsid": true, "ionice": true, "xargs": true, "builtin": true,
}

var subagentWrapperValueFlags = map[string]map[string]bool{
	"env":     {"-u": true, "--unset": true, "-C": true, "--chdir": true, "-S": true, "--split-string": true},
	"timeout": {"-s": true, "--signal": true, "-k": true, "--kill-after": true},
	"nice":    {"-n": true, "--adjustment": true},
	"stdbuf":  {"-i": true, "--input": true, "-o": true, "--output": true, "-e": true, "--error": true},
	"ionice":  {"-c": true, "--class": true, "-n": true, "--classdata": true, "-p": true, "--pid": true},
}

var subagentShellPrograms = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "ksh": true, "dash": true, "fish": true,
}

var subagentDestinationPrograms = map[string]bool{
	"tee": true, "cp": true, "mv": true, "ln": true, "install": true,
	"chmod": true, "chown": true, "chgrp": true,
}

func subagentFileArgsEscapeWorkspace(request agent.PermissionRequest, root string, base string) bool {
	if root == "" {
		return false
	}
	if request.ToolName == "apply_patch" {
		patch, _ := request.Args["patch"].(string)
		if patch == "" {
			patch, _ = request.Args["diff"].(string)
		}
		for _, line := range strings.Split(strings.ReplaceAll(patch, "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			for _, prefix := range []string{"*** Add File: ", "*** Delete File: ", "*** Update File: ", "*** Move to: "} {
				if path, ok := strings.CutPrefix(trimmed, prefix); ok {
					if subagentPathOutsideWorkspace(strings.TrimSpace(path), root, base) {
						return true
					}
				}
			}
			if strings.HasPrefix(trimmed, "--- ") || strings.HasPrefix(trimmed, "+++ ") {
				fields := strings.Fields(trimmed)
				if len(fields) >= 2 && subagentPathOutsideWorkspace(subagentPatchPath(fields[1]), root, base) {
					return true
				}
			}
		}
		return false
	}
	for _, key := range []string{"path", "file", "file_path", "filepath", "filename"} {
		if value, ok := request.Args[key].(string); ok && value != "" {
			if subagentPathOutsideWorkspace(value, root, base) {
				return true
			}
		}
	}
	return false
}

func subagentPatchPath(path string) string {
	path = strings.TrimSpace(strings.Trim(path, "\"'`"))
	if strings.HasPrefix(path, "a/") || strings.HasPrefix(path, "b/") {
		return path[2:]
	}
	return path
}

func subagentPathOutsideWorkspace(path string, root string, base string) bool {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\"'`")
	if path == "" || path == "/dev/null" {
		return false
	}
	if strings.HasPrefix(path, "~") || strings.Contains(path, "$HOME") || strings.Contains(path, "${HOME}") {
		return true
	}
	if len(path) >= 3 && path[1] == ':' && len(root) >= 2 && !strings.EqualFold(path[:2], root[:2]) {
		return true
	}
	target := path
	if !filepath.IsAbs(target) {
		if base == "" {
			return false
		}
		target = filepath.Join(base, target)
	}
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel)
}

func subagentShellCommandBlocked(command string, root string, base string) bool {
	if strings.TrimSpace(command) == "" {
		return false
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return true
	}
	blocked := false
	syntax.Walk(file, func(node syntax.Node) bool {
		if blocked {
			return false
		}
		switch typed := node.(type) {
		case *syntax.Redirect:
			if subagentRedirectBlocked(typed, root, base) {
				blocked = true
				return false
			}
		case *syntax.CallExpr:
			if subagentCallBlocked(typed, root, base) {
				blocked = true
				return false
			}
		}
		return true
	})
	return blocked
}

func subagentRedirectBlocked(redirect *syntax.Redirect, root string, base string) bool {
	switch redirect.Op {
	case syntax.RdrOut, syntax.AppOut, syntax.RdrInOut, syntax.RdrClob, syntax.AppClob, syntax.RdrAll, syntax.RdrAllClob, syntax.AppAll, syntax.AppAllClob:
	default:
		return false
	}
	if redirect.Word == nil {
		return true
	}
	text, dynamic := subagentWordText(redirect.Word)
	return subagentDestinationBlocked(text, dynamic, root, base)
}

func subagentCallBlocked(call *syntax.CallExpr, root string, base string) bool {
	if len(call.Args) == 0 {
		return false
	}
	fields := make([]subagentField, 0, len(call.Args))
	for _, arg := range call.Args {
		text, dynamic := subagentWordText(arg)
		fields = append(fields, subagentField{text: text, dynamic: dynamic})
	}
	progIndex := -1
	prog := ""
	sawExec := false
	wrapper := ""
	for i := 0; i < len(fields); i++ {
		raw := fields[i].text
		if fields[i].dynamic && !strings.Contains(raw, "=") {
			return true
		}
		if strings.Contains(raw, "=") && !strings.HasPrefix(raw, "=") {
			continue
		}
		if strings.HasPrefix(raw, "-") {
			if subagentWrapperConsumesValue(wrapper, raw) && i+1 < len(fields) {
				i++
			}
			continue
		}
		if subagentNumericToken(raw) {
			continue
		}
		token := subagentProgramToken(raw)
		if token == "" {
			continue
		}
		if token == "sudo" || token == "su" || token == "doas" || token == "eval" {
			return true
		}
		if token == "exec" {
			sawExec = true
			wrapper = token
			continue
		}
		if subagentWrapperPrograms[token] {
			wrapper = token
			continue
		}
		prog = token
		progIndex = i
		break
	}
	if progIndex < 0 {
		return false
	}
	if subagentShellPrograms[prog] {
		if sawExec {
			return true
		}
		for _, arg := range fields[progIndex+1:] {
			if arg.text == "--command" {
				return true
			}
			if strings.HasPrefix(arg.text, "-") && !strings.HasPrefix(arg.text, "--") && strings.Contains(arg.text[1:], "c") {
				return true
			}
		}
		return false
	}
	if !subagentDestinationPrograms[prog] {
		return false
	}
	var operands []subagentField
	var targetDir *subagentField
	for i := progIndex + 1; i < len(fields); i++ {
		field := fields[i]
		arg := field.text
		if arg == "--" {
			operands = append(operands, fields[i+1:]...)
			break
		}
		if arg == "-t" || arg == "--target-directory" {
			if i+1 < len(fields) {
				value := fields[i+1]
				targetDir = &value
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "--target-directory=") {
			value := subagentField{text: strings.TrimPrefix(arg, "--target-directory="), dynamic: field.dynamic}
			targetDir = &value
			continue
		}
		if (prog == "cp" || prog == "mv" || prog == "ln" || prog == "install") && strings.HasPrefix(arg, "-t") && len(arg) > 2 && !strings.HasPrefix(arg, "--") {
			value := subagentField{text: arg[2:], dynamic: field.dynamic}
			targetDir = &value
			continue
		}
		if subagentDestinationValueFlag(prog, arg) {
			if i+1 < len(fields) {
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			continue
		}
		operands = append(operands, field)
	}
	var destinations []subagentField
	switch prog {
	case "tee":
		destinations = operands
	case "cp", "mv", "ln", "install":
		if targetDir != nil {
			destinations = []subagentField{*targetDir}
		} else if len(operands) > 0 {
			destinations = operands[len(operands)-1:]
		}
	case "chmod", "chown", "chgrp":
		if len(operands) > 1 {
			destinations = operands[1:]
		}
	}
	for _, destination := range destinations {
		if subagentDestinationBlocked(destination.text, destination.dynamic, root, base) {
			return true
		}
	}
	return false
}

func subagentDestinationValueFlag(prog string, arg string) bool {
	if strings.Contains(arg, "=") {
		return false
	}
	switch prog {
	case "install":
		switch arg {
		case "-m", "--mode", "-o", "--owner", "-g", "--group", "-S", "--suffix":
			return true
		}
	case "cp", "ln":
		return arg == "-S" || arg == "--suffix"
	case "chmod", "chown", "chgrp":
		return arg == "--reference"
	}
	return false
}

func subagentDestinationBlocked(text string, dynamic bool, root string, base string) bool {
	text = strings.TrimSpace(text)
	if text == "" || text == "-" || text == "/dev/null" {
		return dynamic && text == ""
	}
	if dynamic || strings.Contains(text, "$") {
		return true
	}
	if strings.HasPrefix(text, "~") {
		return true
	}
	if root == "" {
		return false
	}
	return subagentPathOutsideWorkspace(text, root, base)
}

func subagentWordText(word *syntax.Word) (string, bool) {
	if word == nil {
		return "", true
	}
	var builder strings.Builder
	dynamic := false
	var appendParts func(parts []syntax.WordPart)
	appendParts = func(parts []syntax.WordPart) {
		for _, part := range parts {
			switch typed := part.(type) {
			case *syntax.Lit:
				builder.WriteString(typed.Value)
			case *syntax.SglQuoted:
				builder.WriteString(typed.Value)
			case *syntax.DblQuoted:
				appendParts(typed.Parts)
			case *syntax.ParamExp:
				name := ""
				if typed.Param != nil {
					name = typed.Param.Value
				}
				builder.WriteString("$" + name)
				dynamic = true
			default:
				dynamic = true
			}
		}
	}
	appendParts(word.Parts)
	return builder.String(), dynamic
}

func subagentProgramToken(text string) string {
	token := strings.TrimSpace(text)
	token = strings.Trim(token, "\"'`")
	if i := strings.LastIndexAny(token, "/\\"); i >= 0 {
		token = token[i+1:]
	}
	token = strings.ToLower(token)
	for _, suffix := range []string{".exe", ".cmd", ".bat", ".com"} {
		if strings.HasSuffix(token, suffix) {
			return strings.TrimSuffix(token, suffix)
		}
	}
	return token
}

func subagentWrapperConsumesValue(wrapper string, option string) bool {
	if strings.Contains(option, "=") {
		return false
	}
	flags, ok := subagentWrapperValueFlags[wrapper]
	return ok && flags[option]
}

func subagentNumericToken(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func permissionJudgeQGProfile(resolved config.ResolvedConfig) (config.ProviderProfile, bool) {
	if resolved.Provider.IsQGProfile() {
		return resolved.Provider, true
	}
	for _, profile := range resolved.Providers {
		if profile.IsQGProfile() {
			return profile, true
		}
	}
	return config.ProviderProfile{}, false
}
