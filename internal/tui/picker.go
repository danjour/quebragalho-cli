package tui

import (
	"context"
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelcatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
)

type pickerKind int

var errNoAgentModels = errors.New("the client exposed no models")

const modelPickerDiscoveryTTL = 5 * time.Minute

const modelPickerDiscoveryLoadingStaleAfter = 30 * time.Second

const (
	pickerModel pickerKind = iota
	pickerEffort
	pickerSession
	pickerTheme
	pickerSkill
	pickerSTTModel
	pickerSTTDownload
	pickerUsage
	pickerConfig
	pickerStyle
	pickerRole
	pickerRoleModel
	pickerAccount
	pickerKindHistory
)

type pickerItem struct {
	Group         string
	Label         string
	Value         string
	Meta          string
	Detail        string
	Provider      string
	OwnerProvider string
	Remote        bool
	Local         bool
	Favorite      bool
	Window        int
	PriceIn       string
	PriceOut      string
	PriceCache    string
	HasTools      bool
	HasVision     bool
	HasReasoning  bool
	HasBonus      bool
	fusionItems   []pickerItem
}

type commandPicker struct {
	kind             pickerKind
	title            string
	items            []pickerItem
	allItems         []pickerItem
	query            string
	selected         int
	scroll           listScroll
	loading          bool
	effort           string
	usageTab         int
	account          *usageAccountResult
	accountLoading   bool
	providerQuotas   []providerQuotaEntry
	providersLoading bool
	providersReady   bool
	searching        bool
	panel            bool
	resume           *commandPicker
	effortModel      string
	effortOwner      string
	header           string
	voiceFirstUse    bool
	keepsFlagModel   bool
	fusionStep       int
	accountLevel     int
	accountCatalogID string
	accountConfirm   bool
	accountConfirmID string
	deleteConfirmID  string
}

func (p *commandPicker) wrappedHeader(innerWidth int) []string {
	if p == nil || strings.TrimSpace(p.header) == "" {
		return nil
	}
	return wrapPlainText(strings.TrimSpace(p.header), innerWidth)
}

func (p *commandPicker) move(delta int) {
	p.scroll.unpin()
	p.deleteConfirmID = ""
	n := len(p.items)
	if n == 0 {
		return
	}
	p.selected = ((p.selected+delta)%n + n) % n
}

func (p *commandPicker) current() (pickerItem, bool) {
	if p.selected < 0 || p.selected >= len(p.items) {
		return pickerItem{}, false
	}
	return p.items[p.selected], true
}

func (p *commandPicker) appendQuery(runes []rune) {
	for _, r := range runes {
		if r < 32 {
			continue
		}
		p.query += string(r)
	}
	p.applyQuery()
}

func (p *commandPicker) deleteQueryRune() {
	p.deleteConfirmID = ""
	if p.query == "" {
		return
	}
	runes := []rune(p.query)
	p.query = string(runes[:len(runes)-1])
	p.applyQuery()
}

func (p *commandPicker) applyQuery() {
	p.scroll.unpin()
	p.deleteConfirmID = ""
	source := p.allItems
	if len(source) == 0 {
		source = p.items
	}
	query := strings.ToLower(strings.TrimSpace(p.query))
	if query == "" {
		p.items = append([]pickerItem{}, source...)
		p.selected = clampInt(p.selected, 0, maxInt(0, len(p.items)-1))
		return
	}

	type entry struct {
		item  pickerItem
		score int
		order int
	}
	groupFirst := map[string]int{}
	groupBest := map[string]int{}
	entries := make([]entry, 0, len(source))
	for index, item := range source {
		score, ok := scorePickerItem(item, query)
		if !ok {
			continue
		}
		if _, seen := groupFirst[item.Group]; !seen {
			groupFirst[item.Group] = index
		}
		if best, seen := groupBest[item.Group]; !seen || score < best {
			groupBest[item.Group] = score
		}
		entries = append(entries, entry{item: item, score: score, order: index})
	}
	sort.SliceStable(entries, func(a, b int) bool {
		ga, gb := entries[a].item.Group, entries[b].item.Group
		if ga != gb {
			if groupBest[ga] != groupBest[gb] {
				return groupBest[ga] < groupBest[gb]
			}
			return groupFirst[ga] < groupFirst[gb]
		}
		if entries[a].score != entries[b].score {
			return entries[a].score < entries[b].score
		}
		return entries[a].order < entries[b].order
	})
	filtered := make([]pickerItem, 0, len(entries))
	for _, e := range entries {
		filtered = append(filtered, e.item)
	}
	p.items = filtered
	p.selected = 0
}

func scorePickerItem(item pickerItem, query string) (int, bool) {
	label := strings.ToLower(item.Label)
	hay := strings.ToLower(strings.Join([]string{item.Group, item.Label, item.Value, item.Meta, item.Detail}, " "))
	switch {
	case label == query:
		return 0, true
	case strings.HasPrefix(label, query):
		return 20, true
	case strings.Contains(label, query):
		return 40, true
	case strings.HasPrefix(hay, query):
		return 60, true
	case strings.Contains(hay, query):
		return 80, true
	default:
		if gap, ok := fuzzySubsequenceGap(hay, query); ok {
			return 120 + gap, true
		}
		return 0, false
	}
}

func (m model) newModelPicker() *commandPicker {
	if p := m.liveQGModelPicker(); p != nil {
		return p
	}
	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return nil
	}
	activeModel := strings.TrimSpace(m.modelName)
	recent := []pickerItem{}
	for _, pair := range m.recentModelPairsForPicker() {
		if strings.EqualFold(strings.TrimSpace(pair.Model), "default") && m.isAgentProviderName(pair.Provider) {
			continue
		}
		item := m.modelPickerRecentItem(registry, pair.Provider, pair.Model)
		if profile, ok := m.savedProviderByName(pair.Provider); ok {
			if descriptor, ok := m.descriptorForProfile(profile); ok {
				m.applyDevinPriceToItem(descriptor, &item)
			}
		}
		recent = append(recent, item)
	}
	catalog := []pickerItem{}
	for _, source := range m.modelPickerProviders() {
		catalog = append(catalog, m.savedProviderModelPickerItems(source, activeModel)...)
	}
	if len(catalog) == 0 {
		for _, entry := range registry.List(modelregistry.ListOptions{}) {
			if !entry.ConversationUsable() {
				continue
			}
			group := "Catálogo"
			if descriptor, ok := providercatalog.Get(string(entry.Provider)); ok && strings.TrimSpace(descriptor.Name) != "" {
				group = descriptor.Name
			}
			catalog = append(catalog, registryModelPickerItem(entry, group))
		}
		sort.SliceStable(catalog, func(a, b int) bool {
			qa := strings.EqualFold(strings.TrimSpace(catalog[a].OwnerProvider), providercatalog.QGID)
			qb := strings.EqualFold(strings.TrimSpace(catalog[b].OwnerProvider), providercatalog.QGID)
			if qa != qb {
				return qa
			}
			return strings.ToLower(catalog[a].Group) < strings.ToLower(catalog[b].Group)
		})
	}
	items := m.assembleModelPickerItems(recent, catalog)
	if len(items) == 0 {
		return nil
	}
	items = m.normalizeDevinPickerLabels(items)
	return &commandPicker{kind: pickerModel, title: i18n.T("tui.final.picker.chooseModel"), items: items, allItems: append([]pickerItem{}, items...), selected: m.currentModelPickerIndex(items)}
}

func (m model) newSkillPicker() *commandPicker {
	installed := m.installedSkills()
	items := make([]pickerItem, 0, len(installed))
	for _, skill := range installed {
		name := strings.TrimSpace(skill.Name)
		if name == "" {
			continue
		}
		label := name
		if slash := skillSlashName(name); slash != "" {
			label = "/" + slash
		}
		items = append(items, pickerItem{Label: label, Value: name, Meta: strings.TrimSpace(skill.Description)})
	}
	if len(items) == 0 {
		return nil
	}
	return &commandPicker{kind: pickerSkill, title: i18n.T("tui.notice.picker.skillTitle"), items: items, allItems: append([]pickerItem{}, items...), selected: 0}
}

