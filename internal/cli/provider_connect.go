package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerconnect"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerurl"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type providersConnectArgs struct {
	catalogID      string
	apiKey         string
	apiKeyStdin    bool
	apiKeyFromArgv bool
	baseURL        string
	name           string
	model          string
	authMethod     string
	help           bool
}

func runProvidersConnect(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersConnectArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	descriptor, ok := providercatalog.Get(parsed.catalogID)
	if !ok || (!descriptor.APIKey && descriptor.Agent == nil) {
		return writeExecUsageError(stderr, fmt.Sprintf("provedor %q não está no catálogo; veja `qg providers catalog`", parsed.catalogID))
	}
	if descriptor.Agent != nil {
		return runProvidersConnectAgent(parsed, descriptor, stdout, stderr, deps)
	}
	if parsed.authMethod != "" {
		return writeExecUsageError(stderr, "--auth-method só vale para o login pelo cliente oficial (claude-agent, codex-agent, gemini-agent, grok-agent, antigravity-agent, devin-agent)")
	}
	if parsed.apiKeyFromArgv {
		warnAPIKeyArgv(stderr)
	}
	return runProvidersConnectAPIKey(parsed, descriptor, stdout, stderr, deps)
}

func runProvidersConnectAPIKey(parsed providersConnectArgs, descriptor providercatalog.Descriptor, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	switch {
	case descriptor.CustomBaseURL && parsed.baseURL == "":
		return writeExecUsageError(stderr, fmt.Sprintf("%s precisa de --base-url <url> (ex.: https://gateway.example.com/v1)", descriptor.Name))
	case !descriptor.CustomBaseURL && parsed.baseURL != "":
		return writeExecUsageError(stderr, fmt.Sprintf("--base-url não vale para %s; para outro endpoint compatível com OpenAI use `qg providers connect custom --base-url <url>`", descriptor.Name))
	}
	if parsed.baseURL != "" {
		if err := providerurl.Validate(parsed.baseURL); err != nil {
			return writeExecUsageError(stderr, "--base-url: "+err.Error())
		}
	}
	key := strings.TrimSpace(parsed.apiKey)
	if parsed.apiKeyStdin {
		var err error
		key, err = readAPIKeyStdin(deps.stdin, stderr)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if key == "" {
		var err error
		key, err = readLoginKeyPrompt(stdout, deps.stdin, "Chave de API de "+descriptor.Name+": ")
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if key == "" {
		return writeExecUsageError(stderr, "Chave de API obrigatória: cole quando for pedido ou use --api-key-stdin")
	}
	switch descriptor.ID {
	case "openai", "anthropic", "google":
		if _, err := fmt.Fprintf(stderr, "Para usar o plano (conta) em vez de chave, use `qg providers connect codex-agent` / `claude-agent` / `gemini-agent` / `grok-agent` / `antigravity-agent` / `devin-agent` (o `/connect` no TUI também faz).\n"); err != nil {
			return exitCrash
		}
	}
	ctx, stop := signalContext()
	defer stop()
	result, err := newProviderConnector(deps).ConnectAPIKey(ctx, providerconnect.APIKeyRequest{
		CatalogID: descriptor.ID,
		Name:      parsed.name,
		BaseURL:   parsed.baseURL,
		Key:       key,
		Model:     parsed.model,
		Activate:  true,
	})
	if err != nil {
		return writeProviderConnectError(stderr, err, key)
	}
	if _, err := fmt.Fprintf(stdout, "Chave de API validada e guardada no cofre de credenciais.\n%s\n", connectedProviderLine(result)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

// runProvidersConnectAgent connects an official client the user installed. The
// login stays with that client: no key is asked for and none is stored.
func runProvidersConnectAgent(parsed providersConnectArgs, descriptor providercatalog.Descriptor, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	switch {
	case parsed.apiKeyStdin || parsed.apiKeyFromArgv:
		return writeExecUsageError(stderr, fmt.Sprintf("%s entra pela conta do cliente oficial: não use --api-key nem --api-key-stdin", descriptor.Name))
	case parsed.baseURL != "":
		return writeExecUsageError(stderr, fmt.Sprintf("--base-url não vale para %s: o cliente oficial usa o endereço dele", descriptor.Name))
	case parsed.model != "":
		return writeExecUsageError(stderr, fmt.Sprintf("--model não vale para %s: o modelo é escolhido dentro do cliente oficial", descriptor.Name))
	}
	ctx, stop := signalContext()
	defer stop()
	result, err := newProviderConnector(deps).ConnectAgent(ctx, providerconnect.AgentRequest{
		CatalogID:  descriptor.ID,
		Name:       parsed.name,
		AuthMethod: parsed.authMethod,
		Activate:   true,
	})
	if err != nil {
		return writeProviderConnectError(stderr, err, "")
	}
	if _, err := fmt.Fprintf(stdout, "Cliente oficial verificado. O login continua com ele; o qg não guarda credencial.\n%s\nO cliente roda as próprias ferramentas na pasta do projeto, fora do isolamento do qg; o que ele pede para aprovar é recusado e as ferramentas do qg não são oferecidas a ele.\n", connectedProviderLine(result)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runProvidersDisconnect(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseProviderNamesArgs(args, 1, "uso: qg providers disconnect <nome>")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	name := strings.TrimSpace(options.names[0])
	result, err := newProviderConnector(deps).Disconnect(name)
	if err != nil {
		if errors.Is(err, providerconnect.ErrNotConnected) {
			return writeAppError(stderr, fmt.Sprintf("%s não está conectado; nada foi removido", name), exitCrash)
		}
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, map[string]any{"disconnected": name}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if result.Method == providerconnect.MethodAgent {
		if _, err := fmt.Fprintf(stdout, "Perfil %s removido. O login do cliente oficial não foi tocado; para sair da conta, use o próprio cliente.\n", name); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "Desconectado de %s: login e chave apagados. O perfil continua salvo; conecte de novo com `%s`.\n", result.Name, providerconnect.ReconnectCommand(config.ProviderProfile{Name: result.Name, CatalogID: result.CatalogID})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func parseProvidersConnectArgs(args []string) (providersConnectArgs, error) {
	var parsed providersConnectArgs
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return providersConnectArgs{help: true}, nil
		case arg == "--api-key-stdin":
			parsed.apiKeyStdin = true
		case arg == "--api-key" || arg == "--base-url" || arg == "--name" || arg == "--model" || arg == "--auth-method":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return providersConnectArgs{}, err
			}
			parsed.setValue(arg, value)
			i = next
		case strings.HasPrefix(arg, "--api-key=") || strings.HasPrefix(arg, "--base-url=") || strings.HasPrefix(arg, "--name=") || strings.HasPrefix(arg, "--model=") || strings.HasPrefix(arg, "--auth-method="):
			flag, _, _ := strings.Cut(arg, "=")
			value, err := requiredInlineFlagValue(arg, flag)
			if err != nil {
				return providersConnectArgs{}, err
			}
			parsed.setValue(flag, value)
		case strings.HasPrefix(arg, "-"):
			return providersConnectArgs{}, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		case parsed.catalogID != "":
			return providersConnectArgs{}, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
		default:
			parsed.catalogID = strings.TrimSpace(arg)
		}
	}
	if parsed.catalogID == "" {
		return providersConnectArgs{}, execUsageError{"uso: qg providers connect <catálogo> [flags] (veja `qg providers catalog`)"}
	}
	if parsed.apiKeyFromArgv && parsed.apiKeyStdin {
		return providersConnectArgs{}, execUsageError{"use --api-key ou --api-key-stdin, não os dois"}
	}
	return parsed, nil
}

func (a *providersConnectArgs) setValue(flag string, value string) {
	value = strings.TrimSpace(value)
	switch flag {
	case "--api-key":
		a.apiKey = value
		a.apiKeyFromArgv = true
	case "--base-url":
		a.baseURL = value
	case "--name":
		a.name = value
	case "--model":
		a.model = value
	case "--auth-method":
		a.authMethod = value
	}
}

func oauthLinkOpener(ctx context.Context, stdout io.Writer, stderr io.Writer, deps appDeps, noBrowser bool) func(string) error {
	return func(authURL string) error {
		if _, err := fmt.Fprintf(stdout, "Autorize o acesso em:\n  %s\n\nAguardando aprovação…\n", authURL); err != nil {
			return err
		}
		if noBrowser || deps.openBrowser == nil {
			return nil
		}
		openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := deps.openBrowser(openCtx, authURL); err != nil {
			_, _ = fmt.Fprintf(stderr, "não foi possível abrir o navegador (%v); abra o link acima manualmente\n", err)
		}
		return nil
	}
}

func connectedProviderLine(result providerconnect.Result) string {
	method := "chave de API"
	switch result.Method {
	case providerconnect.MethodOAuth:
		method = "conta"
	case providerconnect.MethodAgent:
		method = "cliente oficial"
	}
	display := strings.TrimSpace(result.ModelName)
	if display == "" {
		display = result.Model
	}
	line := fmt.Sprintf("Provedor %s conectado (%s, modelo %s)", result.Name, method, display)
	if result.Active {
		return line + " e agora ativo."
	}
	return line + "."
}

func writeProviderConnectError(stderr io.Writer, err error, key string) int {
	message := redaction.RedactString(err.Error(), redaction.Options{ExtraSecretValues: []string{key}})
	var baseURLErr *providerurl.Error
	switch {
	case errors.Is(err, context.Canceled):
		return writeAppError(stderr, "conexão cancelada; nada foi salvo", exitCrash)
	case errors.Is(err, providerconnect.ErrKeyValidation):
		return writeAppError(stderr, "Não foi possível conectar. Detalhe: "+message, exitProvider)
	case errors.Is(err, providerconnect.ErrSecureStoreRequired):
		return writeAppError(stderr, message, exitCrash)
	case errors.As(err, &baseURLErr),
		errors.Is(err, providerconnect.ErrInvalidName),
		errors.Is(err, providerconnect.ErrEmptyKey),
		errors.Is(err, providerconnect.ErrModelRequired),
		errors.Is(err, providerconnect.ErrBaseURLRequired),
		errors.Is(err, providerconnect.ErrBaseURLNotAllowed),
		errors.Is(err, providerconnect.ErrAPIKeyUnavailable),
		errors.Is(err, providerconnect.ErrUnknownProvider):
		return writeExecUsageError(stderr, message)
	default:
		return writeAppError(stderr, "Não foi possível conectar. Detalhe: "+message, exitProvider)
	}
}
