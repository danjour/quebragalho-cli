package tui

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type themeMode string

const (
	themeSystem themeMode = "system"
	themeAuto   themeMode = "auto"
	themeDark   themeMode = "dark"
	themeLight  themeMode = "light"
)

var themeModes = append([]string{string(themeSystem)}, selectableThemeNames()...)

func selectableThemeNames() []string {
	names := make([]string, 0, len(themeRegistry))
	for _, entry := range themeRegistry {
		if entry.Name == string(themeDark) || entry.Name == string(themeLight) {
			continue
		}
		names = append(names, entry.Name)
	}
	return names
}

func resolveThemeMode(candidates ...string) themeMode {
	for _, v := range candidates {
		s := strings.ToLower(strings.TrimSpace(v))
		if s == "" {
			continue
		}
		if s == string(themeSystem) || s == string(themeAuto) || s == string(themeDark) || s == string(themeLight) {
			return themeSystem
		}
		if _, ok := lookupTheme(s); ok {
			return themeMode(s)
		}
	}
	return themeSystem
}

func validThemeMode(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == string(themeSystem) || s == string(themeAuto) {
		return true
	}
	if s == string(themeDark) || s == string(themeLight) {
		return false
	}
	_, ok := lookupTheme(s)
	return ok
}

func ValidThemeArg(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == string(themeDark) || s == string(themeLight) {
		return true
	}
	return validThemeMode(s)
}

func ApplyUpdatePromptTheme(flagTheme, savedTheme, qgThemeEnv string) themeMode {
	mode := resolveThemeMode(flagTheme, strings.TrimSpace(qgThemeEnv), savedTheme)
	applyTheme(mode, true)
	updatePromptThemeMode = mode
	return mode
}

func applyTheme(mode themeMode, terminalDark bool) themeMode {
	resolved, theme := themeForMode(mode, terminalDark)
	qgTheme = theme
	themeRevision++
	rebuildStreamingFadePalette()
	clearWorkingLabelCache()
	if defaultRenderCache != nil {
		defaultRenderCache.clear()
	} else {
		resetStreamingMarkdownCache()
	}
	resetAssistantMarkdownCache()
	return resolved
}

func themeForMode(mode themeMode, terminalDark bool) (themeMode, tuiTheme) {
	if mode == themeSystem || mode == themeAuto || mode == "" {
		return themeSystem, buildSystemThemeForTerminal(terminalDark)
	}
	if entry, ok := lookupTheme(string(mode)); ok {
		theme := buildTheme(paletteForTerminal(entry.Palette, entry.IsDark, terminalDark))
		if entry.IsDark == terminalDark {
			theme.codeTheme = codeThemeForMode(themeMode(entry.Name))
		}
		return themeMode(entry.Name), theme
	}
	return themeSystem, buildSystemThemeForTerminal(terminalDark)
}

func (m model) handleThemeCommand(args string) (model, string, bool) {
	arg := strings.ToLower(strings.TrimSpace(args))
	if arg == "" || arg == "list" {
		return m, m.themeStateText(), false
	}
	if !validThemeMode(arg) {
		return m, i18n.T("tui.theme.unknown", arg), false
	}
	m.themeMode = resolveThemeMode(arg)
	active := string(applyTheme(m.themeMode, m.hasDarkBg))
	lines := []string{
		i18n.T("tui.theme.title"),
		i18n.T("tui.theme.active", active),
		i18n.T("tui.theme.scrolledNote"),
	}
	saveFailed := false
	if note := m.persistThemePreference(); note != "" {
		lines = append(lines, note)
		saveFailed = true
	}
	return m, strings.Join(lines, "\n"), saveFailed
}

func (m model) themeAppliedNotice() string {
	if m.themeMode == themeSystem {
		return i18n.T("tui.theme.appliedSystem")
	}
	if entry, ok := lookupTheme(string(m.themeMode)); ok {
		return i18n.T("tui.theme.applied", entry.Label)
	}
	return i18n.T("tui.theme.applied", string(m.themeMode))
}

func (m model) persistThemePreference() string {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return ""
	}
	if _, err := config.SetTheme(m.userConfigPath, string(m.themeMode)); err != nil {
		return i18n.T("tui.theme.saveNote", err.Error())
	}
	return ""
}

func (m model) themeStateText() string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.theme.title"),
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T("tui.theme.state.title"),
			Lines: []string{
				i18n.T("tui.theme.active", m.themeDisplayLabel()),
				i18n.T("tui.theme.available", strings.Join(themeModes, ", ")),
			},
		}},
		Hints: []string{i18n.T("tui.theme.hint")},
	})
}

func (m model) themeDisplayLabel() string {
	if m.themeMode == themeSystem {
		return i18n.T("tui.theme.system")
	}
	if entry, ok := lookupTheme(string(m.themeMode)); ok {
		return entry.Label
	}
	return string(m.themeMode)
}
