package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func defaultValidateLoginKey(ctx context.Context, key string) error {
	descriptor, err := providercatalog.Require(providercatalog.QGID)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	return validateQuebraGalhoKey(ctx, descriptor.DefaultBaseURL, key, client)
}

func defaultValidateEndpointKey(ctx context.Context, baseURL, key string) error {
	client := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return validateQuebraGalhoKey(ctx, baseURL, key, client)
}

func validateQuebraGalhoKey(ctx context.Context, baseURL, key string, client *http.Client) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("API key is empty")
	}
	url := strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build validation request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reach the gateway: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("the gateway rejected the API key (HTTP %d)", resp.StatusCode)
	}
	return fmt.Errorf("unexpected gateway response (HTTP %d)", resp.StatusCode)
}

func runLogin(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseLoginArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeLoginHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if parsed.device {
		return runLoginDevice(stdout, stderr, deps, parsed.noBrowser)
	}
	key := strings.TrimSpace(parsed.apiKey)
	keyPrompt := "Chave de API do Quebra Galho: "
	if parsed.baseURL != "" {
		keyPrompt = "Chave de API de " + parsed.name + ": "
	}
	if key == "" {
		key, err = readLoginKeyPrompt(stdout, deps.stdin, keyPrompt)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if key == "" {
		return writeExecUsageError(stderr, "Chave de API obrigatória: cole quando for pedido ou passe --api-key")
	}
	validate := deps.validateLoginKey
	if parsed.baseURL != "" {
		endpointValidate := deps.validateEndpointKey
		if endpointValidate == nil {
			return writeAppError(stderr, "login validator unavailable", exitCrash)
		}
		validate = func(ctx context.Context, key string) error { return endpointValidate(ctx, parsed.baseURL, key) }
	}
	if validate == nil {
		return writeAppError(stderr, "login validator unavailable", exitCrash)
	}
	ctx, stop := signalContext()
	defer stop()
	if validateErr := validate(ctx, key); validateErr != nil {
		msg := redaction.RedactString(validateErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, "Não foi possível concluir o login. Detalhe: "+msg, exitProvider)
	}
	result, saveErr := saveSetupProvider(deps, tui.SetupSelection{
		CatalogID: providercatalog.QGID,
		Name:      parsed.name,
		BaseURL:   parsed.baseURL,
		Model:     parsed.model,
		APIKey:    key,
	}, setupSaveOptions{})
	if saveErr != nil {
		msg := redaction.RedactString(saveErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, msg, exitCrash)
	}
	if result.KeyStoreFallback {
		warnKeyStoreFallback(stderr, result.ConfigPath)
	}
	if _, err := fmt.Fprintf(stdout, "Chave de API validada e salva.\nProvedor %s agora ativo (config: %s).\n", result.Provider.Name, result.ConfigPath); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type qgDeviceAPI interface {
	RequestDeviceCode(ctx context.Context) (qgaccount.DeviceAuth, error)
	PollDeviceToken(ctx context.Context, auth qgaccount.DeviceAuth, opts qgaccount.DevicePollOptions) (string, error)
}

var _ qgDeviceAPI = (*qgaccount.Client)(nil)

func qgDeviceClient(deps appDeps) (qgDeviceAPI, error) {
	if deps.newQGDeviceClient != nil {
		return deps.newQGDeviceClient()
	}
	return qgaccount.NewClient(""), nil
}

func runLoginDevice(stdout io.Writer, stderr io.Writer, deps appDeps, noBrowser bool) int {
	client, err := qgDeviceClient(deps)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	ctx, stop := signalContext()
	defer stop()
	auth, err := client.RequestDeviceCode(ctx)
	if err != nil {
		msg := redaction.ErrorMessage(err, redaction.Options{})
		return writeAppError(stderr, "Não foi possível concluir o login via dispositivo. Detalhe: "+msg, exitProvider)
	}
	uri := auth.VerificationURIComplete
	if uri == "" {
		uri = auth.VerificationURI
	}
	if _, err := fmt.Fprintf(stdout, "Aprove o acesso em:\n  %s\nCódigo: %s\n\nAguardando aprovação…\n", uri, auth.UserCode); err != nil {
		return exitCrash
	}
	if !noBrowser && deps.openBrowser != nil {
		openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := deps.openBrowser(openCtx, uri); err != nil {
			_, _ = fmt.Fprintf(stderr, "não foi possível abrir o navegador (%v); abra o link acima manualmente\n", err)
		}
		cancel()
	}
	key, err := client.PollDeviceToken(ctx, auth, qgaccount.DevicePollOptions{})
	if err != nil {
		msg := redaction.ErrorMessage(err, redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, "Não foi possível concluir o login via dispositivo. Detalhe: "+msg, exitProvider)
	}
	if deps.validateLoginKey == nil {
		return writeAppError(stderr, "login validator unavailable", exitCrash)
	}
	if validateErr := deps.validateLoginKey(ctx, key); validateErr != nil {
		msg := redaction.RedactString(validateErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, "Não foi possível concluir o login. Detalhe: "+msg, exitProvider)
	}
	result, saveErr := saveSetupProvider(deps, tui.SetupSelection{
		CatalogID: providercatalog.QGID,
		APIKey:    key,
	}, setupSaveOptions{})
	if saveErr != nil {
		msg := redaction.RedactString(saveErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, msg, exitCrash)
	}
	if result.KeyStoreFallback {
		warnKeyStoreFallback(stderr, result.ConfigPath)
	}
	if _, err := fmt.Fprintf(stdout, "Chave de API validada e salva.\nProvedor %s agora ativo (config: %s).\n", result.Provider.Name, result.ConfigPath); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type loginArgs struct {
	apiKey                  string
	baseURL, name, model    string
	device, noBrowser, help bool
}

func parseLoginArgs(args []string) (loginArgs, error) {
	var parsed loginArgs
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return loginArgs{help: true}, nil
		case arg == "--api-key":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.apiKey = value
			i = next
		case strings.HasPrefix(arg, "--api-key="):
			value, err := requiredInlineFlagValue(arg, "--api-key")
			if err != nil {
				return loginArgs{}, err
			}
			parsed.apiKey = value
		case arg == "--base-url" || arg == "--name" || arg == "--model":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.setEndpointFlag(arg, value)
			i = next
		case strings.HasPrefix(arg, "--base-url=") || strings.HasPrefix(arg, "--name=") || strings.HasPrefix(arg, "--model="):
			flag, _, _ := strings.Cut(arg, "=")
			value, err := requiredInlineFlagValue(arg, flag)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.setEndpointFlag(flag, value)
		case arg == "--device":
			parsed.device = true
		case arg == "--no-browser":
			parsed.noBrowser = true
		case strings.HasPrefix(arg, "-"):
			return loginArgs{}, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			return loginArgs{}, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
		}
	}
	if parsed.device && strings.TrimSpace(parsed.apiKey) != "" {
		return loginArgs{}, execUsageError{"--device and --api-key are mutually exclusive"}
	}
	if parsed.noBrowser && !parsed.device {
		return loginArgs{}, execUsageError{"--no-browser requires --device"}
	}
	if err := parsed.validateEndpoint(); err != nil {
		return loginArgs{}, err
	}
	return parsed, nil
}

func (a *loginArgs) setEndpointFlag(flag, value string) {
	value = strings.TrimSpace(value)
	switch flag {
	case "--base-url":
		a.baseURL = value
	case "--name":
		a.name = value
	case "--model":
		a.model = value
	}
}

func (a loginArgs) validateEndpoint() error {
	if a.baseURL == "" {
		if a.name != "" {
			return execUsageError{"--name requires --base-url"}
		}
		if a.model != "" {
			return execUsageError{"--model requires --base-url"}
		}
		return nil
	}
	if a.device {
		return execUsageError{"--device and --base-url are mutually exclusive"}
	}
	if a.name == "" {
		return execUsageError{"--base-url requires --name <profile> (the name of the saved endpoint profile)"}
	}
	if strings.EqualFold(a.name, providercatalog.QGID) {
		return execUsageError{fmt.Sprintf("--name %q is reserved for the Quebra Galho gateway; pick another profile name", a.name)}
	}
	if oauth.ValidateProviderName(a.name) != nil {
		return execUsageError{fmt.Sprintf("invalid --name %q: use letters, digits, '.', '_' or '-' (max 64)", a.name)}
	}
	u, err := neturl.Parse(a.baseURL)
	switch {
	case err != nil:
		return execUsageError{"invalid --base-url: not a valid URL (expected e.g. https://gateway.example.com/v1)"}
	case u.User != nil:
		return execUsageError{"--base-url must not embed credentials (user:password@); use --api-key or the prompt"}
	case u.Hostname() == "":
		return execUsageError{"--base-url needs a host, e.g. https://gateway.example.com/v1"}
	case u.RawQuery != "" || u.Fragment != "":
		return execUsageError{"--base-url must not contain a query string or fragment"}
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && baseURLIsLoopback(a.baseURL):
		return nil
	default:
		return execUsageError{"--base-url must use https (http is accepted only for localhost and private-network hosts)"}
	}
}

func readLoginKeyPrompt(stdout io.Writer, stdin io.Reader, prompt string) (string, error) {
	if stdin == nil {
		return "", nil
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if _, err := fmt.Fprint(stdout, prompt); err != nil {
			return "", err
		}
		hidden, err := term.ReadPassword(int(file.Fd()))
		_, _ = fmt.Fprintln(stdout)
		if err != nil {
			return "", fmt.Errorf("read API key: %w", err)
		}
		return strings.TrimSpace(string(hidden)), nil
	}
	if _, err := fmt.Fprint(stdout, prompt); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read API key: %w", err)
	}
	return strings.TrimSpace(line), nil
}

func writeLoginHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg login [--api-key <key>]
  qg login --device [--no-browser]
  qg login --base-url <url> --name <perfil> [--model <modelo>] [--api-key <key>]

Valida uma chave de API do Quebra Galho em GET /v1/models e a salva no
cofre de credenciais (provedor qg, ativado). Sem --api-key, a chave é
pedida no terminal, oculta em um TTY. Se o cofre
de credenciais estiver indisponível, a chave é
gravada em config.json em texto puro e um aviso é mostrado.

--device inicia o fluxo device no navegador: aprove o código mostrado no
link impresso e a chave de API da conta é buscada e salva automaticamente.
O link abre no seu navegador; --no-browser só o imprime (SSH, headless).

--base-url usa outro endpoint compatível com OpenAI (gateway, proxy,
OpenRouter, LiteLLM, Ollama…): a chave é validada em GET <url>/models e
salva no cofre como o perfil --name, que passa a ficar ativo; o perfil qg
não é alterado. A URL precisa ser https (http só para localhost e redes
privadas) e não pode conter usuário:senha. --model define o modelo padrão
do perfil, já que o modelo padrão do catálogo qg não existe em outro
endpoint. Endpoints locais sem autenticação aceitam qualquer chave.

Precedência da chave em runtime: uma chave inline no perfil (e
`+"`qg exec --api-key <key>`"+` naquela execução) vale mais que QG_API_KEY (ou
QUEBRAGALHO_API_KEY) do ambiente, que vale mais que a chave salva.
`)
	return err
}
