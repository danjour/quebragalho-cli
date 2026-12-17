package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

const accountAddValue = "__add__"

const accountSwitchPendingText = "A troca de conta vale a partir da próxima mensagem; espere a resposta atual terminar."

type accountNamePrompt struct{}

type accountLoginPending struct {
	catalogID   string
	profileName string
	account     agentaccounts.Account
	seq         int
}

type accountLoginDoneMsg struct {
	seq       int
	catalogID string
	accountID string
	err       error
}

func (m model) activeAccountCatalog() (string, bool) {
	if descriptor, ok := m.activeProviderDescriptor(); ok && agentaccounts.Supported(descriptor.ID) {
		return descriptor.ID, true
	}
	if id := strings.TrimSpace(m.providerProfile.CatalogID); agentaccounts.Supported(id) {
		return id, true
	}
	return "", false
}

func accountEntries(catalogID string) ([]agentaccounts.Account, error) {
	entries := []agentaccounts.Account{}
	if sistema, err := agentaccounts.DefaultAccount(catalogID); err == nil {
		entries = append(entries, sistema)
	}
	stored, err := agentaccounts.List(catalogID)
	if err != nil {
		return nil, err
	}
	return append(entries, stored...), nil
}

func resolveAccountArg(catalogID string, arg string) (agentaccounts.Account, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return agentaccounts.Account{}, false
	}
	if agentaccounts.IsSistema(arg) {
		account, err := agentaccounts.DefaultAccount(catalogID)
		return account, err == nil
	}
	entries, err := accountEntries(catalogID)
	if err != nil {
		return agentaccounts.Account{}, false
	}
	slug := agentaccounts.Slug(arg)
	for _, account := range entries {
		if strings.EqualFold(account.ID, arg) || strings.EqualFold(account.Name, arg) || (slug != "" && strings.EqualFold(account.ID, slug)) {
			return account, true
		}
	}
	return agentaccounts.Account{}, false
}

func availableAccountNames(catalogID string) string {
	entries, err := accountEntries(catalogID)
	if err != nil || len(entries) == 0 {
		return "sistema"
	}
	names := make([]string, 0, len(entries))
	for _, account := range entries {
		names = append(names, displayValue(account.Name, account.ID))
	}
	return strings.Join(names, ", ")
}

func (m model) currentAccountID() string {
	account := strings.TrimSpace(m.providerProfile.Account)
	if agentaccounts.IsSistema(account) {
		return "sistema"
	}
	return account
}

func accountPickerItem(catalogID string, account agentaccounts.Account, current bool) pickerItem {
	signedIn, email := agentaccounts.State(catalogID, account)
	state := "desconectada"
	if signedIn {
		state = "conectada"
	}
	meta := state
	if email != "" {
		meta += " · " + email
	}
	label := displayValue(account.Name, account.ID)
	if current {
		meta += " · atual"
		label += " (atual)"
	}
	return pickerItem{Label: label, Value: account.ID, Meta: meta}
}

func (m model) openAccountPicker(catalogID string) (model, tea.Cmd) {
	entries, err := accountEntries(catalogID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	currentID := m.currentAccountID()
	items := make([]pickerItem, 0, len(entries)+1)
	selected := 0
	for _, account := range entries {
		current := strings.EqualFold(account.ID, currentID)
		if current {
			selected = len(items)
		}
		items = append(items, accountPickerItem(catalogID, account, current))
	}
	items = append(items, pickerItem{Label: "Adicionar conta…", Value: accountAddValue})
	m.picker = &commandPicker{kind: pickerAccount, title: "Escolher conta", items: items, allItems: append([]pickerItem{}, items...), selected: selected}
	m.clearSuggestions()
	return m, nil
}

func (m model) dispatchAccountCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\nContas só existem para Claude, Codex e Antigravity."})
		return m, nil
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingText})
		return m, nil
	}
	arg := strings.TrimSpace(command.text)
	if arg != "" {
		account, found := resolveAccountArg(catalogID, arg)
		if !found {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: fmt.Sprintf("Conta\nConta %q não encontrada. Disponíveis: %s", arg, availableAccountNames(catalogID))})
			return m, nil
		}
		return m.switchOrLoginAccount(catalogID, account)
	}
	return m.openAccountPicker(catalogID)
}

