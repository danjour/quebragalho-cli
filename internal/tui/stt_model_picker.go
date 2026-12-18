package tui

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/dictation"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelcatalog"
)

const sttValueSep = ":"

var baselineSTTModels = map[string][]string{
	string(config.STTProviderGroq):   {"whisper-large-v3-turbo", "whisper-large-v3", "distil-whisper-large-v3-en"},
	string(config.STTProviderOpenAI): {"whisper-1", "gpt-4o-transcribe", "gpt-4o-mini-transcribe"},
}

func (m model) newSTTModelPicker() *commandPicker {
	current := m.dictation.cfg
	var items []pickerItem

	localMeta := i18n.T(i18n.TUISTTLocalEngineMeta)
	if current.STTProvider() == config.STTProviderLocal {
		localMeta = i18n.T(i18n.TUISTTLocalEngineMetaCurrent)
	}
	items = append(items, pickerItem{
		Group: "Local",
		Label: "Local (sherpa-onnx)",
		Value: string(config.STTProviderLocal) + sttValueSep,
		Meta:  localMeta,
	})

	for _, prov := range []string{string(config.STTProviderGroq), string(config.STTProviderOpenAI)} {
		group := titleCase(prov)
		for _, id := range sttModelsForProvider(prov) {
			meta := ""
			if current.STTProvider() == config.STTProviderKind(prov) && current.Model == id {
				meta = i18n.T(i18n.TUIMediaCurrent)
			}
			items = append(items, pickerItem{
				Group: group,
				Label: id,
				Value: prov + sttValueSep + id,
				Meta:  meta,
			})
		}
	}
	if len(items) == 0 {
		return nil
	}
	return &commandPicker{
		kind:     pickerSTTModel,
		title:    i18n.T(i18n.TUISTTChooseModelTitle),
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
}

func sttModelsForProvider(provider string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range baselineSTTModels[provider] {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if descriptor, ok := providercatalog.Get(provider); ok {
		for _, model := range providermodelcatalog.Models(descriptor) {
			id := strings.TrimSpace(model.ID)
			if id == "" || seen[id] || !providermodelcatalog.IsSTTModel(model) {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (m model) openSTTModelPicker() (model, tea.Cmd) {
	picker := m.newSTTModelPicker()
	if picker == nil {
		return m, nil
	}
	m.picker = picker
	m.clearSuggestions()
	return m, nil
}

func (m model) maybeOpenSTTDownloadPicker(value string) (model, tea.Cmd, bool) {
	provider, _, _ := strings.Cut(value, sttValueSep)
	if config.STTProviderKind(provider) != config.STTProviderLocal {
		return m, nil, false
	}
	if m.dictation.downloadRoot == "" || !dictation.AutoDownloadSupported() {
		return m, nil, false
	}
	m.clearSuggestions()
	if len(m.dictation.browseVariants) > 0 {
		m.picker = newSTTDownloadPickerFrom(m.dictation.browseVariants, false, m.dictation.downloadRoot, m.engineDownloaded(), m.dictation.cfg.LocalModelPath, m.dictation.lang)
		return m, nil, true
	}
	m.dictation.browseLoading = true
	m.picker = newSTTDownloadLoadingPicker()
	return m, fetchSTTModelsCmd(), true
}

func newSTTDownloadLoadingPicker() *commandPicker {
	return &commandPicker{
		kind:    pickerSTTDownload,
		title:   i18n.T(i18n.TUISTTDownloadLoadingTitle),
		loading: true,
	}
}

type sttModelsFetchedMsg struct {
	variants []dictation.ModelVariant
	err      error
}

func fetchSTTModelsCmd() tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Timeout: 30 * time.Second}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		variants, err := dictation.ListModels(ctx, client, "")
		return sttModelsFetchedMsg{variants: variants, err: err}
	}
}

func (m model) handleSTTModelsFetched(msg sttModelsFetchedMsg) model {
	m.dictation.browseLoading = false
	if msg.err == nil && len(msg.variants) > 0 {
		m.dictation.browseVariants = msg.variants
	}
	if m.picker == nil || m.picker.kind != pickerSTTDownload {
		return m
	}
	variants := m.dictation.browseVariants
	if len(variants) == 0 {
		variants = dictation.ModelVariants()
	}
	query := m.picker.query
	selectedValue := ""
	if item, ok := m.picker.current(); ok {
		selectedValue = item.Value
	}
	m.picker = newSTTDownloadPickerFrom(variants, false, m.dictation.downloadRoot, m.engineDownloaded(), m.dictation.cfg.LocalModelPath, m.dictation.lang)
	m.picker.query = query
	m.picker.applyQuery()
	m.selectPickerValue(selectedValue)
	return m
}

func (m model) handleSTTModelSelection(value string) (model, string) {
	provider, modelID, _ := strings.Cut(value, sttValueSep)
	kind := config.STTProviderKind(provider)

	if kind == config.STTProviderLocal {
		m.dictation.cfg.Provider = kind
		if _, err := config.SetSTTProvider(m.userConfigPath, kind); err != nil {
			return m, i18n.T(i18n.TUISTTProviderSaveFailed, err)
		}
		if strings.TrimSpace(m.dictation.cfg.LocalModelPath) == "" {
			return m, i18n.T(i18n.TUISTTLocalConfiguredNoModel)
		}
		return m, i18n.T(i18n.TUISTTLocalConfiguredWithModel, voiceCaptureUsageText())
	}

	if m.dictation.saveKey == nil {
		m.dictation.cfg.Provider = kind
		m.dictation.cfg.Model = modelID
		if _, err := config.SetSTTModel(m.userConfigPath, kind, modelID); err != nil {
			return m, i18n.T(i18n.TUISTTModelSaveFailed, err)
		}
		return m, i18n.T(i18n.TUISTTModelConfiguredFor, titleCase(provider), modelID)
	}
	hasKey := m.dictation.keyAvailable != nil && m.dictation.keyAvailable(provider)
	return m.openSTTKeyPrompt(provider, value, hasKey), ""
}

func (m model) voiceSetupPickerOpen() bool {
	if m.picker == nil || m.picker.kind != pickerSTTDownload {
		return false
	}
	return m.picker.voiceFirstUse || m.dictation.voiceAfterSetup
}

const (
	voiceFirstUseChoose = "voice:choose-model"
	voiceFirstUseLater  = "voice:not-now"
)

func voiceFirstUseHeader() string {
	return i18n.T(i18n.TUISTTVoiceHeader)
}

func newVoiceFirstUsePicker(v dictation.ModelVariant, downloadRoot string, engineHave bool) *commandPicker {
	row1Label := i18n.T(i18n.TUISTTDownloadNow, v.Label, v.Bytes>>20+engineHaveBytes(engineHave))
	if dictation.ModelDownloaded(downloadRoot, v.DirName) && engineHave {
		row1Label = i18n.T(i18n.TUISTTUseDownloaded, v.Label)
	}
	items := []pickerItem{
		{Label: row1Label, Value: v.ID, Meta: v.Description},
		{Label: i18n.T(i18n.TUISTTChooseAnother), Value: voiceFirstUseChoose},
		{Label: i18n.T(i18n.TUISTTNotNow), Value: voiceFirstUseLater},
	}
	return &commandPicker{
		kind:          pickerSTTDownload,
		title:         i18n.T(i18n.TUISTTVoiceTitle),
		header:        voiceFirstUseHeader(),
		voiceFirstUse: true,
		items:         items,
		allItems:      append([]pickerItem{}, items...),
	}
}

func engineHaveBytes(engineHave bool) int64 {
	if engineHave {
		return 0
	}
	return engineDownloadBytes >> 20
}

func (m model) openVoiceFirstUsePanel() (model, tea.Cmd) {
	if lang := strings.TrimSpace(m.dictation.lang); lang != "" {
		if variant, ok := dictation.DefaultVariantFor(lang); ok {
			m.dictation.voiceAfterSetup = true
			m.picker = newVoiceFirstUsePicker(variant, m.dictation.downloadRoot, m.engineDownloaded())
			m.clearSuggestions()
			return m, nil
		}
	}
	m.dictation.voiceAfterSetup = true
	next, cmd, opened := m.maybeOpenSTTDownloadPicker(string(config.STTProviderLocal) + sttValueSep)
	if !opened {
		return m.appendSystemNotice(i18n.T(i18n.TUISTTOpenListFailed)), nil
	}
	next = next.showTransientNoticeInline(i18n.T(i18n.TUISTTChooseModelNotice), transientNoticeInfo)
	return next, cmd
}

func (m model) engineDownloaded() bool {
	return dictation.EngineDownloaded(m.dictation.downloadRoot, m.dictation.cfg.EngineVersion)
}

func newSTTDownloadPickerFrom(variants []dictation.ModelVariant, loading bool, downloadRoot string, engineHave bool, currentPath string, lang string) *commandPicker {
	isCurrent := func(v dictation.ModelVariant) bool {
		return currentPath != "" && v.DirName != "" && filepath.Base(currentPath) == v.DirName
	}
	sorted := append([]dictation.ModelVariant(nil), variants...)
	installed := func(v dictation.ModelVariant) bool {
		return dictation.ModelDownloaded(downloadRoot, v.DirName)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Recommended != b.Recommended {
			return a.Recommended
		}
		if ra, rb := dictation.LanguageRank(a, lang), dictation.LanguageRank(b, lang); ra != rb {
			return ra < rb
		}
		if ia, ib := installed(a), installed(b); ia != ib {
			return ia
		}
		return a.Bytes < b.Bytes
	})
	var items []pickerItem
	for _, v := range sorted {
		label := v.Label
		if v.Recommended {
			label = "★ " + label
		}
		totalMB := v.Bytes >> 20
		if !engineHave {
			totalMB += engineDownloadBytes >> 20
		}
		tag := i18n.T(i18n.TUISTTTagBatch)
		if v.Streaming {
			tag = i18n.T(i18n.TUISTTTagLive)
		}
		parts := []string{tag}
		if v.Description != "" {
			parts = append(parts, v.Description)
		}
		parts = append(parts, fmt.Sprintf("%d MB", totalMB))
		switch {
		case isCurrent(v):
			parts = append(parts, i18n.T(i18n.TUISTTCurrentTag))
		case installed(v):
			parts = append(parts, i18n.T(i18n.TUISTTDownloadedTag))
		}
		items = append(items, pickerItem{
			Label: label,
			Value: v.ID,
			Meta:  strings.Join(parts, " · "),
		})
	}
	title := i18n.T(i18n.TUISTTDownloadTitle)
	if loading {
		title = i18n.T(i18n.TUISTTDownloadLoadingFullTitle)
	}
	return &commandPicker{
		kind:     pickerSTTDownload,
		title:    title,
		items:    items,
		allItems: append([]pickerItem{}, items...),
	}
}

const engineDownloadBytes = 23 << 20

func (m model) handleSTTDownloadSelection(value string) (model, tea.Cmd) {
	switch value {
	case voiceFirstUseLater:
		m.dictation.voiceAfterSetup = false
		return m, nil
	case voiceFirstUseChoose:
		if next, cmd, opened := m.maybeOpenSTTDownloadPicker(string(config.STTProviderLocal) + sttValueSep); opened {
			return next, cmd
		}
		return m.appendSystemNotice(i18n.T(i18n.TUISTTOpenListFailed)), nil
	}
	if v, ok := sttVariantByID(m.sttDownloadVariants(), value); ok {
		return m.applyVoiceVariant(v)
	}
	if v, ok := sttVariantByID(dictation.ModelVariants(), value); ok {
		return m.applyVoiceVariant(v)
	}
	return m, nil
}

func sttVariantByID(variants []dictation.ModelVariant, id string) (dictation.ModelVariant, bool) {
	for _, v := range variants {
		if v.ID == id {
			return v, true
		}
	}
	return dictation.ModelVariant{}, false
}

func (m model) applyVoiceVariant(v dictation.ModelVariant) (model, tea.Cmd) {
	if m.engineDownloaded() && dictation.ModelDownloaded(m.dictation.downloadRoot, v.DirName) {
		return m.applyInstalledModel(v)
	}
	return m.startVariantDownload(v)
}

func (m model) applyInstalledModel(v dictation.ModelVariant) (model, tea.Cmd) {
	comp, err := dictation.EnsureLocalEngine(context.Background(), dictation.DownloadOptions{
		DestRoot:          m.dictation.downloadRoot,
		EngineVersion:     m.dictation.cfg.EngineVersion,
		ModelAssetName:    v.AssetName,
		ModelPinnedDigest: v.Digest,
		ModelDirName:      v.DirName,
		ModelLabel:        v.Label,
	})
	if err != nil {
		return m.startVariantDownload(v)
	}
	m, aerr := m.applyEngineComponents(comp)
	if aerr != nil {
		return m.appendSystemNotice(i18n.T(i18n.TUIDictationSaveConfigFailed, aerr)), nil
	}
	if m.dictation.voiceAfterSetup {
		m.dictation.voiceAfterSetup = false
		return m.enableVoiceMode(i18n.T(i18n.TUIDictationReadyPrefix, v.Label))
	}
	return m.showTransientNoticeInline(i18n.T(i18n.TUIDictationModelReady, v.Label), transientNoticeSuccess), nil
}

func (m model) sttDownloadVariants() []dictation.ModelVariant {
	if len(m.dictation.browseVariants) > 0 {
		return m.dictation.browseVariants
	}
	return dictation.ModelVariants()
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
