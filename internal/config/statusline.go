package config

import (
	"fmt"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

const (
	DefaultStatusLineTimeoutMs = 2000
	DefaultStatusLineRefreshMs = 5000
	MinStatusLineRefreshMs     = 1000
	MaxStatusLineLines         = 3
)

type StatusLineCommand struct {
	Command string `json:"command"`
}

type StatusLineLine struct {
	Left  []string `json:"left,omitempty"`
	Right []string `json:"right,omitempty"`
}

type StatusLineConfig struct {
	Lines     []StatusLineLine   `json:"lines,omitempty"`
	Separator string             `json:"separator,omitempty"`
	Command   *StatusLineCommand `json:"command,omitempty"`
	TimeoutMs int                `json:"timeoutMs,omitempty"`
	RefreshMs int                `json:"refreshMs,omitempty"`
}

func (c StatusLineConfig) IsCustom() bool {
	return len(c.Lines) > 0 || (c.Command != nil && strings.TrimSpace(c.Command.Command) != "")
}

func (c StatusLineConfig) EffectiveTimeoutMs() int {
	if c.TimeoutMs <= 0 {
		return DefaultStatusLineTimeoutMs
	}
	return c.TimeoutMs
}

func (c StatusLineConfig) EffectiveRefreshMs() int {
	if c.RefreshMs <= 0 {
		return DefaultStatusLineRefreshMs
	}
	return c.RefreshMs
}

func (c StatusLineConfig) Normalized() StatusLineConfig {
	return c.normalize()
}
func (c StatusLineConfig) normalize() StatusLineConfig {
	out := StatusLineConfig{
		Separator: c.Separator,
		TimeoutMs: c.TimeoutMs,
		RefreshMs: c.RefreshMs,
	}
	for _, line := range c.Lines {
		trimmed := StatusLineLine{}
		for _, id := range line.Left {
			if id = strings.TrimSpace(id); id != "" {
				trimmed.Left = append(trimmed.Left, id)
			}
		}
		for _, id := range line.Right {
			if id = strings.TrimSpace(id); id != "" {
				trimmed.Right = append(trimmed.Right, id)
			}
		}
		out.Lines = append(out.Lines, trimmed)
	}
	if c.Command != nil && strings.TrimSpace(c.Command.Command) != "" {
		out.Command = &StatusLineCommand{Command: strings.TrimSpace(c.Command.Command)}
	}
	return out
}

func sanitizeStatuslineSeparator(sep string) (string, bool) {
	var b strings.Builder
	cells, runes := 0, 0
	for _, r := range sep {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			continue
		}
		if w := lipgloss.Width(string(r)); cells+w > 8 || runes >= 16 {
			break
		} else {
			cells += w
		}
		runes++
		b.WriteRune(r)
	}
	out := b.String()
	return out, out != sep
}

func (c StatusLineConfig) Adjusted() (StatusLineConfig, []string) {
	out := c.normalize()
	var warnings []string
	if out.TimeoutMs < 0 {
		warnings = append(warnings, fmt.Sprintf("statusline: timeoutMs %d inválido, usando o padrão %d", c.TimeoutMs, DefaultStatusLineTimeoutMs))
		out.TimeoutMs = 0
	}
	if out.RefreshMs < 0 {
		warnings = append(warnings, fmt.Sprintf("statusline: refreshMs %d inválido, usando o padrão %d", c.RefreshMs, DefaultStatusLineRefreshMs))
		out.RefreshMs = 0
	} else if out.RefreshMs > 0 && out.RefreshMs < MinStatusLineRefreshMs {
		warnings = append(warnings, fmt.Sprintf("statusline: refreshMs %d ajustado para o mínimo %d", c.RefreshMs, MinStatusLineRefreshMs))
		out.RefreshMs = MinStatusLineRefreshMs
	}
	if len(out.Lines) > MaxStatusLineLines {
		warnings = append(warnings, fmt.Sprintf("statusline: %d linhas, usando as %d primeiras", len(out.Lines), MaxStatusLineLines))
		out.Lines = out.Lines[:MaxStatusLineLines]
	}
	if clean, changed := sanitizeStatuslineSeparator(out.Separator); changed {
		warnings = append(warnings, fmt.Sprintf("statusline: separador inválido ajustado para %q", clean))
		out.Separator = clean
	}
	return out, warnings
}
