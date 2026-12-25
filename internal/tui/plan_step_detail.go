package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type planStepWork struct {
	tool    string
	summary string
	detail  string
}

func isPlanWorkTool(name string) bool {
	switch name {
	case "write_file", "edit_file", "apply_patch", "bash", "exec_command":
		return true
	}
	return false
}

func isPlanCommandTool(name string) bool {
	return name == "bash" || name == "exec_command"
}

func planStepWorkSummary(row transcriptRow) string {
	text := strings.TrimSpace(strings.SplitN(row.text, "\n", 2)[0])
	if text == "" {
		text = row.tool
	}
	return text
}

func (m model) captureStepWork(row transcriptRow) model {
	if row.kind != rowToolResult || !isPlanWorkTool(row.tool) {
		return m
	}
	key := currentStepContent(m.plan.steps)
	if key == "" {
		return m
	}
	if m.stepWork == nil {
		m.stepWork = map[string][]planStepWork{}
	}
	m.stepWork[key] = append(m.stepWork[key], planStepWork{tool: row.tool, summary: planStepWorkSummary(row), detail: row.detail})
	return m
}

func (m model) captureStepNarration(text string) model {
	text = strings.TrimSpace(text)
	if text == "" {
		return m
	}
	key := currentStepContent(m.plan.steps)
	if key == "" {
		return m
	}
	if m.stepNarration == nil {
		m.stepNarration = map[string][]string{}
	}
	prev := m.stepNarration[key]
	if n := len(prev); n > 0 && prev[n-1] == text {
		return m
	}
	m.stepNarration[key] = append(prev, text)
	return m
}

const planStepDetailRowID = "plan/step-detail"

func dropTranscriptRowsByID(rows []transcriptRow, id string) []transcriptRow {
	if id == "" {
		return rows
	}
	out := make([]transcriptRow, 0, len(rows))
	for _, r := range rows {
		if r.id != id {
			out = append(out, r)
		}
	}
	return out
}

func (m model) appendPlanStepCard(stepIndex int, explanation string, loading bool) []transcriptRow {
	step := m.plan.steps[stepIndex]
	work := m.stepWork[step.content]

	var changes, commands []planStepWork
	for _, w := range work {
		if isPlanCommandTool(w.tool) {
			commands = append(commands, w)
		} else {
			changes = append(changes, w)
		}
	}
	done := step.status == "completed" || step.status == "failed"

	sections := []commandSection{{
		Title: step.content,
		Lines: m.planStepOutcomeLines(step, len(changes), len(commands)),
	}}

	sections = append(sections, commandSection{
		Title: planStepExplanationTitle(step.status),
		Lines: m.planStepExplanationLines(step, explanation, loading),
	})

	if note := strings.TrimSpace(step.notes); note != "" {
		label := i18n.T("tui.plan.section.plan")
		if done {
			label = i18n.T("tui.plan.section.notes")
		}
		sections = append(sections, commandSection{Title: label, Lines: planWrapText(note, 76)})
	}

	if len(changes) > 0 {
		sections = append(sections, commandSection{
			Title: i18n.T("tui.plan.filesChanged", len(changes)),
			Lines: planChangeLines(changes),
		})
	}
	if len(commands) > 0 {
		sections = append(sections, commandSection{
			Title: i18n.T("tui.plan.commandsRun", len(commands)),
			Lines: planCommandLines(commands),
		})
	}

	card := renderPlanCard(commandOutput{
		Title:    i18n.T("tui.plan.stepTitle", stepIndex+1, len(m.plan.steps), planStepStateLabel(step.status)),
		Status:   planStepDetailStatus(step.status),
		Sections: sections,
		Hints:    []string{planStepDetailHint(step.status)},
	})
	return appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "plan", id: planStepDetailRowID, text: card})
}

func planStepExplanationKey(step planStep) string {
	return step.status + "\x00" + step.content
}

func (m model) planStepOutcomeLines(step planStep, nChanges, nCommands int) []string {
	switch step.status {
	case "completed":
		head := i18n.T("tui.plan.outcome.completed")
		if d := formatPlanStepDuration(step.completedAt.Sub(step.startedAt)); d != "" {
			head = i18n.T("tui.plan.outcome.completedIn", d)
		}
		return []string{head, planWorkTally("done", nChanges, nCommands)}
	case "failed":
		head := i18n.T("tui.plan.outcome.failed")
		if d := formatPlanStepDuration(step.completedAt.Sub(step.startedAt)); d != "" {
			head = i18n.T("tui.plan.outcome.failedAfter", d)
		}
		return []string{head, planWorkTally("attempted", nChanges, nCommands)}
	case "in_progress":
		head := i18n.T("tui.plan.outcome.inProgress")
		if d := formatPlanStepDuration(m.planNow().Sub(step.startedAt)); d != "" {
			head = i18n.T("tui.plan.outcome.inProgressFor", d)
		}
		return []string{head, planWorkTally("soFar", nChanges, nCommands)}
	default:
		return []string{i18n.T("tui.plan.outcome.notStarted")}
	}
}

