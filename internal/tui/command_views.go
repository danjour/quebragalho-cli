package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgcommands"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func (m model) toolsText() string {
	registered := m.registeredTools()
	count := len(registered)
	if len(registered) == 0 {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.final.tools.title"),
			Summary: []string{i18n.T("tui.final.tools.zero"), i18n.T("tui.final.tools.noneSummary")},
			Sections: []commandCardSection{{
				Title: i18n.T("tui.final.tools.registry"),
				Fields: []commandField{
					{Key: i18n.T("tui.final.tools.registeredKey"), Value: "0"},
				},
			}},
			Actions: []string{i18n.T("tui.notice.views.actionMcpManage"), i18n.T("tui.notice.views.actionPermManage")},
		})
	}

	names := make([]string, 0, count)
	for _, tool := range registered {
		names = append(names, tool.Name())
	}
	sort.Strings(names)
	available := make([]string, 0, len(names))
	for _, name := range names {
		available = append(available, commandBullet(name))
	}

	registeredSummary := i18n.T("tui.final.tools.countMany", count)
	if count == 1 {
		registeredSummary = i18n.T("tui.final.tools.countOne")
	}

	return renderCommandCardTranscript(commandCard{
		Title:   i18n.T("tui.final.tools.title"),
		Summary: []string{registeredSummary, i18n.T("tui.final.tools.catalogSummary")},
		Sections: []commandCardSection{
			{
				Title: i18n.T("tui.final.tools.registry"),
				Fields: []commandField{
					{Key: i18n.T("tui.final.tools.registeredKey"), Value: fmt.Sprint(count)},
				},
			},
			{
				Title: i18n.T("tui.final.tools.available"),
				Lines: available,
			},
		},
		Actions: []string{i18n.T("tui.notice.views.actionMcpManage"), i18n.T("tui.notice.views.actionPermManage")},
	})
}

func (m *model) mcpText() string {
	width := 0
	if m.width > 0 {
		width = chatWidth(m.width)
	}
	return renderMCPView(m.mcpViewState(), width)
}

func (m *model) refreshMCPViewState() {
	var status []mcp.ServerStatus
	if m.mcpStatus != nil {
		status = m.mcpStatus()
	}
	m.mcpViewStateCache = BuildMCPViewState(MCPStateOptions{
		Config:          m.mcpConfig,
		Registry:        m.registry,
		PermissionStore: m.mcpPermissionStore,
		PermissionMode:  string(m.permissionMode),
		TokenStore:      m.mcpTokenStore,
		Skipped:         m.mcpSkipped,
		Status:          status,
	})
	m.mcpViewStateReady = true
}

func (m *model) mcpViewState() MCPViewState {
	if m.mcpViewStateReady {
		return m.mcpViewStateCache
	}
	m.refreshMCPViewState()
	return m.mcpViewStateCache
}

func (m model) startMCPTranscriptCommand(args string) (model, tea.Cmd) {
	args = strings.TrimSpace(args)
	if args == "" {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: m.mcpText()})
		return m, nil
	}
	parsedArgs, err := splitMCPCommandArgs(args)
	if err != nil {
		text := strings.Join([]string{
			i18n.T("tui.final.mcpView.actionFailed"),
			err.Error(),
			"",
			m.mcpText(),
		}, "\n")
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: text})
		return m, nil
	}
	return m.startMCPCommand(mcpCommandRequest{origin: mcpCommandOriginTranscript, raw: args, args: parsedArgs})
}

func (m model) startMCPCommand(request mcpCommandRequest) (model, tea.Cmd) {
	if m.mcpCommand == nil {
		result := MCPCommandResult{
			ExitCode: 1,
			Error:    i18n.T("tui.final.mcpView.actionUnavailable"),
			Config:   m.mcpConfig,
		}
		return m.applyMCPCommandResultMessage(mcpCommandResultMsg{request: request, result: result}), nil
	}
	m.cancelMCPCommand()
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	m.mcpCommandSeq++
	request.id = m.mcpCommandSeq
	request.args = append([]string{}, request.args...)
	m.mcpCommandCancel = cancel
	runner := m.mcpCommand
	return m, func() tea.Msg {
		return mcpCommandResultMsg{
			request: request,
			result:  runner(ctx, request.args),
		}
	}
}

func (m *model) cancelMCPCommand() {
	if m.mcpCommandCancel != nil {
		m.mcpCommandCancel()
		m.mcpCommandCancel = nil
		m.mcpCommandSeq++
	}
}

func (m model) applyMCPReconnectResult(msg mcpReconnectResultMsg) model {
	m.refreshMCPViewState()
	if msg.err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: i18n.T("tui.final.mcpView.reconnectFail", msg.server, strings.TrimSpace(msg.err.Error()))})
	} else {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: i18n.T("tui.final.mcpView.reconnected", msg.server)})
	}
	m.mcpManager = &mcpManagerState{}
	m.clearSuggestions()
	return m
}

