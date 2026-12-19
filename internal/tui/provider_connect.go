package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerconnect"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerurl"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type providerPanelStep int

const (
	providerStepManage providerPanelStep = iota
	providerStepChoose
	providerStepBaseURL
	providerStepKey
	providerStepModel
	providerStepKeyWait
	providerStepInstallConfirm
)

type providerPanelState struct {
	step       providerPanelStep
	fromManage bool
	seq        int
	cancel     context.CancelFunc

	options           []providerconnect.Option
	query             string
	choice            int
	option            providerconnect.Option
	fallback          string
	baseURL           string
	key               string
	modelID           string
	err               string
	agentStates       map[string]providerconnect.State
	installOption     providerconnect.Option
	installCommand    string
	agentLoginRetried bool

	rows       []providerconnect.ProviderStatus
	rowIndex   int
	loading    bool
	busy       bool
	confirming bool
	status     string
}

type providerSnapshot struct {
	profiles    []config.ProviderProfile
	statuses    []providerconnect.ProviderStatus
	profilesErr error
	statusErr   error
}

type providerSnapshotMsg struct {
	seq      int
	text     bool
	snapshot providerSnapshot
}

type providerInstallDoneMsg struct {
	seq int
	err error
}

type providerLoginDoneMsg struct {
	seq int
	err error
}

type providerConnectDoneMsg struct {
	seq      int
	method   providerconnect.Method
	result   providerconnect.Result
	err      error
	snapshot providerSnapshot
}

type providerDisconnectDoneMsg struct {
	seq      int
	status   providerconnect.ProviderStatus
	err      error
	snapshot providerSnapshot
}

func loadProviderSnapshot(connector providerconnect.Connector) providerSnapshot {
	profiles, profilesErr := connector.Profiles()
	statuses, statusErr := connector.Status()
	return providerSnapshot{profiles: profiles, statuses: statuses, profilesErr: profilesErr, statusErr: statusErr}
}

func providerKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func mergeSavedProviders(previous []config.ProviderProfile, snapshot providerSnapshot) []config.ProviderProfile {
	states := map[string]providerconnect.State{}
	if snapshot.statusErr == nil {
		for _, status := range snapshot.statuses {
			states[providerKey(status.Name)] = status.State
		}
	}
	connected := map[string]config.ProviderProfile{}
	order := []string{}
	for _, profile := range snapshot.profiles {
		key := providerKey(profile.Name)
		if state, ok := states[key]; key == "" || (ok && !state.Usable()) {
			continue
		}
		if _, seen := connected[key]; !seen {
			order = append(order, key)
		}
		connected[key] = profile
	}
	merged := make([]config.ProviderProfile, 0, len(previous)+len(order))
	placed := map[string]bool{}
	for _, profile := range previous {
		key := providerKey(profile.Name)
		if current, ok := connected[key]; ok {
			if !placed[key] {
				merged = append(merged, current)
				placed[key] = true
			}
			continue
		}
		if _, known := states[key]; known {
			continue
		}
		merged = append(merged, profile)
	}
	for _, key := range order {
		if !placed[key] {
			merged = append(merged, connected[key])
		}
	}
	return merged
}

func removeSavedProvider(saved []config.ProviderProfile, name string) []config.ProviderProfile {
	kept := make([]config.ProviderProfile, 0, len(saved))
	for _, profile := range saved {
		if strings.EqualFold(strings.TrimSpace(profile.Name), strings.TrimSpace(name)) {
			continue
		}
		kept = append(kept, profile)
	}
	return kept
}

func (m model) applyProviderSnapshot(snapshot providerSnapshot) model {
	if snapshot.profilesErr == nil {
		m.savedProviders = mergeSavedProviders(m.savedProviders, snapshot)
	}
	return m
}

func (state *providerPanelState) setRows(snapshot providerSnapshot) {
	if snapshot.statusErr != nil {
		state.status = i18n.T("tui.final.provider.loadFail", redaction.RedactString(snapshot.statusErr.Error(), redaction.Options{}))
		return
	}
	state.rows = snapshot.statuses
	state.rowIndex = clampInt(state.rowIndex, 0, maxInt(0, len(state.rows)-1))
}