type modelPickerSource struct {
	profile config.ProviderProfile
	key     string
	group   string
	active  bool
	qg      bool
}

func (m model) modelPickerProviders() []modelPickerSource {
	sources := []modelPickerSource{}
	seen := map[string]bool{}
	if config.HasProviderProfile(m.providerProfile) && !m.activeProviderDisconnected {
		key := m.activeProfileKey()
		seen[strings.ToLower(key)] = true
		sources = append(sources, modelPickerSource{profile: m.providerProfile, key: key, active: true})
	}
	for _, profile := range m.savedProviders {
		name := strings.TrimSpace(profile.Name)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		sources = append(sources, modelPickerSource{profile: profile, key: profileDiscoveryKey(profile)})
	}
	counts := map[string]int{}
	for index := range sources {
		descriptor, hasDescriptor := m.descriptorForProfile(sources[index].profile)
		sources[index].group = modelPickerProviderGroup(sources[index].profile, descriptor, hasDescriptor)
		sources[index].qg = hasDescriptor && strings.EqualFold(strings.TrimSpace(descriptor.ID), providercatalog.QGID)
		counts[strings.ToLower(sources[index].group)]++
	}
	for index := range sources {
		name := strings.TrimSpace(sources[index].profile.Name)
		if counts[strings.ToLower(sources[index].group)] > 1 && name != "" && !strings.EqualFold(name, sources[index].group) {
			sources[index].group += " · " + name
		}
	}
	sort.SliceStable(sources, func(a, b int) bool {
		if sources[a].qg != sources[b].qg {
			return sources[a].qg
		}
		return strings.ToLower(sources[a].group) < strings.ToLower(sources[b].group)
	})
	return sources
}

func profileDiscoveryKey(profile config.ProviderProfile) string {
	name := strings.TrimSpace(profile.Name)
	account := strings.TrimSpace(profile.Account)
	if name == "" || account == "" || strings.EqualFold(account, "sistema") || strings.EqualFold(account, "system") {
		return name
	}
	return name + "\x00" + account
}

func (m model) activeProfileKey() string {
	if key := profileDiscoveryKey(m.providerProfile); key != "" {
		return key
	}
	return firstNonEmptyString(m.providerProfile.Name, m.providerName, m.providerProfile.CatalogID)
}

func (m model) isActiveProfileName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	return strings.EqualFold(name, strings.TrimSpace(m.providerName)) || strings.EqualFold(name, strings.TrimSpace(m.providerProfile.Name))
}

func (m model) liveModelsForProfile(profile config.ProviderProfile, aliases ...string) []providermodeldiscovery.Model {
	for _, key := range append([]string{profileDiscoveryKey(profile), profile.Name}, aliases...) {
		if models := m.modelPickerLiveByProvider[strings.TrimSpace(key)]; strings.TrimSpace(key) != "" && len(models) > 0 {
			return models
		}
	}
	catalogID := strings.TrimSpace(profile.CatalogID)
	if models := m.modelPickerLiveByProvider[catalogID]; catalogID != "" && len(models) > 0 && !genericProviderCatalogID(catalogID) {
		return models
	}
	return nil
}

func (m model) secondaryModelPickerItems() []pickerItem {
	activeModel := strings.TrimSpace(m.modelName)
	items := []pickerItem{}
	for _, source := range m.modelPickerProviders() {
		if source.active {
			continue
		}
		for _, item := range m.savedProviderModelPickerItems(source, activeModel) {
			item.Favorite = m.favoriteModels[item.Value]
			items = append(items, item)
		}
	}
	return m.normalizeDevinPickerLabels(items)
}

func (m model) savedProviderModelPickerItems(source modelPickerSource, _ string) []pickerItem {
	profile := source.profile
	descriptor, hasDescriptor := m.descriptorForProfile(profile)
	group := source.group
	live := m.liveModelsForProfile(profile, source.key)

	var raw []pickerItem
	switch {
	case len(live) > 0:
		for _, model := range live {
			if strings.TrimSpace(model.ID) == "" {
				continue
			}
			if hasDescriptor && descriptor.Agent != nil && strings.EqualFold(strings.TrimSpace(model.ID), "default") {
				continue
			}
			raw = append(raw, discoveredModelPickerItem(descriptor, model, group))
		}
	case hasDescriptor && descriptor.OAuth != nil && profile.UsesOAuth():
		for _, model := range providermodelcatalog.OAuthModels(descriptor) {
			raw = append(raw, providerModelPickerItem(descriptor, model, group))
		}
	case hasDescriptor && descriptor.Local:
	case hasDescriptor:
		for _, model := range providermodelcatalog.Models(descriptor) {
			if strings.TrimSpace(model.ID) == "" {
				continue
			}
			raw = append(raw, providerModelPickerItem(descriptor, model, group))
		}
	default:
		if mdl := strings.TrimSpace(profile.Model); mdl != "" {
			raw = append(raw, pickerItem{Label: modelPickerDisplayName(mdl, ""), Value: mdl})
		}
	}

	owner := strings.TrimSpace(profile.Name)
	out := make([]pickerItem, 0, len(raw))
	for _, item := range raw {
		item.Group = group
		item.OwnerProvider = owner
		m.applyDevinPriceToItem(descriptor, &item)
		out = append(out, item)
	}
	if hasDescriptor && isDevinProviderID(descriptor.ID) {
		out = collapseDevinFusionItems(out, m.devinFusionCurrentValues(source))
	}
	return out
}

func (m model) descriptorForProfile(profile config.ProviderProfile) (providercatalog.Descriptor, bool) {
	if descriptor, ok := providercatalog.Get(profile.CatalogID); ok && !genericProviderCatalogID(descriptor.ID) {
		return descriptor, true
	}
	if descriptor, ok := providerDescriptorByBaseURL(profile.BaseURL); ok {
		return descriptor, true
	}
	if strings.TrimSpace(profile.CatalogID) != "" || strings.TrimSpace(profile.BaseURL) != "" {
		return providercatalog.Descriptor{}, false
	}
	for _, candidate := range []string{profile.Name, profile.Provider, string(profile.ProviderKind)} {
		if descriptor, ok := providercatalog.Get(candidate); ok {
			return descriptor, true
		}
	}
	return providercatalog.Descriptor{}, false
}

func modelPickerProviderGroup(profile config.ProviderProfile, descriptor providercatalog.Descriptor, hasDescriptor bool) string {
	if hasDescriptor && strings.TrimSpace(descriptor.Name) != "" {
		return descriptor.Name
	}
	if name := strings.TrimSpace(profile.Name); name != "" {
		return name
	}
	return "Provedor"
}

func pickerGroupLabel(group string) string {
	switch group {
	case "Catálogo":
		return i18n.T("tui.final.picker.group.catalog")
	case "Provedor":
		return i18n.T("tui.final.picker.group.provider")
	case "Favoritos":
		return i18n.T("tui.final.picker.group.favorites")
	case "MODELOS":
		return i18n.T("tui.final.picker.group.models")
	case "PAPÉIS DE MODELO":
		return i18n.T("tui.final.picker.group.roles")
	case "PADRÃO":
		return i18n.T("tui.final.picker.group.default")
	case "ATIVO NA ROLE":
		return i18n.T("tui.final.picker.group.activeRole")
	case "SESSÃO":
		return i18n.T("tui.final.picker.group.session")
	case "Outro endpoint compatível com OpenAI":
		return i18n.T(i18n.ProvidercatalogCustomName)
	case "FAVORITOS":
		return i18n.T("tui.final.picker.group.favoritesUpper")
	case "RECENTES":
		return i18n.T("tui.final.picker.group.recent")
	default:
		return group
	}
}

