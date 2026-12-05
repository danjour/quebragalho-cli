package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qggit"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/selfverify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testrunner"
	"github.com/quebragalho-dev/quebragalho-cli/internal/verify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

type worktreeCommandOptions struct {
	json    bool
	name    string
	baseDir string
	cwd     string
}

type verifyCommandOptions struct {
	json      bool
	cwd       string
	only      []string
	timeoutMS int
	attempts  int
}

type changesCommandOptions struct {
	json         bool
	cwd          string
	baseRef      string
	message      string
	hasMessage   bool
	dryRun       bool
	maxDiffBytes int
	remote       string
	force        bool
	title        string
	body         string
	fill         bool
	draft        bool
	yes          bool
	auto         bool
}

func runWorktrees(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command := "prepare"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if command == "help" {
		if err := writeWorktreesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if command == "release" {
		return runWorktreesRelease(args, stdout, stderr, deps)
	}
	if command != "prepare" {
		return writeExecUsageError(stderr, fmt.Sprintf("comando worktrees desconhecido %q", command))
	}
	options, help, err := parseWorktreeCommandArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeWorktreesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	result, err := deps.prepareWorktree(context.Background(), worktrees.Options{
		Cwd:     workspaceRoot,
		Name:    options.name,
		BaseDir: options.baseDir,
		Now:     deps.now,
	})
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	safeResult := redactWorktreeResult(result)
	if options.json {
		if err := writePrettyJSON(stdout, safeResult); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatWorktreeResult(safeResult)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runWorktreesRelease(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	var path string
	var cwdFlag string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			if err := writeWorktreesHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case arg == "-C" || arg == "--cwd":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return writeExecUsageError(stderr, err.Error())
			}
			cwdFlag = value
			index = next
		case strings.HasPrefix(arg, "--cwd="):
			cwdFlag = strings.TrimSpace(strings.TrimPrefix(arg, "--cwd="))
		case strings.HasPrefix(arg, "-"):
			return writeExecUsageError(stderr, fmt.Sprintf("flag desconhecida em worktrees release: %q", arg))
		default:
			if path != "" {
				return writeExecUsageError(stderr, "caminho da worktree informado mais de uma vez")
			}
			path = arg
		}
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return writeExecUsageError(stderr, "worktrees release precisa do caminho da worktree")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return writeExecUsageError(stderr, redactCLIString(err.Error()))
	}
	releaseOptions := worktrees.Options{}
	if cwdFlag != "" {
		workspaceRoot, err := resolveWorkspaceRoot(cwdFlag, deps)
		if err != nil {
			return writeExecUsageError(stderr, redactCLIString(err.Error()))
		}
		releaseOptions.Cwd = workspaceRoot
	} else if workspaceRoot, rootErr := resolveWorkspaceRoot("", deps); rootErr == nil {
		releaseOptions.Cwd = workspaceRoot
	}
	if err := deps.releaseWorktree(context.Background(), releaseOptions, absPath); err != nil {
		return writeExecUsageError(stderr, redactCLIString(err.Error()))
	}
	if _, err := fmt.Fprintf(stdout, "worktree liberada: %s\n", redactCLIString(absPath)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runVerifyCommand(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseVerifyCommandArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeVerifyHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	plan, err := deps.detectVerifyPlan(workspaceRoot)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if options.attempts > 1 {
		loopReport := deps.runSelfVerify(context.Background(), plan, selfverify.Options{
			RunOptions: verify.RunOptions{
				Only:      options.only,
				TimeoutMS: options.timeoutMS,
				Now:       deps.now,
			},
			MaxAttempts: options.attempts,
		})
		safeLoopReport := redactVerifyLoopReport(loopReport)
		if options.json {
			if err := writePrettyJSON(stdout, selfverify.SnapshotFromReport(safeLoopReport)); err != nil {
				return exitCrash
			}
		} else if _, err := fmt.Fprintln(stdout, formatVerifyLoopReport(safeLoopReport)); err != nil {
			return exitCrash
		}
		if !loopReport.OK {
			return exitProvider
		}
		return exitSuccess
	}
	report := deps.runVerify(context.Background(), plan, verify.RunOptions{
		Only:      options.only,
		TimeoutMS: options.timeoutMS,
		Now:       deps.now,
	})
	safeReport := redactVerifyReport(report)
	if options.json {
		if err := writePrettyJSON(stdout, verify.SnapshotFromReport(safeReport)); err != nil {
			return exitCrash
		}
	} else if _, err := fmt.Fprintln(stdout, formatVerifyReport(safeReport)); err != nil {
		return exitCrash
	}
	if !report.OK {
		return exitProvider
	}
	return exitSuccess
}

func runChanges(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command := "inspect"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if command == "help" {
		if err := writeChangesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	options, help, err := parseChangesArgs(args, command)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeChangesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	switch command {
	case "inspect", "status":
		summary, err := deps.inspectChanges(context.Background(), qggit.InspectOptions{
			Cwd:          workspaceRoot,
			BaseRef:      options.baseRef,
			MaxDiffBytes: options.maxDiffBytes,
		})
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
		safeSummary := redactChangeSummary(summary)
		if options.json {
			if err := writePrettyJSON(stdout, qggit.SnapshotFromSummary(safeSummary)); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if _, err := fmt.Fprintln(stdout, formatChangeSummary(safeSummary)); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "commit":
		var message string
		if options.auto {
			summary, err := deps.inspectChanges(context.Background(), qggit.InspectOptions{
				Cwd:          workspaceRoot,
				MaxDiffBytes: options.maxDiffBytes,
			})
			if err != nil {
				return writeExecUsageError(stderr, fmt.Sprintf("Não foi possível inspecionar as alterações. Detalhe: %v", err))
			}
			if summary.Clean {
				return writeExecUsageError(stderr, "nada para commitar")
			}

			resolved, err := deps.resolveConfig(workspaceRoot, config.Overrides{})
			if err != nil {
				return writeExecUsageError(stderr, fmt.Sprintf("Não foi possível carregar a configuração. Detalhe: %v", err))
			}
			if !config.HasProviderProfile(resolved.Provider) {
				return writeExecUsageError(stderr, "nenhum provedor configurado para gerar a mensagem de commit")
			}
			provider, err := deps.newProvider(resolved.Provider)
			if err != nil {
				return writeExecUsageError(stderr, fmt.Sprintf("Não foi possível criar o provedor. Detalhe: %v", err))
			}

			if !options.json {
				if _, err := fmt.Fprintln(stdout, "Gerando mensagem de commit..."); err != nil {
					return exitCrash
				}
			}

			safeSummary := redactChangeSummary(summary)
			genCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			msg, err := generateAutoCommitMessage(genCtx, provider, resolved.Provider.Model, safeSummary)
			if err != nil {
				return writeExecUsageError(stderr, fmt.Sprintf("Não foi possível gerar a mensagem de commit. Detalhe: %v", err))
			}
			message = msg
		} else {
			message = options.message
		}

		result, err := deps.commitChanges(context.Background(), qggit.CommitOptions{
			Cwd:          workspaceRoot,
			Message:      message,
			DryRun:       options.dryRun,
			MaxDiffBytes: options.maxDiffBytes,
		})
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
		safeResult := redactCommitResult(result)
		if options.json {
			if err := writePrettyJSON(stdout, safeResult); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if _, err := fmt.Fprintln(stdout, formatCommitResult(safeResult)); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "push":
		return runChangesPush(args, stdout, stderr, deps)
	case "pr", "pull-request":
		return runChangesPR(args, stdout, stderr, deps)
	default:
		return writeExecUsageError(stderr, fmt.Sprintf("comando changes desconhecido %q", command))
	}
}

func parseWorktreeCommandArgs(args []string) (worktreeCommandOptions, bool, error) {
	options := worktreeCommandOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "--name":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			if err := setWorktreeName(&options, value); err != nil {
				return options, false, err
			}
			index = next
		case strings.HasPrefix(arg, "--name="):
			if err := setWorktreeName(&options, strings.TrimPrefix(arg, "--name=")); err != nil {
				return options, false, err
			}
		case arg == "--dir":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.baseDir = value
			index = next
		case strings.HasPrefix(arg, "--dir="):
			options.baseDir = strings.TrimSpace(strings.TrimPrefix(arg, "--dir="))
		case arg == "-C" || arg == "--cwd":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.cwd = value
			index = next
		case strings.HasPrefix(arg, "--cwd="):
			options.cwd = strings.TrimSpace(strings.TrimPrefix(arg, "--cwd="))
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("flag worktrees desconhecida %q", arg)}
		default:
			if err := setWorktreeName(&options, arg); err != nil {
				return options, false, err
			}
		}
	}
	return options, false, nil
}

func setWorktreeName(options *worktreeCommandOptions, value string) error {
	name := strings.TrimSpace(value)
	if name == "" {
		return nil
	}
	if options.name != "" {
		return execUsageError{"nome da worktree informado mais de uma vez"}
	}
	options.name = name
	return nil
}

func parseVerifyCommandArgs(args []string) (verifyCommandOptions, bool, error) {
	options := verifyCommandOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "-C" || arg == "--cwd":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.cwd = value
			index = next
		case strings.HasPrefix(arg, "--cwd="):
			options.cwd = strings.TrimSpace(strings.TrimPrefix(arg, "--cwd="))
		case arg == "--only":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.only = append(options.only, parseToolList(value)...)
			index = next
		case strings.HasPrefix(arg, "--only="):
			options.only = append(options.only, parseToolList(strings.TrimSpace(strings.TrimPrefix(arg, "--only=")))...)
		case arg == "--timeout-ms":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			timeoutMS, err := parsePositiveIntFlag("--timeout-ms", value)
			if err != nil {
				return options, false, err
			}
			options.timeoutMS = timeoutMS
			index = next
		case strings.HasPrefix(arg, "--timeout-ms="):
			timeoutMS, err := parsePositiveIntFlag("--timeout-ms", strings.TrimSpace(strings.TrimPrefix(arg, "--timeout-ms=")))
			if err != nil {
				return options, false, err
			}
			options.timeoutMS = timeoutMS
		case arg == "--attempts":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			attempts, err := parsePositiveIntFlag("--attempts", value)
			if err != nil {
				return options, false, err
			}
			options.attempts = attempts
			index = next
		case strings.HasPrefix(arg, "--attempts="):
			attempts, err := parsePositiveIntFlag("--attempts", strings.TrimSpace(strings.TrimPrefix(arg, "--attempts=")))
			if err != nil {
				return options, false, err
			}
			options.attempts = attempts
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("flag verify desconhecida %q", arg)}
		default:
			return options, false, execUsageError{fmt.Sprintf("argumento verify inesperado %q", arg)}
		}
	}
	return options, false, nil
}