func (state *providerPanelState) currentRow() (providerconnect.ProviderStatus, bool) {
	if len(state.rows) == 0 {
		return providerconnect.ProviderStatus{}, false
	}
	state.rowIndex = clampInt(state.rowIndex, 0, len(state.rows)-1)
	return state.rows[state.rowIndex], true
}

func providerOptionNames(option providerconnect.Option) []string {
	names := []string{option.Name, option.CatalogID}
	if descriptor, ok := providercatalog.Get(option.CatalogID); ok {
		names = append(names, descriptor.Aliases...)
	}
	return names
}

func (state *providerPanelState) filteredOptions() []providerconnect.Option {
	query := strings.ToLower(strings.TrimSpace(state.query))
	if query == "" {
		return state.options
	}
	filtered := make([]providerconnect.Option, 0, len(state.options))
	for _, option := range state.options {
		if strings.Contains(strings.ToLower(strings.Join(providerOptionNames(option), " ")), query) {
			filtered = append(filtered, option)
		}
	}
	return filtered
}

func (state *providerPanelState) inputField() *string {
	switch state.step {
	case providerStepBaseURL:
		return &state.baseURL
	case providerStepModel:
		return &state.modelID
	default:
		return &state.key
	}
}

func (state *providerPanelState) entryStep() providerPanelStep {
	return providerStepChoose
}

func (state *providerPanelState) keyFlowStep() providerPanelStep {
	switch {
	case state.option.APIKey:
		return providerStepKey
	case state.option.CustomBaseURL:
		return providerStepBaseURL
	default:
		// An official client has no input step: go back to the list.
		return providerStepChoose
	}
}

func providerOptionByID(options []providerconnect.Option, query string) (providerconnect.Option, bool) {
	wanted := providercatalog.NormalizeID(query)
	if wanted == "" {
		return providerconnect.Option{}, false
	}
	for _, option := range options {
		for _, name := range providerOptionNames(option) {
			if providercatalog.NormalizeID(name) == wanted {
				return option, true
			}
		}
	}
	return providerconnect.Option{}, false
}

func orderedProviderOptions(options []providerconnect.Option) []providerconnect.Option {
	order := map[string]int{}
	for i, id := range providercatalog.OfficialOrder() {
		order[providercatalog.NormalizeID(id)] = i
	}
	officials := []providerconnect.Option{}
	rest := []providerconnect.Option{}
	for _, opt := range options {
		if _, ok := order[providercatalog.NormalizeID(opt.CatalogID)]; ok && opt.Agent {
			officials = append(officials, opt)
			continue
		}
		rest = append(rest, opt)
	}
	sort.SliceStable(officials, func(i, j int) bool {
		return order[providercatalog.NormalizeID(officials[i].CatalogID)] < order[providercatalog.NormalizeID(officials[j].CatalogID)]
	})
	return append(officials, rest...)
}

func agentStateLabel(state providerconnect.State) string {
	switch state {
	case providerconnect.StateConnected:
		return i18n.T("tui.final.provider.agentConnected")
	case providerconnect.StateInstalled:
		return i18n.T("tui.final.provider.agentInstalled")
	default:
		return i18n.T("tui.final.provider.agentNotInstalled")
	}
}

func (m model) refreshAgentStates(state *providerPanelState) {
	if m.connector == nil {
		return
	}
	state.agentStates = m.connector.AgentAvailability()
}

func descriptorAgentAuthMethod(catalogID string) string {
	if descriptor, ok := providercatalog.Get(catalogID); ok && descriptor.Agent != nil {
		return descriptor.Agent.AuthMethod
	}
	return ""
}

func buildOfficialInstallCmd(catalogID string) (*exec.Cmd, string, error) {
	descriptor, ok := providercatalog.Get(catalogID)
	if !ok || descriptor.Agent == nil {
		return nil, "", errors.New(i18n.T("tui.final.provider.unknown"))
	}
	display := descriptor.Agent.InstallDisplay()
	if descriptor.Agent.InstallNPM != "" {
		npmPath, err := exec.LookPath("npm")
		if err != nil {
			return nil, display, errors.New(i18n.T("tui.final.provider.npmMissing", display))
		}
		return exec.Command(npmPath, "install", "-g", descriptor.Agent.InstallNPM), display, nil
	}
	if runtime.GOOS == "windows" {
		return exec.Command("powershell", "-Command", descriptor.Agent.InstallWindows), display, nil
	}
	return exec.Command("sh", "-c", descriptor.Agent.InstallUnix), display, nil
}

