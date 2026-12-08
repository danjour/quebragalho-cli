package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/dictation"
	"github.com/quebragalho-dev/quebragalho-cli/internal/secrets"
)

type sttKeyPromptState struct {
	provider      string
	label         string
	modelValue    string
	input         string
	optional      bool
	pasted        bool
	keyConfigured bool
}

func (m model) maybeOfferKeyOnAuthError(err error) (model, bool) {
	var authErr *dictation.AuthError
	if !errors.As(err, &authErr) || m.dictation.saveKey == nil {
		return m, false
	}
	provider := string(m.dictation.cfg.Provider)
	if provider == "" || m.dictation.cfg.STTProvider() == config.STTProviderLocal {
		return m, false
	}
	value := provider + sttValueSep + m.dictation.cfg.Model
	m = m.appendSystemNotice(dictationErrorText(err) + " — cole sua chave de API de " + titleCase(provider) + " abaixo para corrigir e tentar de novo.")
	return m.openSTTKeyPrompt(provider, value, false), true
}

var pastedKeyProviders = map[string]string{
	"anthropic_key":  "anthropic",
	"openai_key":     "openai",
	"google_api_key": "google",
}

func pastedKeyProvider(key string) string {
	findings := secrets.Scan(key)
	if len(findings) != 1 || findings[0].Match != key {
		return ""
	}
	if findings[0].Type == "openai_key" && !strings.HasPrefix(key, "sk-proj-") &&
		!strings.HasPrefix(key, "sk-svcacct-") && !strings.HasPrefix(key, "sk-admin-") {
		return ""
	}
	return pastedKeyProviders[findings[0].Type]
}

func (m model) maybeOpenPastedKeyPrompt(content string) (model, bool) {
	if m.dictation.saveKey == nil {
		return m, false
	}
	key := strings.TrimSpace(sanitizeComposerPaste(content))
	provider := pastedKeyProvider(key)
	if provider == "" {
		return m, false
	}
	m = m.openSTTKeyPrompt(provider, "", false)
	m.sttKeyPrompt.input = key
	m.sttKeyPrompt.pasted = true
	m.sttKeyPrompt.keyConfigured = m.dictation.keyAvailable != nil && m.dictation.keyAvailable(provider)
	return m, true
}

func (m model) openSTTKeyPrompt(provider, modelValue string, optional bool) model {
	m.sttKeyPrompt = &sttKeyPromptState{
		provider:   provider,
		label:      titleCase(provider),
		modelValue: modelValue,
		optional:   optional,
	}
	m.clearSuggestions()
	return m
}

func (m model) captureSTTKeyPromptPaste(content string) (model, bool) {
	if m.sttKeyPrompt == nil {
		return m, false
	}
	if m.sttKeyPrompt.pasted {
		m.sttKeyPrompt.input = strings.TrimSpace(content)
		return m, true
	}
	m.sttKeyPrompt.input += strings.TrimSpace(content)
	return m, true
}

func (m model) handleSTTKeyPromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.sttKeyPrompt
	switch {
	case p.pasted && keyIs(msg, tea.KeyEsc):
		m.sttKeyPrompt = nil
		m = m.applyComposerText(m.currentComposerState(), p.input, true)
		m.recomputeSuggestions()
		return m, nil
	case keyIs(msg, tea.KeyEsc), keyCtrl(msg, 'c'):
		if p.optional {
			return m.finalizeSTTModelFromKey(p, "Chave de API de "+p.label+" mantida. ")
		}
		m.sttKeyPrompt = nil
		return m.showTransientNoticeInline("Cancelado — nenhuma chave de API de "+p.label+" salva.", transientNoticeInfo), nil
	case keyIs(msg, tea.KeyEnter):
		return m.submitSTTKey()
	case keyBackspace(msg):
		if r := []rune(p.input); len(r) > 0 {
			p.input = string(r[:len(r)-1])
		}
		return m, nil
	case keyCtrl(msg, 'u'):
		p.input = ""
		return m, nil
	default:
		if t := keyText(msg); t != "" && !keyAlt(msg) && !keyHasMod(msg, tea.ModCtrl) {
			p.input += t
		}
		return m, nil
	}
}