func (m model) openModelPicker() (model, tea.Cmd) {
	picker := m.currentModelPicker()
	if picker == nil {
		return m, nil
	}
	m.picker = picker
	m.refreshModelPickerDiscoveryErrorHeader()
	m.clearModelPickerLoadState()
	devinCmd := m.devinModelPricesCmd()
	if devinCmd != nil {
		m.devinPricesLoading = true
	}
	return m, tea.Batch(m.modelPickerDiscoveryCmds(), devinCmd)
}

func (m model) currentModelPicker() *commandPicker {
	picker := m.newModelPicker()
	if picker == nil {
		return nil
	}
	if m.providerProfile.CatalogID == "qg" && !m.activeProviderDisconnected && len(m.discoveredModelsForActiveProvider()) == 0 {
		others := m.secondaryModelPickerItems()
		others, selected := m.promoteFavoriteItems(others, m.currentModelPickerIndex(others))
		return &commandPicker{kind: pickerModel, title: i18n.T("tui.final.picker.chooseModel"), items: others, allItems: append([]pickerItem{}, others...), selected: selected, panel: true}
	}
	return picker
}

func (m model) modelPickerDiscoveryCmds() tea.Cmd {
	cmds := []tea.Cmd{}
	for _, source := range m.modelPickerProviders() {
		if cmd := m.modelPickerProfileDiscoveryCmd(source.profile, source.key); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m model) modelPickerDiscoveryFresh(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" || len(m.modelPickerLiveByProvider[key]) == 0 {
		return false
	}
	at, ok := m.modelPickerDiscoveryAt[key]
	if !ok || at.IsZero() {
		return false
	}
	return time.Since(at) < modelPickerDiscoveryTTL
}

func (m *model) invalidateModelPickerDiscovery(keys ...string) {
	if m.modelPickerDiscoveryAt == nil {
		m.modelPickerDiscoveryAt = map[string]time.Time{}
	}
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		m.modelPickerDiscoveryAt[key] = time.Time{}
		delete(m.modelPickerDiscoveryLoading, key)
		delete(m.modelPickerDiscoveryLoadAt, key)
	}
}

func (m *model) invalidateDevinModelPrices() {
	m.devinPricesLoading = false
	m.devinPricesLoaded = false
	m.devinPricesLoadedAt = time.Time{}
	m.devinModelPrices = nil
}

func (m model) activeProviderDiscoveryCmd() tea.Cmd {
	if !config.HasProviderProfile(m.providerProfile) {
		return nil
	}
	return m.modelPickerProfileDiscoveryCmd(m.providerProfile, m.activeProfileKey())
}

func (m model) modelPickerProfileDiscoveryCmd(profile config.ProviderProfile, key string) (cmd tea.Cmd) {
	key = strings.TrimSpace(key)
	if key == "" || m.modelPickerDiscoveryFresh(key) {
		return nil
	}
	if m.modelPickerDiscoveryLoading != nil {
		if m.modelPickerDiscoveryLoading[key] {
			startedAt, hasStartedAt := m.modelPickerDiscoveryLoadAt[key]
			if hasStartedAt && !startedAt.IsZero() && time.Since(startedAt) < modelPickerDiscoveryLoadingStaleAfter {
				return nil
			}
			delete(m.modelPickerDiscoveryLoading, key)
			delete(m.modelPickerDiscoveryLoadAt, key)
		}
		m.modelPickerDiscoveryLoading[key] = true
		if m.modelPickerDiscoveryLoadAt != nil {
			m.modelPickerDiscoveryLoadAt[key] = time.Now()
		}
		defer func() {
			if cmd == nil {
				delete(m.modelPickerDiscoveryLoading, key)
				delete(m.modelPickerDiscoveryLoadAt, key)
			}
		}()
	}
	discover := m.discoverProviderModels
	discoveryProfile := profile
	if discover == nil {
		descriptor, ok := m.descriptorForProfile(profile)
		if !ok {
			return nil
		}
		if descriptor.Agent != nil {
			spec, err := acpagent.SpecFor(descriptor, profile.AgentAuthMethod)
			if err != nil {
				return nil
			}
			cwd := m.cwd
			parentAgent := m.ctx
			if parentAgent == nil {
				parentAgent = context.Background()
			}
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(parentAgent, 8*time.Second)
				defer cancel()
				models, current, thought, err := acpagent.DiscoverModels(ctx, acpagent.Options{Spec: spec, Cwd: cwd, Model: strings.TrimSpace(profile.Model), Account: profile.Account})
				if err != nil {
					return modelPickerModelsDiscoveredMsg{profile: key, err: err}
				}
				current = strings.TrimSpace(current)
				if current == "" || strings.EqualFold(current, "default") {
					for _, found := range models {
						value := strings.TrimSpace(found.ID)
						if value == "" || strings.EqualFold(value, "default") {
							continue
						}
						current = value
						break
					}
				}
				efforts := []string{}
				effortDescs := map[string]string{}
				defEffort := ""
				if thought != nil {
					defEffort = strings.TrimSpace(thought.CurrentValue)
					for _, candidate := range thought.Options {
						value := strings.TrimSpace(candidate.Value)
						if value == "" || strings.EqualFold(value, "default") {
							continue
						}
						efforts = append(efforts, strings.ToLower(value))
						if desc := strings.TrimSpace(candidate.Description); desc != "" {
							effortDescs[strings.ToLower(value)] = desc
						}
					}
				}
				converted := make([]providermodeldiscovery.Model, 0, len(models))
				for _, found := range models {
					if strings.TrimSpace(found.ID) == "" {
						continue
					}
					if strings.EqualFold(strings.TrimSpace(found.ID), "default") {
						continue
					}
					converted = append(converted, providermodeldiscovery.Model{ID: strings.TrimSpace(found.ID), Name: strings.TrimSpace(found.Name), Description: strings.TrimSpace(found.Description), Source: "live", ReasoningEfforts: efforts, ReasoningEffortDescriptions: effortDescs, DefaultReasoningEffort: defEffort})
				}
				if len(converted) == 0 {
					return modelPickerModelsDiscoveredMsg{profile: key, err: errNoAgentModels}
				}
				return modelPickerModelsDiscoveredMsg{profile: key, models: converted, currentModel: current}
			}
		} else {
			authed := m.profileWithCredential(profile)
			discoveryProfile = authed
			if !authed.UsesOAuth() {
				discoveryProfile = providerWizardDiscoveryProfile(descriptor, strings.TrimSpace(authed.APIKey), authed.BaseURL)
			}
			discoveryOptions := m.modelPickerDiscoveryOptions(authed)
			discover = func(ctx context.Context, p config.ProviderProfile) ([]providermodeldiscovery.Model, error) {
				return providermodeldiscovery.DiscoverCatalog(ctx, descriptor, p, discoveryOptions)
			}
		}
	}
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 8*time.Second)
		defer cancel()
		models, err := discover(ctx, discoveryProfile)
		return modelPickerModelsDiscoveredMsg{profile: key, models: models, err: err}
	}
}

func (m model) modelPickerDiscoveryOptions(config.ProviderProfile) providermodeldiscovery.Options {
	return providermodeldiscovery.Options{
		UserAgent: m.userAgent,
	}
}

func (m model) modelPickerIsLoading() bool {
	return m.picker != nil && m.picker.kind == pickerModel && m.modelPickerLoading
}

func (m *model) clearModelPickerLoadState() {
	m.modelPickerLoading = false
	m.modelPickerLoadingProviderID = ""
	m.modelPickerLoadError = ""
}

func pickerItemDedupKey(item pickerItem) string {
	if owner := strings.TrimSpace(item.OwnerProvider); owner != "" {
		return strings.ToLower(owner) + "\x00" + item.Value
	}
	return item.Value
}