func (m model) applyMCPCommandResultMessage(msg mcpCommandResultMsg) model {
	if msg.request.id != 0 && msg.request.id != m.mcpCommandSeq {
		return m
	}
	m.mcpCommandCancel = nil
	switch msg.request.origin {
	case mcpCommandOriginManager:
		text := ""
		m, text = m.applyMCPCommandResult(strings.Join(msg.request.args, " "), msg.result)
		m.mcpManager = &mcpManagerState{selected: msg.request.managerSelected, query: msg.request.managerQuery}
		if items := m.mcpManagerItems(); len(items) > 0 {
			m.mcpManager.selected = clampInt(m.mcpManager.selected, 0, len(items)-1)
		}
		if text != "" {
			m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: text})
		}
	case mcpCommandOriginWizard:
		m = m.applyMCPAddWizardSaveResult(msg.result, msg.request.wizardDisabled)
	default:
		text := ""
		m, text = m.applyMCPCommandResult(msg.request.raw, msg.result)
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, tool: "mcp", text: text})
	}
	return m
}

func (m model) applyMCPCommandResult(args string, result MCPCommandResult) (model, string) {
	if result.ExitCode != 0 || strings.TrimSpace(result.Error) != "" {
		message := strings.TrimSpace(result.Error)
		if message == "" {
			message = strings.TrimSpace(result.Output)
		}
		if message == "" {
			message = i18n.T("tui.final.mcpView.cmdFailed")
		}
		return m, strings.Join([]string{
			i18n.T("tui.final.mcpView.actionFailed"),
			message,
			"",
			m.mcpText(),
		}, "\n")
	}
	if len(result.Config.Servers) > 0 || len(m.mcpConfig.Servers) > 0 {
		m.mcpConfig = result.Config
		m.refreshMCPViewState()
	}
	output := strings.TrimSpace(result.Output)
	if output == "" {
		output = "qg mcp " + args
	}
	return m, strings.Join([]string{
		i18n.T("tui.final.mcpView.actionDone"),
		output,
		"",
		m.mcpText(),
	}, "\n")
}

func splitMCPCommandArgs(args string) ([]string, error) {
	args = strings.TrimSpace(args)
	if args == "" {
		return nil, nil
	}
	out := []string{}
	var current strings.Builder
	var quote rune
	hasToken := false
	runes := []rune(args)
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		if quote != 0 {
			if r == quote {
				quote = 0
				hasToken = true
				continue
			}
			if r == '\\' && index+1 < len(runes) && runes[index+1] == quote {
				index++
				current.WriteRune(runes[index])
				hasToken = true
				continue
			}
			current.WriteRune(r)
			hasToken = true
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			hasToken = true
		case r == '\\' && index+1 < len(runes) && (runes[index+1] == '\'' || runes[index+1] == '"' || strings.TrimSpace(string(runes[index+1])) == ""):
			index++
			current.WriteRune(runes[index])
			hasToken = true
		case strings.TrimSpace(string(r)) == "":
			if hasToken {
				out = append(out, current.String())
				current.Reset()
				hasToken = false
			}
		default:
			current.WriteRune(r)
			hasToken = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("%s", i18n.T("tui.notice.views.mcpUnterminatedQuote"))
	}
	if hasToken {
		out = append(out, current.String())
	}
	return out, nil
}

func (m model) permissionsText() string {
	if m.sandboxStore == nil {
		return m.permissionsTextWithStore(nil)
	}
	return m.permissionsTextWithStore(m.sandboxStore)
}