func (m model) switchOrLoginAccount(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingText})
		return m, nil
	}
	if !agentaccounts.IsSistema(account.ID) {
		if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
			name := displayValue(account.Name, account.ID)
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: fmt.Sprintf("Conta %s está desconectada; iniciando o login antes da troca.", name)})
			return m.startAccountLogin(catalogID, account)
		}
	}
	return m.applyAccountSwitch(catalogID, account)
}

func (m model) applyAccountSwitch(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	if m.newProvider == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\nProvedor não pode ser reconstruído nesta sessão."})
		return m, nil
	}
	nextProfile := m.switchableActiveProfile()
	if strings.TrimSpace(nextProfile.CatalogID) == "" {
		nextProfile.CatalogID = catalogID
	}
	if agentaccounts.IsSistema(account.ID) {
		nextProfile.Account = ""
	} else {
		nextProfile.Account = account.ID
	}
	nextProfile = m.profileWithCredential(nextProfile)
	metadata, err := providers.ResolveRuntimeMetadata(nextProfile, providers.Options{})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	nextProvider, err := m.newProvider(nextProfile)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	modelID := displayValue(m.modelName, nextProfile.Model)
	m, err = m.applySwitchedProvider(nextProfile, metadata, nextProvider, modelID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	for index := range m.savedProviders {
		if strings.EqualFold(strings.TrimSpace(m.savedProviders[index].Name), strings.TrimSpace(nextProfile.Name)) {
			m.savedProviders[index].Account = nextProfile.Account
		}
	}
	m.invalidateModelPickerDiscovery(profileDiscoveryKey(nextProfile))
	_, persistErr := m.persistSelectedAccount(nextProfile)
	name := displayValue(account.Name, account.ID)
	_, email := agentaccounts.State(catalogID, account)
	text := ""
	if email != "" {
		text = fmt.Sprintf("Conta trocada para %s (%s). A próxima mensagem usa essa conta.", name, email)
	} else {
		text = fmt.Sprintf("Conta trocada para %s. A próxima mensagem usa essa conta.", name)
	}
	if persistErr != nil {
		text += " Não foi possível salvar a escolha: " + persistErr.Error()
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m, m.activeProviderDiscoveryCmd()
}

func (m model) persistSelectedAccount(profile config.ProviderProfile) (bool, error) {
	path := strings.TrimSpace(m.userConfigPath)
	if path == "" {
		return false, nil
	}
	name := strings.TrimSpace(profile.Name)
	if name == "" {
		return false, nil
	}
	persisted, err := config.ProviderPersisted(path, name)
	if err != nil {
		return false, err
	}
	if !persisted {
		return false, nil
	}
	if _, err := config.SetProviderAccount(path, name, profile.Account); err != nil {
		return false, err
	}
	return true, nil
}

func (m model) startAccountLogin(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	descriptor, ok := providercatalog.Get(catalogID)
	if !ok || descriptor.Agent == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\nprovedor desconhecido"})
		return m, nil
	}
	m.accountLoginSeq++
	seq := m.accountLoginSeq
	m.accountLogin = &accountLoginPending{catalogID: catalogID, profileName: strings.TrimSpace(m.switchableActiveProfile().Name), account: account, seq: seq}
	if strings.TrimSpace(descriptor.Agent.LoginCommand) != "" {
		cmd, err := buildOfficialLoginCmdForAccount(catalogID, account.ID)
		if err != nil {
			m.accountLogin = nil
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
			return m, nil
		}
		return m, tea.ExecProcess(cmd, func(execErr error) tea.Msg {
			return accountLoginDoneMsg{seq: seq, catalogID: catalogID, accountID: account.ID, err: execErr}
		})
	}
	spec, err := acpagent.SpecFor(descriptor, descriptor.Agent.AuthMethod)
	if err != nil {
		m.accountLogin = nil
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	env, err := agentaccounts.Env(catalogID, account.ID, os.Environ())
	if err != nil {
		m.accountLogin = nil
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
		defer cancel()
		_, err := acpagent.Probe(ctx, acpagent.Options{Spec: spec, LookPath: exec.LookPath, Account: account.ID, Env: env}, spec.AuthMethod)
		return accountLoginDoneMsg{seq: seq, catalogID: catalogID, accountID: account.ID, err: err}
	}
}

func (m model) applyAccountLoginDone(msg accountLoginDoneMsg) (tea.Model, tea.Cmd) {
	pending := m.accountLogin
	if pending == nil || pending.seq != msg.seq {
		return m, nil
	}
	m.accountLogin = nil
	if msg.err != nil {
		text := fmt.Sprintf("Login da conta %s não concluído: %s. A pasta da conta foi mantida; para tentar de novo rode /conta %s.", displayValue(pending.account.Name, msg.accountID), redaction.RedactString(msg.err.Error(), redaction.Options{}), msg.accountID)
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return m, nil
	}
	if activeCatalogID, ok := m.activeAccountCatalog(); !ok || activeCatalogID != msg.catalogID || strings.TrimSpace(m.switchableActiveProfile().Name) != pending.profileName {
		text := fmt.Sprintf("Login da conta %s concluído. O provedor ativo mudou; para usar essa conta rode /conta %s.", displayValue(pending.account.Name, pending.account.ID), msg.accountID)
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return m, nil
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingText})
		return m, nil
	}
	account, err := agentaccounts.Get(msg.catalogID, msg.accountID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	return m.applyAccountSwitch(msg.catalogID, account)
}