func (m model) currentModelPickerIndex(items []pickerItem) int {
	candidates := []string{}
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || strings.EqualFold(value, "default") || seen[strings.ToLower(value)] {
			return
		}
		seen[strings.ToLower(value)] = true
		candidates = append(candidates, value)
	}
	add(m.modelName)
	add(m.agentCurrentModelID())
	if len(candidates) == 0 {
		return 0
	}
	descriptorID := ""
	if descriptor, ok := m.activeProviderDescriptor(); ok {
		descriptorID = strings.TrimSpace(descriptor.ID)
	}
	ownerMatches := func(owner string) bool {
		owner = strings.TrimSpace(owner)
		if owner == "" {
			return true
		}
		if m.isActiveProfileName(owner) {
			return true
		}
		if strings.EqualFold(owner, strings.TrimSpace(m.providerProfile.CatalogID)) {
			return true
		}
		return descriptorID != "" && strings.EqualFold(owner, descriptorID)
	}
	exactActiveOwner := func(owner string) bool {
		owner = strings.TrimSpace(owner)
		if owner == "" {
			return false
		}
		if profileName := strings.TrimSpace(m.providerProfile.Name); profileName != "" {
			return strings.EqualFold(owner, profileName)
		}
		return m.isActiveProfileName(owner)
	}
	for _, candidate := range candidates {
		for index, item := range items {
			if item.Value == candidate && exactActiveOwner(item.OwnerProvider) {
				return index
			}
		}
		for index, item := range items {
			if item.Value == candidate && ownerMatches(item.OwnerProvider) {
				return index
			}
		}
	}
	return 0
}

func (m model) promoteFavoriteItems(items []pickerItem, selected int) ([]pickerItem, int) {
	if len(items) == 0 {
		return items, 0
	}
	selectedItem, hasSelected := pickerItem{}, false
	if selected >= 0 && selected < len(items) {
		selectedItem, hasSelected = items[selected], true
	}
	favoriteValues := map[string]bool{}
	for _, item := range items {
		if value := strings.TrimSpace(item.Value); value != "" && (item.Favorite || m.favoriteModels[value]) {
			favoriteValues[value] = true
		}
		for _, combo := range item.fusionItems {
			if value := strings.TrimSpace(combo.Value); value != "" && (combo.Favorite || m.favoriteModels[value]) {
				favoriteValues[value] = true
			}
		}
	}
	if len(favoriteValues) == 0 {
		return items, clampInt(selected, 0, len(items)-1)
	}
	favorites := []pickerItem{}
	rest := []pickerItem{}
	seenFavorite := map[string]bool{}
	for _, item := range items {
		value := strings.TrimSpace(item.Value)
		if value != "" && favoriteValues[value] {
			key := pickerItemDedupKey(item)
			if !seenFavorite[key] {
				seenFavorite[key] = true
				item.Group = "Favoritos"
				item.Favorite = true
				favorites = append(favorites, item)
			}
		} else {
			rest = append(rest, item)
		}
		for _, combo := range item.fusionItems {
			comboValue := strings.TrimSpace(combo.Value)
			if comboValue == "" || !favoriteValues[comboValue] {
				continue
			}
			if strings.TrimSpace(combo.OwnerProvider) == "" {
				combo.OwnerProvider = item.OwnerProvider
			}
			if strings.TrimSpace(combo.Provider) == "" {
				combo.Provider = item.Provider
			}
			key := pickerItemDedupKey(combo)
			if seenFavorite[key] {
				continue
			}
			seenFavorite[key] = true
			combo.fusionItems = nil
			combo.Group = "Favoritos"
			combo.Favorite = true
			favorites = append(favorites, combo)
		}
	}
	out := append(favorites, rest...)
	next := clampInt(selected, 0, len(out)-1)
	if hasSelected {
		next = -1
		for index, item := range out {
			if item.Value == selectedItem.Value && strings.EqualFold(item.OwnerProvider, selectedItem.OwnerProvider) {
				next = index
				break
			}
		}
		if next < 0 {
			for index, item := range out {
				if item.Value == selectedItem.Value {
					next = index
					break
				}
			}
		}
		if next < 0 {
			next = clampInt(selected, 0, len(out)-1)
		}
	}
	return out, next
}

func (m model) assembleModelPickerItems(recent []pickerItem, catalog []pickerItem) []pickerItem {
	result := []pickerItem{}
	favoriteSeen := map[string]bool{}
	addFavorite := func(item pickerItem) {
		if item.Value == "" || !m.favoriteModels[item.Value] {
			return
		}
		key := pickerItemDedupKey(item)
		if favoriteSeen[key] {
			return
		}
		favoriteSeen[key] = true
		item.Group = "Favoritos"
		item.Favorite = true
		result = append(result, item)
	}
	addFavorites := func(items []pickerItem) {
		for _, item := range items {
			addFavorite(item)
			for _, combo := range item.fusionItems {
				if strings.TrimSpace(combo.OwnerProvider) == "" {
					combo.OwnerProvider = item.OwnerProvider
				}
				if strings.TrimSpace(combo.Provider) == "" {
					combo.Provider = item.Provider
				}
				combo.fusionItems = nil
				addFavorite(combo)
			}
		}
	}
	addFavorites(catalog)
	addFavorites(recent)
	seen := map[string]bool{}
	for _, item := range catalog {
		if item.Value == "" || favoriteSeen[pickerItemDedupKey(item)] {
			continue
		}
		key := pickerItemDedupKey(item)
		if seen[key] {
			continue
		}
		item.Favorite = m.favoriteModels[item.Value]
		result = append(result, item)
		seen[key] = true
	}
	if !m.activeProviderDisconnected {
		candidate := strings.TrimSpace(m.modelName)
		if candidate == "" || strings.EqualFold(candidate, "default") {
			candidate = strings.TrimSpace(m.agentCurrentModelID())
		}
		if candidate != "" && !strings.EqualFold(candidate, "default") {
			owner := strings.TrimSpace(m.providerProfile.Name)
			if owner == "" {
				owner = strings.TrimSpace(m.providerName)
			}
			group := ""
			for _, source := range m.modelPickerProviders() {
				if source.active {
					if strings.TrimSpace(source.profile.Name) != "" {
						owner = strings.TrimSpace(source.profile.Name)
					}
					group = source.group
					break
				}
			}
			descriptor, hasDescriptor := m.descriptorForProfile(m.providerProfile)
			if group == "" {
				group = modelPickerProviderGroup(m.providerProfile, descriptor, hasDescriptor)
				if group == "Provedor" && strings.TrimSpace(m.providerName) != "" {
					if named, ok := providercatalog.Get(strings.TrimSpace(m.providerName)); ok && strings.TrimSpace(named.Name) != "" {
						group = strings.TrimSpace(named.Name)
					} else {
						group = strings.TrimSpace(m.providerName)
					}
				}
			}
			presentPair := func(item pickerItem) bool {
				if item.Value != candidate {
					return false
				}
				if owner != "" {
					return strings.EqualFold(strings.TrimSpace(item.OwnerProvider), owner)
				}
				return m.isActiveProfileName(item.OwnerProvider)
			}
			found := false
			checkPresent := func(items []pickerItem) {
				for _, item := range items {
					if presentPair(item) {
						found = true
					}
					for _, combo := range item.fusionItems {
						if presentPair(combo) {
							found = true
						}
					}
				}
			}
			checkPresent(catalog)
			if !found {
				checkPresent(result)
			}
			if !found && owner != "" {
				item := pickerItem{}
				for _, recentItem := range recent {
					if presentPair(recentItem) {
						item = recentItem
						break
					}
				}
				if item.Value == "" {
					label := m.discoveredModelName(candidate)
					if label == "" {
						label = modelPickerDisplayName(candidate, "")
					}
					item = pickerItem{Label: label, Value: candidate}
					if hasDescriptor {
						applyProviderPickerMeta(&item, descriptor)
						m.applyDevinPriceToItem(descriptor, &item)
					}
				}
				item.Value = candidate
				if owner != "" {
					item.OwnerProvider = owner
				}
				item.Group = group
				item.Favorite = m.favoriteModels[candidate]
				insertAt := len(result)
				for index := len(result) - 1; index >= 0; index-- {
					if result[index].Group == group {
						insertAt = index + 1
						break
					}
				}
				if insertAt == len(result) {
					for index := len(result) - 1; index >= 0; index-- {
						if result[index].Group != "Favoritos" && strings.EqualFold(strings.TrimSpace(result[index].OwnerProvider), owner) {
							insertAt = index + 1
							break
						}
					}
				}
				if insertAt == len(result) {
					synthesizedQG := (hasDescriptor && strings.EqualFold(strings.TrimSpace(descriptor.ID), providercatalog.QGID)) || strings.EqualFold(strings.TrimSpace(owner), providercatalog.QGID) || strings.EqualFold(strings.TrimSpace(item.Provider), providercatalog.QGID)
					for index := range result {
						if result[index].Group == "Favoritos" {
							continue
						}
						itemQG := strings.EqualFold(strings.TrimSpace(result[index].OwnerProvider), providercatalog.QGID) || strings.EqualFold(strings.TrimSpace(result[index].Provider), providercatalog.QGID)
						before := false
						if synthesizedQG != itemQG {
							before = synthesizedQG
						} else {
							before = strings.ToLower(group) < strings.ToLower(result[index].Group)
						}
						if before {
							insertAt = index
							break
						}
					}
				}
				result = append(result, pickerItem{})
				copy(result[insertAt+1:], result[insertAt:])
				result[insertAt] = item
			}
		}
	}
	return result
}

