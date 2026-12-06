package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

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
	if _, err := fmt.Fprintf(stdout, "Provedor ativo: %s\npróximo: %s\n", cfg.ActiveProvider, providerCheckCommand(cfg.ActiveProvider, false)); err != nil {
		return exitCrash
	}
	if override != "" {
		if _, err := fmt.Fprintf(stderr, "Atenção: %s=%s está definido e tem prioridade sobre o config.json, então %s continua sendo o provedor ativo até você remover %s.\n", config.ActiveProviderEnv, override, override, config.ActiveProviderEnv); err != nil {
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
	options := providerSetupOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "--set-active":
			options.setActive = true
		case arg == "--name":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.name = value
			index = next
		case strings.HasPrefix(arg, "--name="):
			value, err := requiredInlineFlagValue(arg, "--name")
			if err != nil {
				return options, false, err
			}
			options.name = value
		case arg == "--model":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.model = value
			index = next
		case strings.HasPrefix(arg, "--model="):
			value, err := requiredInlineFlagValue(arg, "--model")
			if err != nil {
				return options, false, err
			}
			options.model = value
		case arg == "--base-url":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.baseURL = value
			index = next
		case strings.HasPrefix(arg, "--base-url="):
			value, err := requiredInlineFlagValue(arg, "--base-url")
			if err != nil {
				return options, false, err
			}
			options.baseURL = value
		case arg == "--api-key-env":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.apiKeyEnv = value
			index = next
		case strings.HasPrefix(arg, "--api-key-env="):
			value, err := requiredInlineFlagValue(arg, "--api-key-env")
			if err != nil {
				return options, false, err
			}
			options.apiKeyEnv = value
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			if options.catalogID != "" {
				return options, false, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
			}
			options.catalogID = arg
		}
	}
	if strings.TrimSpace(options.catalogID) == "" {
		return options, false, execUsageError{"provider catalog id is required"}
	}
	return options, false, nil
}

func providerSetupAddCommand(options providerSetupOptions, profile config.ProviderProfile) string {
	parts := []string{"qg", "providers", "add", profile.CatalogID}
	if strings.TrimSpace(options.name) != "" {
		parts = append(parts, "--name", options.name)
	}
	if strings.TrimSpace(options.model) != "" {
		parts = append(parts, "--model", options.model)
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
	return providerCommand(parts...)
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
	lines := []string{"Plano de configuração do provedor"}
	if plan.EnvVar != "" {
		lines = append(lines, "Defina "+plan.EnvVar+" com sua chave de API antes de rodar as verificações de conectividade.")
	}
	lines = append(lines, "Próximos comandos:", "  "+plan.AddCommand, "  "+plan.CheckCommand)
	if plan.UseCommand != "" {
		lines = append(lines, "  "+plan.UseCommand)
	}
	return strings.Join(lines, "\n")
}

func providerUseCommand(name string) string {
	return provideronboarding.UseCommand(name)
}

func providerCheckCommand(name string, connectivity bool) string {
	return provideronboarding.CheckCommand(name, connectivity)
}

func providerCommand(parts ...string) string {
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			quoted = append(quoted, providerCommandArg(part))
		}
	}
	return strings.Join(quoted, " ")
}

func providerCommandArg(value string) string {
	if value == "" {
		return strconv.Quote(value)
	}
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '-', '_', '.', '/', ':', '@':
			continue
		default:
			return strconv.Quote(value)
		}
	}
	return value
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
	if _, err := fmt.Fprintf(stdout, "Provedor %s removido\n", name); err != nil {
		return exitCrash
	}
	if keyErr != nil {
		if _, err := fmt.Fprintf(stderr, "aviso: não foi possível apagar a chave de API guardada, que continua no cofre de credenciais. Detalhe: %v\n", keyErr); err != nil {
			return exitCrash
		}
	} else if keyRemoved {
		if _, err := fmt.Fprintln(stdout, "Chave de API guardada apagada."); err != nil {
			return exitCrash
		}
	}
	if oauthErr != nil {
		if _, err := fmt.Fprintf(stderr, "aviso: não foi possível apagar o login OAuth, que continua guardado. Rode `qg auth logout %s`. Detalhe: %v\n", name, oauthErr); err != nil {
			return exitCrash
		}
	} else if oauthRemoved {
		if _, err := fmt.Fprintln(stdout, "Login OAuth apagado."); err != nil {
			return exitCrash
		}
	}
	if active := strings.TrimSpace(cfg.ActiveProvider); active != "" {
		if _, err := fmt.Fprintf(stdout, "Provedor ativo: %s\n", active); err != nil {
			return exitCrash
		}
	} else {
		if _, err := fmt.Fprintln(stdout, "Não resta nenhum provedor — rode qg setup para adicionar um."); err != nil {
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
		return false, fmt.Errorf("já existe um login OAuth chamado %s", to)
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
	if _, err := fmt.Fprintf(stdout, "Provedor %s renomeado para %s\n", options.names[0], options.names[1]); err != nil {
		return exitCrash
	}
	if oauthErr != nil {
		if _, err := fmt.Fprintf(stderr, "aviso: não foi possível mover o login OAuth para o novo nome, e o perfil %s fica sem login. Rode `qg login --oauth %s --base-url <url>` e `qg auth logout %s`. Detalhe: %v\n", options.names[1], options.names[1], options.names[0], oauthErr); err != nil {
			return exitCrash
		}
	} else if oauthMoved {
		if _, err := fmt.Fprintln(stdout, "Login OAuth movido para o novo nome."); err != nil {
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
	if _, err := fmt.Fprintln(stdout, message); err != nil {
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
	if _, err := fmt.Fprintln(stdout, message); err != nil {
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
	if _, err := fmt.Fprintln(stdout, message); err != nil {
		return exitCrash, true
	}
	return exitSuccess, true
}
