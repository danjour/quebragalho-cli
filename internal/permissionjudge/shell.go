package permissionjudge

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type ShellRejection string

const (
	ShellRejectParse       ShellRejection = "parse"
	ShellRejectDynamic     ShellRejection = "dynamic"
	ShellRejectInterpreter ShellRejection = "interpreter"
	ShellRejectRedirect    ShellRejection = "redirect"
	ShellRejectProgram     ShellRejection = "program"
	ShellRejectPath        ShellRejection = "path"
	ShellRejectProtected   ShellRejection = "protected"
	ShellRejectCredential  ShellRejection = "credential"
)

type ShellRejectionError struct {
	Kind   ShellRejection
	Detail string
}

func (err *ShellRejectionError) Error() string {
	return fmt.Sprintf("shell command is not literal (%s: %s)", err.Kind, err.Detail)
}

type LiteralShellCommand struct {
	Commands  [][]string
	Redirects []string
}

var interpreterPattern = regexp.MustCompile(`^(python|py|php|ruby|node|nodejs|perl|deno|bun)[\d.]*$`)

var launcherPrograms = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "ksh": true, "dash": true, "fish": true,
	"npx": true, "xargs": true, "env": true, "sudo": true, "doas": true,
	"powershell": true, "pwsh": true, "cmd": true,
	"builtin": true, "eval": true, "source": true, "exec": true, "command": true, "busybox": true,
	"nice": true, "ionice": true, "stdbuf": true, "timeout": true, "watch": true,
	"parallel": true, "nohup": true, "chroot": true, "taskset": true, "time": true,
	"setsid": true, "unshare": true, "nsenter": true, "runuser": true, "su": true,
	"ssh": true, "scp": true, "sftp": true, "docker": true, "podman": true,
	"kubectl": true, "systemd-run": true, "firejail": true, "bwrap": true,
}

func ParseLiteralShell(script string, workspaceRoot string, cwd string) (LiteralShellCommand, error) {
	result := LiteralShellCommand{}
	if strings.TrimSpace(script) == "" {
		return result, &ShellRejectionError{Kind: ShellRejectParse, Detail: "empty command"}
	}
	file, err := syntax.NewParser(syntax.KeepComments(true)).Parse(strings.NewReader(script), "")
	if err != nil {
		return result, &ShellRejectionError{Kind: ShellRejectParse, Detail: "unparseable"}
	}
	ctx, ok := newCommandContext(workspaceRoot, cwd)
	if !ok {
		return result, &ShellRejectionError{Kind: ShellRejectPath, Detail: "workdir fora do workspace"}
	}
	if rel, err := filepath.Rel(ctx.workspaceRoot, ctx.workdir); err == nil && rel != "." {
		slashed := filepath.ToSlash(rel)
		if IsProtectedWorkspacePath(slashed) {
			return result, &ShellRejectionError{Kind: ShellRejectProtected, Detail: slashed}
		}
		if TouchesCredentialPath(slashed) {
			return result, &ShellRejectionError{Kind: ShellRejectCredential, Detail: slashed}
		}
		if hasHiddenSegment(slashed) {
			return result, &ShellRejectionError{Kind: ShellRejectPath, Detail: "segmento oculto em " + slashed}
		}
	}
	if err := walkLiteralShell(file, &result, ctx); err != nil {
		return result, err
	}
	if len(result.Commands) == 0 {
		return result, &ShellRejectionError{Kind: ShellRejectParse, Detail: "no command found"}
	}
	return result, nil
}

func walkLiteralShell(file *syntax.File, result *LiteralShellCommand, ctx commandContext) error {
	var rejection *ShellRejectionError
	syntax.Walk(file, func(node syntax.Node) bool {
		if rejection != nil || node == nil {
			return false
		}
		switch typed := node.(type) {
		case *syntax.File:
			return true
		case *syntax.Stmt:
			if typed.Negated || typed.Background || typed.Coprocess {
				rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "background, negation or coprocess"}
				return false
			}
			return true
		case *syntax.BinaryCmd:
			switch typed.Op {
			case syntax.AndStmt, syntax.OrStmt, syntax.Pipe:
				return true
			}
			rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "operator " + typed.Op.String()}
			return false
		case *syntax.CallExpr:
			if len(typed.Assigns) > 0 {
				rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "variable assignment"}
				return false
			}
			fields, err := literalCallFields(typed)
			if err != nil {
				rejection = err
				return false
			}
			if len(fields) > 0 {
				program := programName(fields[0])
				if launcherPrograms[program] || interpreterPattern.MatchString(program) || program == "." {
					rejection = &ShellRejectionError{Kind: ShellRejectInterpreter, Detail: program}
					return false
				}
				if program == "cd" || program == "pushd" || program == "popd" {
					rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "directory change"}
					return false
				}
				if violation := validateGrammar(fields, ctx); violation != nil {
					rejection = violation
					return false
				}
				result.Commands = append(result.Commands, fields)
			}
			return false
		case *syntax.Redirect:
			target, err := checkLiteralRedirect(typed, ctx)
			if err != nil {
				rejection = err
				return false
			}
			if target != "" {
				result.Redirects = append(result.Redirects, target)
			}
			return true
		case *syntax.Word, *syntax.Lit, *syntax.SglQuoted, *syntax.DblQuoted:
			return true
		case *syntax.Comment:
			rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "comment"}
			return false
		default:
			rejection = &ShellRejectionError{Kind: ShellRejectDynamic, Detail: fmt.Sprintf("construct %T", node)}
			return false
		}
	})
	if rejection != nil {
		return rejection
	}
	return nil
}

