package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const bashEscapeTimeout = 30 * time.Second

type bashResultMsg struct {
	command string
	output  string
}

func runBashEscape(cwd, command string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), bashEscapeTimeout)
		defer cancel()

		cmd := tools.NewHostShellCommandContext(ctx, command)
		if strings.TrimSpace(cwd) != "" {
			cmd.Dir = cwd
		}
		out, err := cmd.CombinedOutput()
		text := strings.TrimRight(string(out), "\n")

		switch {
		case ctx.Err() == context.DeadlineExceeded:
			text = appendNote(text, i18n.T("tui.notice.bash.timedOut", bashEscapeTimeout.String()))
		case err != nil:
			text = appendNote(text, i18n.T("tui.notice.bash.exitError", err.Error()))
		}
		if strings.TrimSpace(text) == "" {
			text = i18n.T("tui.notice.bash.noOutput")
		}
		return bashResultMsg{command: command, output: text}
	}
}

func appendNote(text, note string) string {
	if text == "" {
		return note
	}
	return text + "\n" + note
}