func parseChangesArgs(args []string, command string) (changesCommandOptions, bool, error) {
	options := changesCommandOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "--dry-run":
			options.dryRun = true
		case arg == "-C" || arg == "--cwd":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.cwd = value
			index = next
		case strings.HasPrefix(arg, "--cwd="):
			options.cwd = strings.TrimSpace(strings.TrimPrefix(arg, "--cwd="))
		case arg == "--base":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.baseRef = strings.TrimSpace(value)
			index = next
		case strings.HasPrefix(arg, "--base="):
			v := strings.TrimSpace(strings.TrimPrefix(arg, "--base="))
			if v == "" || flagValueLooksLikeOption(v) {
				return options, false, execUsageError{"--base precisa de um valor"}
			}
			options.baseRef = v
		case arg == "-m" || arg == "--message":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.message = value
			options.hasMessage = true
			index = next
		case strings.HasPrefix(arg, "--message="):
			options.message = strings.TrimSpace(strings.TrimPrefix(arg, "--message="))
			options.hasMessage = true
		case arg == "--diff-bytes":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			maxDiffBytes, err := parsePositiveIntFlag("--diff-bytes", value)
			if err != nil {
				return options, false, err
			}
			options.maxDiffBytes = maxDiffBytes
			index = next
		case strings.HasPrefix(arg, "--diff-bytes="):
			maxDiffBytes, err := parsePositiveIntFlag("--diff-bytes", strings.TrimSpace(strings.TrimPrefix(arg, "--diff-bytes=")))
			if err != nil {
				return options, false, err
			}
			options.maxDiffBytes = maxDiffBytes
		case arg == "--remote":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.remote = strings.TrimSpace(value)
			index = next
		case strings.HasPrefix(arg, "--remote="):
			options.remote = strings.TrimSpace(strings.TrimPrefix(arg, "--remote="))
		case arg == "--force":
			options.force = true
		case arg == "--title":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.title = value
			index = next
		case strings.HasPrefix(arg, "--title="):
			options.title = strings.TrimPrefix(arg, "--title=")
		case arg == "--body":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.body = value
			index = next
		case strings.HasPrefix(arg, "--body="):
			options.body = strings.TrimPrefix(arg, "--body=")
		case arg == "--fill":
			options.fill = true
		case arg == "--draft":
			options.draft = true
		case arg == "--yes":
			options.yes = true
		case arg == "-a" || arg == "--auto":
			options.auto = true
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("flag changes desconhecida %q", arg)}
		default:
			return options, false, execUsageError{fmt.Sprintf("argumento changes inesperado %q", arg)}
		}
	}
	if command != "commit" && options.hasMessage {
		return options, false, execUsageError{"--message só vale para `qg changes commit`"}
	}
	if command == "commit" && options.hasMessage && options.auto {
		return options, false, execUsageError{"não dá para usar --message e --auto juntos"}
	}
	if command != "commit" && command != "push" && options.dryRun {
		return options, false, execUsageError{"--dry-run só vale para commit ou push"}
	}
	if command != "commit" && command != "push" && command != "pr" && options.auto {
		return options, false, execUsageError{"--auto só vale para commit, push ou pr"}
	}
	if command != "inspect" && options.baseRef != "" {
		return options, false, execUsageError{"--base só vale para `qg changes inspect`"}
	}
	if command != "push" && command != "pr" && (options.remote != "" || options.force) {
		return options, false, execUsageError{"--remote e --force só valem para push ou pr"}
	}
	if command != "pr" && (options.title != "" || options.body != "" || options.fill || options.draft) {
		return options, false, execUsageError{"--title, --body, --fill e --draft só valem para `qg changes pr`"}
	}
	if command != "push" && command != "pr" && options.yes {
		return options, false, execUsageError{"--yes só vale para push ou pr"}
	}
	return options, false, nil
}