func (m model) permissionsTextWithStore(store grantLister) string {
	mode := string(m.permissionMode)
	if store == nil {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.final.perm.title"),
			Summary: []string{i18n.T("tui.final.perm.summary", mode), i18n.T("tui.final.perm.unavailable")},
			Sections: []commandCardSection{
				{
					Title: i18n.T("tui.final.perm.state"),
					Fields: []commandField{
						{Key: i18n.T("tui.final.perm.modeKey"), Value: mode},
					},
				},
				{
					Title: i18n.T("tui.final.perm.grants"),
					Lines: []string{i18n.T("tui.final.perm.grantsUnavailable")},
				},
			},
		})
	}

	grants, err := store.List()
	if err != nil {
		return renderCommandCardTranscript(commandCard{
			Title:   i18n.T("tui.final.perm.title"),
			Summary: []string{i18n.T("tui.final.perm.summary", mode), i18n.T("tui.final.perm.grantError")},
			Sections: []commandCardSection{
				{
					Title: i18n.T("tui.final.perm.state"),
					Fields: []commandField{
						{Key: i18n.T("tui.final.perm.modeKey"), Value: mode},
					},
				},
				{
					Title: i18n.T("tui.final.perm.grants"),
					Lines: []string{i18n.T("tui.final.perm.errorPrefix", err.Error())},
				},
			},
		})
	}
	prefixes := []sandbox.CommandPrefixGrant{}
	if prefixStore, ok := store.(commandPrefixGrantLister); ok {
		var prefixErr error
		prefixes, prefixErr = prefixStore.ListCommandPrefixes()
		if prefixErr != nil {
			return renderCommandCardTranscript(commandCard{
				Title:   i18n.T("tui.final.perm.title"),
				Summary: []string{i18n.T("tui.final.perm.summary", mode), i18n.T("tui.final.perm.grantError")},
				Sections: []commandCardSection{
					{
						Title: i18n.T("tui.final.perm.state"),
						Fields: []commandField{
							{Key: i18n.T("tui.final.perm.modeKey"), Value: mode},
						},
					},
					{
						Title: i18n.T("tui.final.perm.grants"),
						Lines: []string{i18n.T("tui.final.perm.errorPrefix", prefixErr.Error())},
					},
				},
			})
		}
	}

	snapshots := qgcommands.SandboxGrantSnapshots(grants)
	grantRows := []commandRow{}
	if len(snapshots) == 0 && len(prefixes) == 0 {
		grantRows = append(grantRows, commandRow{Text: i18n.T("tui.final.perm.none")})
	} else {
		for _, grant := range snapshots {
			line := fmt.Sprintf("%s [%s]", grant.ToolName, grant.Decision)
			if grant.ApprovedAt != "" {
				line += i18n.T("tui.final.perm.approvedAt", grant.ApprovedAt)
			}
			if grant.Reason != "" {
				line += " - " + grant.Reason
			}
			grantRows = append(grantRows, commandRow{Text: line})
		}
		for _, grant := range prefixes {
			line := fmt.Sprintf("%s `%s` [command-prefix]", grant.ToolName, strings.Join(grant.Prefix, " "))
			if grant.ApprovedAt != "" {
				line += i18n.T("tui.final.perm.approvedAt", grant.ApprovedAt)
			}
			if grant.Reason != "" {
				line += " - " + grant.Reason
			}
			grantRows = append(grantRows, commandRow{Text: line})
		}
	}

	return renderCommandCardTranscript(commandCard{
		Title:   i18n.T("tui.final.perm.title"),
		Summary: []string{i18n.T("tui.final.perm.summary", mode), formatGrantCount(len(snapshots) + len(prefixes))},
		Sections: []commandCardSection{
			{
				Title: i18n.T("tui.final.perm.state"),
				Fields: []commandField{
					{Key: i18n.T("tui.final.perm.modeKey"), Value: mode},
				},
			},
			{
				Title: i18n.T("tui.final.perm.grants"),
				Rows:  grantRows,
			},
		},
	})
}

type grantLister interface {
	List() ([]sandbox.Grant, error)
}

type commandPrefixGrantLister interface {
	ListCommandPrefixes() ([]sandbox.CommandPrefixGrant, error)
}

func formatGrantCount(count int) string {
	if count == 0 {
		return i18n.T("tui.final.perm.grantNone")
	}
	if count == 1 {
		return i18n.T("tui.final.perm.grantOne")
	}
	return i18n.T("tui.final.perm.grantMany", count)
}

func firstProviderDisplayValue(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func (m model) modelText(args string) string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.final.modelView.title"),
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T("tui.final.modelView.active"),
			Lines: []string{
				i18n.T("tui.notice.modelView.modelLine", displayValue(m.activeModelLabel(), i18n.T("tui.final.modelView.none"))),
				i18n.T("tui.final.modelView.providerLine", displayValue(m.providerName, i18n.T("tui.final.modelView.none"))),
				i18n.T("tui.final.modelView.levelLine", effortDisplayLabel(m.effortDisplay())),
			},
		}},
		Hints: []string{i18n.T("tui.final.modelView.hint")},
	})
}

func (m model) avgTurnLatencyText() string {
	if m.turnLatencyCount == 0 {
		return "n/a"
	}
	turns := turnCountText(m.turnLatencyCount)
	avgSeconds := m.turnLatencySum.Seconds() / float64(m.turnLatencyCount)
	if m.turnTTFTCount > 0 {
		ttftSeconds := m.turnTTFTSum.Seconds() / float64(m.turnTTFTCount)
		return i18n.T("tui.final.latency.withTTFT", avgSeconds, ttftSeconds, turns)
	}
	return i18n.T("tui.final.latency.avg", avgSeconds, turns)
}

func turnCountText(count int) string {
	if count == 1 {
		return i18n.T("tui.final.turns.one")
	}
	return i18n.T("tui.final.turns.many", count)
}

