package tui

import (
	"fmt"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type currentPlanReader interface {
	CurrentPlan() []tools.PlanItem
}

func (m model) handlePlanCommand(args string) (model, string) {
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "status":
		return m, m.planText()
	case "", "on":
		if m.pending {
			return m, i18n.T("tui.final.plan.busy")
		}
		if m.permissionMode == agent.PermissionModePlan {
			return m, i18n.T("tui.final.plan.already")
		}
		m.permissionModeBeforePlan = m.permissionMode
		m.permissionMode = agent.PermissionModePlan
		return m, i18n.T("tui.final.plan.active")
	case "off":
		if m.pending {
			return m, i18n.T("tui.final.plan.busy")
		}
		if m.permissionMode != agent.PermissionModePlan {
			return m, i18n.T("tui.final.plan.inactive")
		}
		restored := m.permissionModeBeforePlan
		if restored == "" {
			restored = agent.PermissionModeAuto
		}
		m.permissionMode = restored
		m.permissionModeBeforePlan = ""
		return m, i18n.T("tui.final.plan.off", string(restored))
	default:
		return m, i18n.T("tui.final.plan.usage")
	}
}

func planModeCommandUnavailable(command parsedCommand) bool {
	switch command.kind {
	case commandRewind, commandExport, commandSandboxSetup, commandSpec, commandInit:
		return true
	case commandMCP:
		return strings.TrimSpace(command.text) != ""
	case commandGitHub:
		return strings.TrimSpace(command.text) != ""
	case commandStatusline:
		return strings.TrimSpace(command.text) != ""
	default:
		return false
	}
}

func (m model) planText() string {
	tool, ok := m.registry.Get("update_plan")
	if !ok {
		return i18n.T("tui.final.plan.none")
	}

	reader, ok := tool.(currentPlanReader)
	if !ok {
		return i18n.T("tui.final.plan.none")
	}

	plan := reader.CurrentPlan()
	if len(plan) == 0 {
		return i18n.T("tui.final.plan.none")
	}

	lines := make([]string, 0, len(plan)+1)
	lines = append(lines, i18n.T("tui.final.plan.current"))
	for index, item := range plan {
		line := fmt.Sprintf("%d. [%s] %s", index+1, item.Status, item.Content)
		if item.Notes != "" {
			line += i18n.T("tui.final.plan.notes", item.Notes)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
