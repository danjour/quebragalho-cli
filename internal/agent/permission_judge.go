package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/permissionjudge"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func permissionJudgeShellTool(toolName string) bool {
	return toolName == tools.ExecCommandToolName || toolName == "bash"
}

func permissionJudgeExclusion(request PermissionRequest, options Options) string {
	if request.PermissionMode == PermissionModePlan {
		return "modo plan"
	}
	if request.PermissionMode == PermissionModeSpecDraft {
		return "modo spec-draft"
	}
	if !permissionJudgeShellTool(request.ToolName) {
		if permissionJudgeEditToolName(request.ToolName) {
			return "edição de arquivo"
		}
		return strings.TrimSpace(request.ToolName)
	}
	if request.Risk.Level == sandbox.RiskCritical || request.Block != nil {
		return "risco crítico"
	}
	for _, exclusion := range []struct {
		category string
		reason   string
	}{
		{"destructive", "comando destrutivo"},
		{"piped_installer", "instalador via pipe"},
		{"out_of_workspace", "fora do workspace"},
		{"path_escape", "escape de caminho"},
		{"symlink_traversal", "escape de caminho"},
		{"network", "comando de rede"},
		{"unparseable_command", "comando não parseável"},
	} {
		if sandbox.HasRiskCategory(request.Risk, exclusion.category) {
			return exclusion.reason
		}
	}
	if request.SandboxEscalation || shellCommandRequiresEscalated(request.Args) || shellCommandAdditionalPermissionsRequested(request.Args) {
		return "sandbox escalado"
	}
	if request.Reason == sandbox.ReasonEscalatedSandboxRequired || request.Reason == ReasonShellNeedsUnsandboxed {
		return "sandbox escalado"
	}
	if !permissionjudge.WithinStateLimits(permissionjudge.Input{
		ToolName:      request.ToolName,
		Args:          request.Args,
		Risk:          request.Risk,
		WorkspaceRoot: options.Cwd,
	}) {
		return "entrada grande demais"
	}
	return permissionJudgeShellExclusion(request, options)
}

func permissionJudgeShellExclusion(request PermissionRequest, options Options) string {
	if sandbox.ShellAliasesConflictForTool(request.ToolName, request.Args) {
		return "aliases conflitantes"
	}
	command, _ := sandbox.ShellCommandFromArgsForTool(request.ToolName, request.Args)
	if strings.TrimSpace(command) == "" {
		return "comando ausente"
	}
	if sandbox.IsDestructiveShellCommand(command) {
		return "comando destrutivo"
	}
	if sandbox.IsPipedInstallerCommand(command) {
		return "instalador via pipe"
	}
	if runtime.GOOS == "windows" {
		return "shell no Windows"
	}
	if tty, present := request.Args["tty"]; present {
		if value, ok := tty.(bool); !ok || value {
			return "tty"
		}
	}
	cwd, _ := sandbox.ShellWorkdirFromArgsForTool(request.ToolName, request.Args)
	literal, err := permissionjudge.ParseLiteralShell(command, options.Cwd, cwd)
	if err == nil && permissionJudgeLiteralUsesGit(literal) {
		dir := options.Cwd
		if strings.TrimSpace(cwd) != "" {
			if filepath.IsAbs(cwd) {
				dir = cwd
			} else {
				dir = filepath.Join(options.Cwd, cwd)
			}
		}
		if !gitSupportsEndOfOptions() {
			return "git < 2.30"
		}
		if !gitRepoConfigSafe(dir) {
			return "config local do git insegura"
		}
		if reason := permissionJudgeGitRevsAreCommits(literal, dir); reason != "" {
			return reason
		}
	}
	if err != nil {
		var rejection *permissionjudge.ShellRejectionError
		if errors.As(err, &rejection) {
			switch rejection.Kind {
			case permissionjudge.ShellRejectParse:
				return "comando não parseável"
			case permissionjudge.ShellRejectInterpreter:
				return "interpretador ou lançador"
			case permissionjudge.ShellRejectProgram:
				return strings.TrimSpace(rejection.Detail)
			case permissionjudge.ShellRejectRedirect:
				if rejection.Detail == "target outside workspace" {
					return "redirecionamento para fora do workspace"
				}
				if strings.TrimSpace(rejection.Detail) != "" {
					return strings.TrimSpace(rejection.Detail)
				}
				return "redirecionamento não suportado"
			case permissionjudge.ShellRejectProtected:
				return "arquivo protegido"
			case permissionjudge.ShellRejectCredential:
				return "caminho de credenciais"
			case permissionjudge.ShellRejectPath:
				if strings.TrimSpace(rejection.Detail) != "" {
					return strings.TrimSpace(rejection.Detail)
				}
				return "caminho fora do workspace"
			default:
				return "comando dinâmico"
			}
		}
		return "comando não parseável"
	}
	_ = literal
	return ""
}

