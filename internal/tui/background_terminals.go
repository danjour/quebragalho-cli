package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func (m model) execSessionController() (tools.ExecSessionController, bool) {
	if m.registry == nil {
		return nil, false
	}
	tool, ok := m.registry.Get(tools.ExecCommandToolName)
	if !ok {
		return nil, false
	}
	controller, ok := tool.(tools.ExecSessionController)
	return controller, ok
}

func (m model) backgroundTerminalSessions() []tools.ExecSessionSnapshot {
	controller, ok := m.execSessionController()
	if !ok {
		return nil
	}
	return controller.ExecSessions()
}

func (m model) backgroundTerminalSummary() string {
	sessions := m.backgroundTerminalSessions()
	if len(sessions) == 0 {
		return ""
	}
	summary := i18n.T("tui.notice.bgTerm.summaryMany", len(sessions))
	if len(sessions) == 1 {
		summary = i18n.T("tui.notice.bgTerm.summaryOne")
	}
	for _, session := range sessions {
		if session.TTY {
			return summary + i18n.T("tui.notice.bgTerm.summaryAttachSuffix")
		}
	}
	return summary
}

func (m model) stopAllBackgroundTerminalSessions() []int {
	controller, ok := m.execSessionController()
	if !ok {
		return nil
	}
	return controller.StopAllExecSessions()
}

func (m model) backgroundTerminalsText() string {
	sessions := m.backgroundTerminalSessions()
	card := commandCard{
		Title:   i18n.T("tui.notice.bgTerm.title"),
		Summary: []string{i18n.T("tui.notice.bgTerm.runningCount", len(sessions))},
	}
	if len(sessions) == 0 {
		card.Sections = []commandCardSection{{
			Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.noneRunningMsg")}},
		}}
		return renderCommandCardTranscript(card)
	}
	rows := make([]commandRow, 0, len(sessions))
	now := m.now()
	for _, session := range sessions {
		rows = append(rows, commandRow{Text: formatBackgroundTerminalRow(session, now)})
	}
	card.Sections = []commandCardSection{{
		Title: i18n.T("tui.notice.bgTerm.sectionRunning"),
		Rows:  rows,
	}}
	card.Actions = []string{"/stop <session_id>", "/stop"}
	for _, session := range sessions {
		if session.TTY {
			card.Actions = append([]string{"/attach <session_id>"}, card.Actions...)
			break
		}
	}
	return renderCommandCardTranscript(card)
}

func (m model) stopBackgroundTerminalsText(input string) string {
	controller, ok := m.execSessionController()
	if !ok {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.notice.bgTerm.title"),
			Summary: []string{i18n.T("tui.notice.bgTerm.unavailable")},
			Sections: []commandCardSection{{
				Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.notRegistered")}},
			}},
		})
	}
	input = strings.TrimSpace(input)
	if input == "" {
		stopped := m.stopAllBackgroundTerminalSessions()
		return renderStopBackgroundTerminalsCard(stopped, "")
	}
	id, err := strconv.Atoi(input)
	if err != nil || id <= 0 {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.notice.bgTerm.title"),
			Summary: []string{i18n.T("tui.notice.bgTerm.invalidSessionID")},
			Sections: []commandCardSection{{
				Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.stopUsage")}},
			}},
		})
	}
	if !controller.StopExecSession(id) {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.notice.bgTerm.title"),
			Summary: []string{i18n.T("tui.notice.bgTerm.notFound")},
			Sections: []commandCardSection{{
				Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.noSessionWithID", id)}},
			}},
		})
	}
	return renderStopBackgroundTerminalsCard([]int{id}, "")
}

