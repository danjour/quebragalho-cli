package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/repoinfo"
)

type repoInfoOptions struct {
	json bool
	cwd  string
}

func runRepoInfo(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseRepoInfoArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return exitUsage
	}
	if help {
		writeRepoInfoHelp(stdout)
		return exitSuccess
	}
	workspaceRoot, err := resolveWorkspaceRoot(options.cwd, deps)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return exitUsage
	}
	now := time.Now
	if deps.now != nil {
		now = deps.now
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	info, err := repoinfo.Collect(ctx, repoinfo.Options{Cwd: workspaceRoot, Now: now()})
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return exitCrash
	}
	if options.json {
		data, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			return exitCrash
		}
		fmt.Fprintln(stdout, string(data))
		return exitSuccess
	}
	fmt.Fprint(stdout, formatRepoInfo(info))
	return exitSuccess
}

func parseRepoInfoArgs(args []string) (repoInfoOptions, bool, error) {
	var options repoInfoOptions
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
		default:
			return options, false, execUsageError{helpText(i18n.CLIErrorRepoInfoFlag, arg)}
		}
	}
	return options, false, nil
}

const repoInfoTopLanguages = 8

const repoInfoLabelWidth = 21

func repoInfoRow(label, value string) string {
	return fmt.Sprintf("%-*s %s\n", repoInfoLabelWidth, label+":", value)
}

func repoInfoFileCountLabel(n int) string {
	if n == 1 {
		return helpText(i18n.CLIOutputRepoInfoFileOne)
	}
	return helpText(i18n.CLIOutputRepoInfoFileOther, n)
}

func repoInfoCommitLabel(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}

func repoInfoAgeLabel(n int) string {
	if n == 1 {
		return helpText(i18n.CLIOutputRepoInfoAgeOne)
	}
	return helpText(i18n.CLIOutputRepoInfoAgeOther, n)
}

func repoInfoPackageSuffix(n int) string {
	if n == 1 {
		return helpText(i18n.CLIOutputRepoInfoPackageOne)
	}
	return helpText(i18n.CLIOutputRepoInfoPackageOther, n)
}

func formatRepoInfo(info repoinfo.Info) string {
	var b strings.Builder
	b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelFiles), fmt.Sprint(info.FileCount)))
	b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelDirs), helpText(i18n.CLIOutputRepoInfoDirsValue, info.DirectoryCount, info.MaxDepth)))
	b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelLOC), fmt.Sprint(info.LOCEstimate)))
	if info.CommitCount != nil {
		b.WriteString(repoInfoRow("Commits", fmt.Sprint(*info.CommitCount)))
	}
	if info.BranchCount != nil {
		b.WriteString(repoInfoRow("Branches", fmt.Sprint(*info.BranchCount)))
	}
	if info.TagCount != nil {
		b.WriteString(repoInfoRow("Tags", fmt.Sprint(*info.TagCount)))
	}
	if info.PrimaryLanguage != "" {
		b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelLanguage), info.PrimaryLanguage))
	}
	if len(info.Languages) > 0 {
		b.WriteString(helpText(i18n.CLIOutputRepoInfoLanguagesTitle))
		shown := info.Languages
		extra := 0
		if len(shown) > repoInfoTopLanguages {
			extra = len(shown) - repoInfoTopLanguages
			shown = shown[:repoInfoTopLanguages]
		}
		for _, lang := range shown {
			fmt.Fprintf(&b, "  %-14s ~%d LOC  (%s)\n", lang.Name, lang.LOCEstimate, repoInfoFileCountLabel(lang.FileCount))
		}
		if extra > 0 {
			fmt.Fprint(&b, helpText(i18n.CLIOutputRepoInfoMoreLanguages, extra))
		}
	}
	workspaceType := info.WorkspaceType
	if workspaceType == "none" {
		workspaceType = helpText(i18n.CLIOutputRepoInfoWorkspaceNone)
	}
	workspaceValue := workspaceType
	if info.WorkspacePackageCount > 0 {
		workspaceValue += repoInfoPackageSuffix(info.WorkspacePackageCount)
	}
	b.WriteString(repoInfoRow("Monorepo", workspaceValue))
	writeRepoInfoList(&b, helpText(i18n.CLIOutputRepoInfoLabelBuild), info.BuildTools)
	writeRepoInfoList(&b, helpText(i18n.CLIOutputRepoInfoLabelTest), info.TestTools)
	writeRepoInfoList(&b, "CI/CD", info.CICD)
	if info.Branch != "" {
		b.WriteString(repoInfoRow("Branch", info.Branch))
	}
	if info.RemoteURL != "" {
		b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelRemote), info.RemoteURL))
	}
	if info.AgeDays != nil {
		b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelAge), repoInfoAgeLabel(*info.AgeDays)))
	}
	if info.Contributors90d != nil {
		b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelContributors), helpText(i18n.CLIOutputRepoInfoContributorsValue, *info.Contributors90d)))
	}
	if info.CommitVelocity30d != nil {
		b.WriteString(repoInfoRow(helpText(i18n.CLIOutputRepoInfoLabelPace), helpText(i18n.CLIOutputRepoInfoVelocityValue, repoInfoCommitLabel(*info.CommitVelocity30d))))
	}
	return b.String()
}

func writeRepoInfoList(b *strings.Builder, label string, items []string) {
	if len(items) == 0 {
		return
	}
	sorted := append([]string{}, items...)
	sort.Strings(sorted)
	fmt.Fprintf(b, "%-*s %s\n", repoInfoLabelWidth, label+":", strings.Join(sorted, ", "))
}

func writeRepoInfoHelp(w io.Writer) {
	fmt.Fprint(w, helpText(i18n.CLIHelpRepoInfo))
}