func buildOfficialLoginCmdForAccount(catalogID string, account string) (*exec.Cmd, error) {
	descriptor, ok := providercatalog.Get(catalogID)
	if !ok || descriptor.Agent == nil {
		return nil, errors.New(i18n.T("tui.final.provider.unknown"))
	}
	if descriptor.Agent.LoginCommand == "" {
		return nil, errors.New(i18n.T("tui.final.provider.loginNoCmd"))
	}
	loginPath, err := exec.LookPath(descriptor.Agent.LoginCommand)
	if err != nil {
		if descriptor.Agent.LoginHintText() != "" {
			return nil, errors.New(descriptor.Agent.LoginHintText())
		}
		return nil, errors.New(i18n.T("tui.final.provider.cmdMissing", descriptor.Agent.LoginCommand))
	}
	cmd := exec.Command(loginPath, descriptor.Agent.LoginArgs...)
	if strings.TrimSpace(account) != "" {
		env, err := agentaccounts.Env(catalogID, account, os.Environ())
		if err != nil {
			return nil, err
		}
		cmd.Env = env
	}
	return cmd, nil
}

func providerMethodLabel(method providerconnect.Method) string {
	switch method {
	case providerconnect.MethodOAuth:
		return i18n.T("tui.final.provider.methodOAuth")
	case providerconnect.MethodAgent:
		return i18n.T("tui.final.provider.methodAccount")
	case providerconnect.MethodAPIKey:
		return i18n.T("tui.final.provider.methodAPIKey")
	default:
		return string(method)
	}
}

func providerStateLabel(state providerconnect.State) string {
	switch state {
	case providerconnect.StateConnected:
		return i18n.T("tui.final.provider.stateConnected")
	case providerconnect.StateInstalled:
		return i18n.T("tui.final.provider.stateInstalled")
	case providerconnect.StateExpired:
		return i18n.T("tui.final.provider.stateExpired")
	case providerconnect.StateMissing:
		return i18n.T("tui.final.provider.stateMissing")
	case providerconnect.StateBindingError:
		return i18n.T("tui.final.provider.stateError")
	default:
		return string(state)
	}
}

func providerStatusLabel(status providerconnect.ProviderStatus) string {
	if name := strings.TrimSpace(status.Name); name != "" && !strings.EqualFold(name, status.CatalogID) {
		return name
	}
	return firstNonEmptyString(status.Label, status.Name)
}

func providerConnectErrorText(err error, secrets ...string) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.T("tui.final.provider.connectTimeout")
	case errors.Is(err, context.Canceled):
		return i18n.T("tui.final.provider.connectCanceled")
	}
	return redaction.RedactString(err.Error(), redaction.Options{ExtraSecretValues: secrets})
}

func (m model) providerContext() context.Context {
	if m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}

func (m model) openProviderManager() (model, tea.Cmd) {
	m.providerPanelSeq++
	m.providerPanel = &providerPanelState{step: providerStepManage, seq: m.providerPanelSeq, loading: true}
	m.clearSuggestions()
	return m, m.providerSnapshotCmd(m.providerPanelSeq, false)
}

func (m model) providerSnapshotCmd(seq int, text bool) tea.Cmd {
	connector := m.connector
	return func() tea.Msg {
		return providerSnapshotMsg{seq: seq, text: text, snapshot: loadProviderSnapshot(connector)}
	}
}

func (m model) providerStatusTextCmd() tea.Cmd {
	return m.providerSnapshotCmd(0, true)
}

func (m model) applyProviderSnapshotMsg(msg providerSnapshotMsg) (tea.Model, tea.Cmd) {
	if msg.text {
		return m.appendSystemNotice(m.providerStatusText(msg.snapshot)), nil
	}
	state := m.providerPanel
	if state == nil || state.seq != msg.seq {
		return m, nil
	}
	m = m.applyProviderSnapshot(msg.snapshot)
	state.loading = false
	state.setRows(msg.snapshot)
	return m, nil
}