func parsePositiveIntFlag(flag string, value string) (int, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, execUsageError{flag + " precisa de um valor"}
	}
	number, err := strconv.Atoi(trimmed)
	if err != nil || number <= 0 {
		return 0, execUsageError{fmt.Sprintf("%s %q inválido: use um inteiro positivo.", flag, value)}
	}
	return number, nil
}

func redactWorktreeResult(result worktrees.Result) worktrees.Result {
	result.Name = redactCLIString(result.Name)
	result.Path = redactCLIString(result.Path)
	result.RepoRoot = redactCLIString(result.RepoRoot)
	result.SourceBranch = redactCLIString(result.SourceBranch)
	result.SourceCommit = redactCLIString(result.SourceCommit)
	return result
}

func redactVerifyReport(report verify.Report) verify.Report {
	report.Root = redactCLIString(report.Root)
	report.Results = append([]verify.Result{}, report.Results...)
	for index := range report.Results {
		report.Results[index].Stdout = redactCLIString(report.Results[index].Stdout)
		report.Results[index].Stderr = redactCLIString(report.Results[index].Stderr)
		report.Results[index].Error = redactCLIString(report.Results[index].Error)
		if report.Results[index].OutputSummary != nil {
			summary := *report.Results[index].OutputSummary
			summary.Lines = append([]string{}, summary.Lines...)
			for lineIndex := range summary.Lines {
				summary.Lines[lineIndex] = redactCLIString(summary.Lines[lineIndex])
			}
			report.Results[index].OutputSummary = &summary
		}
		if report.Results[index].TestSummary != nil {
			summary := *report.Results[index].TestSummary
			summary.Failures = append([]testrunner.Failure{}, summary.Failures...)
			for failureIndex := range summary.Failures {
				summary.Failures[failureIndex].Name = redactCLIString(summary.Failures[failureIndex].Name)
				summary.Failures[failureIndex].File = redactCLIString(summary.Failures[failureIndex].File)
				summary.Failures[failureIndex].Message = redactCLIString(summary.Failures[failureIndex].Message)
			}
			report.Results[index].TestSummary = &summary
		}
	}
	return report
}

