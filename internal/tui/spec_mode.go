package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/specmode"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func (m model) handleSpecCommand(task string) (tea.Model, tea.Cmd) {
	task = strings.TrimSpace(task)
	if task == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.notice.spec.usage")})
		return m, nil
	}
	if m.pending || m.exiting {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.busy")})
		return m, nil
	}
	if m.pendingSpecReview != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.notice.spec.reviewPending")})
		return m, nil
	}
	if m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.final.spec.compacting")})
		return m, nil
	}
	if m.provider == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendAssistant, text: i18n.T("tui.notice.spec.noProvider")})
		return m, nil
	}

	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendUser, text: "/spec " + task})
	var err error
	m, err = m.createSpecDraftSession(task)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.sessionCreateErr", err.Error())})
		return m, nil
	}
	m, err = m.appendSessionEvent(sessions.EventMessage, map[string]any{
		"role":    "user",
		"content": task,
	})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.final.spec.sessionErr", err.Error())})
	}

	turnImages := m.pendingImages
	if len(turnImages) > 0 && !m.modelSupportsVisionTUI() {
		name := m.modelName
		if name == "" {
			name = i18n.T("tui.notice.spec.activeModel")
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T("tui.final.spec.noVision", name, len(turnImages)),
		})
		turnImages = nil
	}
	m.pendingImages = nil
	m.pendingImageLabels = nil
	m.pendingImageOrigins = nil
	m.attachmentThumbs = nil
	m.discardPendingImageTemps()

	specRegistry := cloneToolRegistry(m.registry)
	specmode.RegisterDraftTools(specRegistry, m.cwd, m.now)
	runCtx, cancel := context.WithCancel(m.ctx)
	m = m.beginRun(cancel)
	return m, tea.Batch(m.runAgentWithOptions(m.activeRunID, runCtx, task, turnImages, tuiAgentRunOptions{
		registry:       specRegistry,
		permissionMode: agent.PermissionModeSpecDraft,
		systemPrompt:   specmode.DraftSystemPrompt,
		specDraft:      true,
	}), m.spinner.Tick)
}

func (m model) createSpecDraftSession(task string) (model, error) {
	session, err := m.sessionStore.Create(sessions.CreateInput{
		SessionKind:        sessions.SessionKindSpecDraft,
		Title:              tuiSessionTitle(task),
		Cwd:                m.cwd,
		ModelID:            m.modelName,
		Provider:           m.providerName,
		ProviderName:       m.providerIdentityName(),
		ProviderAccounts:   m.sessionProviderAccountsSnapshot(),
		SpecDraftModelID:   m.modelName,
		SpecDraftReasoning: string(m.currentEffort()),
	})
	if err != nil {
		return m, err
	}
	m.activeSession = session
	m.sessionEvents = []sessions.Event{}
	m = m.syncPeerIdentity()
	return m, nil
}

func tuiSpecReviewFromToolResult(result agent.ToolResult, draftSessionID string) (pendingSpecReviewPrompt, bool) {
	if result.Name != specmode.SubmitToolName || result.Meta["control"] != specmode.ControlSpecReviewRequired {
		return pendingSpecReviewPrompt{}, false
	}
	return pendingSpecReviewPrompt{
		SpecID:         strings.TrimSpace(result.Meta["specId"]),
		SpecTitle:      strings.TrimSpace(result.Meta["specTitle"]),
		SpecFilePath:   strings.TrimSpace(result.Meta["specFilePath"]),
		RelativePath:   strings.TrimSpace(result.Meta["relativePath"]),
		DraftSessionID: strings.TrimSpace(draftSessionID),
	}, true
}

func (m model) activateSpecReview(review pendingSpecReviewPrompt) model {
	updated, event, err := m.sessionStore.RecordSpec(review.DraftSessionID, sessions.RecordSpecInput{
		SpecID:             review.SpecID,
		SpecFilePath:       review.SpecFilePath,
		SpecStatus:         sessions.SpecStatusDraft,
		SpecDraftModelID:   m.modelName,
		SpecDraftReasoning: string(m.currentEffort()),
	})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.recordErr", err.Error())})
		return m
	}
	if m.activeSession.SessionID == updated.SessionID {
		m.activeSession = updated
		m.sessionEvents = append(m.sessionEvents, event)
	}
	_ = m.promptTransition(PromptEvOpenSpecReview, promptArgs{spec: &review})
	m.clearSuggestions()
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: specReviewSummary(review)})
	return m
}

func (m model) handleSpecReviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "a":
		return m.approveSpecReview()
	case "r":
		return m.rejectSpecReview("")
	case "e":
		review := m.pendingSpecReview
		if review == nil {
			return m, nil
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T("tui.notice.spec.editPrompt", reviewDisplayPath(*review)),
		})
		return m, nil
	case "c":
		return m.cancelSpecReview()
	default:
		return m, nil
	}
}

