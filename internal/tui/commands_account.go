package tui

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

const accountAddValue = "__add__"

func accountSwitchPendingNotice() string {
	return i18n.T("tui.final.account.pending")
}

type accountNamePrompt struct {
	rename    bool
	catalogID string
	account   agentaccounts.Account
}

type accountLoginProc struct {
	lines    chan string
	waited   chan struct{}
	finished chan struct{}
	stop     chan struct{}
	err      error
}

type accountLoginPending struct {
	catalogID    string
	profileName  string
	account      agentaccounts.Account
	seq          int
	created      bool
	wasActive    bool
	providerName string
	hasCode      bool
	code         string
	sentCodes    []string
	url          string
	lastLine     string
	stdin        io.WriteCloser
	cancel       context.CancelFunc
	proc         *accountLoginProc
}

type accountLoginLineMsg struct {
	seq  int
	line string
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

var officialAccountProviderIDs = []string{"claude-agent", "codex-agent", "grok-agent", "antigravity-agent", "devin-agent"}

func accountProviderName(catalogID string) string {
	if descriptor, ok := providercatalog.Get(catalogID); ok {
		return descriptor.Name
	}
	return catalogID
}

func officialAccountProviderByArg(arg string) (string, bool) {
	normalized := providercatalog.NormalizeID(arg)
	if normalized == "" {
		return "", false
	}
	for _, id := range officialAccountProviderIDs {
		descriptor, ok := providercatalog.Get(id)
		if !ok {
			continue
		}
		candidates := []string{descriptor.ID, descriptor.Name, strings.TrimSuffix(descriptor.ID, "-agent")}
		candidates = append(candidates, descriptor.Aliases...)
		for _, candidate := range candidates {
			if providercatalog.NormalizeID(candidate) == normalized {
				return descriptor.ID, true
			}
		}
	}
	return "", false
}

func profileMatchesCatalog(profile config.ProviderProfile, catalogID string) bool {
	if providercatalog.NormalizeID(profile.CatalogID) == providercatalog.NormalizeID(catalogID) && providercatalog.NormalizeID(catalogID) != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(profile.Name), strings.TrimSpace(catalogID)) {
		return true
	}
	if descriptor, ok := providercatalog.Get(catalogID); ok && strings.EqualFold(strings.TrimSpace(profile.Name), descriptor.Name) {
		return true
	}
	return false
}

func (m model) savedProfileForCatalog(catalogID string) (config.ProviderProfile, bool) {
	for _, profile := range m.savedProviders {
		if profileMatchesCatalog(profile, catalogID) {
			return profile, true
		}
	}
	return config.ProviderProfile{}, false
}

func (m model) activeAccountProviderID() string {
	if descriptor, ok := m.activeProviderDescriptor(); ok {
		for _, id := range officialAccountProviderIDs {
			if descriptor.ID == id {
				return descriptor.ID
			}
		}
	}
	catalogID := providercatalog.NormalizeID(m.providerProfile.CatalogID)
	for _, id := range officialAccountProviderIDs {
		if catalogID == id {
			return catalogID
		}
	}
	return ""
}