func (m model) recentModelPairsForPicker() []config.RecentModelEntry {
	pairs := make([]config.RecentModelEntry, 0, len(m.recentModels)+1)
	if !m.activeProviderDisconnected {
		pairs = append(pairs, config.RecentModelEntry{Provider: m.providerName, Model: m.modelName})
	}
	for _, pair := range m.recentModels {
		if m.recentProviderConnected(pair.Provider) {
			pairs = append(pairs, pair)
		}
	}
	for index := range pairs {
		pairs[index] = m.canonicalRecentModelPair(pairs[index])
	}
	return config.NormalizeRecentModels(pairs)
}

func (m model) recentProviderConnected(provider string) bool {
	provider = strings.TrimSpace(provider)
	if strings.EqualFold(provider, strings.TrimSpace(m.providerName)) {
		return !m.activeProviderDisconnected
	}
	for _, profile := range m.savedProviders {
		if strings.EqualFold(strings.TrimSpace(profile.Name), provider) {
			return true
		}
	}
	return false
}

func (m model) canonicalRecentModelPair(pair config.RecentModelEntry) config.RecentModelEntry {
	pair.Provider = strings.TrimSpace(pair.Provider)
	pair.Model = strings.TrimSpace(pair.Model)
	return pair
}

func (m model) discoveredModelName(modelID string) string {
	id := strings.TrimSpace(modelID)
	if id == "" {
		return ""
	}
	for _, models := range m.modelPickerLiveByProvider {
		for _, candidate := range models {
			if strings.EqualFold(strings.TrimSpace(candidate.ID), id) {
				if name := strings.TrimSpace(candidate.Name); name != "" {
					return name
				}
			}
		}
	}
	return ""
}

func (m model) activeModelLabel() string {
	var raw string
	if strings.EqualFold(strings.TrimSpace(m.modelName), "default") {
		if current := strings.TrimSpace(m.agentCurrentModelID()); current != "" && !strings.EqualFold(current, "default") {
			if name := m.discoveredModelName(current); name != "" {
				raw = name
			} else {
				raw = current
			}
		} else {
			raw = strings.TrimSpace(m.modelName)
		}
	} else if name := m.discoveredModelName(m.modelName); name != "" {
		raw = name
	} else {
		raw = strings.TrimSpace(m.modelName)
	}
	if providerID, ok := m.devinActiveProviderID(); ok {
		return devinDisplayModel(providerID, raw, m.devinSiblingRawsForActive())
	}
	return raw
}

func (m model) agentCurrentModelID() string {
	if len(m.agentCurrentModelByProvider) == 0 {
		return ""
	}
	keys := []string{strings.TrimSpace(m.providerProfile.Name), strings.TrimSpace(m.providerName), strings.TrimSpace(m.providerProfile.CatalogID)}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if current, ok := m.agentCurrentModelByProvider[key]; ok && strings.TrimSpace(current) != "" {
			return strings.TrimSpace(current)
		}
	}
	return ""
}

func (m model) isAgentProviderName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(m.providerProfile.Name), name) || strings.EqualFold(strings.TrimSpace(m.providerName), name) {
		if descriptor, ok := m.descriptorForProfile(m.providerProfile); ok && descriptor.Agent != nil {
			return true
		}
	}
	if profile, ok := m.savedProviderByName(name); ok {
		if descriptor, hasDescriptor := m.descriptorForProfile(profile); hasDescriptor && descriptor.Agent != nil {
			return true
		}
	}
	if descriptor, ok := providercatalog.Get(name); ok && descriptor.Agent != nil {
		return true
	}
	return false
}

func (m model) modelPickerRecentItem(registry modelregistry.Registry, providerName, modelID string) pickerItem {
	providerName = strings.TrimSpace(providerName)
	if entry, ok := registry.Resolve(modelID); ok {
		group := "Catálogo"
		if descriptor, ok := providercatalog.Get(string(entry.Provider)); ok && strings.TrimSpace(descriptor.Name) != "" {
			group = descriptor.Name
		}
		item := registryModelPickerItem(entry, group)
		item.Value = modelID
		item.OwnerProvider = providerName
		return item
	}
	if profile, ok := m.savedProviderByName(providerName); ok {
		if descriptor, hasDescriptor := m.descriptorForProfile(profile); hasDescriptor {
			group := modelPickerProviderGroup(profile, descriptor, true)
			for _, model := range providermodelcatalog.Models(descriptor) {
				if model.ID == modelID {
					item := providerModelPickerItem(descriptor, model, group)
					item.Value = modelID
					item.OwnerProvider = profile.Name
					if name := m.discoveredModelName(modelID); name != "" {
						item.Label = name
					}
					return item
				}
			}
			item := providerModelPickerItem(descriptor, providermodelcatalog.Model{ID: modelID}, group)
			item.Value = modelID
			item.OwnerProvider = profile.Name
			if name := m.discoveredModelName(modelID); name != "" {
				item.Label = name
			}
			return item
		}
	}
	group := providerName
	if group == "" {
		group = "Catálogo"
	}
	if name := m.discoveredModelName(modelID); name != "" {
		return pickerItem{Group: group, Label: name, Value: modelID, OwnerProvider: providerName}
	}
	return pickerItem{Group: group, Label: modelPickerDisplayName(modelID, ""), Value: modelID, OwnerProvider: providerName}
}

func registryModelPickerItem(entry modelregistry.ModelEntry, group string) pickerItem {
	item := pickerItem{
		Group:         group,
		Label:         firstProviderDisplayValue(entry.DisplayName, entry.ID),
		Value:         entry.ID,
		OwnerProvider: string(entry.Provider),
		Window:        entry.ContextLimits.ContextWindow,
		HasTools:      entry.Supports(modelregistry.ModelCapabilityToolCalling),
		HasVision:     entry.Supports(modelregistry.ModelCapabilityVision),
		HasReasoning:  entry.Supports(modelregistry.ModelCapabilityReasoning),
	}
	item.Meta = registryModelPickerMeta(entry)
	if descriptor, ok := providercatalog.Get(string(entry.Provider)); ok {
		applyProviderPickerMeta(&item, descriptor)
	}
	return item
}

func providerModelPickerItem(provider providercatalog.Descriptor, model providermodelcatalog.Model, group string) pickerItem {
	item := pickerItem{
		Group: group,
		Label: modelPickerDisplayName(model.ID, model.Description),
		Value: model.ID,
	}
	item.Meta = providerWizardModelMeta(model.ContextWindow, model.ToolCall, model.Reasoning, model.InputCost, model.OutputCost, model.Tags)
	item.Window = model.ContextWindow
	item.PriceIn = formatPalettePriceUSD(model.InputCost)
	item.PriceOut = formatPalettePriceUSD(model.OutputCost)
	item.HasTools = model.ToolCall
	item.HasReasoning = model.Reasoning
	applyProviderPickerMeta(&item, provider)
	return item
}