func permissionJudgeFailureNote(verdict permissionjudge.Verdict, err error) string {
	model := verdict.Model
	if err != nil {
		var invalid *permissionjudge.InvalidResponseError
		if errors.As(err, &invalid) {
			return "resposta do juiz inválida (" + permissionJudgeInvalidReason(invalid.Kind) + ")"
		}
		return "juiz indisponível (" + permissionJudgeUnavailableReason(err) + ")"
	}
	percent := verdict.Probability * 100
	switch verdict.Choice {
	case "pedir_confirmacao":
		return fmt.Sprintf("juiz pediu confirmação (%s, liberar %.0f%%)", model, percent)
	case "bloquear":
		return fmt.Sprintf("juiz sugeriu bloqueio (%s, liberar %.0f%%)", model, percent)
	default:
		return fmt.Sprintf("juiz sem confiança para liberar (%s, liberar %.0f%%)", model, percent)
	}
}

func permissionJudgeInvalidReason(kind permissionjudge.InvalidKind) string {
	switch kind {
	case permissionjudge.InvalidMissingAnswer:
		return "veredito ausente"
	case permissionjudge.InvalidAnswerType:
		return "tipo inesperado"
	case permissionjudge.InvalidChoice:
		return "escolha fora dos critérios"
	case permissionjudge.InvalidProbabilities:
		return "probabilidades ausentes"
	case permissionjudge.InvalidUsage:
		return "uso inválido"
	case permissionjudge.InvalidModel:
		return "modelo divergente"
	}
	return "formato inesperado"
}

func permissionJudgeUnavailableReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
		return "timeout"
	}
	var apiErr *qgaccount.APIError
	if errors.As(err, &apiErr) {
		return fmt.Sprintf("HTTP %d", apiErr.StatusCode)
	}
	return "erro na chamada"
}

func permissionJudgeDecisionReason(verdict permissionjudge.Verdict) string {
	return fmt.Sprintf("liberado pelo juiz (%s, %.0f%%)", verdict.Model, verdict.Probability*100)
}

func emitPermissionJudgeUsage(options Options, usage Usage) {
	if options.OnUsage == nil || usage.InputTokens+usage.OutputTokens <= 0 {
		return
	}
	options.OnUsage(usage)
}

func permissionJudgeLiteralUsesGit(literal permissionjudge.LiteralShellCommand) bool {
	for _, parsed := range literal.Commands {
		if len(parsed) > 0 && parsed[0] == "git" {
			return true
		}
	}
	return false
}

func permissionJudgeEditToolName(toolName string) bool {
	switch toolName {
	case "write_file", "edit_file", "apply_patch":
		return true
	}
	return false
}

func permissionJudgeGitRevsAreCommits(literal permissionjudge.LiteralShellCommand, dir string) string {
	for _, parsed := range literal.Commands {
		if len(parsed) < 2 || parsed[0] != "git" {
			continue
		}
		sub := parsed[1]
		if sub != "diff" && sub != "show" && sub != "log" {
			continue
		}
		for _, rev := range permissionJudgeGitRevArgs(parsed[2:]) {
			if !gitRevResolvesToCommit(dir, rev) {
				return "revisão não é commit"
			}
		}
	}
	return ""
}

func permissionJudgeGitRevArgs(args []string) []string {
	revs := []string{}
	skipNext := false
	for _, arg := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if arg == "--" {
			break
		}
		if arg == "-n" || arg == "--max-count" {
			skipNext = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		revs = append(revs, arg)
	}
	return revs
}

func gitRevResolvesToCommit(dir string, rev string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitConfigCheckTimeout)
	defer cancel()
	out, err := runGitReadOnlyCommand(ctx, dir, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return false
	}
	return len(strings.TrimSpace(string(out))) == 40
}

var gitVersionCache struct {
	sync.Once
	major, minor int
	err          error
}

func gitSupportsEndOfOptions() bool {
	gitVersionCache.Do(func() {
		gitVersionCache.major, gitVersionCache.minor, gitVersionCache.err = detectGitVersion()
	})
	if gitVersionCache.err != nil {
		return false
	}
	return gitVersionAtLeast(gitVersionCache.major, gitVersionCache.minor, 2, 30)
}

func detectGitVersion() (int, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitConfigCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "version")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, err
	}
	return parseGitVersion(string(out))
}

func gitVersionAtLeast(major int, minor int, wantMajor int, wantMinor int) bool {
	return major > wantMajor || (major == wantMajor && minor >= wantMinor)
}

func parseGitVersion(output string) (int, int, error) {
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) < 3 {
		return 0, 0, fmt.Errorf("unexpected git version output %q", output)
	}
	parts := strings.Split(fields[2], ".")
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("unexpected git version number %q", fields[2])
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}
	return major, minor, nil
}