func (m model) accountInUseName(catalogID string) (string, bool) {
	inUse := ""
	found := false
	if entry, ok := m.sessionAccountForCatalog(catalogID); ok {
		inUse = entry
		found = true
	} else if activeID, supported := m.activeAccountCatalog(); supported && activeID == catalogID {
		inUse = m.providerProfile.Account
		found = true
	} else if profile, ok := m.savedProfileForCatalog(catalogID); ok {
		inUse = profile.Account
		found = true
	} else if m.activeAccountProviderID() == catalogID {
		inUse = m.providerProfile.Account
		found = true
	}
	if !found {
		return "", false
	}
	if agentaccounts.IsSistema(inUse) {
		return "sistema", true
	}
	if account, found := resolveAccountArg(catalogID, strings.TrimSpace(inUse)); found {
		return displayValue(account.Name, account.ID), true
	}
	return strings.TrimSpace(inUse), true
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

func accountIDOrSistema(account string) string {
	account = strings.TrimSpace(account)
	if agentaccounts.IsSistema(account) {
		return "sistema"
	}
	return account
}

func (m model) sessionAccountForCatalog(catalogID string) (string, bool) {
	if len(m.providerAccounts) == 0 {
		return "", false
	}
	value, ok := m.providerAccounts[providercatalog.NormalizeID(catalogID)]
	if !ok || strings.TrimSpace(value) == "" {
		return "", false
	}
	return value, true
}

func cloneSessionProviderAccounts(accounts map[string]string) map[string]string {
	if len(accounts) == 0 {
		return nil
	}
	out := make(map[string]string, len(accounts))
	for key, value := range accounts {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (m model) sessionProviderAccountsSnapshot() map[string]string {
	out := cloneSessionProviderAccounts(m.providerAccounts)
	if catalogID, ok := m.activeAccountCatalog(); ok {
		if out == nil {
			out = map[string]string{}
		}
		out[providercatalog.NormalizeID(catalogID)] = m.currentAccountID()
	}
	return out
}

func (m model) persistSessionProviderAccount() model {
	if m.sessionStore == nil || strings.TrimSpace(m.activeSession.SessionID) == "" {
		return m
	}
	meta, err := m.sessionStore.UpdateProviderAccounts(m.activeSession.SessionID, m.sessionProviderAccountsSnapshot())
	if err != nil {
		return m
	}
	m.activeSession.ProviderAccounts = meta.ProviderAccounts
	return m
}

func (m model) defaultAccountForCatalog(catalogID string) string {
	if profile, ok := m.savedProfileForCatalog(catalogID); ok {
		return accountIDOrSistema(profile.Account)
	}
	if activeID, ok := m.activeAccountCatalog(); ok && activeID == catalogID {
		return accountIDOrSistema(m.defaultProviderAccount)
	}
	return "sistema"
}

func (m model) restoreDefaultProviderAccount() model {
	if m.pending {
		if catalogID, ok := m.activeAccountCatalog(); ok {
			m.providerAccounts = map[string]string{providercatalog.NormalizeID(catalogID): m.defaultAccountForCatalog(catalogID)}
		} else {
			m.providerAccounts = nil
		}
		return m
	}
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		m.providerAccounts = nil
		return m
	}
	targetID := m.defaultAccountForCatalog(catalogID)
	m.providerAccounts = map[string]string{providercatalog.NormalizeID(catalogID): targetID}
	if strings.EqualFold(accountIDOrSistema(m.currentAccountID()), targetID) {
		return m
	}
	account, found := resolveAccountArg(catalogID, targetID)
	if !found {
		account, found = resolveAccountArg(catalogID, "sistema")
		if !found {
			return m
		}
	}
	if m.newProvider == nil {
		if agentaccounts.IsSistema(account.ID) {
			m.providerProfile.Account = ""
		} else {
			m.providerProfile.Account = account.ID
		}
		m.providerAccounts[providercatalog.NormalizeID(catalogID)] = accountIDOrSistema(account.ID)
		return m.refreshAccountStatusName()
	}
	next, _ := m.applyAccountSwitchQuiet(catalogID, account)
	return next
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
	state := i18n.T("tui.final.account.disconnectedFem")
	if signedIn {
		state = i18n.T("tui.final.account.connectedFem")
	}
	meta := state
	if email != "" {
		meta += " · " + email
	}
	label := displayValue(account.Name, account.ID)
	if current {
		meta += " · " + i18n.T("tui.final.account.currentWord")
		label += " (" + i18n.T("tui.final.account.currentWord") + ")"
	}
	return pickerItem{Label: label, Value: account.ID, Meta: meta}
}

func (m model) openAccountProviderPicker(preselect string) (model, tea.Cmd) {
	activeID := m.activeAccountProviderID()
	items := make([]pickerItem, 0, len(officialAccountProviderIDs))
	selected := 0
	for index, catalogID := range officialAccountProviderIDs {
		descriptor, ok := providercatalog.Get(catalogID)
		if !ok {
			continue
		}
		meta := ""
		if agentaccounts.Supported(catalogID) {
			count := 0
			if stored, err := agentaccounts.List(catalogID); err == nil {
				count = len(stored)
			}
			if count == 1 {
				meta = i18n.T("tui.final.account.countOne")
			} else {
				meta = i18n.T("tui.final.account.countMany", count)
			}
			if name, found := m.accountInUseName(catalogID); found {
				meta += i18n.T("tui.final.account.inUse", name)
			}
		} else {
			meta = i18n.T("tui.final.account.unsupported")
		}
		if catalogID == activeID {
			meta += i18n.T("tui.final.account.activeSuffix")
		}
		if (preselect != "" && catalogID == preselect) || (preselect == "" && catalogID == activeID) {
			selected = len(items)
			_ = index
		}
		items = append(items, pickerItem{Label: descriptor.Name, Value: catalogID, Meta: meta, Provider: catalogID})
	}
	m.picker = &commandPicker{kind: pickerAccount, title: i18n.T("tui.final.account.chooseProvider"), items: items, allItems: append([]pickerItem{}, items...), selected: selected, accountLevel: 1}
	m.clearSuggestions()
	return m, nil
}

func (m model) openAccountPicker(catalogID string) (model, tea.Cmd) {
	entries, err := accountEntries(catalogID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	currentID := "sistema"
	if activeID, ok := m.activeAccountCatalog(); ok && activeID == catalogID {
		currentID = m.currentAccountID()
	} else if entry, ok := m.sessionAccountForCatalog(catalogID); ok {
		currentID = entry
	} else if profile, ok := m.savedProfileForCatalog(catalogID); ok && !agentaccounts.IsSistema(profile.Account) {
		currentID = strings.TrimSpace(profile.Account)
	}
	items := make([]pickerItem, 0, len(entries)+1)
	selected := 0
	for _, account := range entries {
		current := strings.EqualFold(account.ID, currentID)
		if current {
			selected = len(items)
		}
		items = append(items, accountPickerItem(catalogID, account, current))
	}
	items = append(items, pickerItem{Label: i18n.T("tui.final.account.add"), Value: accountAddValue})
	m.picker = &commandPicker{kind: pickerAccount, title: i18n.T("tui.final.account.ofProvider", accountProviderName(catalogID)), items: items, allItems: append([]pickerItem{}, items...), selected: selected, accountLevel: 2, accountCatalogID: catalogID}
	m.clearSuggestions()
	return m, nil
}

func (m model) dispatchAccountCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	arg := strings.TrimSpace(command.text)
	if arg != "" {
		if catalogID, found := officialAccountProviderByArg(arg); found {
			if !agentaccounts.Supported(catalogID) {
				next, _ := m.openAccountProviderPicker(catalogID)
				next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.unsupportedFor", accountProviderName(catalogID))})
				return next, nil
			}
			return m.openAccountPicker(catalogID)
		}
	}
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.onlyProviders")})
		return m, nil
	}
	if arg != "" {
		account, found := resolveAccountArg(catalogID, arg)
		if !found {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.notFound", arg, availableAccountNames(catalogID))})
			return m, nil
		}
		return m.switchOrLoginAccount(catalogID, account)
	}
	return m.openAccountProviderPicker("")
}

func (m model) switchOrLoginAccount(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	activeID, hasActive := m.activeAccountCatalog()
	if !hasActive || activeID != catalogID {
		if !agentaccounts.IsSistema(account.ID) {
			if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
				if _, ok := m.savedProfileForCatalog(catalogID); !ok {
					m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.connectFirst", accountProviderName(catalogID))})
					return m, nil
				}
				name := displayValue(account.Name, account.ID)
				m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.disconnectedLogin", name)})
				return m.startAccountLogin(catalogID, account, false)
			}
		}
		return m.applyAccountSwitchCross(catalogID, account)
	}
	if !agentaccounts.IsSistema(account.ID) {
		if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
			name := displayValue(account.Name, account.ID)
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.disconnectedLogin", name)})
			return m.startAccountLogin(catalogID, account, false)
		}
	}
	return m.applyAccountSwitch(catalogID, account)
}

