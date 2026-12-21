package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type roleSummary struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Model       string `json:"model,omitempty"`
	Active      bool   `json:"active"`
}

func runRoles(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	switch command {
	case "help":
		if err := writeRolesHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "list", "ls":
		return runRolesList(args, stdout, stderr, deps)
	case "set":
		return runRolesSet(args, stdout, stderr, deps)
	case "unset", "clear", "reset", "rm", "remove":
		return runRolesUnset(args, stdout, stderr, deps)
	default:
		return writeExecUsageError(stderr, fmt.Sprintf("unknown roles command %q (use list, set, or unset)", command))
	}
}

func runRolesList(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	applySavedLanguage()
	jsonOutput := false
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeRolesHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		default:
			return writeExecUsageError(stderr, fmt.Sprintf("unknown flag %q for roles list", arg))
		}
	}
	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode
	}
	items := buildRoleSummaries(resolved.Preferences.Roles)
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{"roles": items}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatRoleSummaries(items)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runRolesSet(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	var positional []string
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeRolesHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		default:
			if strings.HasPrefix(arg, "-") {
				return writeExecUsageError(stderr, fmt.Sprintf("unknown flag %q for roles set", arg))
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 {
		return writeExecUsageError(stderr, "usage: qg roles set <role> <model>")
	}
	roleName := config.NormalizeRoleName(positional[0])
	modelName := strings.TrimSpace(positional[1])
	if !config.IsValidRole(roleName) {
		return writeExecUsageError(stderr, fmt.Sprintf("unknown role %q (valid roles: %s)", positional[0], strings.Join(config.KnownRoleNames(), ", ")))
	}
	if modelName == "" {
		return writeExecUsageError(stderr, "model id is required")
	}
	if err := config.ValidateRoleModelRef(modelName); err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	userConfigPath, err := deps.userConfigPath()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] config_error: %s\n", err)
		return exitCrash
	}
	if _, err := config.SetRoleModel(userConfigPath, roleName, modelName); err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] config_error: %s\n", err)
		return exitCrash
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"role":   roleName,
			"model":  modelName,
			"active": true,
		}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	_, _ = fmt.Fprint(stdout, helpText(i18n.CLIOutputRolesSetDone, roleName, modelName))
	return exitSuccess
}

func runRolesUnset(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	jsonOutput := false
	var positional []string
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "-h", "--help":
			if err := writeRolesHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		case "--json":
			jsonOutput = true
		default:
			if strings.HasPrefix(arg, "-") {
				return writeExecUsageError(stderr, fmt.Sprintf("unknown flag %q for roles unset", arg))
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		return writeExecUsageError(stderr, "usage: qg roles unset <role>")
	}
	roleName := config.NormalizeRoleName(positional[0])
	if !config.IsValidRole(roleName) {
		return writeExecUsageError(stderr, fmt.Sprintf("unknown role %q (valid roles: %s)", positional[0], strings.Join(config.KnownRoleNames(), ", ")))
	}
	userConfigPath, err := deps.userConfigPath()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] config_error: %s\n", err)
		return exitCrash
	}
	if _, err := config.SetRoleModel(userConfigPath, roleName, ""); err != nil {
		_, _ = fmt.Fprintf(stderr, "[qg] config_error: %s\n", err)
		return exitCrash
	}
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"role":   roleName,
			"model":  "",
			"active": false,
		}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	_, _ = fmt.Fprint(stdout, helpText(i18n.CLIOutputRolesUnsetDone, roleName))
	return exitSuccess
}

func buildRoleSummaries(configured map[string]string) []roleSummary {
	prefs := config.PreferencesConfig{Roles: configured}
	defs := config.KnownRoles()
	items := make([]roleSummary, 0, len(defs))
	for _, def := range defs {
		model := prefs.RoleModel(def.Name)
		items = append(items, roleSummary{
			Name:        def.Name,
			Label:       def.Label,
			Description: def.DescriptionText(),
			Model:       model,
			Active:      model != "",
		})
	}
	return items
}

func formatRoleSummaries(items []roleSummary) string {
	var b strings.Builder
	b.WriteString("Model roles:\n")
	for _, item := range items {
		status := helpText(i18n.CLIOutputRolesDefaultStatus)
		if item.Active {
			status = item.Model
		}
		description := item.Description
		if item.Name == config.RoleTask {
			description = helpText(i18n.CLIOutputRolesTaskDescription)
		}
		fmt.Fprintf(&b, "  %-10s %s — %s\n", item.Name, status, description)
	}
	return strings.TrimRight(b.String(), "\n")
}

func writeRolesHelp(w io.Writer) error {
	_, err := fmt.Fprintln(w, helpText(i18n.CLIHelpRoles))
	return err
}