func (m model) submitSTTKey() (tea.Model, tea.Cmd) {
	p := m.sttKeyPrompt
	key := strings.TrimSpace(p.input)
	if key == "" {
		if p.optional {
			return m.finalizeSTTModelFromKey(p, "Chave de API de "+p.label+" mantida. ")
		}
		m.sttKeyPrompt = nil
		return m.showTransientNoticeInline("Nenhuma chave digitada — nada salvo.", transientNoticeInfo), nil
	}
	if m.dictation.saveKey != nil {
		if err := m.dictation.saveKey(p.provider, key); err != nil {
			m.sttKeyPrompt = nil
			return m.appendSystemNotice("Não foi possível salvar a chave de API de " + p.label + ": " + err.Error()), nil
		}
	}
	return m.finalizeSTTModelFromKey(p, "Chave de API de "+p.label+" salva. ")
}

func (m model) finalizeSTTModelFromKey(p *sttKeyPromptState, prefix string) (tea.Model, tea.Cmd) {
	m.sttKeyPrompt = nil
	if p.modelValue == "" {
		use := "Para usar no chat, crie ou ajuste um perfil de provedor chamado \"" + p.provider + "\" que leia a chave do cofre e escolha esse perfil."
		if p.provider == "openai" {
			use = "O ditado da OpenAI já passa a usá-la; para usar no chat, crie ou ajuste um perfil chamado \"openai\" que leia a chave do cofre."
		}
		return m.showTransientNoticeInline(prefix+"Ela não foi enviada ao chat. "+use, transientNoticeSuccess), nil
	}
	provider, modelID, _ := strings.Cut(p.modelValue, sttValueSep)
	kind := config.STTProviderKind(provider)
	m.dictation.cfg.Provider = kind
	m.dictation.cfg.Model = modelID
	if _, err := config.SetSTTModel(m.userConfigPath, kind, modelID); err != nil {
		return m.appendSystemNotice(prefix + "Mas não foi possível salvar o modelo: " + err.Error()), nil
	}
	label := p.label
	if modelID != "" {
		label += " " + modelID
	}
	return m.showTransientNoticeInline(prefix+"Modelo de ditado: "+label+". Rode /voice; "+voiceCaptureUsage+".", transientNoticeSuccess), nil
}

func (m model) sttKeyPromptOverlay(width int) string {
	if m.sttKeyPrompt == nil {
		return ""
	}
	p := m.sttKeyPrompt
	overlayWidth := minInt(width, pickerOverlayMaxWidth)
	if overlayWidth < pickerOverlayMinWidth {
		overlayWidth = width
	}
	value := qgTheme.accent.Render("▌") + qgTheme.faint.Render("cole a chave aqui")
	if p.input != "" {
		value = qgTheme.ink.Render(maskedProviderWizardKey(p.input)) + qgTheme.accent.Render("▌")
	}
	input := qgTheme.userPrompt.Render("chave de API > ") + value
	intro := p.label + " ainda não está configurado. Cole ou digite sua chave de API de " + p.label + ":"
	footer := "Enter salvar · Esc cancelar · fica no cofre de credenciais do QG"
	switch {
	case p.pasted:
		intro = "Isso parece uma chave de API de " + p.label + ". Ela foi tirada do chat; salve no cofre ou cole como texto:"
		footer = "Enter salvar · Esc colar como texto · Ctrl+C descartar"
		if p.keyConfigured {
			intro = "Chave de " + p.label + " detectada; já existe uma chave configurada. Enter grava no cofre:"
			footer = "Enter salvar · Esc colar como texto · Ctrl+C descartar"
		}
	case p.optional:
		intro = p.label + " já tem uma chave de API. Cole uma nova para substituir ou pressione Esc para manter:"
		footer = "Enter substituir · Esc manter a chave salva · fica no cofre de credenciais do QG"
	}
	lines := []string{
		qgTheme.ink.Render(intro),
		"",
		input,
		"",
		qgTheme.faint.Render(footer),
	}
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, "Chave de API de "+p.label, lines, qgTheme.lineStrong, lipgloss.NewStyle()), width)
}
