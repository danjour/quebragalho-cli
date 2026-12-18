package cli

import (
	"errors"
	"fmt"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"io"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/provideronboarding"
)

type providerUseOptions struct {
	name string
	json bool
}

type providerSetupOptions struct {
	catalogID string
	name      string
	model     string
	baseURL   string
	apiKeyEnv string
	setActive bool
	json      bool
}

type providerSetupPlan struct {
	CatalogID    string `json:"catalogID"`
	Name         string `json:"name"`
	AddCommand   string `json:"addCommand"`
	CheckCommand string `json:"checkCommand"`
	UseCommand   string `json:"useCommand"`
	EnvVar       string `json:"envVar"`
}

func runProvidersUse(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseProviderUseArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	configPath, err := deps.userConfigPath()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	persisted, err := config.ProviderPersisted(configPath, options.name)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if !persisted {
		if exit, handled := reportUnpersistedProviderUse(stdout, stderr, deps, options, configPath); handled {
			return exit
		}
	}
	cfg, err := config.SetActiveProvider(configPath, options.name)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}

	override := activeProviderEnvOverride(deps.getenv, cfg.ActiveProvider)
	if options.json {
		payload := map[string]any{
			"activeProvider": cfg.ActiveProvider,
			"configPath":     configPath,
		}
		if override != "" {
			payload["effectiveProvider"] = override
			payload["overriddenByEnv"] = config.ActiveProviderEnv
		}
		if err := writePrettyJSON(stdout, payload); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	output := helpText(i18n.CLIOutputProviderActiveLine, cfg.ActiveProvider)
	if next := providerCheckCommand(cfg.ActiveProvider, false); next != "" {
		output += helpText(i18n.CLIOutputProviderNextLine, next)
	}
	if _, err := fmt.Fprint(stdout, output); err != nil {
		return exitCrash
	}
	if override != "" {
		if _, err := fmt.Fprint(stderr, helpText(i18n.CLIErrorProviderEnvOverride, config.ActiveProviderEnv, override, override, config.ActiveProviderEnv)); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func activeProviderEnvOverride(getenv func(string) string, selected string) string {
	if getenv == nil {
		return ""
	}
	override := strings.TrimSpace(getenv(config.ActiveProviderEnv))
	if override == "" || strings.EqualFold(override, strings.TrimSpace(selected)) {
		return ""
	}
	return override
}

func runProvidersSetup(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseProviderSetupArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	profile, err := providerProfileForAdd(providerAddOptions{
		catalogID: options.catalogID,
		name:      options.name,
		model:     options.model,
		baseURL:   options.baseURL,
		apiKeyEnv: options.apiKeyEnv,
		setActive: options.setActive,
	})
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	descriptor, err := providercatalog.Require(profile.CatalogID)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	plan := providerSetupPlan{
		CatalogID:    profile.CatalogID,
		Name:         profile.Name,
		AddCommand:   providerSetupAddCommand(options, profile),
		CheckCommand: providerCheckCommand(profile.Name, true),
		EnvVar:       providerSetupEnvVar(descriptor, profile),
	}
	if !options.setActive {
		plan.UseCommand = providerUseCommand(profile.Name)
	}

	if options.json {
		if err := writePrettyJSON(stdout, plan); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatProviderSetupPlan(plan)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func parseProviderUseArgs(args []string) (providerUseOptions, bool, error) {
	options := providerUseOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			if options.name != "" {
				return options, false, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
			}
			options.name = arg
		}
	}
	if strings.TrimSpace(options.name) == "" {
		return options, false, execUsageError{"provider name is required"}
	}
	return options, false, nil
}

func parseProviderSetupArgs(args []string) (providerSetupOptions, bool, error) {
	values, help, err := parseProviderSetupFlagValues(args, providerSetupFlagParseOptions{
		valueFlags:       providerSetupValueFlagSpecs(),
		boolFlags:        providerSetupBoolFlagSpecs(setActiveProviderSetupBoolFlagSpec()),
		requireCatalogID: true,
	})
	return providerSetupOptions{
		catalogID: values.catalogID,
		name:      values.name,
		model:     values.model,
		baseURL:   values.baseURL,
		apiKeyEnv: values.apiKeyEnv,
		setActive: values.setActive,
		json:      values.json,
	}, help, err
}

func providerSetupAddCommand(options providerSetupOptions, profile config.ProviderProfile) string {
	parts := []string{"qg", "providers", "add", profile.CatalogID}
	if strings.TrimSpace(options.name) != "" {
		parts = append(parts, "--name", options.name)
	}
	if model := strings.TrimSpace(options.model); model != "" {
		if strings.HasPrefix(model, "-") {
			parts = append(parts, "--model="+model)
		} else {
			parts = append(parts, "--model", model)
		}
	}
	if strings.TrimSpace(options.baseURL) != "" {
		parts = append(parts, "--base-url", options.baseURL)
	}
	if apiKeyEnv := envstr.FirstNonEmpty(options.apiKeyEnv, profile.APIKeyEnv); apiKeyEnv != "" {
		parts = append(parts, "--api-key-env", apiKeyEnv)
	}
	if options.setActive {
		parts = append(parts, "--set-active")
	}
	return provideronboarding.JoinCommand(parts...)
}

func providerSetupEnvVar(descriptor providercatalog.Descriptor, profile config.ProviderProfile) string {
	if !descriptor.RequiresAuth || descriptor.Local {
		return ""
	}
	if envVar := strings.TrimSpace(profile.APIKeyEnv); envVar != "" {
		return envVar
	}
	for _, envVar := range descriptor.AuthEnvVars {
		if envVar = strings.TrimSpace(envVar); envVar != "" {
			return envVar
		}
	}
	return ""
}

func formatProviderSetupPlan(plan providerSetupPlan) string {
	lines := []string{helpText(i18n.CLIOutputProviderSetupPlanTitle)}
	if plan.EnvVar != "" {
		lines = append(lines, helpText(i18n.CLIOutputProviderSetupPlanEnv, plan.EnvVar))
	}
	commands := make([]string, 0, 3)
	for _, command := range []string{plan.AddCommand, plan.CheckCommand, plan.UseCommand} {
		if command != "" {
			commands = append(commands, "  "+command)
		}
	}
	if len(commands) > 0 {
		lines = append(lines, helpText(i18n.CLIOutputProviderSetupPlanCommands))
		lines = append(lines, commands...)
	}
	return strings.Join(lines, "\n")
}

func providerUseCommand(name string) string {
	return provideronboarding.UseCommand(name)
}

func providerCheckCommand(name string, connectivity bool) string {
	return provideronboarding.CheckCommand(name, connectivity)
}

type providerNamesOptions struct {
	names []string
	json  bool
}

func parseProviderNamesArgs(args []string, want int, usage string) (providerNamesOptions, bool, error) {
	options := providerNamesOptions{}
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			options.names = append(options.names, arg)
		}
	}
	if len(options.names) != want {
		return options, false, execUsageError{usage}
	}
	return options, false, nil
}

