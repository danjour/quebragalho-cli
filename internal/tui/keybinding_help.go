package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

type keybinding struct {
	keys string
	desc string
}

type keybindingGroup struct {
	title    string
	bindings []keybinding
}

func (m model) buildKeybindingGroups() []keybindingGroup {
	increaseLabel := labelOr(m.keyBindings.increaseReasoningEffort, "Shift+\u2191")
	decreaseLabel := labelOr(m.keyBindings.decreaseReasoningEffort, "Shift+\u2193")
	sharedRunes := []rune{}
	increaseRunes := []rune(increaseLabel)
	decreaseRunes := []rune(decreaseLabel)
	for i := 0; i < len(increaseRunes) && i < len(decreaseRunes) && increaseRunes[i] == decreaseRunes[i]; i++ {
		sharedRunes = append(sharedRunes, increaseRunes[i])
	}
	sharedPrefix := ""
	if idx := strings.LastIndex(string(sharedRunes), "+"); idx >= 0 {
		sharedPrefix = string(sharedRunes)[:idx+1]
	}
	decreaseShort := strings.TrimPrefix(decreaseLabel, sharedPrefix)
	ctrlCDescription := "cancela a execução e sai"
	if m.btw.active {
		ctrlCDescription = "volta à sessão principal se o BTW estiver parado"
	}
	return []keybindingGroup{
		{
			title: "Chat",
			bindings: []keybinding{
				{"Enter", "envia a mensagem"},
				{"Ctrl+Enter, Ctrl+X Ctrl+S", "envia a fila e o rascunho agora"},
				{"Shift+Enter / Alt+Enter", "insere uma quebra de linha (multilinha)"},
				{"Esc (\u00d72)", "cancela a execução / fecha o pop-up / limpa a entrada"},
				{"Ctrl+V / Alt+V", "cola imagem/arquivo da área de transferência como anexo (Alt+V é o do Windows Terminal, que fica com o Ctrl+V)"},
				{"?", "mostra esta ajuda (com a entrada vazia)"},
				{"Ctrl+C", ctrlCDescription},
				{"Ctrl+X e letra", "comandos com / comuns (m=/model, r=/resume, \u2026)"},
				{"Ctrl+X ?", "lista todos os atalhos Ctrl+X com /"},
			},
		},
		{
			title: "Modelo e execução",
			bindings: []keybinding{
				{labelOr(m.keyBindings.cycleReasoning, "Ctrl+T") + " \u00b7 " + increaseLabel + "/" + decreaseShort, "alterna o nível de raciocínio; \u2191\u2193 \u00b11"},
				{"Shift+Tab", "alterna o modo de permissão (auto \u2194 ask)"},
			},
		},
		{
			title: "Navegação e rolagem",
			bindings: []keybinding{
				{"PgUp / PgDn / ↑↓", "rola o histórico por página · move no pop-up / entrada multilinha"},
				{"Ctrl+P / Ctrl+N", "item anterior / próximo nos menus (estilo emacs)"},
				{labelOr(m.keyBindings.toggleDetailed, "Ctrl+O"), "alterna o histórico detalhado (tela cheia)"},
				{labelOr(m.keyBindings.toggleSidebar, "Ctrl+B"), "mostra / oculta os detalhes da execução"},
				{labelOr(m.keyBindings.toggleMouse, "Ctrl+E"), "libera o mouse para selecionar e copiar"},
				{"Tab", "confirma seleção do autocompletar / seletor"},
			},
		},
		{
			title: "Especialistas e seletores",
			bindings: []keybinding{
				{"Clicar no especialista", "entra na subsessão dele"},
				{"\u2191 / Esc (numa subsessão)", "volta para o chat principal"},
				{"Ctrl+F (no /model)", "alterna o modelo destacado como favorito"},
				{"Ctrl+R/D (no /conta)", "renomeia / exclui a conta destacada"},
				{"Clicar na ferramenta", "expande / recolhe a saída dela"},
				{"Botão direito", "cola a área de transferência"},
			},
		},
		{
			title: "Subagentes",
			bindings: []keybinding{
				{"Ctrl+G / ↓", "abre / recolhe o painel (↓ no fim da entrada)"},
				{"↑↓ · Enter · x", "escolhe · abre a conversa · para (pede s/n)"},
				{"← → · Esc", "troca de subagente · recolhe o painel"},
			},
		},
	}
}

const keybindingHelpFooter = "? ou Esc fechar \u00b7 /help para comandos com /"

func (m model) renderKeybindingHelpLines(innerWidth int) []string {
	groups := m.buildKeybindingGroups()
	keyColumn := keybindingKeyColumnWidth(groups)
	lines := make([]string, 0, 64)
	for _, group := range groups {
		lines = append(lines, qgTheme.accent.Render(group.title))
		for _, binding := range group.bindings {
			lines = append(lines, formatKeybindingLine(binding, keyColumn, innerWidth))
		}
	}
	lines = append(lines, qgTheme.faint.Render(keybindingHelpFooter))
	return lines
}

func keybindingKeyColumnWidth(groups []keybindingGroup) int {
	widest := 0
	for _, group := range groups {
		for _, binding := range group.bindings {
			if n := len([]rune(binding.keys)); n > widest {
				widest = n
			}
		}
	}
	return widest
}

func formatKeybindingLine(binding keybinding, keyColumn int, innerWidth int) string {
	keys := binding.keys
	pad := keyColumn - len([]rune(keys))
	if pad < 0 {
		pad = 0
	}
	keyCell := qgTheme.ink.Render(keys) + strings.Repeat(" ", pad)
	descBudget := innerWidth - 2 - keyColumn - 2
	if descBudget < 4 {
		descBudget = 4
	}
	desc := qgTheme.muted.Render(truncateRunes(binding.desc, descBudget))
	return "  " + keyCell + "  " + desc
}

func (m model) renderKeybindingHelpOverlay(width int) string {
	overlayWidth := keybindingHelpOverlayWidth(width)
	lines := m.renderKeybindingHelpLines(overlayWidth - 4)
	block := styledBlockFillTitle(overlayWidth, "Atalhos de teclado", lines, qgTheme.line, lipgloss.NewStyle())
	return centerRenderedBlock(block, width)
}

func keybindingHelpOverlayWidth(terminalWidth int) int {
	width := 76
	if terminalWidth-4 < width {
		width = terminalWidth - 4
	}
	if width < 24 {
		width = 24
	}
	return width
}