func redactVerifyLoopReport(report selfverify.Report) selfverify.Report {
	report.Root = redactCLIString(report.Root)
	report.Error = redactCLIString(report.Error)
	for index := range report.Attempts {
		report.Attempts[index].Report = redactVerifyReport(report.Attempts[index].Report)
		if report.Attempts[index].Remediation != nil {
			remediation := *report.Attempts[index].Remediation
			remediation.StartedAt = redactCLIString(remediation.StartedAt)
			remediation.EndedAt = redactCLIString(remediation.EndedAt)
			remediation.Message = redactCLIString(remediation.Message)
			remediation.Error = redactCLIString(remediation.Error)
			report.Attempts[index].Remediation = &remediation
		}
	}
	return report
}

func redactChangeSummary(summary qggit.ChangeSummary) qggit.ChangeSummary {
	summary.Root = redactCLIString(summary.Root)
	summary.Base = redactCLIString(summary.Base)
	summary.Branch = redactCLIString(summary.Branch)
	summary.Commit = redactCLIString(summary.Commit)
	summary.DiffStat = redactCLIString(summary.DiffStat)
	summary.Diff = redactCLIString(summary.Diff)
	for index := range summary.Files {
		summary.Files[index].Path = redactCLIString(summary.Files[index].Path)
		summary.Files[index].Status = redactCLIString(summary.Files[index].Status)
	}
	return summary
}

func redactCommitResult(result qggit.CommitResult) qggit.CommitResult {
	result.Root = redactCLIString(result.Root)
	result.Message = redactCLIString(result.Message)
	result.CommitHash = redactCLIString(result.CommitHash)
	result.Before = redactChangeSummary(result.Before)
	return result
}

func redactCLIString(value string) string {
	return redaction.RedactString(value, redaction.Options{})
}

func formatWorktreeResult(result worktrees.Result) string {
	lines := []string{
		"Worktree QG pronta",
		"nome: " + result.Name,
		"caminho: " + result.Path,
		"repositório: " + result.RepoRoot,
	}
	if result.SourceBranch != "" {
		lines = append(lines, "branch: "+result.SourceBranch)
	}
	if result.SourceCommit != "" {
		lines = append(lines, "commit: "+result.SourceCommit)
	}
	if result.Reused {
		lines = append(lines, "reutilizada: sim")
	}
	return strings.Join(lines, "\n")
}

func verifyStatusDisplay(status verify.Status) string {
	switch status {
	case verify.StatusPass:
		return "aprovado"
	case verify.StatusFail:
		return "reprovado"
	case verify.StatusError:
		return "erro"
	default:
		return string(status)
	}
}

func formatVerifyReport(report verify.Report) string {
	lines := []string{
		"Verificação QG",
		"raiz: " + report.Root,
		fmt.Sprintf("resumo: total: %d, aprovados: %d, reprovados: %d, com erro: %d", report.Summary.Total, report.Summary.Passed, report.Summary.Failed, report.Summary.Errors),
	}
	if len(report.Results) == 0 {
		lines = append(lines, "  (nenhuma verificação encontrada)")
		return strings.Join(lines, "\n")
	}
	for _, result := range report.Results {
		lines = append(lines, fmt.Sprintf("  [%s] %s - %s", verifyStatusDisplay(result.Status), result.ID, strings.Join(result.Command, " ")))
		if result.TestSummary != nil {
			lines = append(lines, formatVerifyTestSummary(result.TestSummary))
			for _, failure := range result.TestSummary.Failures {
				if failure.Name == "" {
					continue
				}
				detail := failure.Name
				if failure.File != "" {
					detail += " em " + failure.File
				}
				lines = append(lines, "    falha: "+detail)
			}
		}
		if result.Error != "" {
			lines = append(lines, "    erro: "+result.Error)
		}
	}
	return strings.Join(lines, "\n")
}

func formatVerifyTestSummary(summary *testrunner.Summary) string {
	line := fmt.Sprintf("    testes: total: %d, aprovados: %d, reprovados: %d", summary.Total, summary.Passed, summary.Failed)
	if summary.Skipped > 0 {
		line += fmt.Sprintf(", %d ignorados", summary.Skipped)
	}
	return line
}

func formatVerifyLoopReport(report selfverify.Report) string {
	lines := []string{
		"Autoverificação QG",
	}
	if report.Root != "" {
		lines = append(lines, "raiz: "+report.Root)
	}
	lines = append(lines,
		fmt.Sprintf("tentativas: %d", len(report.Attempts)),
		"parada: "+string(report.StopReason),
		fmt.Sprintf("resumo: total: %d, aprovados: %d, reprovados: %d, com erro: %d", report.Summary.Total, report.Summary.Passed, report.Summary.Failed, report.Summary.Errors),
	)
	for _, attempt := range report.Attempts {
		status := "falhou"
		if attempt.Report.OK {
			status = "passou"
		}
		lines = append(lines, fmt.Sprintf("  tentativa %d: %s", attempt.Number, status))
		if attempt.Remediation != nil {
			lines = append(lines, "    correção: "+formatRemediation(*attempt.Remediation))
		}
	}
	if report.Error != "" {
		lines = append(lines, "erro: "+report.Error)
	}
	return strings.Join(lines, "\n")
}

func formatRemediation(remediation selfverify.Remediation) string {
	status := "não aplicada"
	if remediation.Applied {
		status = "aplicada"
	}
	details := []string{status}
	if remediation.Message != "" {
		details = append(details, remediation.Message)
	}
	if remediation.Error != "" {
		details = append(details, "erro: "+remediation.Error)
	}
	return strings.Join(details, " - ")
}