func (m model) approveSpecReview() (tea.Model, tea.Cmd) {
	review := m.pendingSpecReview
	if review == nil {
		return m, nil
	}
	if m.provider == nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendAssistant, text: i18n.T("tui.notice.spec.noProvider")})
		return m, nil
	}
	body, path, err := specmode.LoadSpecFile(m.cwd, review.SpecFilePath)
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.readErr", err.Error())})
		return m, nil
	}
	prompt := specmode.ImplementationPrompt(body, path, review.DraftSessionID, "")
	impl, events, err := m.sessionStore.EnsureSpecImplementation(sessions.EnsureSpecImplementationInput{
		Title:               specImplementationTitle(*review),
		Cwd:                 m.cwd,
		ModelID:             m.modelName,
		Provider:            m.providerName,
		RootSessionID:       review.DraftSessionID,
		SpecID:              review.SpecID,
		SpecFilePath:        path,
		SpecDraftModelID:    m.modelName,
		SpecDraftReasoning:  string(m.currentEffort()),
		SpecSourceSessionID: review.DraftSessionID,
		Prompt:              prompt,
	})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.sessionCreateErr", err.Error())})
		return m, nil
	}
	if _, _, err := m.sessionStore.RecordSpec(review.DraftSessionID, sessions.RecordSpecInput{
		SpecID:             review.SpecID,
		SpecFilePath:       path,
		SpecStatus:         sessions.SpecStatusApproved,
		SpecDraftModelID:   m.modelName,
		SpecDraftReasoning: string(m.currentEffort()),
		SpecImplSessionID:  impl.SessionID,
	}); err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.approveErr", err.Error())})
		return m, nil
	}
	_ = m.promptTransition(PromptEvResolveSpecReview, promptArgs{})
	m.activeSession = impl
	m.sessionEvents = append([]sessions.Event{}, events...)
	m = m.syncPeerIdentity()
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.notice.spec.approved", impl.SessionID)})
	runCtx, cancel := context.WithCancel(m.ctx)
	m = m.beginRun(cancel)
	m.resetStreamingFade()
	m.fadeActive = true
	return m, tea.Batch(m.runAgent(m.activeRunID, runCtx, prompt, nil), m.spinner.Tick)
}

func (m model) rejectSpecReview(reason string) (tea.Model, tea.Cmd) {
	review := m.pendingSpecReview
	if review == nil {
		return m, nil
	}
	updated, event, err := m.sessionStore.RecordSpec(review.DraftSessionID, sessions.RecordSpecInput{
		SpecID:             review.SpecID,
		SpecFilePath:       review.SpecFilePath,
		SpecStatus:         sessions.SpecStatusRejected,
		SpecDraftModelID:   m.modelName,
		SpecDraftReasoning: string(m.currentEffort()),
		SpecRejectReason:   reason,
	})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T("tui.notice.spec.rejectErr", err.Error())})
		return m, nil
	}
	if m.activeSession.SessionID == updated.SessionID {
		m.activeSession = updated
		m.sessionEvents = append(m.sessionEvents, event)
	}
	_ = m.promptTransition(PromptEvResolveSpecReview, promptArgs{})
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.notice.spec.rejected")})
	return m.launchQueuedMessageIfReady()
}

func (m model) cancelSpecReview() (tea.Model, tea.Cmd) {
	_ = m.promptTransition(PromptEvResolveSpecReview, promptArgs{})
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: i18n.T("tui.notice.spec.canceled")})
	return m.launchQueuedMessageIfReady()
}

func cloneToolRegistry(registry *tools.Registry) *tools.Registry {
	return registry.Clone()
}

func renderFocusedSpecReviewPrompt(review pendingSpecReviewPrompt, width int) string {
	fill := qgTheme.onPanel
	actions := qgTheme.badge.Render(i18n.T("tui.notice.spec.promptApprove")) +
		fill(qgTheme.ink).Render(" ") +
		fill(qgTheme.red).Render("[r]") + fill(qgTheme.ink).Render(i18n.T("tui.notice.spec.promptReject")) +
		fill(qgTheme.accent).Render("[e]") + fill(qgTheme.ink).Render(i18n.T("tui.notice.spec.promptEdit")) +
		fill(qgTheme.faint).Render(i18n.T("tui.notice.spec.promptCancel"))
	lines := []string{
		qgTheme.badge.Render(i18n.T("tui.notice.spec.promptBadge")),
		fill(qgTheme.faint).Render(i18n.T("tui.notice.spec.promptPathLabel")) + fill(qgTheme.ink).Render(reviewDisplayPath(review)),
		actions,
	}
	return styledBlockFill(width, lines, qgTheme.line, qgTheme.panel)
}

func specReviewSummary(review pendingSpecReviewPrompt) string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.spec.draftReadyTitle"),
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T("tui.notice.spec.draftReviewSection"),
			Lines: []string{
				"spec: " + review.SpecID,
				i18n.T("tui.notice.spec.promptPathLabel") + reviewDisplayPath(review),
				i18n.T("tui.notice.spec.draftKeys"),
			},
		}},
	})
}

func reviewDisplayPath(review pendingSpecReviewPrompt) string {
	if strings.TrimSpace(review.RelativePath) != "" {
		return review.RelativePath
	}
	return review.SpecFilePath
}

func specImplementationTitle(review pendingSpecReviewPrompt) string {
	title := strings.TrimSpace(review.SpecTitle)
	if title == "" {
		title = strings.TrimSpace(review.SpecID)
	}
	if title == "" {
		return "Spec implementation"
	}
	title = cutRunes(title, tuiSessionTitleLimit)
	return title + " implementation"
}