func (m model) providerStatusText(snapshot providerSnapshot) string {
	lines := []string{i18n.T("tui.final.provider.title")}
	switch {
	case snapshot.statusErr != nil:
		lines = append(lines, i18n.T("tui.final.provider.loadFail", redaction.RedactString(snapshot.statusErr.Error(), redaction.Options{})))
	case len(snapshot.statuses) == 0:
		lines = append(lines, i18n.T("tui.final.provider.noneConnected"))
	default:
		for _, status := range snapshot.statuses {
			line := "• " + providerStatusLabel(status) + " — " + providerMethodLabel(status.Method) + " · " + providerStateLabel(status.State)
			if model := strings.TrimSpace(status.Model); model != "" {
				line += " · " + m.displayModelForProfile(status.Name, model)
			}
			if m.isActiveProfileName(status.Name) && !m.activeProviderDisconnected {
				line += i18n.T("tui.final.provider.activeSuffix")
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) openProviderConnect(args string) (model, tea.Cmd) {
	m.providerPanelSeq++
	state := &providerPanelState{step: providerStepChoose, seq: m.providerPanelSeq, options: orderedProviderOptions(m.connector.Options())}
	m.refreshAgentStates(state)
	m.providerPanel = state
	m.clearSuggestions()
	query := strings.TrimSpace(args)
	if query == "" {
		return m, nil
	}
	if option, ok := providerOptionByID(state.options, query); ok {
		return m.chooseProviderOption(option)
	}
	state.query = query
	return m, nil
}

func (m model) startProviderConnectFromManage() (model, tea.Cmd) {
	state := m.providerPanel
	state.fromManage = true
	state.step = providerStepChoose
	state.options = orderedProviderOptions(m.connector.Options())
	state.query = ""
	state.choice = 0
	state.err = ""
	state.status = ""
	state.confirming = false
	m.refreshAgentStates(state)
	return m, nil
}

func (m model) leaveProviderConnect() (model, tea.Cmd) {
	state := m.providerPanel
	if !state.fromManage {
		return m.closeProviderPanel(), nil
	}
	state.step = providerStepManage
	state.err = ""
	state.key = ""
	if !state.loading {
		return m, nil
	}
	return m, m.providerSnapshotCmd(state.seq, false)
}

func (m model) closeProviderPanel() model {
	if state := m.providerPanel; state != nil {
		if state.cancel != nil {
			state.cancel()
			state.cancel = nil
		}
		state.key = ""
	}
	m.providerPanel = nil
	m.providerPanelSeq++
	return m
}

func (m model) chooseProviderOption(option providerconnect.Option) (model, tea.Cmd) {
	state := m.providerPanel
	state.option = option
	state.err = ""
	state.fallback = ""
	state.baseURL = ""
	state.key = ""
	state.modelID = ""
	state.agentLoginRetried = false
	return m.beginProviderKeyFlow()
}

func (m model) beginProviderKeyFlow() (model, tea.Cmd) {
	state := m.providerPanel
	switch {
	case state.option.Agent:
		return m.beginOfficialFlow()
	case state.option.CustomBaseURL:
		state.step = providerStepBaseURL
	case state.option.APIKey:
		state.step = providerStepKey
	default:
		return m.submitProviderAPIKey()
	}
	return m, nil
}

func (m model) beginOfficialFlow() (model, tea.Cmd) {
	state := m.providerPanel
	catalogID := state.option.CatalogID
	st := providerconnect.StateMissing
	if s, ok := state.agentStates[catalogID]; ok {
		st = s
	}
	if st == providerconnect.StateMissing {
		descriptor, ok := providercatalog.Get(catalogID)
		if !ok || descriptor.Agent == nil {
			state.step = providerStepChoose
			state.err = i18n.T("tui.final.provider.unknown")
			return m, nil
		}
		state.installOption = state.option
		state.installCommand = descriptor.Agent.InstallDisplay()
		state.step = providerStepInstallConfirm
		state.err = ""
		return m, nil
	}
	return m.submitProviderAgent()
}

// submitProviderAgent connects an official client. There is nothing to type:
// the client keeps the login, qg only checks that it is installed and signed in.
func (m model) submitProviderAgent() (model, tea.Cmd) {
	state := m.providerPanel
	m.providerPanelSeq++
	seq := m.providerPanelSeq
	ctx, cancel := context.WithCancel(m.providerContext())
	state.seq = seq
	state.cancel = cancel
	state.step = providerStepKeyWait
	state.err = ""
	authMethod := descriptorAgentAuthMethod(state.option.CatalogID)
	request := providerconnect.AgentRequest{CatalogID: state.option.CatalogID, AuthMethod: authMethod, Activate: true}
	connector := m.connector
	return m, func() tea.Msg {
		result, err := connector.ConnectAgent(ctx, request)
		msg := providerConnectDoneMsg{seq: seq, method: providerconnect.MethodAgent, result: result, err: err}
		if err == nil {
			msg.snapshot = loadProviderSnapshot(connector)
		}
		return msg
	}
}

func (m model) submitProviderAPIKey() (model, tea.Cmd) {
	state := m.providerPanel
	key := strings.TrimSpace(state.key)
	if state.option.APIKey && key == "" {
		state.step = providerStepKey
		state.err = i18n.T("tui.final.provider.pasteKey")
		return m, nil
	}
	m.providerPanelSeq++
	seq := m.providerPanelSeq
	ctx, cancel := context.WithCancel(m.providerContext())
	state.seq = seq
	state.cancel = cancel
	state.step = providerStepKeyWait
	state.err = ""
	request := providerconnect.APIKeyRequest{
		CatalogID: state.option.CatalogID,
		BaseURL:   strings.TrimSpace(state.baseURL),
		Key:       key,
		Model:     strings.TrimSpace(state.modelID),
		Activate:  true,
	}
	connector := m.connector
	return m, func() tea.Msg {
		result, err := connector.ConnectAPIKey(ctx, request)
		msg := providerConnectDoneMsg{seq: seq, method: providerconnect.MethodAPIKey, result: result, err: err}
		if err == nil {
			msg.snapshot = loadProviderSnapshot(connector)
		}
		return msg
	}
}

func (m model) cancelProviderConnect(text string) model {
	state := m.providerPanel
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	m.providerPanelSeq++
	state.seq = m.providerPanelSeq
	state.step = state.keyFlowStep()
	state.err = text
	return m
}

func (m model) applyProviderConnectDone(msg providerConnectDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err == nil {
		m = m.applyProviderSnapshot(msg.snapshot)
	}
	state := m.providerPanel
	if state == nil || state.seq != msg.seq {
		return m, nil
	}
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	if msg.err != nil {
		return m.failProviderConnect(msg.method, msg.err)
	}
	label := state.option.Name
	m = m.closeProviderPanel()
	return m.activateConnectedProvider(msg.result, label)
}

func (m model) failProviderConnect(method providerconnect.Method, err error) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	if method == providerconnect.MethodAgent && !state.agentLoginRetried && providerconnect.IsLoginRequired(err) {
		if descriptor, ok := providercatalog.Get(state.option.CatalogID); ok && descriptor.Agent != nil && descriptor.Agent.LoginCommand != "" {
			account := ""
			for _, profile := range append([]config.ProviderProfile{m.providerProfile}, m.savedProviders...) {
				if providercatalog.NormalizeID(profile.CatalogID) == providercatalog.NormalizeID(state.option.CatalogID) && strings.TrimSpace(profile.Account) != "" {
					account = profile.Account
					break
				}
			}
			cmd, cmdErr := buildOfficialLoginCmdForAccount(state.option.CatalogID, account)
			if cmdErr != nil {
				state.step = state.keyFlowStep()
				state.key = ""
				state.err = cmdErr.Error()
				return m, nil
			}
			state.agentLoginRetried = true
			m.providerPanelSeq++
			seq := m.providerPanelSeq
			state.seq = seq
			state.step = providerStepKeyWait
			state.err = ""
			return m, tea.ExecProcess(cmd, func(execErr error) tea.Msg {
				return providerLoginDoneMsg{seq: seq, err: execErr}
			})
		}
	}
	text := providerConnectErrorText(err, state.key)
	var baseURLErr *providerurl.Error
	switch {
	case errors.Is(err, providerconnect.ErrBaseURLRequired) || errors.As(err, &baseURLErr):
		state.step = providerStepBaseURL
	case errors.Is(err, providerconnect.ErrModelRequired):
		state.step = providerStepModel
	default:
		state.step = state.keyFlowStep()
		state.key = ""
	}
	state.err = text
	return m, nil
}

func (m model) applyProviderInstallDone(msg providerInstallDoneMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	if state == nil || state.seq != msg.seq {
		return m, nil
	}
	if msg.err != nil {
		state.step = providerStepChoose
		state.err = i18n.T("tui.final.provider.installFail", msg.err.Error(), state.installCommand)
		m.refreshAgentStates(state)
		return m, nil
	}
	m.refreshAgentStates(state)
	if st, ok := state.agentStates[state.installOption.CatalogID]; !ok || st == providerconnect.StateMissing {
		if descriptor, ok := providercatalog.Get(state.installOption.CatalogID); ok && descriptor.Agent != nil {
			state.step = providerStepChoose
			state.err = i18n.T("tui.final.provider.installedNotFound", descriptor.Agent.Command)
			state.installOption = providerconnect.Option{}
			state.installCommand = ""
			return m, nil
		}
	}
	state.option = state.installOption
	state.installOption = providerconnect.Option{}
	state.installCommand = ""
	state.agentLoginRetried = false
	return m.submitProviderAgent()
}

func (m model) applyProviderLoginDone(msg providerLoginDoneMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	if state == nil || state.seq != msg.seq {
		return m, nil
	}
	if msg.err != nil {
		state.step = providerStepChoose
		state.err = i18n.T("tui.final.provider.loginFail", msg.err.Error())
		m.refreshAgentStates(state)
		return m, nil
	}
	return m.submitProviderAgent()
}

func (m model) activateConnectedProvider(result providerconnect.Result, label string) (tea.Model, tea.Cmd) {
	m.invalidateModelPickerDiscovery(result.Name)
	m.invalidateDevinModelPrices()
	label = firstNonEmptyString(label, result.Name)
	connected := i18n.T("tui.final.provider.connected", label, providerMethodLabel(result.Method))
	if m.pending {
		return m.appendSystemNotice(i18n.T("tui.final.provider.connectedPending", connected)), nil
	}
	if m.activeProviderDisconnected && m.isActiveProfileName(result.Name) {
		m.activeProviderDisconnected = false
	}
	next, text, switched, _ := m.switchSavedProviderScope(result.Name, result.Model, false)
	if !switched {
		return next.appendSystemNotice(i18n.T("tui.final.provider.connectedActivateFail", connected, strings.TrimPrefix(strings.TrimPrefix(text, "Modelo\n"), i18n.T("tui.final.modelPrefix")))), nil
	}
	next = next.appendSystemNotice(i18n.T("tui.final.provider.connectedWithModel", connected, next.connectedModelDisplay(result)))
	return next, next.activeProviderDiscoveryCmd()
}

func (m model) connectedModelDisplay(result providerconnect.Result) string {
	if name := strings.TrimSpace(result.ModelName); name != "" && strings.EqualFold(strings.TrimSpace(result.Model), strings.TrimSpace(m.modelName)) {
		return m.displayModelID(name)
	}
	return m.activeModelLabel()
}

func (m model) useProviderRow() (model, tea.Cmd) {
	state := m.providerPanel
	row, ok := state.currentRow()
	if !ok {
		return m, nil
	}
	label := providerStatusLabel(row)
	if !row.State.Usable() {
		state.status = i18n.T("tui.final.provider.notUsable", label, providerStateLabel(row.State))
		return m, nil
	}
	if m.isActiveProfileName(row.Name) && !m.activeProviderDisconnected {
		m = m.closeProviderPanel()
		return m.showTransientNoticeInline(i18n.T("tui.final.provider.alreadyActive", label), transientNoticeInfo), nil
	}
	previousProvider := m.providerName
	next, text, switched, persistErr := m.switchSavedProviderScope(row.Name, row.Model, false)
	if !switched {
		state.status = strings.TrimPrefix(strings.TrimPrefix(text, "Modelo\n"), i18n.T("tui.final.modelPrefix"))
		return next, nil
	}
	next = next.closeProviderPanel()
	notice, tone := next.modelAppliedNoticeFor(persistErr)
	next = next.showTransientNoticeInline(notice, tone)
	if next.providerName == previousProvider {
		return next, nil
	}
	return next, next.activeProviderDiscoveryCmd()
}

func (m model) startProviderDisconnect() (model, tea.Cmd) {
	state := m.providerPanel
	row, ok := state.currentRow()
	state.confirming = false
	if !ok {
		return m, nil
	}
	m.providerPanelSeq++
	seq := m.providerPanelSeq
	state.seq = seq
	state.busy = true
	state.status = i18n.T("tui.final.provider.disconnecting", providerStatusLabel(row))
	connector := m.connector
	return m, func() tea.Msg {
		_, err := connector.Disconnect(row.Name)
		return providerDisconnectDoneMsg{seq: seq, status: row, err: err, snapshot: loadProviderSnapshot(connector)}
	}
}

func (m model) applyProviderDisconnectDone(msg providerDisconnectDoneMsg) (tea.Model, tea.Cmd) {
	label := providerStatusLabel(msg.status)
	if msg.err == nil {
		m.invalidateModelPickerDiscovery(msg.status.Name)
		m.invalidateDevinModelPrices()
		m = m.applyProviderSnapshot(msg.snapshot)
		m.savedProviders = removeSavedProvider(m.savedProviders, msg.status.Name)
		if m.isActiveProfileName(msg.status.Name) {
			m.activeProviderDisconnected = true
			m = m.appendSystemNotice(i18n.T("tui.final.provider.disconnectedActive", label))
		}
	}
	state := m.providerPanel
	if state == nil || state.seq != msg.seq {
		return m, nil
	}
	state.busy = false
	if msg.err != nil {
		state.status = i18n.T("tui.final.provider.disconnectFail", label, providerConnectErrorText(msg.err))
		return m, nil
	}
	state.setRows(msg.snapshot)
	state.status = i18n.T("tui.final.provider.disconnected", label)
	return m, nil
}

func providerNavDelta(msg tea.KeyMsg) (int, bool) {
	switch {
	case keyIs(msg, tea.KeyUp), keyCtrl(msg, 'p'), keyIs(msg, tea.KeyTab) && keyShift(msg):
		return -1, true
	case keyIs(msg, tea.KeyDown), keyCtrl(msg, 'n'), keyIs(msg, tea.KeyTab):
		return 1, true
	}
	return 0, false
}

func wrapIndex(index int, delta int, count int) int {
	if count <= 0 {
		return 0
	}
	return ((index+delta)%count + count) % count
}

func dropLastRune(value string) string {
	runes := []rune(value)
	if len(runes) == 0 {
		return value
	}
	return string(runes[:len(runes)-1])
}

func (m model) handleProviderPanelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keyCtrl(msg, 'c') {
		return m.closeProviderPanel(), nil
	}
	switch m.providerPanel.step {
	case providerStepManage:
		return m.handleProviderManageKey(msg)
	case providerStepChoose:
		return m.handleProviderChooseKey(msg)
	case providerStepInstallConfirm:
		return m.handleProviderInstallConfirmKey(msg)
	case providerStepBaseURL, providerStepKey, providerStepModel:
		return m.handleProviderInputKey(msg)
	case providerStepKeyWait:
		if keyIs(msg, tea.KeyEsc) {
			return m.cancelProviderConnect(i18n.T("tui.final.provider.connectCanceled")), nil
		}
	}
	return m, nil
}

func (m model) handleProviderManageKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	if state.confirming {
		switch {
		case keyIs(msg, tea.KeyEnter), keyPrintable(msg) && (strings.EqualFold(keyText(msg), "s") || strings.EqualFold(keyText(msg), "y")):
			return m.startProviderDisconnect()
		case keyIs(msg, tea.KeyEsc), keyPrintable(msg) && strings.EqualFold(keyText(msg), "n"):
			state.confirming = false
		}
		return m, nil
	}
	if keyIs(msg, tea.KeyEsc) {
		return m.closeProviderPanel(), nil
	}
	if state.busy {
		return m, nil
	}
	if keyPrintable(msg) && strings.EqualFold(keyText(msg), "c") {
		return m.startProviderConnectFromManage()
	}
	if state.loading {
		return m, nil
	}
	if delta, ok := providerNavDelta(msg); ok {
		state.rowIndex = wrapIndex(state.rowIndex, delta, len(state.rows))
		state.status = ""
		return m, nil
	}
	switch {
	case keyIs(msg, tea.KeyEnter):
		return m.useProviderRow()
	case keyPrintable(msg) && strings.EqualFold(keyText(msg), "d"):
		if _, ok := state.currentRow(); ok {
			state.confirming = true
			state.status = ""
		}
	}
	return m, nil
}