func literalCallFields(call *syntax.CallExpr) ([]string, *ShellRejectionError) {
	if len(call.Args) == 0 {
		return nil, nil
	}
	fields := make([]string, 0, len(call.Args))
	for _, word := range call.Args {
		text, err := literalWordValue(word)
		if err != nil {
			return nil, err
		}
		fields = append(fields, text)
	}
	return fields, nil
}

func literalWordValue(word *syntax.Word) (string, *ShellRejectionError) {
	if word == nil || len(word.Parts) != 1 {
		return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "concatenated fragments"}
	}
	switch typed := word.Parts[0].(type) {
	case *syntax.Lit:
		return validateBareLiteral(typed.Value)
	case *syntax.SglQuoted:
		if typed.Dollar {
			return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "dollar quoting"}
		}
		return typed.Value, nil
	case *syntax.DblQuoted:
		if typed.Dollar {
			return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "dollar quoting"}
		}
		var builder strings.Builder
		for _, inner := range typed.Parts {
			lit, ok := inner.(*syntax.Lit)
			if !ok {
				return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "expansion inside quotes"}
			}
			builder.WriteString(lit.Value)
		}
		return unescapeDoubleQuoted(builder.String()), nil
	default:
		return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: fmt.Sprintf("expansion %T", word.Parts[0])}
	}
}

func validateBareLiteral(value string) (string, *ShellRejectionError) {
	if strings.ContainsAny(value, "*?[") {
		return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "glob"}
	}
	if strings.ContainsAny(value, "{}") {
		return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "brace expansion"}
	}
	resolved := unescapeBare(value)
	if strings.HasPrefix(resolved, "~") {
		return "", &ShellRejectionError{Kind: ShellRejectDynamic, Detail: "tilde expansion"}
	}
	return resolved, nil
}

func unescapeBare(value string) string {
	if !strings.ContainsRune(value, '\\') {
		return value
	}
	var builder strings.Builder
	builder.Grow(len(value))
	escaped := false
	for _, r := range value {
		if escaped {
			builder.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		builder.WriteRune(r)
	}
	if escaped {
		builder.WriteRune('\\')
	}
	return builder.String()
}

func unescapeDoubleQuoted(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	escaped := false
	for _, r := range value {
		if escaped {
			switch r {
			case '$', '`', '"', '\\':
				builder.WriteRune(r)
			default:
				builder.WriteRune('\\')
				builder.WriteRune(r)
			}
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		builder.WriteRune(r)
	}
	if escaped {
		builder.WriteRune('\\')
	}
	return builder.String()
}

func programName(word string) string {
	return strings.ToLower(strings.TrimSpace(word))
}

func checkLiteralRedirect(redirect *syntax.Redirect, ctx commandContext) (string, *ShellRejectionError) {
	switch redirect.Op {
	case syntax.DplOut, syntax.DplIn:
		if redirect.Word == nil || isFdDuplicationTarget(rawLiteralText(redirect.Word)) {
			return "", nil
		}
		return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "unsupported fd redirect"}
	case syntax.RdrOut, syntax.AppOut, syntax.RdrIn:
	default:
		return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "redirect operator " + redirect.Op.String()}
	}
	if redirect.Word == nil {
		return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "missing target"}
	}
	target, err := literalWordValue(redirect.Word)
	if err != nil {
		return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "dynamic target"}
	}
	if target == "/dev/null" {
		return "", nil
	}
	if redirect.Op == syntax.RdrOut || redirect.Op == syntax.AppOut {
		return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "redirect para arquivo"}
	}
	if err := checkCanonicalTarget(target, ctx, false); err != nil {
		if err.Kind == ShellRejectPath && err.Detail == "caminho fora do workspace" {
			return "", &ShellRejectionError{Kind: ShellRejectRedirect, Detail: "target outside workspace"}
		}
		return "", err
	}
	return target, nil
}

func resolveSymlinkChain(path string, depth int) string {
	if depth > 32 {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		if target, readErr := os.Readlink(path); readErr == nil {
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(path), target)
			}
			return resolveSymlinkChain(filepath.Clean(target), depth+1)
		}
	}
	parent := filepath.Dir(path)
	if parent == path {
		return filepath.Clean(path)
	}
	return filepath.Join(resolveSymlinkChain(parent, depth+1), filepath.Base(path))
}

func rawLiteralText(word *syntax.Word) string {
	var builder strings.Builder
	for _, part := range word.Parts {
		if lit, ok := part.(*syntax.Lit); ok {
			builder.WriteString(lit.Value)
		}
	}
	return builder.String()
}

func isFdDuplicationTarget(target string) bool {
	if target == "-" {
		return true
	}
	if target == "" {
		return false
	}
	for _, r := range target {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