func (m model) openAccountNamePrompt() model {
	m.clearComposer()
	m.input.SetValue("")
	m.input.CursorEnd()
	m.accountNamePrompt = &accountNamePrompt{}
	return m
}

func (m model) handleAccountNamePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		m.accountNamePrompt = nil
		m.clearComposer()
		return m, nil
	case keyIs(msg, tea.KeyEnter):
		name := m.input.Value()
		m.accountNamePrompt = nil
		m.clearComposer()
		return m.submitAccountName(name)
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
}

func (m model) submitAccountName(name string) (model, tea.Cmd) {
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\nContas só existem para Claude, Codex e Antigravity."})
		return m, nil
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingText})
		return m, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\nInforme um nome para a nova conta."})
		return m, nil
	}
	account, err := agentaccounts.Add(catalogID, name)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: "Conta\n" + err.Error()})
		return m, nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: fmt.Sprintf("Conta %s criada; iniciando o login.", displayValue(account.Name, account.ID))})
	return m.startAccountLogin(catalogID, account)
}

func (m model) accountNamePromptView(width int) string {
	if width <= 0 {
		width = defaultStartupWidth
	}
	input := m.input
	input.Prompt = "> "
	input.Placeholder = "Digite um nome para a conta"
	innerWidth := maxInt(1, width-4)
	line := renderComposerInput(
		input,
		composerState{text: input.Value(), cursor: input.Position()},
		innerWidth,
		m.composerCursorVisible,
		composerSelectionState{},
		nil,
		composerDimRange{},
	)
	lines := append(strings.Split(line, "\n"),
		qgTheme.line.Render(strings.Repeat("─", innerWidth)),
		qgTheme.faint.Render("Enter adicionar e entrar   Esc cancelar"),
	)
	return styledBlockFillTitle(width, "Nova conta", lines, qgTheme.lineStrong, lipgloss.NewStyle())
}

func (m model) accountStatusLabel() string {
	account := strings.TrimSpace(m.providerProfile.Account)
	if agentaccounts.IsSistema(account) {
		return ""
	}
	if _, ok := m.activeAccountCatalog(); !ok {
		return ""
	}
	return account
}
