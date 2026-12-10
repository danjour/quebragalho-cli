package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerhealth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/provideronboarding"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

type setupOptions struct {
	catalogID      string
	name           string
	model          string
	baseURL        string
	apiKeyEnv      string
	apiKey         string
	apiKeyStdin    bool
	apiKeyFromArgv bool
	json           bool
	verify         bool
}

func runSetup(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseSetupArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeSetupHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if options.apiKeyFromArgv {
		warnAPIKeyArgv(stderr)
	}
	if strings.TrimSpace(options.catalogID) == "" {
		return writeAppError(stderr, setupUnavailableMessage(), exitUsage)
	}
	if options.apiKeyStdin {
		key, readErr := readAPIKeyStdin(deps.stdin, stderr)
		if readErr != nil {
			return writeExecUsageError(stderr, readErr.Error())
		}
		options.apiKey = key
	}
	apiKey := strings.TrimSpace(options.apiKey)
	secretRedaction := redaction.Options{ExtraSecretValues: []string{apiKey}}

	if strings.EqualFold(strings.TrimSpace(options.catalogID), providercatalog.QGID) {
		if key := apiKey; key != "" {
			if deps.validateLoginKey == nil {
				return writeAppError(stderr, "login validator unavailable", exitCrash)
			}
			ctx, stop := signalContext()
			defer stop()
			if validateErr := deps.validateLoginKey(ctx, key); validateErr != nil {
				msg := redaction.RedactString(validateErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
				return writeAppError(stderr, "setup failed: "+msg, exitProvider)
			}
		}
	}

	result, err := saveSetupProvider(deps, tui.SetupSelection{
		CatalogID: options.catalogID,
		Model:     options.model,
		APIKey:    apiKey,
	}, setupSaveOptions{
		name:      options.name,
		baseURL:   options.baseURL,
		apiKeyEnv: options.apiKeyEnv,
	})
	if err != nil {
		msg := redaction.RedactString(err.Error(), secretRedaction)
		return writeAppError(stderr, msg, exitCrash)
	}
	if result.KeyStoreFallback {
		warnKeyStoreFallback(stderr, result.ConfigPath)
	}

	var verification *setupVerification
	if options.verify {
		verified, probeErr := verifySetupProvider(deps, result.Provider)
		verification = &verified
		if probeErr != nil {
			if options.json {
				if err := writePrettyJSON(stdout, setupJSONPayload(result, verification)); err != nil {
					return exitCrash
				}
			} else {
				if _, err := fmt.Fprintln(stdout, formatSetupComplete(result)); err != nil {
					return exitCrash
				}
			}
			msg := redaction.RedactString(probeErr.Error(), secretRedaction)
			return writeAppError(stderr, "setup verification failed: "+msg, exitProvider)
		}
	}

	if options.json {
		if err := writePrettyJSON(stdout, setupJSONPayload(result, verification)); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	output := formatSetupComplete(result)
	if verification != nil && verification.Ran && verification.OK {
		output += "\nverified: " + verification.Summary
	}
	if _, err := fmt.Fprintln(stdout, output); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type setupVerification struct {
	Ran     bool
	OK      bool
	Summary string
}

func verifySetupProvider(deps appDeps, profile config.ProviderProfile) (setupVerification, error) {
	if deps.probeProviderHealth == nil {
		return setupVerification{Ran: false, Summary: "probe unavailable; skipped"}, nil
	}
	if !profileHasCredential(profile) && !baseURLIsLoopback(profile.BaseURL) {
		name := strings.TrimSpace(profile.Name)
		if name == "" {
			name = "this provider"
		}
		return setupVerification{Ran: true, OK: false, Summary: "no api key"},
			fmt.Errorf("no API key found for %s — set %s in your environment or run `qg login` (or use --api-key-stdin / --api-key-env QUEBRAGALHO_API_KEY), then re-run `qg setup qg`", name, providercatalog.KeyEnvHint)
	}
	ctx, stop := signalContext()
	defer stop()
	result := deps.probeProviderHealth(ctx, providerhealth.Options{
		Profile:      profile,
		Connectivity: true,
		UserAgent:    userAgent(),
	})
	if probeErr, failed := provideronboarding.ClassifySetupProbe(result); failed {
		return setupVerification{Ran: true, OK: false, Summary: string(probeErr.Class)}, probeErr
	}
	summary := "provider endpoint reachable"
	if check := result.PrimaryCheck(); check != nil && strings.TrimSpace(check.Message) != "" {
		summary = strings.TrimSpace(check.Message)
	}
	return setupVerification{Ran: true, OK: true, Summary: summary}, nil
}

func setupJSONPayload(result tui.SetupResult, verification *setupVerification) map[string]any {
	payload := map[string]any{
		"configPath": result.ConfigPath,
		"provider":   result.Provider.Name,
		"model":      result.Provider.Model,
		"catalogID":  result.Provider.CatalogID,
	}
	if verification != nil {
		if verification.Ran {
			payload["verified"] = verification.OK
		}
		if verification.Summary != "" {
			payload["verifyStatus"] = verification.Summary
		}
	}
	return payload
}

func parseSetupArgs(args []string) (setupOptions, bool, error) {
	options := setupOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "--verify":
			options.verify = true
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
		case arg == "--api-key-stdin":
			options.apiKeyStdin = true
		case arg == "--api-key":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.apiKey = value
			options.apiKeyFromArgv = true
			index = next
		case strings.HasPrefix(arg, "--api-key="):
			value, err := requiredInlineFlagValue(arg, "--api-key")
			if err != nil {
				return options, false, err
			}
			options.apiKey = value
			options.apiKeyFromArgv = true
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			if options.catalogID != "" {
				return options, false, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
			}
			options.catalogID = arg
		}
	}
	if options.apiKeyFromArgv && options.apiKeyStdin {
		return options, false, execUsageError{"use either --api-key or --api-key-stdin, not both"}
	}
	return options, false, nil
}

type setupSaveOptions struct {
	keyless   bool
	name      string
	baseURL   string
	apiKeyEnv string
}

func saveSetupProvider(deps appDeps, selection tui.SetupSelection, options setupSaveOptions) (tui.SetupResult, error) {
	profile, err := providerProfileForAdd(providerAddOptions{
		catalogID: selection.CatalogID,
		name:      envstr.FirstNonEmpty(options.name, selection.Name),
		model:     envstr.FirstNonEmpty(selection.Model),
		baseURL:   envstr.FirstNonEmpty(options.baseURL, selection.BaseURL),
		apiKeyEnv: options.apiKeyEnv,
		setActive: true,
	})
	if err != nil {
		return tui.SetupResult{}, err
	}
	if apiKey := strings.TrimSpace(selection.APIKey); apiKey != "" {
		profile.APIKey = apiKey
		profile.APIKeyEnv = ""
	} else if options.keyless {
		profile.APIKeyEnv = ""
	}
	configPath, err := deps.userConfigPath()
	if err != nil {
		return tui.SetupResult{}, err
	}
	secured, fellBack := config.SecureProviderProfile(profile, configPath)
	if _, err := config.UpsertProvider(configPath, secured, true); err != nil {
		return tui.SetupResult{}, err
	}
	return tui.SetupResult{ConfigPath: configPath, Provider: profile, KeyStoreFallback: fellBack}, nil
}

func warnKeyStoreFallback(stderr io.Writer, configPath string) {
	_, _ = fmt.Fprintf(stderr, "warning: credential store unavailable — API key saved in plaintext in %s\n", configPath)
}

func setupProviderOptions() []tui.SetupProviderOption {
	descriptors := providercatalog.All()
	options := make([]tui.SetupProviderOption, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if !providercatalog.RuntimeSupported(descriptor) {
			continue
		}
		options = append(options, tui.SetupProviderOption{
			ID:           descriptor.ID,
			Name:         descriptor.Name,
			DefaultModel: descriptor.DefaultModel,
			EnvVar:       setupProviderEnvVar(descriptor),
			RequiresAuth: descriptor.RequiresAuth,
			Local:        descriptor.Local,
			Recommended:  descriptor.Recommended,
		})
	}
	return options
}

func setupProviderEnvVar(descriptor providercatalog.Descriptor) string {
	for _, envVar := range descriptor.AuthEnvVars {
		if envVar = strings.TrimSpace(envVar); envVar != "" {
			return envVar
		}
	}
	return ""
}

func setupUnavailableMessage() string {
	return "interactive setup is not available: configure the provider with `qg setup qg` (see `qg setup --help`)"
}

func qgCredentialProfile(resolved config.ResolvedConfig) (config.ProviderProfile, bool) {
	for _, profile := range append([]config.ProviderProfile{resolved.Provider}, resolved.Providers...) {
		if profile.IsQGProfile() && !setupRequired(config.ResolvedConfig{Provider: profile}) {
			return profile, true
		}
	}
	return config.ProviderProfile{}, false
}

func qgCredentialPresent(resolved config.ResolvedConfig) bool {
	_, ok := qgCredentialProfile(resolved)
	return ok
}

func setupRequired(resolved config.ResolvedConfig) bool {
	if !config.HasProviderProfile(resolved.Provider) {
		return true
	}
	if _, missing := setupMissingCredentialEnv(resolved.Provider); !missing {
		return false
	}
	return !providerHasOAuthLogin(resolved.Provider, oauthLoggedInProviders())
}

func providerHasOAuthLogin(profile config.ProviderProfile, oauthLogins map[string]bool) bool {
	for _, name := range profile.OAuthLoginCandidates() {
		if oauthLogins[strings.ToLower(strings.TrimSpace(name))] {
			return true
		}
	}
	return false
}

func oauthLoggedInProviders() map[string]bool {
	out := map[string]bool{}
	store, err := oauth.NewStore(oauth.StoreOptions{})
	if err != nil {
		return out
	}
	statuses, err := store.Status(oauth.KeyPrefixProvider)
	if err != nil {
		return out
	}
	for _, status := range statuses {
		if status.HasToken {
			out[strings.ToLower(strings.TrimPrefix(status.Key, oauth.KeyPrefixProvider))] = true
		}
	}
	return out
}

func usableSavedProviders(providers []config.ProviderProfile) []config.ProviderProfile {
	logins := oauthLoggedInProviders()
	store, storeErr := config.ProviderKeyStore()
	usable := make([]config.ProviderProfile, 0, len(providers))
	for _, profile := range providers {
		if !config.HasProviderProfile(profile) {
			continue
		}
		if profile.APIKeyStored && strings.TrimSpace(profile.APIKey) == "" {
			if storeErr == nil {
				if key, ok, err := store.Get(profile.Name); err == nil && ok && strings.TrimSpace(key) != "" {
					usable = append(usable, profile)
					continue
				}
			}
			withoutMarker := profile
			withoutMarker.APIKeyStored = false
			if _, missing := setupMissingCredentialEnv(withoutMarker); !missing {
				usable = append(usable, profile)
			} else if providerHasOAuthLogin(profile, logins) {
				usable = append(usable, profile)
			}
			continue
		}
		if _, missing := setupMissingCredentialEnv(profile); !missing {
			usable = append(usable, profile)
			continue
		}
		if providerHasOAuthLogin(profile, logins) {
			usable = append(usable, profile)
		}
	}
	return usable
}

func formatSetupComplete(result tui.SetupResult) string {
	lines := []string{"QG setup complete"}
	if result.Provider.Name != "" {
		lines = append(lines, "provider: "+result.Provider.Name)
	}
	if result.Provider.Model != "" {
		lines = append(lines, "model: "+result.Provider.Model)
	}
	if result.ConfigPath != "" {
		lines = append(lines, "config: "+result.ConfigPath)
	}
	if envVar, ok := setupMissingCredentialEnv(result.Provider); ok {
		if envVar != "" {
			lines = append(lines, "next: set "+providercatalog.DisplayKeyEnv(envVar)+" in your shell or run `qg login`")
		} else {
			lines = append(lines, "next: set provider credentials in your shell")
		}
	}
	lines = append(lines, "next: "+setupCheckCommand(result.Provider.Name), "next: qg")
	lines = append(lines, "try this: "+setupTryThisExample(result.Provider))
	return strings.Join(lines, "\n")
}

func setupTryThisExample(profile config.ProviderProfile) string {
	example := `qg exec "say hello in one short sentence"`
	if model := strings.TrimSpace(profile.Model); model != "" {
		example += " --model " + setupCommandArg(model)
	}
	return example
}

func setupMissingCredentialEnv(profile config.ProviderProfile) (string, bool) {
	return profile.MissingCredentialEnv()
}

func setupCheckCommand(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "qg providers check --connectivity"
	}
	return "qg providers check " + setupCommandArg(name) + " --connectivity"
}

func setupCommandArg(value string) string {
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

func writeSetupHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg setup <provider> [flags]

Configura <provider> como o provedor ativo. A interface interativa de
configuração foi removida, então o provedor é obrigatório.

Exemplos:
  qg setup qg
  qg setup qg --api-key-env QG_API_KEY
  qg setup qg --api-key-stdin
  qg setup qg --model muse-spark-1.3-contributor

Opções:
      --name <name>             Nome do perfil de provedor
      --model <model>           Troca o modelo padrão
      --base-url <url>          Troca a URL base do provedor
      --api-key-stdin           Lê a primeira linha da entrada padrão, sem
                                eco, e salva a chave no cofre de credenciais
      --api-key-env <name>      Salva o nome da variável de ambiente
                                da chave de API; para o provedor qg prefira
                                QG_API_KEY ou QUEBRAGALHO_API_KEY
      --api-key <key>           Obsoleto: ainda salva a chave, mas ela fica
                                no histórico do shell e na lista de processos;
                                prefira --api-key-stdin ou uma
                                variável de ambiente
      --verify                  Sonda o provedor após salvar e relata um erro
                                corrigível se falhar
      --json                    Resultado da configuração em JSON
  -h, --help                    Mostra esta ajuda
`)
	return err
}