func discoveredModelPickerItem(provider providercatalog.Descriptor, model providermodeldiscovery.Model, group string) pickerItem {
	label := modelPickerDisplayName(model.ID, model.Description)
	if name := strings.TrimSpace(model.Name); name != "" {
		label = name
	}
	item := pickerItem{
		Group:  group,
		Label:  label,
		Value:  strings.TrimSpace(model.ID),
		Detail: strings.TrimSpace(model.Description),
	}
	item.Meta = providerWizardModelMeta(model.ContextWindow, model.ToolCall, model.Reasoning, model.InputCost, model.OutputCost, model.Tags)
	if strings.TrimSpace(model.Name) != "" {
		if desc := strings.TrimSpace(model.Description); desc != "" && !strings.EqualFold(desc, strings.TrimSpace(model.Name)) {
			if strings.TrimSpace(item.Meta) != "" {
				item.Meta += " · " + desc
			} else {
				item.Meta = desc
			}
		}
	}
	item.Window = model.ContextWindow
	item.PriceIn = formatPalettePriceUSD(model.InputCost)
	item.PriceOut = formatPalettePriceUSD(model.OutputCost)
	item.HasTools = model.ToolCall
	item.HasReasoning = model.Reasoning
	applyProviderPickerMeta(&item, provider)
	return item
}

func applyProviderPickerMeta(item *pickerItem, provider providercatalog.Descriptor) {
	item.Remote = !provider.Local
	item.Local = provider.Local
	item.Provider = providerPickerTag(provider)
}

func providerPickerTag(provider providercatalog.Descriptor) string {
	if id := strings.TrimSpace(provider.ID); id != "" {
		return id
	}
	return strings.ToLower(strings.TrimSpace(provider.Name))
}

func registryModelPickerMeta(entry modelregistry.ModelEntry) string {
	parts := []string{}
	if ctx := formatContextWindow(entry.ContextLimits.ContextWindow); ctx != "" {
		parts = append(parts, ctx+" ctx")
	}
	if entry.Supports(modelregistry.ModelCapabilityToolCalling) {
		parts = append(parts, "tools")
	}
	if entry.Supports(modelregistry.ModelCapabilityReasoning) {
		parts = append(parts, "reasoning")
	}
	if entry.Supports(modelregistry.ModelCapabilityVision) {
		parts = append(parts, "vision")
	}
	return strings.Join(parts, " · ")
}

func modelPickerDisplayName(id string, description string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		if description = strings.TrimSpace(description); description != "" && !providerWizardGenericModelDescription(description) {
			return description
		}
		return "model"
	}
	name := id
	if slash := strings.LastIndex(name, "/"); slash >= 0 && slash < len(name)-1 {
		name = name[slash+1:]
	}
	name = strings.NewReplacer("-", " ", "_", " ", ":", " ").Replace(name)
	words := strings.Fields(name)
	for index, word := range words {
		words[index] = modelPickerTitleWord(word)
	}
	return strings.Join(words, " ")
}

func modelPickerTitleWord(word string) string {
	if word == "" {
		return ""
	}
	lower := strings.ToLower(word)
	switch lower {
	case "api", "gpt", "glm", "vl":
		return strings.ToUpper(lower)
	default:
		if strings.HasPrefix(lower, "gpt") || strings.HasPrefix(lower, "glm") {
			return strings.ToUpper(lower[:3]) + word[3:]
		}
		return strings.ToUpper(word[:1]) + word[1:]
	}
}

func (m model) activeProviderDescriptor() (providercatalog.Descriptor, bool) {
	return m.descriptorForProfile(m.providerProfile)
}
func providerDescriptorByBaseURL(baseURL string) (providercatalog.Descriptor, bool) {
	normalized := normalizeProviderBaseURL(baseURL)
	if normalized == "" {
		return providercatalog.Descriptor{}, false
	}
	for _, descriptor := range providercatalog.All() {
		if genericProviderCatalogID(descriptor.ID) {
			continue
		}
		if normalizeProviderBaseURL(descriptor.DefaultBaseURL) == normalized {
			return descriptor, true
		}
	}
	return providercatalog.Descriptor{}, false
}

func normalizeProviderBaseURL(baseURL string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
}

func genericProviderCatalogID(id string) bool {
	if strings.TrimSpace(id) == "" {
		return false
	}
	descriptor, ok := providercatalog.Get(id)
	return ok && descriptor.CustomBaseURL
}

type modelPickerModelsDiscoveredMsg struct {
	profile      string
	models       []providermodeldiscovery.Model
	currentModel string
	err          error
}

func (m model) normalizeProfileForProvider(provider providercatalog.Descriptor) config.ProviderProfile {
	profile := m.providerProfile
	canonicalEndpoint := strings.TrimSpace(profile.BaseURL) == "" || profileMatchesProviderBaseURL(profile, provider)
	normalizeIdentity := canonicalEndpoint && (profileMatchesProviderBaseURL(profile, provider) ||
		genericProviderCatalogID(profile.Name) ||
		genericProviderCatalogID(profile.CatalogID) ||
		strings.TrimSpace(profile.Name) == "" ||
		strings.TrimSpace(profile.CatalogID) == "")
	if normalizeIdentity {
		if strings.TrimSpace(profile.Name) == "" || genericProviderCatalogID(profile.Name) {
			profile.Name = provider.ID
		}
		profile.CatalogID = provider.ID
	}
	if strings.TrimSpace(profile.BaseURL) == "" {
		profile.BaseURL = provider.DefaultBaseURL
	}
	if strings.TrimSpace(string(profile.ProviderKind)) == "" {
		profile.ProviderKind = providerWizardProviderKind(provider)
	}
	if strings.TrimSpace(profile.APIFormat) == "" {
		profile.APIFormat = providerWizardAPIFormat(provider)
	}
	if !canonicalEndpoint {
		return profile
	}
	if len(provider.AuthEnvVars) > 0 && (strings.TrimSpace(profile.APIKeyEnv) == "" || normalizeIdentity) {
		profile.APIKeyEnv = provider.AuthEnvVars[0]
	}
	if strings.TrimSpace(profile.APIKey) == "" && strings.TrimSpace(profile.APIKeyEnv) != "" {
		profile.APIKey = strings.TrimSpace(os.Getenv(profile.APIKeyEnv))
	}
	return profile
}

func profileMatchesProviderBaseURL(profile config.ProviderProfile, provider providercatalog.Descriptor) bool {
	baseURL := normalizeProviderBaseURL(profile.BaseURL)
	return baseURL != "" && baseURL == normalizeProviderBaseURL(provider.DefaultBaseURL)
}

func discoveryModelsAreLive(models []providermodeldiscovery.Model) bool {
	for _, discovered := range models {
		if strings.TrimSpace(discovered.Source) == "live" {
			return true
		}
	}
	return false
}

func modelPickerSourceMatchesKey(source modelPickerSource, key string) bool {
	return source.key == key || profileDiscoveryKey(source.profile) == key || strings.TrimSpace(source.profile.Name) == key || strings.TrimSpace(source.profile.CatalogID) == key
}

func (m model) modelPickerDiscoveryErrorEnv(key string) string {
	for _, source := range m.modelPickerProviders() {
		if modelPickerSourceMatchesKey(source, key) {
			return strings.TrimSpace(source.profile.APIKeyEnv)
		}
	}
	return ""
}

func (m model) modelPickerDiscoveryErrorReason(key string, err error) string {
	if errors.Is(err, providermodeldiscovery.ErrDiscoveryNoCredential) {
		return i18n.T("tui.final.picker.modelListNoKey")
	}
	if errors.Is(err, errNoAgentModels) {
		return i18n.T("tui.notice.picker.noAgentModels")
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "401") || strings.Contains(text, "invalid api key") || strings.Contains(text, "invalid_api_key") || strings.Contains(text, "unauthorized") {
		reason := i18n.T("tui.final.picker.modelListInvalidKey")
		if env := m.modelPickerDiscoveryErrorEnv(key); env != "" {
			reason += " (" + env + ")"
		}
		return reason
	}
	runes := []rune(strings.TrimSpace(err.Error()))
	if len(runes) > 90 {
		runes = runes[:90]
	}
	return string(runes)
}

