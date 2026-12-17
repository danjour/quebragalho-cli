package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type providersAccountsArgs struct {
	positional []string
	json       bool
	noLogin    bool
	yes        bool
	help       bool
}

type providersAccountEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	SignedIn bool   `json:"signedIn"`
	Email    string `json:"email,omitempty"`
	Current  bool   `json:"current,omitempty"`
	Created  string `json:"created,omitempty"`
}

type providersAccountGroup struct {
	CatalogID string                  `json:"catalogID"`
	Name      string                  `json:"name"`
	Accounts  []providersAccountEntry `json:"accounts"`
}

func runProvidersAccounts(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if len(args) == 0 {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	command := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch command {
	case "-h", "--help", "help":
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	case "list", "ls":
		return runProvidersAccountsList(rest, stdout, stderr, deps)
	case "add":
		return runProvidersAccountsAdd(rest, stdout, stderr, deps)
	case "login":
		return runProvidersAccountsLogin(rest, stdout, stderr, deps)
	case "use":
		return runProvidersAccountsUse(rest, stdout, stderr, deps)
	case "rename":
		return runProvidersAccountsRename(rest, stdout, stderr, deps)
	case "remove", "rm":
		return runProvidersAccountsRemove(rest, stdout, stderr, deps)
	default:
		return writeExecUsageError(stderr, fmt.Sprintf("unknown providers accounts command %q", command))
	}
}

func parseProvidersAccountsArgs(args []string) (providersAccountsArgs, error) {
	var parsed providersAccountsArgs
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			parsed.help = true
		case arg == "--json":
			parsed.json = true
		case arg == "--no-login":
			parsed.noLogin = true
		case arg == "--yes" || arg == "-y":
			parsed.yes = true
		case strings.HasPrefix(arg, "-"):
			return parsed, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			parsed.positional = append(parsed.positional, arg)
		}
	}
	if parsed.help {
		return parsed, nil
	}
	return parsed, nil
}

func accountsCatalogID(input string) (providercatalog.Descriptor, error) {
	descriptor, ok := providercatalog.Get(strings.TrimSpace(input))
	if !ok {
		return providercatalog.Descriptor{}, fmt.Errorf("provedor %q não está no catálogo; veja `qg providers catalog`", input)
	}
	if !agentaccounts.Supported(descriptor.ID) {
		if descriptor.ID == "devin-agent" {
			return descriptor, errors.New("contas múltiplas ainda não são suportadas para o Devin")
		}
		return descriptor, fmt.Errorf("contas múltiplas ainda não são suportadas para %s", descriptor.Name)
	}
	return descriptor, nil
}

func readUserConfigProfiles(deps appDeps) ([]config.ProviderProfile, string, error) {
	pathFunc := deps.userConfigPath
	if pathFunc == nil {
		pathFunc = config.DefaultUserConfigPath
	}
	path, err := pathFunc()
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, path, nil
		}
		return nil, path, err
	}
	var cfg config.FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, path, fmt.Errorf("config inválida em %s: %w", path, err)
	}
	return cfg.Providers, path, nil
}

func profilesForCatalog(profiles []config.ProviderProfile, catalogID string) []config.ProviderProfile {
	matched := make([]config.ProviderProfile, 0)
	for _, profile := range profiles {
		if strings.EqualFold(strings.TrimSpace(profile.Name), catalogID) || providercatalog.NormalizeID(profile.CatalogID) == providercatalog.NormalizeID(catalogID) {
			matched = append(matched, profile)
		}
	}
	return matched
}

func currentAccountsByCatalog(deps appDeps) map[string]map[string]bool {
	profiles, _, err := readUserConfigProfiles(deps)
	if err != nil {
		return nil
	}
	current := map[string]map[string]bool{}
	for _, profile := range profiles {
		catalogID := providercatalog.NormalizeID(profile.CatalogID)
		if catalogID == "" {
			if descriptor, ok := providercatalog.Get(profile.Name); ok {
				catalogID = descriptor.ID
			}
		}
		if catalogID == "" || !agentaccounts.Supported(catalogID) {
			continue
		}
		accountID := strings.TrimSpace(profile.Account)
		if agentaccounts.IsSistema(accountID) {
			accountID = "sistema"
		}
		if current[catalogID] == nil {
			current[catalogID] = map[string]bool{}
		}
		current[catalogID][strings.ToLower(accountID)] = true
	}
	return current
}