func formatChangeSummary(summary qggit.ChangeSummary) string {
	lines := []string{
		"Alterações QG",
		"raiz: " + summary.Root,
		fmt.Sprintf("arquivos: %d alterados", len(summary.Files)),
	}
	if summary.Branch != "" {
		lines = append(lines, "branch: "+summary.Branch)
	}
	if summary.Base != "" {
		lines = append(lines, "base: "+summary.Base)
	}
	if summary.Commit != "" {
		lines = append(lines, "commit: "+summary.Commit)
	}
	if summary.Clean {
		lines = append(lines, "limpo: true")
		return strings.Join(lines, "\n")
	}
	for _, file := range summary.Files {
		lines = append(lines, fmt.Sprintf("  [%s] %s", file.Status, file.Path))
	}
	return strings.Join(lines, "\n")
}

func formatCommitResult(result qggit.CommitResult) string {
	lines := []string{
		"Commit de alterações QG",
		"raiz: " + result.Root,
		"mensagem: " + result.Message,
		fmt.Sprintf("dry-run: %t", result.DryRun),
		fmt.Sprintf("efetivado: %t", result.Committed),
		fmt.Sprintf("arquivos: %d alterados", len(result.Before.Files)),
	}
	if result.CommitHash != "" {
		lines = append(lines, "commit: "+result.CommitHash)
	}
	return strings.Join(lines, "\n")
}

func writeWorktreesHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg worktrees prepare [flags] [name]
  qg worktrees release [flags] <path>

Prepara uma worktree git isolada para uma tarefa do QG.

prepare trava a worktree que cria para a limpeza automática do QG nunca
removê-la durante o uso. release destrava uma worktree criada pelo prepare,
quando você termina, para a limpeza poder recuperá-la se ficar obsoleta.
Se a pasta da worktree foi apagada à mão, rode release com -C apontando
para o repositório de origem para limpar o lock órfão.

Opções do prepare:
      --name <name>       Nome da worktree (padrão: tarefa com timestamp)
      --dir <path>        Pasta base das worktrees do QG
  -C, --cwd <path>        Pasta do repositório de origem
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda

Opções do release:
  -C, --cwd <path>        Pasta do repositório de origem; necessária quando a
                          pasta da worktree já foi apagada e você
                          não está dentro do repositório de origem
  -h, --help              Mostra esta ajuda
`)
	return err
}

func writeVerifyHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg verify [flags]

Detecta e executa verificações locais da pasta de trabalho.

Opções:
  -C, --cwd <path>        Pasta de trabalho
      --only <ids>        Executa só verificações com ids correspondentes
      --timeout-ms <n>    Timeout por verificação em milissegundos
      --attempts <n>      Executa um loop limitado de autoverificação
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`)
	return err
}

func writeChangesHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg changes inspect [flags]
  qg changes commit [flags]
  qg changes push [flags]
  qg changes pr [flags]

Inspeciona mudanças git locais, faz commit e push, e cria pull requests.

