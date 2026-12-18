package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type distributionAddOptions struct {
	force bool
	json  bool
}

func parseDistributionAddArgs(args []string, label string) (string, distributionAddOptions, bool, error) {
	options := distributionAddOptions{}
	source := ""
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return "", options, true, nil
		case "--force", "-f":
			options.force = true
		case "--json":
			options.json = true
		default:
			if strings.HasPrefix(arg, "-") {
				return "", options, false, execUsageError{helpText(i18n.CLIErrorDistributionAddFlag, label, arg)}
			}
			if source != "" {
				return "", options, false, execUsageError{helpText(i18n.CLIErrorDistributionAddSource, label)}
			}
			source = arg
		}
	}
	return source, options, false, nil
}

func runSkillAdd(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	source, options, help, err := parseDistributionAddArgs(args, "skill")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeSkillAddHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if source == "" {
		return writeExecUsageError(stderr, "usage: qg skill add <git-url|path> [--force] [--json]")
	}
	if dir == "" {
		return writeAppError(stderr, helpText(i18n.CLIErrorSkillsDirNotFound), exitCrash)
	}

	result, err := skills.Install(context.Background(), skills.InstallOptions{
		Source: source,
		Dir:    dir,
		Force:  options.force,
	})
	if err != nil {
		if errors.Is(err, skills.ErrNameClash) {
			return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitUsage)
		}
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(result, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	lines := []string{}
	if result.Updated {
		lines = append(lines, helpText(i18n.CLIOutputDistributionSkillUpdated, result.Name))
		lines = append(lines, fmt.Sprintf("  hash: %s -> %s", shortHash(result.PreviousHash), shortHash(result.Hash)))
	} else {
		lines = append(lines, helpText(i18n.CLIOutputDistributionSkillInstalled, result.Name))
		lines = append(lines, helpText(i18n.CLIOutputLineHash, result.Hash))
	}
	lines = append(lines, helpText(i18n.CLIOutputLineSource, result.Source))
	lines = append(lines, helpText(i18n.CLIOutputLinePath, result.Path))
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSkillInfo(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	name, asJSON, help, err := parseNameCommandArgs(args, "skill info")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeSkillInfoHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if name == "" {
		return writeExecUsageError(stderr, "usage: qg skill info <name> [--json]")
	}
	info, ok := skills.InfoFromRoots(dir, skills.GlobalRoots(dir), name)
	if !ok {
		return writeAppError(stderr, helpText(i18n.CLIErrorSkillNotFound, name), exitUsage)
	}
	if asJSON {
		if err := writePrettyJSON(stdout, redaction.RedactValue(info, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	lines := []string{info.Skill.Name}
	if info.Skill.Description != "" {
		lines = append(lines, "  "+info.Skill.Description)
	}
	if info.Source != "" {
		lines = append(lines, helpText(i18n.CLIOutputLineSource, info.Source))
	}
	if info.Hash != "" {
		lines = append(lines, helpText(i18n.CLIOutputLineHash, info.Hash))
		if info.HashDrift {
			lines = append(lines, helpText(i18n.CLIOutputHashDriftYes))
		} else {
			lines = append(lines, helpText(i18n.CLIOutputHashDriftNo))
		}
	}
	lines = append(lines, helpText(i18n.CLIOutputLinePath, info.Skill.Path))
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runSkillRemove(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	name, asJSON, help, err := parseNameCommandArgs(args, "skill remove")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeSkillRemoveHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if asJSON {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorSkillRemoveJSON))
	}
	if name == "" {
		return writeExecUsageError(stderr, "usage: qg skill remove <name>")
	}
	if err := skills.Remove(dir, name); err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitUsage)
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputDistributionSkillRemoved, name)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runPluginAdd(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	source, options, help, err := parseDistributionAddArgs(args, "plugin")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writePluginAddHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if source == "" {
		return writeExecUsageError(stderr, "usage: qg plugin add <git-url|path> [--force] [--json]")
	}
	if dir == "" {
		return writeAppError(stderr, helpText(i18n.CLIErrorPluginsDirNotFound), exitCrash)
	}

	result, err := plugins.Install(context.Background(), plugins.InstallOptions{
		Source: source,
		Dir:    dir,
		Force:  options.force,
	})
	if err != nil {
		if errors.Is(err, plugins.ErrNameClash) {
			return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitUsage)
		}
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(result, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	lines := []string{}
	if result.Updated {
		lines = append(lines, helpText(i18n.CLIOutputDistributionPluginUpdated, result.ID, result.Version))
		lines = append(lines, fmt.Sprintf("  hash: %s -> %s", shortHash(result.PreviousHash), shortHash(result.Hash)))
	} else {
		lines = append(lines, helpText(i18n.CLIOutputDistributionPluginInstalled, result.ID, result.Version))
		lines = append(lines, helpText(i18n.CLIOutputLineHash, result.Hash))
	}
	lines = append(lines, helpText(i18n.CLIOutputLineSource, result.Source))
	lines = append(lines, helpText(i18n.CLIOutputLinePath, result.ManifestPath))
	lines = append(lines, helpText(i18n.CLIOutputDistributionPluginActivation))
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runPluginRemove(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	id, asJSON, help, err := parseNameCommandArgs(args, "plugin remove")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writePluginRemoveHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if asJSON {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorPluginRemoveJSON))
	}
	if id == "" {
		return writeExecUsageError(stderr, "usage: qg plugin remove <id>")
	}
	if err := plugins.Remove(dir, id); err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitUsage)
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputDistributionPluginRemoved, id)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runPluginInfo(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	id, options, help, err := parsePluginInfoArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writePluginInfoHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if id == "" {
		return writeExecUsageError(stderr, "usage: qg plugins info <id> [--user] [--json]")
	}

	cwd, err := deps.getwd()
	if err != nil {
		return writeAppError(stderr, helpText(i18n.CLIErrorResolveWorkspace, err.Error()), exitCrash)
	}
	info, err := plugins.Info(plugins.InfoOptions{
		LoadOptions: pluginLoadOptions(deps, cwd, options.user),
	}, id)
	if err != nil {
		if errors.Is(err, plugins.ErrNotInstalled) {
			return writeExecUsageError(stderr, err.Error())
		}
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}

	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(info, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	plugin := info.Plugin
	lines := []string{fmt.Sprintf("%s (%s) %s", plugin.ID, plugin.Name, plugin.Version)}
	if plugin.Enabled {
		lines = append(lines, helpText(i18n.CLIOutputDistributionStateEnabled))
	} else {
		lines = append(lines, helpText(i18n.CLIOutputDistributionStateDisabled))
	}
	lines = append(lines, helpText(i18n.CLIOutputLineSource, string(plugin.Source)))
	if len(plugin.Tools) > 0 {
		lines = append(lines, helpText(i18n.CLIOutputDistributionLineTools, len(plugin.Tools)))
	}
	if len(plugin.Hooks) > 0 {
		lines = append(lines, fmt.Sprintf("  hooks: %d", len(plugin.Hooks)))
	}
	if len(plugin.Skills) > 0 {
		lines = append(lines, fmt.Sprintf("  skills: %d", len(plugin.Skills)))
	}
	if len(plugin.Prompts) > 0 {
		lines = append(lines, fmt.Sprintf("  prompts: %d", len(plugin.Prompts)))
	}
	if info.LockSource != "" {
		lines = append(lines, helpText(i18n.CLIOutputDistributionLineLockSource, info.LockSource))
	}
	if info.LockHash != "" {
		lines = append(lines, helpText(i18n.CLIOutputDistributionLineLockHash, info.LockHash))
		if info.HashDrift {
			lines = append(lines, helpText(i18n.CLIOutputHashDriftYes))
		} else {
			lines = append(lines, helpText(i18n.CLIOutputHashDriftNo))
		}
	}
	lines = append(lines, helpText(i18n.CLIOutputLineManifest, plugin.ManifestPath))
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type pluginInfoOptions struct {
	json bool
	user bool
}

func parsePluginInfoArgs(args []string) (string, pluginInfoOptions, bool, error) {
	options := pluginInfoOptions{}
	id := ""
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return "", options, true, nil
		case "--json":
			options.json = true
		case "--user":
			options.user = true
		default:
			if strings.HasPrefix(arg, "-") {
				return "", options, false, execUsageError{helpText(i18n.CLIErrorPluginsInfoFlag, arg)}
			}
			if id != "" {
				return "", options, false, execUsageError{helpText(i18n.CLIErrorPluginsInfoOneID)}
			}
			id = arg
		}
	}
	return id, options, false, nil
}

func pluginLoadOptions(deps appDeps, cwd string, userOnly bool) plugins.LoadOptions {
	opts := plugins.LoadOptions{Cwd: cwd, ExcludeProject: userOnly}
	roots := []plugins.Root{{Source: plugins.SourceUser, Path: deps.pluginsDir()}}
	if !userOnly {
		roots = append(roots, plugins.Root{Source: plugins.SourceProject, Path: filepath.Join(cwd, ".qg", "plugins")})
	}
	opts.Roots = roots
	return opts
}

func runTools(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if len(args) == 0 {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorToolsRequired))
	}
	switch args[0] {
	case "-h", "--help", "help":
		if err := writeToolsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "make", "new", "scaffold":
		return runToolsMake(args[1:], deps.toolsDir(), stdout, stderr)
	case "list", "ls":
		return runToolsList(args[1:], deps.toolsDir(), stdout, stderr)
	default:
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorToolsUnknown, args[0]))
	}
}