func (m model) applyAccountSwitchCross(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	profile, ok := m.savedProfileForCatalog(catalogID)
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.connectFirst", accountProviderName(catalogID))})
		return m, nil
	}
	return m.applyAccountSwitchWithProfile(profile, catalogID, account, true)
}

func (m model) applyAccountSwitch(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	return m.applyAccountSwitchWithProfile(m.switchableActiveProfile(), catalogID, account, false)
}

func (m model) applyAccountSwitchQuiet(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	return m.applyAccountSwitchWithProfileQuiet(m.switchableActiveProfile(), catalogID, account, false, true)
}

func (m model) applyAccountSwitchWithProfile(nextProfile config.ProviderProfile, catalogID string, account agentaccounts.Account, cross bool) (model, tea.Cmd) {
	return m.applyAccountSwitchWithProfileQuiet(nextProfile, catalogID, account, cross, false)
}

func (m model) applyAccountSwitchWithProfileQuiet(nextProfile config.ProviderProfile, catalogID string, account agentaccounts.Account, cross bool, quiet bool) (model, tea.Cmd) {
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	if m.newProvider == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.noRebuild")})
		return m, nil
	}
	if strings.TrimSpace(nextProfile.CatalogID) == "" {
		nextProfile.CatalogID = catalogID
	}
	if agentaccounts.IsSistema(account.ID) {
		nextProfile.Account = ""
	} else {
		nextProfile.Account = account.ID
	}
	nextProfile = m.profileWithCredential(nextProfile)
	if cross && strings.TrimSpace(nextProfile.Model) == "" {
		if descriptor, ok := providercatalog.Get(catalogID); ok {
			nextProfile.Model = descriptor.DefaultModel
		}
	}
	metadata, err := providers.ResolveRuntimeMetadata(nextProfile, providers.Options{})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	nextProvider, err := m.newProvider(nextProfile)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	modelID := displayValue(m.modelName, nextProfile.Model)
	if cross {
		modelID = firstNonEmptyString(strings.TrimSpace(nextProfile.Model), metadata.APIModel)
		if modelID == "" {
			if descriptor, ok := providercatalog.Get(catalogID); ok {
				modelID = descriptor.DefaultModel
			}
		}
	}
	m, err = m.applySwitchedProvider(nextProfile, metadata, nextProvider, modelID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	m.invalidateModelPickerDiscovery(profileDiscoveryKey(nextProfile))
	if m.providerAccounts == nil {
		m.providerAccounts = map[string]string{}
	}
	m.providerAccounts[providercatalog.NormalizeID(catalogID)] = accountIDOrSistema(account.ID)
	m = m.persistSessionProviderAccount()
	name := displayValue(account.Name, account.ID)
	_, email := agentaccounts.State(catalogID, account)
	text := ""
	if cross {
		text = i18n.T("tui.final.account.nowUsing", accountProviderName(catalogID), name)
	} else if email != "" {
		text = i18n.T("tui.final.account.switchedEmail", name, email)
	} else {
		text = i18n.T("tui.final.account.switched", name)
	}
	if !quiet {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	}
	m.accountAutoProbation = nil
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

func accountLoginLineCmd(seq int, lines chan string, proc *accountLoginProc) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-lines
		if !ok {
			return accountLoginDoneMsg{seq: seq, err: proc.err}
		}
		return accountLoginLineMsg{seq: seq, line: line}
	}
}