func (m model) attachTerminalCommand(input string) (model, tea.Cmd) {
	controller, ok := m.execSessionController()
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.notice.bgTerm.title"),
			Summary: []string{i18n.T("tui.notice.bgTerm.unavailable")},
			Sections: []commandCardSection{{
				Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.notRegistered")}},
			}},
		})})
		return m, nil
	}
	if !m.terminalAttachCanOpen() {
		return m.showTransientNoticeInline(i18n.T("tui.notice.bgTerm.leaveViewFirst"), transientNoticeInfo), nil
	}
	input = strings.TrimSpace(input)
	if input != "" {
		id, err := strconv.Atoi(input)
		if err != nil || id <= 0 {
			return m.appendAttachCard(i18n.T("tui.notice.bgTerm.invalidSessionID"), i18n.T("tui.notice.bgTerm.attachUsage")), nil
		}
		snapshot, found := controller.ExecSession(id)
		if !found {
			return m.appendAttachCard(i18n.T("tui.notice.bgTerm.notFound"), i18n.T("tui.notice.bgTerm.noTerminalSession", id)), nil
		}
		if !snapshot.TTY {
			return m.appendAttachCard(i18n.T("tui.notice.bgTerm.notInteractive"), i18n.T("tui.notice.bgTerm.noTerminalPTY", id, id)), nil
		}
		return m.openTerminalAttach(id)
	}
	var interactive []tools.ExecSessionSnapshot
	for _, session := range controller.ExecSessions() {
		if session.TTY {
			interactive = append(interactive, session)
		}
	}
	switch len(interactive) {
	case 0:
		return m.showTransientNoticeInline(i18n.T("tui.notice.bgTerm.noInteractiveSessions"), transientNoticeInfo), nil
	case 1:
		return m.openTerminalAttach(interactive[0].ID)
	}
	rows := make([]commandRow, 0, len(interactive))
	now := m.now()
	for _, session := range interactive {
		rows = append(rows, commandRow{Text: formatBackgroundTerminalRow(session, now)})
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: renderCommandCardTranscript(commandCard{
		Title:   i18n.T("tui.notice.bgTerm.title"),
		Summary: []string{i18n.T("tui.notice.bgTerm.interactiveCount", len(interactive))},
		Sections: []commandCardSection{{
			Title: i18n.T("tui.notice.bgTerm.sectionRunning"),
			Rows:  rows,
		}},
		Actions: []string{"/attach <session_id>"},
	})})
	return m, nil
}

func (m model) appendAttachCard(summary string, text string) model {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: renderCommandCardTranscript(commandCard{
		Title:   i18n.T("tui.notice.bgTerm.title"),
		Summary: []string{summary},
		Sections: []commandCardSection{{
			Rows: []commandRow{{Text: text}},
		}},
	})})
	return m
}

func renderStopBackgroundTerminalsCard(stopped []int, note string) string {
	card := commandCard{Title: i18n.T("tui.notice.bgTerm.title")}
	if len(stopped) == 0 {
		card.Summary = []string{i18n.T("tui.notice.bgTerm.noneRunning")}
		card.Sections = []commandCardSection{{
			Rows: []commandRow{{Text: i18n.T("tui.notice.bgTerm.noneRunningMsg")}},
		}}
		return renderCommandCardTranscript(card)
	}
	values := make([]string, 0, len(stopped))
	for _, id := range stopped {
		values = append(values, strconv.Itoa(id))
	}
	card.Summary = []string{i18n.T("tui.notice.bgTerm.stoppingIDs", strings.Join(values, ", "))}
	rows := []commandRow{{Text: i18n.T("tui.notice.bgTerm.stoppingSessions")}}
	if strings.TrimSpace(note) != "" {
		rows = append(rows, commandRow{Text: note})
	}
	card.Sections = []commandCardSection{{Rows: rows}}
	return renderCommandCardTranscript(card)
}

func formatBackgroundTerminalRow(session tools.ExecSessionSnapshot, now time.Time) string {
	age := formatTerminalAge(now.Sub(session.StartedAt))
	cwd := strings.TrimSpace(session.RelativeCwd)
	if cwd == "" {
		cwd = shortenPath(session.Cwd)
	}
	command := compactCommandOutputText(session.Command)
	if command == "" {
		command = i18n.T("tui.notice.bgTerm.commandFallback")
	}
	preview := compactCommandOutputText(session.RecentOutput)
	status := session.Status
	if status == "running" {
		status = i18n.T("tui.notice.bgTerm.sectionRunning")
	}
	prefix := fmt.Sprintf("%d · %s · %s · %s", session.ID, status, age, cwd)
	if session.OutputTruncated {
		prefix += i18n.T("tui.notice.bgTerm.outputTruncated")
	}
	if preview != "" {
		return prefix + " · " + command + " · " + preview
	}
	return prefix + " · " + command
}

func formatTerminalAge(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	switch {
	case duration < time.Minute:
		return fmt.Sprintf("%ds", int(duration.Seconds()))
	case duration < time.Hour:
		return fmt.Sprintf("%dm", int(duration.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(duration.Hours()))
	}
}