func (m model) contextText() string {
	toolCount := len(m.registeredTools())
	return renderCommandCardTranscript(commandCard{
		Title: i18n.T("tui.final.context.title"),
		Summary: []string{
			"runtime go",
			i18n.T("tui.final.context.permSummary", string(m.permissionMode)),
			func() string {
				if toolCount == 1 {
					return i18n.T("tui.final.context.toolOne", toolCount)
				}
				return i18n.T("tui.final.context.toolMany", toolCount)
			}(),
		},
		Sections: []commandCardSection{
			{
				Title: i18n.T("tui.final.context.execution"),
				Fields: []commandField{
					{Key: "cwd", Value: displayValue(m.cwd, i18n.T("tui.final.context.unknown"))},
					{Key: i18n.T("tui.final.context.providerKey"), Value: displayValue(m.providerName, i18n.T("tui.final.context.none"))},
					{Key: i18n.T("tui.final.context.modelKey"), Value: displayValue(m.displayModelID(m.modelName), i18n.T("tui.final.context.none"))},
					{Key: i18n.T("tui.final.context.levelKey"), Value: m.effortDisplay()},
					{Key: i18n.T("tui.final.context.styleKey"), Value: displayValue(m.responseStyle, defaultResponseStyle)},
					{Key: i18n.T("tui.final.context.usageKey"), Value: m.usageSummaryText()},
					{Key: "cache", Value: m.cacheEfficiencyText()},
					{Key: i18n.T("tui.final.context.latencyKey"), Value: m.avgTurnLatencyText()},
					{Key: i18n.T("tui.final.context.maxTurnsKey"), Value: fmt.Sprint(m.agentOptions.MaxTurns)},
				},
			},
			{
				Title: i18n.T("tui.final.context.session"),
				Fields: []commandField{
					{Key: i18n.T("tui.final.context.activeKey"), Value: displayValue(m.activeSession.SessionID, i18n.T("tui.final.context.noneFem"))},
					{Key: i18n.T("tui.final.context.rootKey"), Value: displayValue(m.sessionRootDir(), i18n.T("tui.final.context.unknownFem"))},
					{Key: i18n.T("tui.final.context.compactionKey"), Value: contextCompactionStatus(m.compactionStatus())},
				},
			},
			{
				Title: i18n.T("tui.final.context.tools"),
				Fields: []commandField{
					{Key: i18n.T("tui.final.tools.registeredKey"), Value: fmt.Sprint(toolCount)},
				},
			},
		},
		Actions: []string{i18n.T("tui.notice.views.actionPermManage"), i18n.T("tui.notice.views.actionToolsInspect")},
	})
}

func (m model) registeredTools() []tools.Tool {
	if m.registry == nil {
		return nil
	}
	return m.registry.All()
}

func (m model) sessionRootDir() string {
	if m.sessionStore == nil {
		return ""
	}
	return m.sessionStore.RootDir
}

func contextCompactionStatus(status string) string {
	switch status {
	case "not compacted":
		return i18n.T("tui.final.compactStatus.idle")
	case "compacting context":
		return i18n.T("tui.final.compactStatus.compacting")
	case "compacted manually":
		return i18n.T("tui.final.compactStatus.compactedManually")
	case "manual compactor completed without changes":
		return i18n.T("tui.final.compactStatus.manualNoChanges")
	case "manual compaction failed":
		return i18n.T("tui.final.compactStatus.manualFail")
	case "requested, awaiting manual compactor":
		return i18n.T("tui.final.compactStatus.requested")
	default:
		return status
	}
}

func onOff(v bool) string {
	if v {
		return i18n.T("tui.final.onOff.on")
	}
	return i18n.T("tui.final.onOff.off")
}

func (m model) debugText() string {
	state := i18n.T("tui.final.debug.idle")
	if m.pending {
		state = i18n.T("tui.final.debug.running")
	}
	pending := i18n.T("tui.final.debug.no")
	if m.pendingPermission != nil {
		pending = i18n.T("tui.final.debug.yes")
	}
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.final.debug.title"),
		Status: commandStatusInfo,
		Sections: []commandSection{{
			Title: i18n.T("tui.final.context.execution"),
			Lines: []string{
				i18n.T("tui.final.debug.stateLine", state),
				i18n.T("tui.final.debug.activeLine", fmt.Sprint(m.activeRunID)),
				i18n.T("tui.final.debug.pendingLine", pending),
			},
		}},
	})
}

func (m model) skillsText() string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.views.skillsTitle"),
		Status: commandStatusInfo,
		Sections: []commandSection{{
			Lines: []string{i18n.T("tui.notice.views.noSkillsInstalled")},
		}},
		Hints: []string{
			i18n.T("tui.notice.views.skillsInstallHint"),
		},
	})
}