func extractAccountLoginURL(line string) string {
	index := strings.Index(line, "https://")
	if index < 0 {
		return ""
	}
	rest := line[index:]
	if cut := strings.IndexAny(rest, " \t\r\n\"'<>\")"); cut >= 0 {
		rest = rest[:cut]
	}
	return strings.TrimSpace(rest)
}

func (m model) startAccountLogin(catalogID string, account agentaccounts.Account, created bool) (model, tea.Cmd) {
	descriptor, ok := providercatalog.Get(catalogID)
	if !ok || descriptor.Agent == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.unknownProviderCmd")})
		return m, nil
	}
	m.accountLoginSeq++
	seq := m.accountLoginSeq
	activeID, hasActive := m.activeAccountCatalog()
	pending := &accountLoginPending{catalogID: catalogID, profileName: strings.TrimSpace(m.switchableActiveProfile().Name), account: account, seq: seq, created: created, wasActive: hasActive && activeID == catalogID, providerName: descriptor.Name}
	m.accountLogin = pending
	m.picker = nil
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	if strings.TrimSpace(descriptor.Agent.LoginCommand) != "" {
		loginPath, err := exec.LookPath(descriptor.Agent.LoginCommand)
		if err != nil {
			m.accountLogin = nil
			var message string
			if descriptor.Agent.LoginHintText() != "" {
				message = descriptor.Agent.LoginHintText()
			} else {
				message = i18n.T("tui.final.account.cmdMissing", descriptor.Agent.LoginCommand)
			}
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", message)})
			return m, nil
		}
		env, err := agentaccounts.Env(catalogID, account.ID, os.Environ())
		if err != nil {
			m.accountLogin = nil
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m, nil
		}
		ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
		cmd := exec.CommandContext(ctx, loginPath, descriptor.Agent.LoginArgs...)
		cmd.Env = env
		cmd.WaitDelay = 2 * time.Second
		execution.ConfigureProcessGroup(cmd)
		cmd.Cancel = func() error { return execution.KillProcessTree(cmd.Process.Pid) }
		stdinPipe, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			m.accountLogin = nil
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m, nil
		}
		readPipe, writePipe, err := os.Pipe()
		if err != nil {
			cancel()
			m.accountLogin = nil
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m, nil
		}
		cmd.Stdout = writePipe
		cmd.Stderr = writePipe
		if err := cmd.Start(); err != nil {
			cancel()
			_ = readPipe.Close()
			_ = writePipe.Close()
			m.accountLogin = nil
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m, nil
		}
		_ = writePipe.Close()
		lines := make(chan string, 64)
		proc := &accountLoginProc{lines: lines, waited: make(chan struct{}), finished: make(chan struct{}), stop: make(chan struct{})}
		pending.proc = proc
		pending.stdin = stdinPipe
		pending.cancel = cancel
		pending.hasCode = true
		go func() {
			scanner := bufio.NewScanner(readPipe)
			scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		loop:
			for scanner.Scan() {
				select {
				case lines <- scanner.Text():
				case <-proc.stop:
					break loop
				}
			}
			<-proc.finished
			close(lines)
		}()
		go func() {
			proc.err = cmd.Wait()
			if cmd.Process != nil {
				accountLoginKillSobras(cmd.Process.Pid)
			}
			close(proc.waited)
			time.Sleep(400 * time.Millisecond)
			_ = readPipe.Close()
			close(proc.stop)
			close(proc.finished)
		}()
		m.spinnerTicking = true
		lineCmd := accountLoginLineCmd(seq, lines, proc)
		if m.reducedMotion {
			return m, lineCmd
		}
		return m, tea.Batch(lineCmd, m.spinner.Tick)
	}
	spec, err := acpagent.SpecFor(descriptor, descriptor.Agent.AuthMethod)
	if err != nil {
		m.accountLogin = nil
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	env, err := agentaccounts.Env(catalogID, account.ID, os.Environ())
	if err != nil {
		m.accountLogin = nil
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	pending.cancel = cancel
	m.spinnerTicking = true
	probeCmd := func() tea.Msg {
		_, err := acpagent.Probe(ctx, acpagent.Options{Spec: spec, LookPath: exec.LookPath, Account: account.ID, Env: env}, spec.AuthMethod)
		return accountLoginDoneMsg{seq: seq, catalogID: catalogID, accountID: account.ID, err: err}
	}
	if m.reducedMotion {
		return m, probeCmd
	}
	return m, tea.Batch(probeCmd, m.spinner.Tick)
}

func (m model) applyAccountLoginLine(msg accountLoginLineMsg) (tea.Model, tea.Cmd) {
	pending := m.accountLogin
	if pending == nil || pending.seq != msg.seq || pending.proc == nil {
		return m, nil
	}
	if url := extractAccountLoginURL(msg.line); url != "" {
		pending.url = url
	}
	trimmed := strings.TrimSpace(msg.line)
	if trimmed != "" && extractAccountLoginURL(trimmed) == "" {
		pending.lastLine = redaction.RedactString(trimmed, redaction.Options{ExtraSecretValues: pending.sentCodes})
	}
	return m, accountLoginLineCmd(msg.seq, pending.proc.lines, pending.proc)
}

func (m model) finishAccountLoginPending() (model, *accountLoginPending) {
	pending := m.accountLogin
	if pending == nil {
		return m, nil
	}
	m.accountLogin = nil
	if pending.stdin != nil {
		_ = pending.stdin.Close()
		pending.stdin = nil
	}
	if pending.cancel != nil {
		pending.cancel()
		pending.cancel = nil
	}
	return m, pending
}

func (m model) applyAccountLoginDone(msg accountLoginDoneMsg) (tea.Model, tea.Cmd) {
	pending := m.accountLogin
	if pending == nil || pending.seq != msg.seq {
		return m, nil
	}
	catalogID := pending.catalogID
	accountID := displayValue(pending.account.ID, msg.accountID)
	if msg.catalogID == "" {
		msg.catalogID = catalogID
	}
	if msg.accountID == "" {
		msg.accountID = accountID
	}
	m, _ = m.finishAccountLoginPending()
	if msg.err != nil {
		text := i18n.T("tui.final.account.loginFailErr", displayValue(pending.account.Name, msg.accountID), redaction.RedactString(msg.err.Error(), redaction.Options{}), msg.accountID)
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return m, nil
	}
	account, err := agentaccounts.Get(catalogID, msg.accountID)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
		text := i18n.T("tui.final.account.loginIncomplete", displayValue(account.Name, account.ID), msg.accountID)
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return m, nil
	}
	if pending.wasActive {
		if activeCatalogID, ok := m.activeAccountCatalog(); !ok || activeCatalogID != catalogID || strings.TrimSpace(m.switchableActiveProfile().Name) != pending.profileName {
			text := i18n.T("tui.final.account.loginDoneProviderChanged", displayValue(pending.account.Name, pending.account.ID), msg.accountID)
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
			return m, nil
		}
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	if pending.wasActive {
		return m.applyAccountSwitch(catalogID, account)
	}
	if _, ok := m.savedProfileForCatalog(catalogID); ok {
		return m.applyAccountSwitchCross(catalogID, account)
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.loginDoneConnect", displayValue(account.Name, account.ID), accountProviderName(catalogID))})
	return m, nil
}

func (m model) cancelAccountLogin() (model, tea.Cmd) {
	pending := m.accountLogin
	if pending == nil {
		return m, nil
	}
	catalogID := pending.catalogID
	account := pending.account
	created := pending.created
	proc := pending.proc
	m.accountLoginSeq++
	m, _ = m.finishAccountLoginPending()
	if proc != nil && proc.waited != nil {
		select {
		case <-proc.waited:
		case <-time.After(3 * time.Second):
		}
	}
	name := displayValue(account.Name, account.ID)
	if created {
		if signedIn, _ := agentaccounts.State(catalogID, account); !signedIn {
			if err := agentaccounts.Remove(catalogID, account.ID); err == nil {
				m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.connectionCanceled", name)})
				return m, nil
			}
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.connectionCanceled", name)})
			return m, nil
		}
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.loginCanceled", name)})
	return m, nil
}

func (m model) handleAccountLoginKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	pending := m.accountLogin
	if pending == nil {
		return m, nil
	}
	switch {
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		return m.cancelAccountLogin()
	case keyIs(msg, tea.KeyEnter):
		if pending.hasCode && pending.stdin != nil {
			code := pending.code
			if code != "" {
				pending.sentCodes = append(pending.sentCodes, code)
			}
			_, _ = pending.stdin.Write([]byte(code + "\n"))
			pending.code = ""
		}
		return m, nil
	case keyBackspace(msg):
		pending.code = dropLastRune(pending.code)
	case keyCtrl(msg, 'u'):
		pending.code = ""
	case keyPrintable(msg):
		if pending.hasCode {
			pending.code += keyText(msg)
		}
	}
	return m, nil
}

func (m model) accountLoginPanelView(width int) string {
	pending := m.accountLogin
	if pending == nil {
		return ""
	}
	if width <= 0 {
		width = defaultStartupWidth
	}
	overlayWidth := minInt(width, pickerOverlayMaxWidth)
	if overlayWidth < pickerOverlayMinWidth {
		overlayWidth = width
	}
	innerWidth := maxInt(1, overlayWidth-4)
	lines := []string{}
	lines = append(lines, qgTheme.accent.Render(m.spinnerGlyph())+" "+qgTheme.ink.Render(i18n.T("tui.final.account.browserOpened")))
	if pending.url != "" {
		lines = append(lines, "", qgTheme.muted.Render(i18n.T("tui.final.account.linkFallback")))
		for _, line := range wrapPlainText(pending.url, innerWidth) {
			lines = append(lines, qgTheme.accent.Render(line))
		}
	}
	if pending.lastLine != "" {
		lines = append(lines, "")
		for _, line := range wrapPlainText(pending.lastLine, innerWidth) {
			lines = append(lines, qgTheme.muted.Render(line))
		}
	}
	if pending.hasCode {
		lines = append(lines, "", qgTheme.muted.Render(i18n.T("tui.final.account.codeHint")))
		code := pending.code
		if code == "" {
			code = " "
		}
		lines = append(lines, qgTheme.ink.Render("> "+code))
	}
	lines = append(lines, qgTheme.line.Render(strings.Repeat("─", innerWidth)), qgTheme.faint.Render(i18n.T("tui.final.account.loginFooter")))
	title := i18n.T("tui.final.account.connectingTitle", displayValue(pending.account.Name, pending.account.ID), pending.providerName)
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, title, lines, qgTheme.lineStrong, lipgloss.NewStyle()), width)
}