func runProvidersAccountsList(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) > 1 {
		return writeExecUsageError(stderr, "uso: qg providers accounts list [<catalog-id>] [--json]")
	}
	catalogIDs := agentaccounts.SupportedIDs()
	descriptors := map[string]providercatalog.Descriptor{}
	for _, id := range catalogIDs {
		if descriptor, ok := providercatalog.Get(id); ok {
			descriptors[id] = descriptor
		}
	}
	if len(parsed.positional) == 1 {
		descriptor, err := accountsCatalogID(parsed.positional[0])
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
		catalogIDs = []string{descriptor.ID}
		descriptors[descriptor.ID] = descriptor
	}
	currentByCatalog := currentAccountsByCatalog(deps)
	groups := make([]providersAccountGroup, 0, len(catalogIDs))
	for _, catalogID := range catalogIDs {
		descriptor := descriptors[catalogID]
		group := providersAccountGroup{CatalogID: catalogID, Name: descriptor.Name}
		current := currentByCatalog[catalogID]
		if sistema, err := agentaccounts.DefaultAccount(catalogID); err == nil {
			signedIn, email := agentaccounts.State(catalogID, sistema)
			group.Accounts = append(group.Accounts, providersAccountEntry{
				ID: sistema.ID, Name: sistema.Name, SignedIn: signedIn, Email: email,
				Current: current["sistema"],
			})
		}
		stored, err := agentaccounts.List(catalogID)
		if err != nil {
			return writeAppError(stderr, err.Error(), exitCrash)
		}
		for _, account := range stored {
			signedIn, email := agentaccounts.State(catalogID, account)
			group.Accounts = append(group.Accounts, providersAccountEntry{
				ID: account.ID, Name: account.Name, SignedIn: signedIn, Email: email,
				Current: current[strings.ToLower(account.ID)], Created: account.Created,
			})
		}
		groups = append(groups, group)
	}
	if parsed.json {
		if err := writePrettyJSON(stdout, map[string]any{"clients": groups}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	for _, group := range groups {
		if _, err := fmt.Fprintf(stdout, "%s (%s):\n", group.CatalogID, group.Name); err != nil {
			return exitCrash
		}
		if len(group.Accounts) == 0 {
			if _, err := fmt.Fprintln(stdout, "  (nenhuma conta)"); err != nil {
				return exitCrash
			}
			continue
		}
		for _, entry := range group.Accounts {
			state := "desconectada"
			if entry.SignedIn {
				state = "conectada"
			}
			line := fmt.Sprintf("  %s (%s) — %s", entry.Name, entry.ID, state)
			if entry.Email != "" {
				line += " <" + entry.Email + ">"
			}
			if entry.Current {
				line += " [em uso]"
			}
			if _, err := fmt.Fprintln(stdout, line); err != nil {
				return exitCrash
			}
		}
	}
	return exitSuccess
}

func runProvidersAccountsAdd(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) != 2 {
		return writeExecUsageError(stderr, "uso: qg providers accounts add <catalog-id> <nome> [--no-login]")
	}
	descriptor, err := accountsCatalogID(parsed.positional[0])
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	account, err := agentaccounts.Add(descriptor.ID, parsed.positional[1])
	if err != nil {
		if errors.Is(err, agentaccounts.ErrNotFound) {
			return writeExecUsageError(stderr, err.Error())
		}
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if _, err := fmt.Fprintf(stdout, "Conta %s (%s) criada para %s em %s\n", account.Name, account.ID, descriptor.Name, account.Home); err != nil {
		return exitCrash
	}
	if parsed.noLogin {
		if _, err := fmt.Fprintf(stdout, "Login pulado. Para entrar depois: `qg providers accounts login %s %s`\n", descriptor.ID, account.ID); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	return runAccountLogin(descriptor, account, stdout, stderr, deps)
}

func runProvidersAccountsLogin(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) != 2 {
		return writeExecUsageError(stderr, "uso: qg providers accounts login <catalog-id> <conta>")
	}
	descriptor, err := accountsCatalogID(parsed.positional[0])
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if agentaccounts.IsSistema(parsed.positional[1]) && strings.TrimSpace(parsed.positional[1]) != "" {
		return writeExecUsageError(stderr, "a conta sistema usa o login padrão do cliente; entre com o próprio cliente oficial")
	}
	account, err := agentaccounts.Get(descriptor.ID, agentaccounts.Slug(parsed.positional[1]))
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	return runAccountLogin(descriptor, account, stdout, stderr, deps)
}

func runAccountLogin(descriptor providercatalog.Descriptor, account agentaccounts.Account, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	retryHint := fmt.Sprintf("`qg providers accounts login %s %s`", descriptor.ID, account.ID)
	fail := func(message string) int {
		_, _ = fmt.Fprintf(stderr, "[qg] %s\n[qg] A pasta da conta foi mantida. Para tentar de novo: %s\n", message, retryHint)
		return exitCrash
	}
	env, err := agentaccounts.Env(descriptor.ID, account.ID, os.Environ())
	if err != nil {
		return fail(err.Error())
	}
	if descriptor.Agent != nil && descriptor.Agent.LoginCommand != "" {
		lookPath := exec.LookPath
		loginPath, err := lookPath(descriptor.Agent.LoginCommand)
		if err != nil {
			if descriptor.Agent.LoginHint != "" {
				return fail(descriptor.Agent.LoginHint)
			}
			return fail("comando " + descriptor.Agent.LoginCommand + " não encontrado no PATH")
		}
		cmd := exec.Command(loginPath, descriptor.Agent.LoginArgs...)
		cmd.Env = env
		cmd.Stdin = deps.stdin
		if cmd.Stdin == nil {
			cmd.Stdin = os.Stdin
		}
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			return fail(fmt.Sprintf("login de %s não concluído: %v", account.Name, err))
		}
	} else {
		ctx, stop := signalContext()
		defer stop()
		spec, err := acpagent.SpecFor(descriptor, descriptor.Agent.AuthMethod)
		if err != nil {
			return fail(err.Error())
		}
		probe := deps.probeAgent
		if probe == nil {
			probe = acpagent.Probe
		}
		lookPath := deps.agentLookPath
		if lookPath == nil {
			lookPath = exec.LookPath
		}
		if _, err := probe(ctx, acpagent.Options{Spec: spec, LookPath: lookPath, Account: account.ID, Env: env}, spec.AuthMethod); err != nil {
			if ctx.Err() != nil {
				return fail("login cancelado")
			}
			return fail(fmt.Sprintf("login de %s não concluído: %s", account.Name, redaction.ErrorMessage(err, redaction.Options{})))
		}
	}
	signedIn, email := agentaccounts.State(descriptor.ID, account)
	state := "desconectada"
	if signedIn {
		state = "conectada"
	}
	line := fmt.Sprintf("Conta %s (%s) de %s: %s", account.Name, account.ID, descriptor.Name, state)
	if email != "" {
		line += " <" + email + ">"
	}
	if _, err := fmt.Fprintln(stdout, line); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runProvidersAccountsUse(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) != 2 {
		return writeExecUsageError(stderr, "uso: qg providers accounts use <catalog-id> <conta|sistema>")
	}
	descriptor, err := accountsCatalogID(parsed.positional[0])
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	accountID := ""
	accountName := "sistema"
	if !agentaccounts.IsSistema(parsed.positional[1]) {
		account, err := agentaccounts.Get(descriptor.ID, agentaccounts.Slug(parsed.positional[1]))
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
		accountID = account.ID
		accountName = account.Name
	}
	profiles, configPath, err := readUserConfigProfiles(deps)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	matched := profilesForCatalog(profiles, descriptor.ID)
	if len(matched) == 0 {
		return writeExecUsageError(stderr, fmt.Sprintf("nenhum perfil de %s conectado; rode `qg providers connect %s` primeiro", descriptor.Name, descriptor.ID))
	}
	for _, profile := range matched {
		updated := profile
		updated.Account = accountID
		if _, err := config.ReplaceProvider(configPath, updated, false); err != nil {
			return writeAppError(stderr, err.Error(), exitCrash)
		}
	}
	if accountID == "" {
		if _, err := fmt.Fprintf(stdout, "%s agora usa a conta sistema (login padrão) nos perfis: %s\n", descriptor.Name, strings.Join(profileNames(matched), ", ")); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintf(stdout, "%s agora usa a conta %s (%s) nos perfis: %s\n", descriptor.Name, accountName, accountID, strings.Join(profileNames(matched), ", ")); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func profileNames(profiles []config.ProviderProfile) []string {
	names := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		names = append(names, profile.Name)
	}
	return names
}

func runProvidersAccountsRename(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) != 3 {
		return writeExecUsageError(stderr, "uso: qg providers accounts rename <catalog-id> <conta> <novo-nome>")
	}
	descriptor, err := accountsCatalogID(parsed.positional[0])
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if agentaccounts.IsSistema(parsed.positional[1]) && strings.TrimSpace(parsed.positional[1]) != "" {
		return writeExecUsageError(stderr, "a conta sistema não pode ser renomeada")
	}
	account, err := agentaccounts.Get(descriptor.ID, agentaccounts.Slug(parsed.positional[1]))
	if err != nil {
		if errors.Is(err, agentaccounts.ErrNotFound) {
			return writeExecUsageError(stderr, err.Error())
		}
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	renamed, err := agentaccounts.Rename(descriptor.ID, account.ID, parsed.positional[2])
	if err != nil {
		if errors.Is(err, agentaccounts.ErrNotFound) {
			return writeExecUsageError(stderr, err.Error())
		}
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	if _, err := fmt.Fprintf(stdout, "Conta %s (%s) de %s renomeada para %s\n", account.Name, account.ID, descriptor.Name, renamed.Name); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runProvidersAccountsRemove(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseProvidersAccountsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeProvidersAccountsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if len(parsed.positional) != 2 {
		return writeExecUsageError(stderr, "uso: qg providers accounts remove <catalog-id> <conta> [--yes]")
	}
	descriptor, err := accountsCatalogID(parsed.positional[0])
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if agentaccounts.IsSistema(parsed.positional[1]) && strings.TrimSpace(parsed.positional[1]) != "" {
		return writeExecUsageError(stderr, "a conta sistema não pode ser removida")
	}
	account, err := agentaccounts.Get(descriptor.ID, agentaccounts.Slug(parsed.positional[1]))
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	profiles, configPath, err := readUserConfigProfiles(deps)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	using := make([]config.ProviderProfile, 0)
	seenUsing := map[string]bool{}
	for _, profile := range profiles {
		key := strings.ToLower(strings.TrimSpace(profile.Name))
		if seenUsing[key] {
			continue
		}
		catalogID := providercatalog.NormalizeID(profile.CatalogID)
		if catalogID == "" {
			if found, ok := providercatalog.Get(profile.Name); ok && found.Agent != nil {
				catalogID = found.ID
			}
		}
		if catalogID != descriptor.ID && !strings.EqualFold(strings.TrimSpace(profile.Name), descriptor.ID) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(profile.Account), account.ID) {
			seenUsing[key] = true
			using = append(using, profile)
		}
	}
	accountDir := accountDirOf(account)
	if !parsed.yes {
		if _, err := fmt.Fprintf(stdout, "Nada foi removido. Seria apagada a pasta da conta %s (%s) de %s: %s\n", account.Name, account.ID, descriptor.Name, accountDir); err != nil {
			return exitCrash
		}
		if len(using) > 0 {
			_, _ = fmt.Fprintf(stdout, "Os perfis %s voltariam para a conta sistema.\n", strings.Join(profileNames(using), ", "))
		}
		if descriptor.ID == "claude-agent" {
			_, _ = fmt.Fprintln(stdout, "Observação: no macOS o login do Claude também deixou uma entrada no Keychain, que não é removida.")
		}
		_, _ = fmt.Fprintf(stdout, "Para remover de verdade, rode: `qg providers accounts remove %s %s --yes`\n", descriptor.ID, account.ID)
		return exitUsage
	}
	if err := agentaccounts.Remove(descriptor.ID, account.ID); err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	for _, profile := range using {
		updated := profile
		updated.Account = ""
		if _, err := config.ReplaceProvider(configPath, updated, false); err != nil {
			return writeAppError(stderr, err.Error(), exitCrash)
		}
	}
	if _, err := fmt.Fprintf(stdout, "Conta %s (%s) de %s removida: %s\n", account.Name, account.ID, descriptor.Name, accountDir); err != nil {
		return exitCrash
	}
	if len(using) > 0 {
		if _, err := fmt.Fprintf(stdout, "Os perfis %s voltaram para a conta sistema.\n", strings.Join(profileNames(using), ", ")); err != nil {
			return exitCrash
		}
	}
	if descriptor.ID == "claude-agent" {
		if _, err := fmt.Fprintln(stdout, "Observação: no macOS o login do Claude também deixou uma entrada no Keychain, que não é removida."); err != nil {
			return exitCrash
		}
	}
	return exitSuccess
}

func accountDirOf(account agentaccounts.Account) string {
	if account.Home != "" {
		return strings.TrimSuffix(account.Home, string(os.PathSeparator)+"home")
	}
	return account.Home
}

func writeProvidersAccountsHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <nome> [--no-login]
  qg providers accounts login <catalog-id> <conta>
  qg providers accounts use <catalog-id> <conta|sistema>
  qg providers accounts rename <catalog-id> <conta> <novo-nome>
  qg providers accounts remove <catalog-id> <conta> [--yes]

Contas nomeadas por cliente oficial (claude-agent, codex-agent e
antigravity-agent): cada conta é uma pasta com o login daquele cliente, e o
perfil conectado passa a usar essa conta. A conta sistema é o login padrão,
sem pasta própria do qg. Contas múltiplas ainda não são suportadas para o
Devin.

List mostra a conta sistema e as contas salvas de cada cliente, com o estado
(conectada ou desconectada), o e-mail quando conhecido e a conta em uso.
Add cria a pasta da conta e entra com o cliente oficial apontado para ela;
--no-login só cria a pasta. Login entra de novo numa conta existente. Use
define qual conta o perfil do cliente usa (sistema volta ao padrão). Rename
muda só o nome exibido da conta, sem mudar a pasta dela. Remove
apaga a pasta da conta (exige --yes) e volta os perfis que a usavam para a
conta sistema.

Opções:
      --json                    Imprime a lista em JSON (list)
      --no-login                Só cria a pasta da conta (add)
      --yes                     Confirma a remoção da pasta da conta (remove)
  -h, --help                    Mostra esta ajuda
`)
	return err
}