Opções:
  -C, --cwd <path>        Pasta de trabalho
      --base <ref>        Compara com <ref>...HEAD em vez da árvore de trabalho
      --diff-bytes <n>    Máximo de bytes de diff incluídos
  -m, --message <text>    Mensagem de commit para `+"`qg changes commit`"+`
      --dry-run           Prévia do commit/push sem alterar o git
      --remote <name>     Remoto do push (padrão: upstream ou origin)
      --force             Usa force-with-lease no push
      --title <text>      Título do PR
      --body <text>       Corpo do PR
      --fill              Preenche título e corpo do PR pelos commits
      --draft             Cria o PR como rascunho
      --yes               Confirma o push para uma branch padrão/protegida
  -a, --auto              Usa o LLM: commit gera a mensagem, push/pr nomeiam
                          a branch autocriada (envia o diff ao provedor)
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`)
	return err
}

func runChangesPush(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseChangesArgs(args, "push")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeChangesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	branch, remote, created, err := ensureFeatureBranch(ctx, stdout, workspaceRoot, options.remote, featureBranchOptions{
		JSONMode:           options.json,
		AllowDefaultBranch: options.yes,
		DryRun:             options.dryRun,
		AutoNaming:         options.auto,
		MaxDiffBytes:       options.maxDiffBytes,
	}, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	result, err := deps.pushChanges(context.Background(), qggit.PushOptions{
		Cwd:                    workspaceRoot,
		Remote:                 envstr.FirstNonEmpty(options.remote, remote),
		Branch:                 branch,
		Force:                  options.force,
		DryRun:                 options.dryRun,
		RequireNewRemoteBranch: created,
		AllowPushDefaultBranch: options.yes,
	})
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	if options.json {
		if err := writePrettyJSON(stdout, result); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	dryRunStr := ""
	if options.dryRun {
		dryRunStr = " (simulação)"
	}
	if _, err := fmt.Fprintf(stdout, "Branch %s enviada para %s%s\n", result.Branch, result.Remote, dryRunStr); err != nil {
		return exitCrash
	}
	if result.Output != "" {
		if _, err := fmt.Fprintln(stdout, result.Output); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func runChangesPR(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseChangesArgs(args, "pr")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeChangesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if !options.fill && options.title == "" {
		return writeExecUsageError(stderr, "informe --fill ou --title para rodar sem interação")
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	branch, remote, created, err := ensureFeatureBranch(ctx, stdout, workspaceRoot, options.remote, featureBranchOptions{
		JSONMode:           options.json,
		AllowDefaultBranch: options.yes,
		DryRun:             false,
		AutoNaming:         options.auto,
		MaxDiffBytes:       options.maxDiffBytes,
	}, deps)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	targetRemote := strings.TrimSpace(options.remote)
	if targetRemote == "" {
		targetRemote = remote
	}
	if targetRemote == "" {
		currentBranch := ""
		if deps.currentGitBranch != nil {
			currentBranch = deps.currentGitBranch(context.Background(), workspaceRoot)
		}
		if deps.branchUpstreamRemote != nil && currentBranch != "" {
			targetRemote = deps.branchUpstreamRemote(context.Background(), workspaceRoot, currentBranch)
		}
		if targetRemote == "" {
			targetRemote = "origin"
		}
	}

	if deps.isUnbornRemote != nil {
		if unborn, unbornErr := deps.isUnbornRemote(context.Background(), workspaceRoot, targetRemote); unbornErr == nil && unborn {
			return writeExecUsageError(stderr, fmt.Sprintf("não é possível abrir pull request no remoto %s, que ainda está vazio; envie primeiro a branch padrão", targetRemote))
		}
	}

	if !options.json {
		if _, err := fmt.Fprintln(stdout, "Enviando a branch atual para definir o upstream..."); err != nil {
			return exitCrash
		}
	}
	pushResult, err := deps.pushChanges(context.Background(), qggit.PushOptions{
		Cwd:                    workspaceRoot,
		Remote:                 envstr.FirstNonEmpty(options.remote, remote),
		Branch:                 branch,
		Force:                  options.force,
		RequireNewRemoteBranch: created,
		AllowPushDefaultBranch: options.yes,
	})
	if err != nil {
		return writeExecUsageError(stderr, fmt.Sprintf("Não foi possível enviar automaticamente. Detalhe: %v", err))
	}
	if !options.json {
		if _, err := fmt.Fprintf(stdout, "Branch %s enviada para %s\n", pushResult.Branch, pushResult.Remote); err != nil {
			return exitCrash
		}
	}

	prResult, err := deps.createPR(context.Background(), qggit.PROptions{
		Cwd:   workspaceRoot,
		Fill:  options.fill,
		Draft: options.draft,
		Title: options.title,
		Body:  options.body,
	})
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}

	if options.json {
		type prJSONResult struct {
			Branch string `json:"branch"`
			Remote string `json:"remote"`
			Output string `json:"output"`
		}
		res := prJSONResult{
			Branch: pushResult.Branch,
			Remote: pushResult.Remote,
			Output: strings.TrimSpace(prResult.Output),
		}
		if err := writePrettyJSON(stdout, res); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	if _, err := fmt.Fprintln(stdout, strings.TrimSpace(prResult.Output)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func generateAutoCommitMessage(ctx context.Context, provider qgruntime.Provider, model string, summary qggit.ChangeSummary) (string, error) {
	var promptBuilder strings.Builder
	promptBuilder.WriteString("Analyze the following git diff and generate a concise, conventional commit message.\n")
	promptBuilder.WriteString("The commit message subject line must be 72 characters or fewer, starting with a conventional commit type (e.g., feat, fix, docs, style, refactor, test, chore) followed by a colon and space, and a lowercase description.\n")
	promptBuilder.WriteString("You may optionally include a blank line and a bulleted list of changes for the body if there are multiple files or complex changes.\n")
	promptBuilder.WriteString("Output ONLY the raw commit message text. Do not wrap the message in markdown code block fence, do not include quotes or any introduction/explanation.\n\n")
	promptBuilder.WriteString("Git Diff:\n")
	promptBuilder.WriteString(summary.Diff)

	request := qgruntime.CompletionRequest{
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleUser, Content: promptBuilder.String()},
		},
	}
	stream, err := provider.StreamCompletion(ctx, request)
	if err != nil {
		return "", err
	}
	collected := qgruntime.CollectStream(ctx, stream)
	if collected.Error != "" {
		return "", fmt.Errorf("%s", collected.Error)
	}

	msg := strings.TrimSpace(collected.Text)
	if strings.HasPrefix(msg, "```") {
		if idx := strings.Index(msg, "\n"); idx != -1 {
			msg = msg[idx+1:]
		}
	}
	msg = strings.TrimSuffix(msg, "```")
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "", fmt.Errorf("o provedor retornou uma mensagem de commit vazia")
	}
	return msg, nil
}

type featureBranchOptions struct {
	JSONMode           bool
	AllowDefaultBranch bool
	DryRun             bool
	AutoNaming         bool
	MaxDiffBytes       int
}

type branchPushPlan struct {
	ShouldBranch           bool
	CurrentBranch          string
	PushRemote             string
	RequireNewRemoteBranch bool
	TrackingRemote         string
	TrackingBranch         string
	RestoreTip             string
	PublishabilityBase     string
	Summary                qggit.ChangeSummary
	Slug                   string
}

