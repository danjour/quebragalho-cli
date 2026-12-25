package tui

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func (m model) handleAddDirCommand(arg string) model {
	engine := m.agentOptions.Sandbox
	if engine == nil || engine.Scope() == nil {
		return m.appendSystemNotice(i18n.T("tui.notice.addDir.unavailable"))
	}
	scope := engine.Scope()
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" {
		return m.appendSystemNotice(i18n.T("tui.notice.addDir.usage", strings.Join(scope.Roots(), "\n  ")))
	}
	root, err := scope.Add(trimmed)
	if err != nil {
		return m.appendSystemNotice("add-dir: " + err.Error())
	}
	return m.showTransientNoticeInline(i18n.T("tui.notice.addDir.added", root), transientNoticeSuccess)
}

func (m model) appendSystemNotice(text string) model {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m
}