func (m model) openAccountNamePromptFor(catalogID string) model {
	m.clearComposer()
	m.input.SetValue("")
	m.input.CursorEnd()
	m.accountNamePrompt = &accountNamePrompt{catalogID: catalogID}
	return m
}

func (m model) openAccountRenamePrompt(catalogID string, account agentaccounts.Account) model {
	m.clearComposer()
	m.input.SetValue(displayValue(account.Name, account.ID))
	m.input.CursorEnd()
	m.accountNamePrompt = &accountNamePrompt{rename: true, catalogID: catalogID, account: account}
	return m
}

func (m model) handleAccountNamePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		prompt := m.accountNamePrompt
		m.accountNamePrompt = nil
		m.clearComposer()
		if prompt != nil && prompt.catalogID != "" {
			return m.openAccountPicker(prompt.catalogID)
		}
		return m, nil
	case keyIs(msg, tea.KeyEnter):
		prompt := m.accountNamePrompt
		name := m.input.Value()
		m.accountNamePrompt = nil
		m.clearComposer()
		return m.submitAccountNamePrompt(prompt, name)
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
}

func (m model) submitAccountNamePrompt(prompt *accountNamePrompt, name string) (model, tea.Cmd) {
	if prompt == nil {
		prompt = &accountNamePrompt{}
	}
	catalogID := prompt.catalogID
	if catalogID == "" {
		activeID, ok := m.activeAccountCatalog()
		if !ok {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.onlyProviders")})
			return m, nil
		}
		catalogID = activeID
	}
	if !agentaccounts.Supported(catalogID) {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.onlyProviders")})
		return m, nil
	}
	if m.pending && !prompt.rename {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	name = strings.TrimSpace(name)
	if prompt.rename {
		if name == "" {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.nameRequired")})
			return m.openAccountPicker(catalogID)
		}
		renamed, err := agentaccounts.Rename(catalogID, prompt.account.ID, name)
		if err != nil {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m.openAccountPicker(catalogID)
		}
		if strings.EqualFold(strings.TrimSpace(m.accountStatusID), renamed.ID) {
			m.accountStatusName = displayValue(renamed.Name, renamed.ID)
		}
		if entry, ok := m.sessionAccountForCatalog(catalogID); ok && strings.EqualFold(entry, prompt.account.ID) {
			if m.providerAccounts == nil {
				m.providerAccounts = map[string]string{}
			}
			m.providerAccounts[providercatalog.NormalizeID(catalogID)] = renamed.ID
			m = m.persistSessionProviderAccount()
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.renamed", displayValue(renamed.Name, renamed.ID))})
		return m.openAccountPicker(catalogID)
	}
	if m.pending {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
		return m, nil
	}
	if name == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.newNameRequired")})
		return m, nil
	}
	account, err := agentaccounts.Add(catalogID, name)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		return m, nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.createdLogin", displayValue(account.Name, account.ID))})
	return m.startAccountLogin(catalogID, account, true)
}

func (m model) accountNamePromptView(width int) string {
	if width <= 0 {
		width = defaultStartupWidth
	}
	input := m.input
	input.Prompt = "> "
	input.Placeholder = i18n.T("tui.final.account.namePlaceholder")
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
	title := i18n.T("tui.final.account.newTitle")
	footer := i18n.T("tui.final.account.addFooter")
	if m.accountNamePrompt != nil && m.accountNamePrompt.rename {
		title = i18n.T("tui.final.account.renameTitle")
		footer = i18n.T("tui.final.account.renameFooter")
	}
	lines := append(strings.Split(line, "\n"),
		qgTheme.line.Render(strings.Repeat("─", innerWidth)),
		qgTheme.faint.Render(footer),
	)
	return styledBlockFillTitle(width, title, lines, qgTheme.lineStrong, lipgloss.NewStyle())
}

func (m model) handleAccountPickerKey(msg tea.KeyMsg) (model, tea.Cmd, bool) {
	picker := m.picker
	if picker == nil || picker.kind != pickerAccount {
		return m, nil, false
	}
	if keyCtrl(msg, 'c') {
		m.picker = nil
		return m, nil, true
	}
	if keyIs(msg, tea.KeyEsc) {
		if picker.accountConfirm {
			picker.accountConfirm = false
			picker.accountConfirmID = ""
			return m, nil, true
		}
		if picker.accountLevel == 2 {
			next, _ := m.openAccountProviderPicker("")
			return next, nil, true
		}
		m.picker = nil
		return m, nil, true
	}
	if picker.accountLevel != 2 {
		if keyCtrl(msg, 'r') || keyCtrl(msg, 'd') {
			return m, nil, true
		}
		return m, nil, false
	}
	catalogID := picker.accountCatalogID
	if catalogID == "" {
		if activeID, ok := m.activeAccountCatalog(); ok {
			catalogID = activeID
		}
	}
	if picker.accountConfirm {
		if keyIs(msg, tea.KeyEnter) {
			accountID := picker.accountConfirmID
			picker.accountConfirm = false
			picker.accountConfirmID = ""
			if accountID == "" {
				if item, ok := picker.current(); ok {
					accountID = item.Value
				}
			}
			account, found := resolveAccountArg(catalogID, accountID)
			if !found {
				next, _ := m.openAccountPicker(catalogID)
				return next, nil, true
			}
			next, cmd := m.deleteAccount(catalogID, account)
			return next, cmd, true
		}
		return m, nil, true
	}
	if keyCtrl(msg, 'p') {
		item, ok := picker.current()
		if !ok || item.Value == accountAddValue {
			return m, nil, true
		}
		account, found := resolveAccountArg(catalogID, item.Value)
		if !found {
			return m, nil, true
		}
		pending := m.pending
		m.picker = nil
		next, cmd := m.switchOrLoginAccount(catalogID, account)
		if !pending {
			if activeID, ok := next.activeAccountCatalog(); ok && activeID == catalogID && strings.EqualFold(accountIDOrSistema(next.currentAccountID()), accountIDOrSistema(account.ID)) {
				profile := next.providerProfile
				persisted, err := next.persistSelectedAccount(profile)
				if err != nil {
					next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.defaultNotSaved", err.Error())})
				} else if persisted {
					for index := range next.savedProviders {
						if strings.EqualFold(strings.TrimSpace(next.savedProviders[index].Name), strings.TrimSpace(profile.Name)) {
							next.savedProviders[index].Account = profile.Account
						}
					}
					if activeID, ok := next.activeAccountCatalog(); ok && providercatalog.NormalizeID(activeID) == providercatalog.NormalizeID(catalogID) {
						next.defaultProviderAccount = accountIDOrSistema(profile.Account)
					}
					next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.defaultUpdated", displayValue(account.Name, account.ID))})
				} else {
					next.transcript = reduceTranscript(next.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.providerNotRegisteredAccount")})
				}
			}
		}
		return next, cmd, true
	}
	if !keyCtrl(msg, 'r') && !keyCtrl(msg, 'd') {
		return m, nil, false
	}
	item, ok := picker.current()
	if !ok || item.Value == accountAddValue {
		return m, nil, true
	}
	account, found := resolveAccountArg(catalogID, item.Value)
	if !found {
		return m, nil, true
	}
	if agentaccounts.IsSistema(account.ID) {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.systemAccount", accountProviderName(catalogID))})
		return m, nil, true
	}
	if keyCtrl(msg, 'r') {
		m.picker = nil
		return m.openAccountRenamePrompt(catalogID, account), nil, true
	}
	picker.accountConfirm = true
	picker.accountConfirmID = account.ID
	return m, nil, true
}

func (m model) deleteAccount(catalogID string, account agentaccounts.Account) (model, tea.Cmd) {
	if agentaccounts.IsSistema(account.ID) {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.systemAccount", accountProviderName(catalogID))})
		return m.openAccountPicker(catalogID)
	}
	activeID, hasActive := m.activeAccountCatalog()
	isSessionAccount := hasActive && activeID == catalogID && strings.EqualFold(account.ID, m.currentAccountID())
	var switchCmd tea.Cmd
	if isSessionAccount {
		if m.pending {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: accountSwitchPendingNotice()})
			return m.openAccountPicker(catalogID)
		}
		sistema, err := agentaccounts.DefaultAccount(catalogID)
		if err != nil {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
			return m.openAccountPicker(catalogID)
		}
		next, cmd := m.applyAccountSwitch(catalogID, sistema)
		m = next
		switchCmd = cmd
	}
	for index := range m.savedProviders {
		if profileMatchesCatalog(m.savedProviders[index], catalogID) && strings.EqualFold(strings.TrimSpace(m.savedProviders[index].Account), account.ID) {
			m.savedProviders[index].Account = ""
			_, _ = m.persistSelectedAccount(m.savedProviders[index])
			if strings.EqualFold(accountIDOrSistema(m.defaultProviderAccount), accountIDOrSistema(account.ID)) {
				m.defaultProviderAccount = ""
			}
		}
	}
	if err := agentaccounts.Remove(catalogID, account.ID); err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.errPrefix", err.Error())})
		next, _ := m.openAccountPicker(catalogID)
		return next, switchCmd
	}
	m = m.refreshAccountStatusName()
	if runtime.GOOS == "darwin" && catalogID == "claude-agent" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.account.keychainNote")})
	}
	next, _ := m.openAccountPicker(catalogID)
	return next, switchCmd
}

func (m model) refreshAccountStatusName() model {
	m.accountStatusName = ""
	m.accountStatusID = ""
	account := strings.TrimSpace(m.providerProfile.Account)
	if agentaccounts.IsSistema(account) {
		return m
	}
	catalogID, ok := m.activeAccountCatalog()
	if !ok {
		return m
	}
	name := account
	if stored, err := agentaccounts.Get(catalogID, account); err == nil {
		name = displayValue(stored.Name, stored.ID)
	}
	m.accountStatusID = account
	m.accountStatusName = name
	return m
}

func (m model) accountStatusLabel() string {
	account := strings.TrimSpace(m.providerProfile.Account)
	if agentaccounts.IsSistema(account) {
		return ""
	}
	if _, ok := m.activeAccountCatalog(); !ok {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(m.accountStatusID), account) && strings.TrimSpace(m.accountStatusName) != "" {
		return m.accountStatusName
	}
	return account
}
