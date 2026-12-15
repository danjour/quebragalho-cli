package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelref"
)

const roleModelUnsetValue = "__unset__"

func (m model) roleModel(role string) string {
	return config.PreferencesConfig{Roles: m.modelRoles}.RoleModel(role)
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
		return "padrão"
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
		meta := "padrão da sessão"
		if modelID := m.roleModel(def.Name); modelID != "" {
			meta = modelID
		}
		items = append(items, pickerItem{
			Group:  "PAPÉIS DE MODELO",
			Label:  def.Name,
			Value:  def.Name,
			Meta:   meta,
			Detail: def.Description,
		})
	}
	return &commandPicker{
		kind:     pickerRole,
		title:    "Papéis de modelo (roles)",
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
}

func (m model) openRoleModelPicker(roleName string) (model, tea.Cmd) {
	role, ok := config.LookupRole(roleName)
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: fmt.Sprintf("Role desconhecida %q (disponíveis: %s).", roleName, strings.Join(config.KnownRoleNames(), ", ")),
		})
		return m, nil
	}
	items := []pickerItem{
		{
			Group:  "PADRÃO",
			Label:  "Usar modelo da sessão (desativar)",
			Value:  roleModelUnsetValue,
			Meta:   displayValue(providermodelref.Format(m.providerIdentityName(), m.modelName), "sessão"),
			Detail: "Herda o modelo ativo da sessão",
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
	if current := m.roleModel(role.Name); current != "" {
		appendCandidate("ATIVO NA ROLE", current, "ativo")
	}
	if basePicker := m.newModelPicker(); basePicker != nil {
		for _, item := range basePicker.allItems {
			modelID := strings.TrimSpace(item.Value)
			if modelID == "" {
				continue
			}
			owner := m.configuredProviderName(item.OwnerProvider)
			modelRef := providermodelref.Format(owner, modelID)
			if seen[modelRef] {
				continue
			}
			seen[modelRef] = true
			group := item.Group
			if group == "" {
				group = "MODELOS"
			}
			label := displayValue(item.Label, modelID)
			if owner != "" && !strings.HasPrefix(strings.ToLower(label), strings.ToLower(owner)+"/") {
				label = owner + "/" + label
			}
			items = append(items, pickerItem{
				Group:  group,
				Label:  label,
				Value:  modelRef,
				Meta:   item.Meta,
				Detail: item.Detail,
			})
		}
	}
	if m.modelName != "" {
		appendCandidate("SESSÃO", providermodelref.Format(m.providerIdentityName(), m.modelName), "sessão")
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
	m.pendingRoleName = role.Name
	m.picker = &commandPicker{
		kind:     pickerRoleModel,
		title:    fmt.Sprintf("Modelo para role %q", role.Name),
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
	if current := m.roleModel(role.Name); current != "" {
		m.selectPickerValue(current)
	}
	return m, nil
}

func (m model) chooseRoleModelItem(item pickerItem) (tea.Model, tea.Cmd) {
	roleName := strings.TrimSpace(m.pendingRoleName)
	m.pendingRoleName = ""
	if roleName == "" {
		roleName = config.RoleTask
	}
	targetModel := strings.TrimSpace(item.Value)
	if targetModel == roleModelUnsetValue {
		targetModel = ""
	}
	var text string
	var persistErr error
	m, text, _, persistErr = m.applyRoleModel(roleName, targetModel)
	if persistErr != nil {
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
			return m, "Uso: /roles set <role> <modelo|provedor/modelo>", false, nil
		}
		return m.applyRoleModel(fields[1], fields[2])
	case "unset", "clear", "reset", "rm", "remove":
		if len(fields) != 2 {
			return m, "Uso: /roles unset <role>", false, nil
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
		return m, fmt.Sprintf("Uso: /roles [list | set <role> <modelo|provedor/modelo> | unset <role>]. Roles válidas: %s.", strings.Join(config.KnownRoleNames(), ", ")), false, nil
	}
}

func (m model) applyRoleModel(role, modelID string) (model, string, bool, error) {
	normalizedRole := config.NormalizeRoleName(role)
	if !config.IsValidRole(normalizedRole) {
		return m, fmt.Sprintf("Role desconhecida %q. Roles disponíveis: %s.", role, strings.Join(config.KnownRoleNames(), ", ")), false, nil
	}
	normalizedModel := strings.TrimSpace(modelID)
	if err := config.ValidateRoleModelRef(normalizedModel); err != nil {
		return m, fmt.Sprintf("Referência de modelo inválida: %s.", err), false, nil
	}
	nextRoles := config.CloneModelRoles(m.modelRoles)
	if normalizedModel == "" {
		delete(nextRoles, normalizedRole)
		if len(nextRoles) == 0 {
			nextRoles = nil
		}
	} else {
		if nextRoles == nil {
			nextRoles = map[string]string{}
		}
		nextRoles[normalizedRole] = normalizedModel
	}
	m.modelRoles = nextRoles

	var persistErr error
	if strings.TrimSpace(m.userConfigPath) != "" {
		_, persistErr = config.SetRoleModel(m.userConfigPath, normalizedRole, normalizedModel)
	}
	if normalizedModel == "" {
		msg := fmt.Sprintf("Role %q desativada (tasks usarão o modelo da sessão).", normalizedRole)
		if persistErr != nil {
			msg += " Falha ao salvar: " + persistErr.Error()
		}
		return m, msg, true, persistErr
	}
	msg := fmt.Sprintf("Role %q ativa com modelo %q.", normalizedRole, normalizedModel)
	if persistErr != nil {
		msg += " Falha ao salvar: " + persistErr.Error()
	}
	return m, msg, true, persistErr
}

func (m model) formatRolesStatus() string {
	var b strings.Builder
	b.WriteString("Papéis de modelo (roles):\n")
	for _, def := range config.KnownRoles() {
		status := "(padrão da sessão)"
		if modelID := m.roleModel(def.Name); modelID != "" {
			status = modelID
		}
		fmt.Fprintf(&b, "  %s: %s — %s\n", def.Name, status, def.Description)
	}
	b.WriteString("Use /roles set task <modelo|provedor/modelo> ou /roles unset task.")
	return b.String()
}