func resolveBranchPushPlan(ctx context.Context, stdout io.Writer, workspaceRoot string, requestedRemote string, opts featureBranchOptions, deps appDeps) (branchPushPlan, error) {
	if opts.AllowDefaultBranch || opts.DryRun {
		return branchPushPlan{
			ShouldBranch:           false,
			PushRemote:             strings.TrimSpace(requestedRemote),
			RequireNewRemoteBranch: false,
		}, nil
	}

	if deps.isDefaultBranch == nil {
		return branchPushPlan{}, fmt.Errorf("isDefaultBranch dependency missing")
	}
	isDefault, currentBranch, remote, err := deps.isDefaultBranch(ctx, qggit.DefaultBranchOptions{Cwd: workspaceRoot, Remote: requestedRemote})
	if err != nil {
		return branchPushPlan{}, err
	}
	if !isDefault {
		if deps.remoteHasBranch == nil {
			return branchPushPlan{
				ShouldBranch:           false,
				CurrentBranch:          currentBranch,
				PushRemote:             remote,
				RequireNewRemoteBranch: true,
			}, nil
		}
		targetRemote := envstr.FirstNonEmpty(requestedRemote, remote)
		exists, existsErr := deps.remoteHasBranch(ctx, workspaceRoot, targetRemote, currentBranch)
		if existsErr != nil {
			return branchPushPlan{}, fmt.Errorf("não foi possível verificar se %s já existe no remoto %s: %w", currentBranch, targetRemote, existsErr)
		}
		return branchPushPlan{
			ShouldBranch:           false,
			CurrentBranch:          currentBranch,
			PushRemote:             remote,
			RequireNewRemoteBranch: !exists,
		}, nil
	}

	workingTree, err := deps.inspectChanges(ctx, qggit.InspectOptions{Cwd: workspaceRoot})
	if err != nil {
		return branchPushPlan{}, fmt.Errorf("falha ao inspecionar a árvore de trabalho: %w", err)
	}
	if !workingTree.Clean {
		return branchPushPlan{}, fmt.Errorf("há mudanças sem commit; faça commit ou stash antes de publicar a partir da branch padrão")
	}

	trackingRemote := remote
	trackingBranch := currentBranch
	if deps.branchUpstreamRemoteAndMerge != nil {
		if r, m := deps.branchUpstreamRemoteAndMerge(ctx, workspaceRoot, currentBranch); r != "" && m != "" {
			trackingRemote = r
			trackingBranch = m
		}
	}

	var fetchErr error
	if deps.refreshTrackingRef != nil {
		fetchErr = deps.refreshTrackingRef(ctx, workspaceRoot, trackingRemote, trackingBranch)
	}

	pushRemote := envstr.FirstNonEmpty(requestedRemote, remote)
	if deps.isUnbornRemote != nil {
		if unbornDest, unbornDestErr := deps.isUnbornRemote(ctx, workspaceRoot, pushRemote); unbornDestErr == nil && unbornDest {
			return branchPushPlan{}, fmt.Errorf("o remoto %s ainda não tem branches; publique a branch padrão inicial primeiro com --yes (`qg changes push --yes`) e use auto-branch nos próximos", pushRemote)
		}
	}

	ahead, aheadErr := deps.commitsAhead(ctx, workspaceRoot, trackingRemote, trackingBranch)
	if fetchErr != nil || aheadErr != nil {
		var unbornRemote bool
		var unbornErr error
		if deps.isUnbornRemote != nil {
			unbornRemote, unbornErr = deps.isUnbornRemote(ctx, workspaceRoot, trackingRemote)
		}
		if unbornErr == nil && unbornRemote {
			return branchPushPlan{}, fmt.Errorf("o remoto %s ainda não tem branches; publique a branch padrão inicial primeiro com --yes (`qg changes push --yes`) e use auto-branch nos próximos", trackingRemote)
		}
		cause := aheadErr
		if cause == nil {
			cause = fetchErr
		}
		return branchPushPlan{}, fmt.Errorf("não deu para saber se HEAD está à frente de %s/%s: %w; atualize a branch de rastreamento do remoto primeiro", trackingRemote, trackingBranch, cause)
	}
	if ahead == 0 {
		return branchPushPlan{}, fmt.Errorf("nada para publicar: HEAD não está à frente de %s/%s; faça commit do seu trabalho antes de publicar", trackingRemote, trackingBranch)
	}

	restoreTip := ""
	if deps.resolveRemoteBranchTip != nil {
		tip, tipErr := deps.resolveRemoteBranchTip(ctx, workspaceRoot, trackingRemote, trackingBranch)
		if tipErr != nil {
			return branchPushPlan{}, fmt.Errorf("não foi possível resolver a referência de restauração para %s/%s: %w", trackingRemote, trackingBranch, tipErr)
		}
		restoreTip = tip
	}
	if restoreTip == "" {
		restoreTip = trackingRemote + "/" + trackingBranch
	}

	baseRef := restoreTip
	summary, err := deps.inspectChanges(ctx, qggit.InspectOptions{Cwd: workspaceRoot, BaseRef: baseRef, MaxDiffBytes: opts.MaxDiffBytes})
	if err != nil {
		return branchPushPlan{}, fmt.Errorf("falha ao inspecionar mudanças: %w", err)
	}

	slug := fallbackBranchSlug(summary)
	if len(summary.Files) == 0 {
		if subject := deps.headCommitSubject(ctx, workspaceRoot); subject != "" {
			slug = qggit.SlugifyBranchComponent(subject)
		}
	}
	if opts.AutoNaming && strings.TrimSpace(summary.Diff) != "" {
		llmSlug := ""
		if resolved, cfgErr := deps.resolveConfig(workspaceRoot, config.Overrides{}); cfgErr == nil && config.HasProviderProfile(resolved.Provider) {
			if provider, provErr := deps.newProvider(resolved.Provider); provErr == nil {
				if !opts.JSONMode {
					fmt.Fprintln(stdout, "Gerando nome de branch...")
				}
				genCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
				generated, genErr := generateAutoBranchSlug(genCtx, provider, resolved.Provider.Model, redactChangeSummary(summary))
				cancel()
				if genErr == nil && generated != "" {
					llmSlug = generated
				}
			}
		}
		if llmSlug != "" {
			slug = llmSlug
		} else if !opts.JSONMode {
			fmt.Fprintln(stdout, "Nome automático indisponível; usando nome padrão.")
		}
	}

	return branchPushPlan{
		ShouldBranch:           true,
		CurrentBranch:          currentBranch,
		PushRemote:             pushRemote,
		RequireNewRemoteBranch: true,
		TrackingRemote:         trackingRemote,
		TrackingBranch:         trackingBranch,
		RestoreTip:             restoreTip,
		PublishabilityBase:     baseRef,
		Summary:                summary,
		Slug:                   slug,
	}, nil
}

