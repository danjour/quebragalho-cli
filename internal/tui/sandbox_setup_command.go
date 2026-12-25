package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

const sandboxSetupStatusRowID = "sandbox/setup"

func (m model) startSandboxSetupCommand(args string) (model, tea.Cmd) {
	if strings.TrimSpace(args) != "" {
		m = m.setSandboxSetupStatusRow(sandboxSetupUsageText(commandStatusBlocked, i18n.T("tui.notice.sandbox.usage")))
		return m, nil
	}
	if m.pending {
		m = m.setSandboxSetupStatusRow(sandboxSetupUsageText(commandStatusWarning, i18n.T("tui.notice.sandbox.busy")))
		return m, nil
	}
	if m.sandboxSetupInFlight {
		m = m.setSandboxSetupStatusRow(sandboxSetupUsageText(commandStatusWarning, i18n.T("tui.notice.sandbox.alreadyRunning")))
		return m, nil
	}
	if m.sandboxSetupCommand == nil {
		m = m.setSandboxSetupStatusRow(sandboxSetupUsageText(commandStatusWarning, i18n.T("tui.notice.sandbox.unavailable")))
		return m, nil
	}

	m.sandboxSetupSeq++
	id := m.sandboxSetupSeq
	run := m.sandboxSetupCommand
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	m.sandboxSetupInFlight = true
	m = m.setSandboxSetupStatusRow(sandboxSetupRunningText())
	return m, func() tea.Msg {
		return sandboxSetupCommandResultMsg{id: id, result: run(ctx)}
	}
}

func sandboxSetupUsageText(status commandStatus, message string) string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.sandbox.title"),
		Status: status,
		Sections: []commandSection{{
			Title: i18n.T("tui.notice.sandbox.sectionCommand"),
			Lines: []string{message},
		}},
		Hints: []string{i18n.T("tui.notice.sandbox.shellHint")},
	})
}

func sandboxSetupRunningText() string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.sandbox.title"),
		Status: commandStatusInfo,
		Sections: []commandSection{{
			Title: i18n.T("tui.notice.sandbox.sectionStatus"),
			Lines: []string{i18n.T("tui.notice.sandbox.running")},
		}},
	})
}

func sandboxSetupResultText(result SandboxSetupCommandResult) string {
	status := commandStatusOK
	if result.ExitCode != 0 {
		status = commandStatusBlocked
	}
	lines := sandboxSetupResultLines(result)
	if len(lines) == 0 {
		if result.ExitCode == 0 {
			lines = []string{i18n.T("tui.notice.sandbox.completed")}
		} else {
			lines = []string{i18n.T("tui.notice.sandbox.failed")}
		}
	}
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.sandbox.title"),
		Status: status,
		Sections: []commandSection{{
			Title: i18n.T("tui.notice.sandbox.sectionResult"),
			Fields: []commandField{{
				Key:   i18n.T("tui.notice.sandbox.exitKey"),
				Value: fmt.Sprintf("%d", result.ExitCode),
			}},
			Lines: lines,
		}},
		Hints: []string{i18n.T("tui.notice.sandbox.doctorHint")},
	})
}

func sandboxSetupResultLines(result SandboxSetupCommandResult) []string {
	lines := []string{}
	for _, text := range []string{result.Output, result.Error} {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func (m model) setSandboxSetupStatusRow(text string) model {
	row := transcriptRow{kind: rowSystem, id: sandboxSetupStatusRowID, tool: "sandbox", text: text}
	for i := len(m.transcript) - 1; i >= 0; i-- {
		if m.transcript[i].id == sandboxSetupStatusRowID {
			m.transcript[i] = row
			if i < m.flushed {
				m.altScreenSettledWidth = 0
			}
			return m
		}
	}
	m.transcript = appendTranscriptRow(m.transcript, row)
	return m
}
