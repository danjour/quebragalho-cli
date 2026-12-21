package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelref"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const roleModelUnsetValue = "__unset__"

func (m model) roleModel(role string) string {
	return config.PreferencesConfig{Roles: m.modelRoles}.RoleModel(role)
}

func (m model) effectiveCompactionModel() string {
	if model := strings.TrimSpace(m.roleModel(config.RoleCompaction)); model != "" {
		return model
	}
	return m.compactionModel
}

func (m model) roleProviderNames() []string {
	names := make([]string, 0, len(m.savedProviders)+1)
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		names = append(names, name)
	}
	add(m.providerIdentityName())
	for _, profile := range m.savedProviders {
		add(profile.Name)
	}
	return names
}

func (m model) profileForModelRef(ref string) (config.ProviderProfile, string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return config.ProviderProfile{}, "", false
	}
	resolved := providermodelref.Resolve(ref, m.roleProviderNames())
	modelID := strings.TrimSpace(resolved.Model)
	if modelID == "" {
		return config.ProviderProfile{}, "", false
	}
	var profile config.ProviderProfile
	if resolved.Provider == "" || m.isActiveProfileName(resolved.Provider) {
		profile = m.switchableActiveProfile()
	} else {
		found, ok := m.savedProviderByName(resolved.Provider)
		if !ok {
			return config.ProviderProfile{}, "", false
		}
		profile = found
	}
	profile.Model = modelID
	profile = m.profileWithCredential(profile)
	return profile, modelID, true
}

func (m model) providerForModelRef(ref string) (config.ProviderProfile, string, qgruntime.Provider, bool) {
	profile, modelID, ok := m.profileForModelRef(ref)
	if !ok || m.newProvider == nil {
		return config.ProviderProfile{}, "", nil, false
	}
	provider, err := m.newProvider(profile)
	if err != nil || provider == nil {
		return config.ProviderProfile{}, "", nil, false
	}
	return profile, modelID, provider, true
}

func (m model) configRolesValue() string {
	defs := config.KnownRoles()
	var active []string
	for _, def := range defs {
		if modelID := m.roleModel(def.Name); modelID != "" {
			active = append(active, def.Name+": "+modelID)
		}
	}
	if len(active) == 0 {
		return i18n.T("tui.final.roles.default")
	}
	return strings.Join(active, ", ")
}

func (m model) configuredProviderName(candidate string) string {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return ""
	}
	if name := strings.TrimSpace(m.providerProfile.Name); name != "" && strings.EqualFold(name, candidate) {
		return name
	}
	for _, profile := range m.savedProviders {
		if name := strings.TrimSpace(profile.Name); name != "" && strings.EqualFold(name, candidate) {
			return name
		}
	}
	return ""
}

func (m model) newRolePicker() *commandPicker {
	defs := config.KnownRoles()
	items := make([]pickerItem, 0, len(defs))
	for _, def := range defs {
		meta := i18n.T("tui.final.roles.sessionDefault")
		if modelID := m.roleModel(def.Name); modelID != "" {
			meta = modelID
		}
		items = append(items, pickerItem{
			Group:  "PAPÉIS DE MODELO",
			Label:  def.Name,
			Value:  def.Name,
			Meta:   meta,
			Detail: config.RoleDescription(def.Name),
		})
	}
	return &commandPicker{
		kind:     pickerRole,
		title:    i18n.T("tui.final.roles.title"),
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
}

func (m model) openRoleModelPicker(roleName string) (model, tea.Cmd) {
	role, ok := config.LookupRole(roleName)
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: i18n.T("tui.final.roles.unknownAvail", roleName, strings.Join(config.KnownRoleNames(), ", ")),
		})
		return m, nil
	}
	m.pendingRoleName = role.Name
	m.picker = m.newRoleModelPicker(role.Name)
	m.selectPickerValue(m.roleModel(role.Name))
	return m, m.modelPickerDiscoveryCmds()
}