func runProvidersRemove(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseProviderNamesArgs(args, 1, "usage: qg providers remove <name>")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	configPath, err := deps.userConfigPath()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	name := options.names[0]
	persisted, err := config.ProviderPersisted(configPath, name)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if !persisted {
		if exit, handled := reportUnpersistedProviderRemove(stdout, stderr, deps, name, options.json, configPath); handled {
			return exit
		}
	}
	cfg, err := config.RemoveProvider(configPath, name)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	keyRemoved, keyErr := removeStoredProviderKeyAt(configPath, name)
	oauthRemoved, oauthErr := removeOAuthLogin(deps, name)
	if options.json {
		payload := map[string]any{
			"removed":        name,
			"keyRemoved":     keyRemoved,
			"oauthRemoved":   oauthRemoved,
			"activeProvider": cfg.ActiveProvider,
			"configPath":     configPath,
		}
		if keyErr != nil {
			payload["keyError"] = keyErr.Error()
		}
		if oauthErr != nil {
			payload["oauthError"] = oauthErr.Error()
		}
		if err := writePrettyJSON(stdout, payload); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputProviderRemoved, name)); err != nil {
		return exitCrash
	}
	if keyErr != nil {
		if _, err := fmt.Fprint(stderr, helpText(i18n.CLIErrorProviderKeyDelete, keyErr)); err != nil {
			return exitCrash
		}
	} else if keyRemoved {
		if _, err := fmt.Fprintln(stdout, helpText(i18n.CLIOutputProviderKeyDeleted)); err != nil {
			return exitCrash
		}
	}
	if oauthErr != nil {
		if _, err := fmt.Fprint(stderr, helpText(i18n.CLIErrorProviderOAuthDelete, name, oauthErr)); err != nil {
			return exitCrash
		}
	} else if oauthRemoved {
		if _, err := fmt.Fprintln(stdout, helpText(i18n.CLIOutputProviderOAuthDeleted)); err != nil {
			return exitCrash
		}
	}
	if active := strings.TrimSpace(cfg.ActiveProvider); active != "" {
		if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputProviderActiveLine, active)); err != nil {
			return exitCrash
		}
	} else {
		if _, err := fmt.Fprintln(stdout, helpText(i18n.CLIErrorProviderRemoveNoneLeft)); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func removeStoredProviderKeyAt(configPath string, provider string) (bool, error) {
	store, err := config.ProviderKeyStoreAt(filepath.Dir(configPath))
	if err != nil {
		return false, err
	}
	return store.Delete(provider)
}

func removeOAuthLogin(deps appDeps, name string) (bool, error) {
	if oauth.ValidateKey(oauth.ProviderKey(name)) != nil {
		return false, nil
	}
	manager, err := newAuthManager(deps)
	if err != nil {
		return false, err
	}
	return manager.Logout(name)
}

func moveOAuthLogin(deps appDeps, from, to string) (bool, error) {
	fromKey, toKey := oauth.ProviderKey(from), oauth.ProviderKey(to)
	if fromKey == toKey || oauth.ValidateKey(fromKey) != nil {
		return false, nil
	}
	store, err := oauth.NewStore(oauth.StoreOptions{Now: deps.now})
	if err != nil {
		return false, err
	}
	token, ok, err := store.Load(fromKey)
	if err != nil || !ok {
		return false, err
	}
	_, taken, err := store.Load(toKey)
	if err != nil {
		return false, err
	}
	if taken {
		return false, errors.New(helpText(i18n.CLIErrorOAuthNameExists, to))
	}
	if err := store.Save(toKey, token); err != nil {
		return false, err
	}
	if _, err := store.Delete(fromKey); err != nil {
		return false, err
	}
	return true, nil
}

func runProvidersRename(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseProviderNamesArgs(args, 2, "usage: qg providers rename <old> <new>")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	configPath, err := deps.userConfigPath()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	oldName := options.names[0]
	persisted, err := config.ProviderPersisted(configPath, oldName)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if !persisted {
		if exit, handled := reportUnpersistedProviderRename(stdout, stderr, deps, oldName, options.json, configPath); handled {
			return exit
		}
	}
	cfg, err := config.RenameProvider(configPath, options.names[0], options.names[1])
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	oauthMoved, oauthErr := moveOAuthLogin(deps, options.names[0], options.names[1])
	if options.json {
		payload := map[string]any{
			"renamed":        map[string]string{"from": options.names[0], "to": options.names[1]},
			"oauthMoved":     oauthMoved,
			"activeProvider": cfg.ActiveProvider,
			"configPath":     configPath,
		}
		if oauthErr != nil {
			payload["oauthError"] = oauthErr.Error()
		}
		if err := writePrettyJSON(stdout, payload); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputProviderRenamed, options.names[0], options.names[1])); err != nil {
		return exitCrash
	}
	if oauthErr != nil {
		if _, err := fmt.Fprint(stderr, helpText(i18n.CLIErrorProviderOAuthMove, options.names[1], options.names[1], options.names[0], oauthErr)); err != nil {
			return exitCrash
		}
	} else if oauthMoved {
		if _, err := fmt.Fprintln(stdout, helpText(i18n.CLIOutputProviderOAuthMoved)); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func providerResolvedByName(providers []config.ProviderProfile, name string) bool {
	name = strings.TrimSpace(name)
	for _, provider := range providers {
		if strings.EqualFold(strings.TrimSpace(provider.Name), name) {
			return true
		}
	}
	return false
}

func reportUnpersistedProviderUse(stdout, stderr io.Writer, deps appDeps, options providerUseOptions, configPath string) (int, bool) {
	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode, true
	}
	if !providerResolvedByName(resolved.Providers, options.name) {
		return exitCode, false
	}
	message := fmt.Sprintf(
		"O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente), então não há perfil salvo para ativar.\nEle fica disponível enquanto a variável de ambiente estiver definida, mas só vale quando selecionado (por exemplo via QG_PROVIDER); remova a variável de ambiente para o QG parar de detectá-lo.",
		options.name,
	)
	humanMessage := helpText(i18n.CLIOutputProviderUnpersistedUse, options.name)
	if options.json {
		if err := writePrettyJSON(stdout, map[string]any{
			"activeProvider": resolved.ActiveProvider,
			"configPath":     configPath,
			"persisted":      false,
			"message":        message,
		}); err != nil {
			return exitCrash, true
		}
		return exitSuccess, true
	}
	if _, err := fmt.Fprintln(stdout, humanMessage); err != nil {
		return exitCrash, true
	}
	return exitSuccess, true
}

func reportUnpersistedProviderRemove(stdout, stderr io.Writer, deps appDeps, name string, jsonOutput bool, configPath string) (int, bool) {
	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode, true
	}
	if !providerResolvedByName(resolved.Providers, name) {
		return exitCode, false
	}
	message := fmt.Sprintf(
		"O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente) — não há nada para remover.\nRemova a variável de ambiente para o QG parar de detectá-lo.",
		name,
	)
	humanMessage := helpText(i18n.CLIOutputProviderUnpersistedRemove, name)
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"removed":        "",
			"keyRemoved":     false,
			"activeProvider": resolved.ActiveProvider,
			"configPath":     configPath,
			"persisted":      false,
			"message":        message,
		}); err != nil {
			return exitCrash, true
		}
		return exitSuccess, true
	}
	if _, err := fmt.Fprintln(stdout, humanMessage); err != nil {
		return exitCrash, true
	}
	return exitSuccess, true
}

func reportUnpersistedProviderRename(stdout, stderr io.Writer, deps appDeps, name string, jsonOutput bool, configPath string) (int, bool) {
	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode, true
	}
	if !providerResolvedByName(resolved.Providers, name) {
		return exitCode, false
	}
	message := fmt.Sprintf(
		"O provedor %q não está salvo no config.json (provavelmente definido por variável de ambiente), então não há perfil salvo para renomear.",
		name,
	)
	humanMessage := helpText(i18n.CLIOutputProviderUnpersistedRename, name)
	if jsonOutput {
		if err := writePrettyJSON(stdout, map[string]any{
			"renamed":    nil,
			"configPath": configPath,
			"persisted":  false,
			"message":    message,
		}); err != nil {
			return exitCrash, true
		}
		return exitSuccess, true
	}
	if _, err := fmt.Fprintln(stdout, humanMessage); err != nil {
		return exitCrash, true
	}
	return exitSuccess, true
}