func (m model) handleProviderChooseKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	options := state.filteredOptions()
	if delta, ok := providerNavDelta(msg); ok {
		state.choice = wrapIndex(state.choice, delta, len(options))
		return m, nil
	}
	switch {
	case keyIs(msg, tea.KeyEsc):
		return m.leaveProviderConnect()
	case keyIs(msg, tea.KeyEnter):
		if len(options) == 0 {
			return m, nil
		}
		return m.chooseProviderOption(options[clampInt(state.choice, 0, len(options)-1)])
	case keyBackspace(msg):
		state.query = dropLastRune(state.query)
		state.choice = 0
	case keyCtrl(msg, 'u'):
		state.query = ""
		state.choice = 0
	case keyPrintable(msg):
		state.query += keyText(msg)
		state.choice = 0
	}
	return m, nil
}

func (m model) handleProviderInstallConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	switch {
	case keyIs(msg, tea.KeyEsc):
		state.step = providerStepChoose
		state.err = ""
		state.installOption = providerconnect.Option{}
		state.installCommand = ""
		return m, nil
	case keyIs(msg, tea.KeyEnter):
		cmd, display, err := buildOfficialInstallCmd(state.installOption.CatalogID)
		state.installCommand = display
		if err != nil {
			state.err = err.Error()
			return m, nil
		}
		m.providerPanelSeq++
		seq := m.providerPanelSeq
		state.seq = seq
		state.err = ""
		return m, tea.ExecProcess(cmd, func(cmdErr error) tea.Msg {
			return providerInstallDoneMsg{seq: seq, err: cmdErr}
		})
	}
	return m, nil
}