func (m *model) recordModelPickerDiscoveryError(key string, err error) {
	if m.modelPickerDiscoveryError == nil {
		m.modelPickerDiscoveryError = map[string]string{}
	}
	m.modelPickerDiscoveryError[key] = m.modelPickerDiscoveryErrorReason(key, err)
}

func (m model) modelPickerDiscoveryErrorHeader() string {
	if len(m.modelPickerDiscoveryError) == 0 {
		return ""
	}
	matched := map[string]bool{}
	lines := []string{}
	for _, source := range m.modelPickerProviders() {
		for key, reason := range m.modelPickerDiscoveryError {
			if matched[key] || !modelPickerSourceMatchesKey(source, key) {
				continue
			}
			matched[key] = true
			name := firstNonEmptyString(strings.TrimSpace(source.group), strings.TrimSpace(source.profile.Name), key)
			lines = append(lines, name+": "+i18n.T("tui.final.picker.modelListOffline", reason))
		}
	}
	leftover := []string{}
	for key := range m.modelPickerDiscoveryError {
		if !matched[key] {
			leftover = append(leftover, key)
		}
	}
	sort.Strings(leftover)
	for _, key := range leftover {
		lines = append(lines, key+": "+i18n.T("tui.final.picker.modelListOffline", m.modelPickerDiscoveryError[key]))
	}
	return strings.Join(lines, " · ")
}

func (m *model) refreshModelPickerDiscoveryErrorHeader() {
	if m.picker == nil {
		return
	}
	m.picker.header = m.modelPickerDiscoveryErrorHeader()
}

func (m model) applyModelPickerModelsDiscovered(msg modelPickerModelsDiscoveredMsg) model {
	m.modelPickerLoading = false
	m.modelPickerLoadingProviderID = ""
	key := strings.TrimSpace(msg.profile)
	delete(m.modelPickerDiscoveryLoading, key)
	delete(m.modelPickerDiscoveryLoadAt, key)
	if msg.err != nil {
		m.recordModelPickerDiscoveryError(key, msg.err)
	} else {
		delete(m.modelPickerDiscoveryError, key)
	}
	if len(msg.models) == 0 {
		m.refreshModelPickerDiscoveryErrorHeader()
		return m
	}
	live := discoveryModelsAreLive(msg.models)
	if !live && discoveryModelsAreLive(m.modelPickerLiveByProvider[key]) {
		m.refreshModelPickerDiscoveryErrorHeader()
		return m
	}
	if m.modelPickerLiveByProvider == nil {
		m.modelPickerLiveByProvider = map[string][]providermodeldiscovery.Model{}
	}
	if m.modelPickerDiscoveryAt == nil {
		m.modelPickerDiscoveryAt = map[string]time.Time{}
	}
	if live {
		m.modelPickerDiscoveryAt[key] = time.Now()
	} else {
		m.modelPickerDiscoveryAt[key] = time.Time{}
	}
	m.modelPickerLiveByProvider[key] = append([]providermodeldiscovery.Model{}, msg.models...)
	if strings.TrimSpace(msg.currentModel) != "" {
		if m.agentCurrentModelByProvider == nil {
			m.agentCurrentModelByProvider = map[string]string{}
		}
		m.agentCurrentModelByProvider[msg.profile] = strings.TrimSpace(msg.currentModel)
	}
	m = m.announceEffortSubstitution()
	if m.picker != nil && (m.picker.kind == pickerModel || m.picker.kind == pickerRoleModel) {
		selected, _ := m.picker.current()
		query := m.picker.query
		effort := m.picker.effort
		searching := m.picker.searching
		m.picker = m.rebuiltModelPicker()
		if m.picker != nil {
			m.picker.query = query
			m.picker.effort = effort
			m.picker.searching = searching
			m.picker.applyQuery()
			m.selectPickerItem(selected)
			m.refreshModelPickerDiscoveryErrorHeader()
		}
	}
	return m
}

func (m model) toggleModelFavorite() model {
	if m.picker == nil || m.picker.kind != pickerModel || m.picker.fusionStep > 0 {
		return m
	}
	item, ok := m.picker.current()
	if !ok || strings.TrimSpace(item.Value) == "" {
		return m
	}
	if m.favoriteModels == nil {
		m.favoriteModels = map[string]bool{}
	}
	if m.favoriteModels[item.Value] {
		delete(m.favoriteModels, item.Value)
	} else {
		m.favoriteModels[item.Value] = true
	}
	if err := m.persistFavoriteModels(); err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.picker.favoriteSaveErr", err.Error())})
	}
	query := m.picker.query
	m.picker = m.rebuiltModelPicker()
	if m.picker == nil {
		return m
	}
	m.picker.query = query
	m.picker.applyQuery()
	m.selectPickerItem(item)
	return m
}

func (m model) rebuiltModelPicker() *commandPicker {
	if m.picker != nil && m.picker.fusionStep > 0 {
		old := m.picker
		var main *commandPicker
		if old.panel {
			main = m.currentModelPicker()
		} else {
			main = m.newModelPicker()
		}
		if main == nil {
			return nil
		}
		main.effort = old.effort
		sources := main.allItems
		if len(sources) == 0 {
			sources = main.items
		}
		findFusion := func(match func(pickerItem) bool) (pickerItem, bool) {
			for _, item := range sources {
				if len(item.fusionItems) == 0 {
					continue
				}
				if match(item) {
					return item, true
				}
				for _, combo := range item.fusionItems {
					if match(combo) {
						return item, true
					}
				}
			}
			return pickerItem{}, false
		}
		restoreSelected := func(next *commandPicker) {
			current, ok := old.current()
			if !ok {
				return
			}
			for index, item := range next.items {
				if item.Value == current.Value && strings.EqualFold(item.OwnerProvider, current.OwnerProvider) {
					next.selected = index
					return
				}
			}
		}
		ownerMatches := func(a, b string) bool {
			return strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" || strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
		}
		selectMainFusionItem := func(fusionItem pickerItem) {
			for index, item := range main.items {
				if item.Value == fusionItem.Value && strings.EqualFold(item.OwnerProvider, fusionItem.OwnerProvider) {
					main.selected = index
					return
				}
			}
		}
		if old.fusionStep == 1 {
			if old.resume == nil {
				return main
			}
			chosen, ok := old.resume.current()
			if !ok {
				return main
			}
			fusionItem, found := findFusion(func(candidate pickerItem) bool {
				return strings.TrimSpace(candidate.Value) != "" && strings.EqualFold(strings.TrimSpace(candidate.Value), strings.TrimSpace(chosen.Value)) && ownerMatches(candidate.OwnerProvider, chosen.OwnerProvider)
			})
			if !found {
				return main
			}
			selectMainFusionItem(fusionItem)
			next := openDevinFusionLeadPicker(main, fusionItem)
			if next == main {
				return main
			}
			next.effort = old.effort
			restoreSelected(next)
			return next
		}
		if old.resume == nil {
			return main
		}
		leadItem, ok := old.resume.current()
		if !ok || strings.TrimSpace(leadItem.Label) == "" {
			return main
		}
		lead := strings.TrimSpace(leadItem.Label)
		fusionItem, found := findFusion(func(candidate pickerItem) bool {
			comboLead, _, ok := parseDevinFusionLabel(candidate.Label)
			return ok && strings.EqualFold(stripDevinFusionLeadLevel(comboLead), lead) && ownerMatches(candidate.OwnerProvider, leadItem.OwnerProvider)
		})
		if !found {
			return main
		}
		selectMainFusionItem(fusionItem)
		leadPicker := openDevinFusionLeadPicker(main, fusionItem)
		if leadPicker == main {
			return main
		}
		leadPicker.effort = old.effort
		var chosenLead pickerItem
		foundLead := false
		for index, item := range leadPicker.items {
			if strings.EqualFold(strings.TrimSpace(item.Label), lead) && ownerMatches(item.OwnerProvider, leadItem.OwnerProvider) {
				chosenLead = item
				foundLead = true
				leadPicker.selected = index
				break
			}
		}
		if !foundLead {
			return main
		}
		next := openDevinFusionHelperPicker(leadPicker, chosenLead)
		if next == leadPicker {
			return main
		}
		next.effort = old.effort
		restoreSelected(next)
		return next
	}
	if m.picker != nil && m.picker.kind == pickerRoleModel {
		return m.newRoleModelPicker(m.pendingRoleName)
	}
	if m.picker != nil && m.picker.panel {
		return m.currentModelPicker()
	}
	return m.newModelPicker()
}