func planStepExplanationTitle(status string) string {
	switch status {
	case "completed", "failed":
		return i18n.T("tui.plan.explanationTitle.done")
	case "in_progress":
		return i18n.T("tui.plan.explanationTitle.inProgress")
	default:
		return i18n.T("tui.plan.explanationTitle.pending")
	}
}

func (m model) planStepExplanationLines(step planStep, explanation string, loading bool) []string {
	if loading {
		return []string{i18n.T("tui.plan.explanation.loading")}
	}
	if e := strings.TrimSpace(explanation); e != "" {
		return planWrapText(e, 76)
	}
	switch step.status {
	case "completed":
		return planWrapText(i18n.T("tui.plan.fallback.completed"), 76)
	case "failed":
		return planWrapText(i18n.T("tui.plan.fallback.failed"), 76)
	case "in_progress":
		return planWrapText(i18n.T("tui.plan.fallback.inProgress"), 76)
	default:
		return planWrapText(i18n.T("tui.plan.fallback.pending"), 76)
	}
}

func planWorkTally(verb string, nChanges, nCommands int) string {
	if nChanges == 0 && nCommands == 0 {
		return i18n.T("tui.plan.tally.none")
	}
	prefix := "tui.plan.tally." + verb + "."
	switch {
	case nChanges > 0 && nCommands > 0 && nChanges == 1 && nCommands == 1:
		return i18n.T(i18n.Key(prefix + "bothOneOne"))
	case nChanges > 0 && nCommands > 0 && nChanges == 1:
		return i18n.T(i18n.Key(prefix+"bothOneMany"), nCommands)
	case nChanges > 0 && nCommands > 0 && nCommands == 1:
		return i18n.T(i18n.Key(prefix+"bothManyOne"), nChanges)
	case nChanges > 0 && nCommands > 0:
		return i18n.T(i18n.Key(prefix+"bothManyMany"), nChanges, nCommands)
	case nChanges == 1:
		return i18n.T(i18n.Key(prefix + "changesOne"))
	case nChanges > 0:
		return i18n.T(i18n.Key(prefix+"changesMany"), nChanges)
	case nCommands == 1:
		return i18n.T(i18n.Key(prefix + "commandsOne"))
	default:
		return i18n.T(i18n.Key(prefix+"commandsMany"), nCommands)
	}
}

func planChangeLines(items []planStepWork) []string {
	var out []string
	for _, w := range items {
		head := "• " + w.summary
		if add, del := planDiffStat(w.detail); add+del > 0 {
			head += fmt.Sprintf("  (+%d −%d)", add, del)
		}
		out = append(out, head)
		out = append(out, planDetailExcerpt(w.detail, 3)...)
	}
	return out
}

func planCommandLines(items []planStepWork) []string {
	var out []string
	for _, w := range items {
		out = append(out, "• "+w.summary)
		out = append(out, planDetailExcerpt(w.detail, 3)...)
	}
	return out
}

func planDiffStat(detail string) (added, removed int) {
	for _, line := range strings.Split(detail, "\n") {
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			continue
		case strings.HasPrefix(line, "+"):
			added++
		case strings.HasPrefix(line, "-"):
			removed++
		}
	}
	return added, removed
}

func planDetailExcerpt(detail string, max int) []string {
	if strings.TrimSpace(detail) == "" {
		return nil
	}
	var kept []string
	for _, line := range strings.Split(detail, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		kept = append(kept, strings.TrimSpace(line))
	}
	more := 0
	if len(kept) > max {
		more = len(kept) - max
		kept = kept[:max]
	}
	if more == 1 {
		kept = append(kept, i18n.T("tui.notice.plan.moreLinesOne"))
	} else if more > 1 {
		kept = append(kept, i18n.T("tui.notice.plan.moreLinesMany", more))
	}
	return kept
}

func planStepStateLabel(status string) string {
	switch status {
	case "completed":
		return i18n.T("tui.plan.state.done")
	case "failed":
		return i18n.T("tui.plan.state.failed")
	case "in_progress":
		return i18n.T("tui.plan.state.inProgress")
	default:
		return i18n.T("tui.plan.state.pending")
	}
}

func planStepDetailStatus(status string) commandStatus {
	switch status {
	case "completed":
		return commandStatusOK
	case "failed":
		return commandStatusBlocked
	default:
		return commandStatusInfo
	}
}

func planStepDetailHint(status string) string {
	switch status {
	case "completed", "failed":
		return i18n.T("tui.plan.hint.done")
	case "in_progress":
		return i18n.T("tui.plan.hint.inProgress")
	default:
		return i18n.T("tui.plan.hint.pending")
	}
}

func formatPlanStepDuration(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()+0.5))
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	if secs == 0 {
		return fmt.Sprintf("%dm", mins)
	}
	return fmt.Sprintf("%dm %ds", mins, secs)
}

func planWrapText(s string, width int) []string {
	if width < 8 {
		width = 8
	}
	var out []string
	for _, para := range strings.Split(strings.TrimSpace(s), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			if len(line)+1+len(w) > width {
				out = append(out, line)
				line = w
				continue
			}
			line += " " + w
		}
		out = append(out, line)
	}
	return out
}