func (m model) handleProviderInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	state := m.providerPanel
	field := state.inputField()
	switch {
	case keyIs(msg, tea.KeyEsc):
		state.err = ""
		switch state.step {
		case providerStepModel:
			state.step = state.keyFlowStep()
		case providerStepKey:
			if state.option.CustomBaseURL {
				state.step = providerStepBaseURL
			} else {
				state.step = state.entryStep()
			}
		default:
			state.step = state.entryStep()
		}
	case keyIs(msg, tea.KeyEnter):
		return m.submitProviderInput()
	case keyCtrl(msg, 'v'), keySuper(msg, 'v'):
		return m, pasteFromClipboardCmd()
	case keyBackspace(msg):
		*field = dropLastRune(*field)
		state.err = ""
	case keyCtrl(msg, 'u'):
		*field = ""
		state.err = ""
	case keyPrintable(msg):
		*field += keyText(msg)
		state.err = ""
	}
	return m, nil
}

func (m model) submitProviderInput() (model, tea.Cmd) {
	state := m.providerPanel
	switch state.step {
	case providerStepBaseURL:
		value := strings.TrimSpace(state.baseURL)
		if value == "" {
			state.err = i18n.T("tui.final.provider.baseURLRequired")
			return m, nil
		}
		if err := providerurl.Validate(value); err != nil {
			state.err = err.Error()
			return m, nil
		}
		state.baseURL = value
		if state.option.APIKey {
			state.step = providerStepKey
			return m, nil
		}
	case providerStepModel:
		if strings.TrimSpace(state.modelID) == "" {
			state.err = i18n.T("tui.final.provider.modelRequired")
			return m, nil
		}
	}
	return m.submitProviderAPIKey()
}

func (m model) captureProviderPanelPaste(content string) (model, bool) {
	state := m.providerPanel
	if state == nil {
		return m, false
	}
	text := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(content))
	switch state.step {
	case providerStepBaseURL, providerStepKey, providerStepModel:
		field := state.inputField()
		*field += text
		state.err = ""
	case providerStepChoose:
		state.query += text
		state.choice = 0
	}
	return m, true
}

func (m model) moveProviderPanel(delta int) model {
	state := m.providerPanel
	switch state.step {
	case providerStepManage:
		if !state.confirming && !state.busy {
			state.rowIndex = wrapIndex(state.rowIndex, delta, len(state.rows))
		}
	case providerStepChoose:
		state.choice = wrapIndex(state.choice, delta, len(state.filteredOptions()))
	}
	return m
}