func (m model) newRoleModelPicker(roleName string) *commandPicker {
	items := []pickerItem{
		{
			Group:  "PADRÃO",
			Label:  i18n.T("tui.final.roles.useSession"),
			Value:  roleModelUnsetValue,
			Meta:   displayValue(providermodelref.Format(m.providerIdentityName(), m.modelName), i18n.T("tui.final.roles.sessionWord")),
			Detail: i18n.T("tui.final.roles.inherit"),
		},
	}
	seen := map[string]bool{}
	appendCandidate := func(group, modelRef, meta string) {
		modelRef = strings.TrimSpace(modelRef)
		if modelRef == "" || seen[modelRef] {
			return
		}
		seen[modelRef] = true
		items = append(items, pickerItem{
			Group: group,
			Label: modelRef,
			Value: modelRef,
			Meta:  meta,
		})
	}
	if current := m.roleModel(roleName); current != "" {
		appendCandidate("ATIVO NA ROLE", current, i18n.T("tui.final.roles.active"))
	}
	if basePicker := m.newModelPicker(); basePicker != nil {
		appendItem := func(item, candidate pickerItem) {
			modelID := strings.TrimSpace(candidate.Value)
			if modelID == "" {
				return
			}
			ownerName := candidate.OwnerProvider
			if strings.TrimSpace(ownerName) == "" {
				ownerName = item.OwnerProvider
			}
			owner := m.configuredProviderName(ownerName)
			modelRef := providermodelref.Format(owner, modelID)
			if seen[modelRef] {
				return
			}
			seen[modelRef] = true
			group := candidate.Group
			if candidate.Value == item.Value && item.Group != "" {
				group = item.Group
			}
			if m.favoriteModels[modelID] || candidate.Favorite {
				group = "Favoritos"
			}
			if group == "" {
				group = "MODELOS"
			}
			label := displayValue(candidate.Label, modelID)
			if owner != "" && !strings.HasPrefix(strings.ToLower(label), strings.ToLower(owner)+"/") {
				label = owner + "/" + label
			}
			items = append(items, pickerItem{
				Group:  group,
				Label:  label,
				Value:  modelRef,
				Meta:   candidate.Meta,
				Detail: candidate.Detail,
			})
		}
		for _, item := range basePicker.allItems {
			if item.Group == "Favoritos" {
				appendItem(item, item)
			}
		}
		for _, item := range basePicker.allItems {
			candidates := []pickerItem{item}
			if len(item.fusionItems) > 0 {
				candidates = item.fusionItems
			}
			for _, candidate := range candidates {
				appendItem(item, candidate)
			}
		}
	}
	if m.modelName != "" {
		appendCandidate("SESSÃO", providermodelref.Format(m.providerIdentityName(), m.modelName), i18n.T("tui.final.roles.sessionWord"))
	}
	favKeys := make([]string, 0, len(m.favoriteModels))
	for fav, ok := range m.favoriteModels {
		if ok {
			favKeys = append(favKeys, fav)
		}
	}
	sort.Strings(favKeys)
	for _, fav := range favKeys {
		appendCandidate("FAVORITOS", fav, "")
	}
	for _, recent := range m.recentModels {
		owner := m.configuredProviderName(recent.Provider)
		appendCandidate("RECENTES", providermodelref.Format(owner, recent.Model), recent.Provider)
	}
	return &commandPicker{
		kind:     pickerRoleModel,
		title:    i18n.T("tui.final.roles.modelFor", roleName),
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
}

func (m model) chooseRoleModelItem(item pickerItem) (tea.Model, tea.Cmd) {
	roleName := strings.TrimSpace(m.pendingRoleName)
	m.pendingRoleName = ""
	targetModel := strings.TrimSpace(item.Value)
	if targetModel == roleModelUnsetValue {
		targetModel = ""
	}
	m, text, changed, _ := m.applyRoleModel(roleName, targetModel)
	if !changed {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
		return m, nil
	}
	return m.showTransientNoticeInline(text, transientNoticeSuccess), nil
}

func (m model) dispatchRolesCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(command.text) == "" {
		if m.pending {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: pickerBusyText(command.name)})
			return m, nil
		}
		m.picker = m.newRolePicker()
		m.clearSuggestions()
		return m, nil
	}
	var text string
	var changed bool
	var persistErr error
	m, text, changed, persistErr = m.handleRolesCommand(command.text)
	if changed && persistErr == nil {
		return m.showTransientNoticeInline(text, transientNoticeSuccess), nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m, nil
}

func (m model) handleRolesCommand(raw string) (model, string, bool, error) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 || strings.EqualFold(fields[0], "list") || strings.EqualFold(fields[0], "ls") {
		return m, m.formatRolesStatus(), false, nil
	}
	sub := strings.ToLower(fields[0])
	switch sub {
	case "set":
		if len(fields) != 3 {
			return m, i18n.T("tui.final.roles.setUsage"), false, nil
		}
		return m.applyRoleModel(fields[1], fields[2])
	case "unset", "clear", "reset", "rm", "remove":
		if len(fields) != 2 {
			return m, i18n.T("tui.final.roles.unsetUsage"), false, nil
		}
		return m.applyRoleModel(fields[1], "")
	default:
		if config.IsValidRole(sub) {
			if len(fields) == 1 {
				return m, m.formatRolesStatus(), false, nil
			}
			if len(fields) == 2 {
				arg := strings.ToLower(fields[1])
				if arg == "off" || arg == "unset" || arg == "clear" || arg == "reset" || arg == "none" {
					return m.applyRoleModel(sub, "")
				}
				return m.applyRoleModel(sub, fields[1])
			}
		}
		return m, i18n.T("tui.final.roles.usageList", strings.Join(config.KnownRoleNames(), ", ")), false, nil
	}
}

func (m model) applyRoleModel(role, modelID string) (model, string, bool, error) {
	normalizedRole := config.NormalizeRoleName(role)
	if !config.IsValidRole(normalizedRole) {
		return m, i18n.T("tui.final.roles.unknown2", role, strings.Join(config.KnownRoleNames(), ", ")), false, nil
	}
	normalizedModel := strings.TrimSpace(modelID)
	if err := config.ValidateRoleModelRef(normalizedModel); err != nil {
		return m, i18n.T("tui.final.roles.badRef", err), false, nil
	}
	saved, err := config.SetRoleModel(m.userConfigPath, normalizedRole, normalizedModel)
	if err != nil {
		return m, i18n.T("tui.final.roles.saveFail", normalizedRole, err), false, err
	}
	m.modelRoles = saved.Preferences.Roles
	if normalizedModel == "" {
		return m, i18n.T("tui.final.roles.disabled", normalizedRole), true, nil
	}
	return m, i18n.T("tui.final.roles.activeWith", normalizedRole, normalizedModel), true, nil
}

func (m model) formatRolesStatus() string {
	var b strings.Builder
	b.WriteString(i18n.T("tui.final.roles.statusTitle"))
	for _, def := range config.KnownRoles() {
		status := "(" + i18n.T("tui.final.roles.sessionDefault") + ")"
		if modelID := m.roleModel(def.Name); modelID != "" {
			status = modelID
		}
		fmt.Fprintf(&b, "  %s: %s — %s\n", def.Name, status, config.RoleDescription(def.Name))
	}
	b.WriteString(i18n.T("tui.final.roles.statusHint"))
	return b.String()
}