func (m model) persistFavoriteModels() error {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return nil
	}
	_, err := config.SetFavoriteModels(m.userConfigPath, favoriteModelValues(m.favoriteModels))
	return err
}

func (m model) recordRecentModels(pairs ...config.RecentModelEntry) model {
	m, changed := m.updateRecentModels(pairs...)
	if !changed {
		return m
	}
	if path := strings.TrimSpace(m.userConfigPath); path != "" {
		if _, err := config.SetRecentModels(path, m.recentModels); err != nil {
			m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.picker.recentSaveErr", err.Error())})
		}
	}
	return m
}

func (m model) updateRecentModels(pairs ...config.RecentModelEntry) (model, bool) {
	entries := append([]config.RecentModelEntry{}, m.recentModels...)
	changed := false
	for _, pair := range pairs {
		modelID := strings.TrimSpace(pair.Model)
		if modelID == "" {
			continue
		}
		changed = true
		entries = append([]config.RecentModelEntry{{Provider: strings.TrimSpace(pair.Provider), Model: modelID}}, entries...)
	}
	if !changed {
		return m, false
	}
	m.recentModels = normalizeRecentModelEntries(entries)
	return m, true
}

func normalizeRecentModelEntries(entries []config.RecentModelEntry) []config.RecentModelEntry {
	return config.NormalizeRecentModels(entries)
}

func favoriteModelSet(models []string) map[string]bool {
	if len(models) == 0 {
		return nil
	}
	favorites := map[string]bool{}
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		favorites[model] = true
	}
	if len(favorites) == 0 {
		return nil
	}
	return favorites
}

func favoriteModelValues(favorites map[string]bool) []string {
	values := make([]string, 0, len(favorites))
	for model, favorite := range favorites {
		model = strings.TrimSpace(model)
		if !favorite || model == "" {
			continue
		}
		values = append(values, model)
	}
	sort.Strings(values)
	return values
}

func (m *model) selectPickerItem(target pickerItem) {
	if m.picker == nil || target.Value == "" {
		return
	}
	for index, item := range m.picker.items {
		if item.Value == target.Value && strings.EqualFold(item.OwnerProvider, target.OwnerProvider) {
			m.picker.selected = index
			return
		}
	}
	m.selectPickerValue(target.Value)
}

func (m *model) selectPickerValue(value string) {
	if m.picker == nil || value == "" {
		return
	}
	for index, item := range m.picker.items {
		if item.Value == value {
			m.picker.selected = index
			return
		}
	}
}

func (m model) newEffortPicker() *commandPicker {
	efforts := m.panelReasoningEfforts()
	current := m.currentEffort()
	descs := m.effortDescriptionsFor(m.modelName)
	items := []pickerItem{{Label: "auto", Value: "auto"}}
	selected := 0
	for _, effort := range efforts {
		key := strings.ToLower(strings.TrimSpace(string(effort)))
		items = append(items, pickerItem{Label: string(effort), Value: string(effort), Detail: descs[key]})
		if effort == current {
			selected = len(items) - 1
		}
	}
	return &commandPicker{kind: pickerEffort, title: i18n.T("tui.final.picker.effortTitle"), items: items, selected: selected}
}

func (m model) newEffortPickerFor(modelID string, preselect string, resume *commandPicker) *commandPicker {
	efforts := m.panelReasoningEffortsFor(modelID)
	ordered := orderAcceptedEfforts(efforts)
	descs := m.effortDescriptionsFor(modelID)
	items := []pickerItem{{Label: effortDisplayLabel("auto"), Value: "auto"}}
	for _, effort := range ordered {
		key := strings.ToLower(strings.TrimSpace(string(effort)))
		items = append(items, pickerItem{Label: effortDisplayLabel(string(effort)), Value: string(effort), Detail: descs[key]})
	}
	selected := 0
	for index, item := range items {
		if item.Value == strings.ToLower(strings.TrimSpace(preselect)) && (item.Value == "auto" || reasoningEffortAllowed(efforts, modelregistry.ReasoningEffort(item.Value))) {
			selected = index
		}
	}
	return &commandPicker{kind: pickerEffort, title: i18n.T("tui.final.picker.levelTitle"), items: items, allItems: append([]pickerItem{}, items...), selected: selected, resume: resume, effortModel: modelID}
}

func (m model) effortDescriptionsFor(modelID string) map[string]string {
	models := m.discoveredModelsForActiveProvider()
	for _, id := range []string{modelID} {
		if strings.TrimSpace(id) == "" {
			continue
		}
		for _, discovered := range models {
			if !strings.EqualFold(strings.TrimSpace(discovered.ID), strings.TrimSpace(id)) {
				continue
			}
			if len(discovered.ReasoningEffortDescriptions) > 0 {
				return discovered.ReasoningEffortDescriptions
			}
		}
	}
	if strings.EqualFold(strings.TrimSpace(modelID), "default") {
		if current := strings.TrimSpace(m.agentCurrentModelID()); current != "" {
			for _, discovered := range models {
				if !strings.EqualFold(strings.TrimSpace(discovered.ID), current) {
					continue
				}
				if len(discovered.ReasoningEffortDescriptions) > 0 {
					return discovered.ReasoningEffortDescriptions
				}
			}
		}
	}
	for _, discovered := range models {
		if len(discovered.ReasoningEffortDescriptions) > 0 {
			return discovered.ReasoningEffortDescriptions
		}
	}
	return nil
}

func (m model) newStylePicker() *commandPicker {
	items := []pickerItem{
		{Label: i18n.T("tui.final.style.label.balanced"), Value: "balanced", Detail: i18n.T("tui.final.style.detail.balanced")},
		{Label: i18n.T("tui.final.style.label.concise"), Value: "concise", Detail: i18n.T("tui.final.style.detail.concise")},
		{Label: i18n.T("tui.final.style.label.explanatory"), Value: "explanatory", Detail: i18n.T("tui.final.style.detail.explanatory")},
		{Label: i18n.T("tui.final.style.label.review"), Value: "review", Detail: i18n.T("tui.final.style.detail.review")},
	}
	selected := 0
	for index, item := range items {
		if item.Value == m.responseStyle {
			selected = index
			break
		}
	}
	return &commandPicker{kind: pickerStyle, title: i18n.T("tui.final.picker.styleTitle"), items: items, allItems: append([]pickerItem{}, items...), selected: selected}
}

func (m model) newThemePicker() *commandPicker {
	items := make([]pickerItem, 0, len(themeModes))
	selected := 0
	for _, name := range themeModes {
		item := pickerItem{Label: name, Value: name}
		if name == string(themeSystem) {
			item.Label = i18n.T("tui.theme.system")
		} else if entry, ok := lookupTheme(name); ok {
			item.Label = entry.Label
		}
		items = append(items, item)
		if name == string(m.themeMode) {
			selected = len(items) - 1
		}
	}
	return &commandPicker{kind: pickerTheme, title: i18n.T("tui.final.picker.themeTitle"), items: items, allItems: append([]pickerItem{}, items...), selected: selected}
}

func (m model) pickerMoved(delta int) (model, tea.Cmd) {
	if m.picker == nil {
		return m, nil
	}
	m.picker.move(delta)
	if m.picker.kind == pickerModel {
		m.picker.effort = ""
	}
	return m, nil
}