type toolsMakeOptions struct {
	runtime     string
	description string
	json        bool
}

func runToolsMake(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	name := ""
	options := toolsMakeOptions{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			if err := writeToolsMakeHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case arg == "--json":
			options.json = true
		case arg == "--runtime":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return writeExecUsageError(stderr, err.Error())
			}
			options.runtime, i = value, next
		case strings.HasPrefix(arg, "--runtime="):
			options.runtime = strings.TrimSpace(strings.TrimPrefix(arg, "--runtime="))
		case arg == "--description":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return writeExecUsageError(stderr, err.Error())
			}
			options.description, i = value, next
		case strings.HasPrefix(arg, "--description="):
			options.description = strings.TrimSpace(strings.TrimPrefix(arg, "--description="))
		case strings.HasPrefix(arg, "-"):
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorToolsMakeFlag, arg))
		default:
			if name != "" {
				return writeExecUsageError(stderr, helpText(i18n.CLIErrorToolsMakeOneName))
			}
			name = arg
		}
	}
	if name == "" {
		return writeExecUsageError(stderr, "usage: qg tools make <name> [--runtime shell|node|python] [--description text]")
	}
	if dir == "" {
		return writeAppError(stderr, helpText(i18n.CLIErrorToolsDirNotFound), exitCrash)
	}

	result, err := tools.Scaffold(tools.ScaffoldOptions{
		Name:        name,
		Dir:         dir,
		Description: options.description,
		Runtime:     tools.ScaffoldRuntime(strings.TrimSpace(options.runtime)),
	})
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitUsage)
	}
	if options.json {
		if err := writePrettyJSON(stdout, redaction.RedactValue(result, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	lines := []string{
		helpText(i18n.CLIOutputDistributionToolCreated, result.Name, result.PluginDir),
		helpText(i18n.CLIOutputLineManifest, result.ManifestPath),
		helpText(i18n.CLIOutputDistributionLineEntry, result.EntryPath),
		"",
		helpText(i18n.CLIOutputDistributionNextStepsTitle),
		helpText(i18n.CLIOutputDistributionNextStep1),
		helpText(i18n.CLIOutputDistributionNextStep2),
		helpText(i18n.CLIOutputDistributionNextStep3),
	}
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runToolsList(args []string, dir string, stdout io.Writer, stderr io.Writer) int {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			if err := writeToolsListHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			asJSON = true
		default:
			return writeExecUsageError(stderr, helpText(i18n.CLIErrorToolsListFlag, arg))
		}
	}
	if dir == "" {
		return writeAppError(stderr, helpText(i18n.CLIErrorToolsDirNotFound), exitCrash)
	}

	result, err := plugins.Load(plugins.LoadOptions{Roots: []plugins.Root{{Source: plugins.SourceUser, Path: dir}}})
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	items := toolboxItems(result.Plugins)
	if asJSON {
		payload := struct {
			Tools       []toolboxItem        `json:"tools"`
			Diagnostics []plugins.Diagnostic `json:"diagnostics"`
		}{Tools: items, Diagnostics: result.Diagnostics}
		if err := writePrettyJSON(stdout, redaction.RedactValue(payload, redaction.Options{})); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(formatToolboxList(items, result.Diagnostics, dir), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type toolboxItem struct {
	Plugin      string `json:"plugin"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Command     string `json:"command"`
	Permission  string `json:"permission"`
}

func toolboxItems(loaded []plugins.LoadedPlugin) []toolboxItem {
	items := []toolboxItem{}
	for _, plugin := range loaded {
		for _, tool := range plugin.Tools {
			command := tool.Command
			if len(tool.Args) > 0 {
				command = strings.TrimSpace(command + " " + strings.Join(tool.Args, " "))
			}
			items = append(items, toolboxItem{
				Plugin:      plugin.ID,
				Name:        tool.Name,
				Description: tool.Description,
				Command:     command,
				Permission:  string(tool.Permission),
			})
		}
	}
	sort.Slice(items, func(left int, right int) bool {
		if items[left].Plugin != items[right].Plugin {
			return items[left].Plugin < items[right].Plugin
		}
		return items[left].Name < items[right].Name
	})
	return items
}

func formatToolboxList(items []toolboxItem, diagnostics []plugins.Diagnostic, dir string) string {
	lines := []string{}
	if len(items) == 0 {
		lines = append(lines, helpText(i18n.CLIOutputDistributionToolboxNone, dir))
	} else {
		lines = append(lines, helpText(i18n.CLIOutputDistributionToolboxTitle))
		for _, item := range items {
			line := "  " + item.Name + " (" + item.Plugin + ")"
			if item.Description != "" {
				line += " - " + item.Description
			}
			lines = append(lines, line)
			lines = append(lines, fmt.Sprintf("    command: %s [%s]", item.Command, item.Permission))
		}
	}
	lines = append(lines, formatToolboxDiagnostics(diagnostics)...)
	return strings.Join(lines, "\n")
}

func formatToolboxDiagnostics(diagnostics []plugins.Diagnostic) []string {
	if len(diagnostics) == 0 {
		return nil
	}
	lines := []string{helpText(i18n.CLIOutputDistributionToolboxDiag)}
	for _, diagnostic := range diagnostics {
		line := fmt.Sprintf("  [%s] %s", diagnostic.Kind, diagnostic.Message)
		lines = append(lines, line)
	}
	return lines
}

func parseNameCommandArgs(args []string, label string) (string, bool, bool, error) {
	name := ""
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return "", false, true, nil
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(arg, "-") {
				return "", false, false, execUsageError{helpText(i18n.CLIErrorDistributionUnknownFlag, label, arg)}
			}
			if name != "" {
				return "", false, false, execUsageError{helpText(i18n.CLIErrorDistributionOneName, label)}
			}
			name = arg
		}
	}
	return name, asJSON, false, nil
}

func shortHash(hash string) string {
	if hash == "" {
		return "(none)"
	}
	algo, hex, found := strings.Cut(hash, ":")
	if !found {
		if len(hash) > 12 {
			return hash[:12]
		}
		return hash
	}
	if len(hex) > 12 {
		hex = hex[:12]
	}
	return algo + ":" + hex
}

func writeSkillAddHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpSkillAdd))
	return err
}

func writeSkillInfoHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpSkillInfo))
	return err
}

func writeSkillRemoveHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpSkillRemove))
	return err
}

func writePluginAddHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpPluginAdd))
	return err
}

func writePluginRemoveHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpPluginRemove))
	return err
}

func writePluginInfoHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpPluginInfo))
	return err
}

func writeToolsHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpTools))
	return err
}

func writeToolsMakeHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpToolsMake))
	return err
}

func writeToolsListHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpToolsList))
	return err
}