func ensureFeatureBranch(ctx context.Context, stdout io.Writer, workspaceRoot string, requestedRemote string, opts featureBranchOptions, deps appDeps) (string, string, bool, error) {
	plan, err := resolveBranchPushPlan(ctx, stdout, workspaceRoot, requestedRemote, opts, deps)
	if err != nil {
		return "", "", false, err
	}
	if !plan.ShouldBranch {
		return plan.CurrentBranch, plan.PushRemote, plan.RequireNewRemoteBranch, nil
	}

	expectedRestoreTip := ""
	if deps.currentBranchTip != nil {
		expectedRestoreTip = deps.currentBranchTip(ctx, workspaceRoot)
	}

	name := qggit.BuildBranchName(deps.currentGitUser(ctx, workspaceRoot), plan.Slug)
	result, err := deps.createBranch(ctx, qggit.BranchOptions{Cwd: workspaceRoot, Name: name, Remote: plan.PushRemote})
	if err != nil {
		return "", "", false, fmt.Errorf("falha ao criar a branch: %w", err)
	}
	if deps.resetBranchRef != nil {
		if err := deps.resetBranchRef(ctx, workspaceRoot, plan.CurrentBranch, plan.RestoreTip, expectedRestoreTip); err != nil {
			if errors.Is(err, qggit.ErrCompareAndSwapConflict) {
				return "", "", false, fmt.Errorf("falha ao restaurar a branch padrão %s para %s após auto-branch: %w; a branch gerada %s foi preservada porque a branch padrão mudou ao mesmo tempo", plan.CurrentBranch, plan.RestoreTip, err, result.Branch)
			}
			var rollbackErr error
			if deps.deleteBranch != nil {
				rollbackErr = deps.deleteBranch(ctx, workspaceRoot, plan.CurrentBranch, result.Branch)
			}
			if rollbackErr != nil {
				return "", "", false, fmt.Errorf("falha ao restaurar a branch padrão %s para %s após auto-branch: %w; o rollback de %s também falhou: %v", plan.CurrentBranch, plan.RestoreTip, err, result.Branch, rollbackErr)
			}
			return "", "", false, fmt.Errorf("falha ao restaurar a branch padrão %s para %s após auto-branch: %w", plan.CurrentBranch, plan.RestoreTip, err)
		}
	}
	if !opts.JSONMode {
		fmt.Fprintf(stdout, "Branch %s criada (estava em %s)\n", result.Branch, plan.CurrentBranch)
	}
	return result.Branch, plan.PushRemote, true, nil
}

func fallbackBranchSlug(summary qggit.ChangeSummary) string {
	switch len(summary.Files) {
	case 0:
		return "changes"
	case 1:
		return qggit.SlugifyBranchComponent(path.Base(summary.Files[0].Path))
	default:
		return fmt.Sprintf("update-%d-files", len(summary.Files))
	}
}

func generateAutoBranchSlug(ctx context.Context, provider qgruntime.Provider, model string, summary qggit.ChangeSummary) (string, error) {
	var promptBuilder strings.Builder
	promptBuilder.WriteString("Analyze the following git diff and generate a short git branch name slug for it.\n")
	promptBuilder.WriteString("The slug must be 2 to 5 lowercase words separated by hyphens (kebab-case), using only letters, digits, and hyphens, with no prefix like \"feature/\" or \"fix/\" and no surrounding quotes.\n")
	promptBuilder.WriteString("Output ONLY the raw slug text, nothing else.\n\n")
	promptBuilder.WriteString("Git Diff:\n")
	promptBuilder.WriteString(summary.Diff)

	request := qgruntime.CompletionRequest{
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleUser, Content: promptBuilder.String()},
		},
	}
	stream, err := provider.StreamCompletion(ctx, request)
	if err != nil {
		return "", err
	}
	collected := qgruntime.CollectStream(ctx, stream)
	if collected.Error != "" {
		return "", fmt.Errorf("%s", collected.Error)
	}

	slug := qggit.SlugifyBranchComponent(extractBranchSlug(collected.Text))
	if slug == "" {
		return "", fmt.Errorf("o provedor retornou um slug vazio")
	}
	return slug, nil
}

var slugLineRe = regexp.MustCompile(`^[a-zA-Z0-9]+(-[a-zA-Z0-9]+)*$`)

func isPreambleText(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	if strings.HasSuffix(lower, ":") || strings.HasSuffix(lower, ".") || strings.HasSuffix(lower, "!") || strings.HasSuffix(lower, "?") {
		return true
	}
	preambles := []string{
		"here is", "here's", "below is", "below are", "sure", "certainly",
		"i suggest", "suggested branch", "branch name", "recommended branch",
		"how about", "you could use",
	}
	for _, p := range preambles {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

func extractBranchSlug(text string) string {
	var firstLine string

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") {
			continue
		}
		line = strings.TrimSpace(strings.Trim(line, `"'`))
		if line == "" {
			continue
		}

		candidate := line
		if idx := strings.Index(line, ":"); idx != -1 {
			after := strings.TrimSpace(strings.Trim(line[idx+1:], `"'`))
			if after != "" {
				candidate = after
			}
		}
		candidate = strings.TrimSpace(strings.TrimRight(candidate, ".!?"))
		if candidate == "" {
			continue
		}

		if slugLineRe.MatchString(candidate) && !isPreambleText(candidate) {
			return candidate
		}

		if firstLine == "" && !isPreambleText(candidate) {
			firstLine = candidate
		}
	}

	return firstLine
}
