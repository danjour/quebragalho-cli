package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/usage"
)

var responseStyles = []string{"balanced", "concise", "explanatory", "review"}

const tuiCompactionPreserveLast = 8
const compactStatusRowID = "compact/status"

var compactFrames = []string{"⠂", "⠒", "⠲", "⠴"}

type SessionCompactor interface {
	CompactSession(context.Context, CompactRequest) (CompactResult, error)
}

type CompactRequest struct {
	SessionID             string
	ModelName             string
	ContextWindow         int
	SessionEventCount     int
	EstimatedTokens       int
	VisibleTranscriptRows int
	CompactRequests       int
}

type CompactResult struct {
	Compacted    bool
	BeforeTokens int
	AfterTokens  int
	Summary      string
}

type compactResultMsg struct {
	result             CompactResult
	err                error
	activeSession      sessions.Metadata
	sessionEvents      []sessions.Event
	transcript         []transcriptRow
	hasSessionSnapshot bool
	compactionUsage    qgruntime.Usage
	compactionModel    string
	hasCompactionUsage bool
}

func (m model) handleEffortCommand(args string) (model, string) {
	raw := strings.TrimSpace(args)
	normalized := strings.TrimSpace(strings.ToLower(canonicalEffortInput(raw)))
	if normalized == "" || normalized == "list" {
		return m, m.effortText()
	}
	if normalized == "auto" {
		m.reasoningEffort = ""
		m.requestedEffort = ""
		m = m.persistSessionModelSelection()
		return m, m.effortStatusCard("auto", i18n.T(i18n.KeyTUIEffortAutoNote))
	}

	requested := modelregistry.ReasoningEffort(normalized)
	if !modelregistry.ValidReasoningEffort(requested) {
		return m, m.effortStatusCard(m.effortDisplay(), i18n.T(i18n.KeyTUIEffortUnknownLevel, raw))
	}
	efforts := m.panelReasoningEfforts()
	if len(efforts) == 0 {
		return m, m.effortStatusCard("", i18n.T(i18n.KeyTUIEffortNoControls))
	}
	if !reasoningEffortAllowed(efforts, requested) {
		return m, m.effortStatusCard(m.effortDisplay(),
			i18n.T(i18n.KeyTUIEffortUnsupported, effortDisplayLabel(string(requested)), displayValue(m.displayModelID(m.modelName), i18n.T(i18n.KeyTUIEffortActiveModel))))
	}

	m.reasoningEffort = requested
	m.requestedEffort = ""
	m = m.persistSessionModelSelection()
	return m, m.effortStatusCard(string(requested), i18n.T(i18n.KeyTUIEffortSavedNote))
}

func (m model) discoveredModelsForActiveProvider() []providermodeldiscovery.Model {
	return m.liveModelsForProfile(m.providerProfile, m.providerName)
}

func (m model) effortStatusCard(value string, detail string) string {
	active := strings.TrimSpace(value)
	if active == "" {
		active = "auto"
	}
	fields := []commandField{
		{Key: i18n.T(i18n.KeyTUIEffortActiveLevelLabel), Value: effortDisplayLabel(active)},
		{Key: i18n.T(i18n.KeyTUIEffortModelLabel), Value: displayValue(m.displayModelID(m.modelName), i18n.T(i18n.KeyTUISessionNone))},
	}
	return renderCommandCardTranscript(commandCard{
		Title:   i18n.T(i18n.KeyTUIEffortTitle),
		Summary: []string{i18n.T(i18n.KeyTUIEffortActiveSummary, effortDisplayLabel(active))},
		Sections: []commandCardSection{{
			Title:  i18n.T(i18n.KeyTUISessionState),
			Fields: fields,
			Lines:  []string{detail},
		}},
	})
}

func (m model) effortText() string {
	efforts := m.panelReasoningEfforts()
	fields := []commandField{
		{Key: i18n.T(i18n.KeyTUIEffortLocalPreferenceLabel), Value: m.effortPreference()},
		{Key: "auto", Value: i18n.T(i18n.KeyTUIEffortAutoValue)},
		{Key: i18n.T(i18n.KeyTUIEffortActiveLevelLabel), Value: effortDisplayLabel(m.effortDisplay())},
		{Key: i18n.T(i18n.KeyTUIEffortModelLabel), Value: displayValue(m.displayModelID(m.modelName), i18n.T(i18n.KeyTUISessionNone))},
	}
	actions := []string{i18n.T(i18n.KeyTUIEffortActionUse), i18n.T(i18n.KeyTUIEffortActionClear)}
	if len(efforts) == 0 {
		fields = append(fields, commandField{Key: i18n.T(i18n.KeyTUIEffortAvailableLabel), Value: i18n.T(i18n.KeyTUIEffortAPINoLevels)})
		return renderCommandCardTranscript(commandCard{
			Title:    i18n.T(i18n.KeyTUIEffortTitle),
			Summary:  []string{i18n.T(i18n.KeyTUIEffortActiveSummary, effortDisplayLabel(m.effortDisplay())), i18n.T(i18n.KeyTUIEffortAPINoLevels)},
			Sections: []commandCardSection{{Title: i18n.T(i18n.KeyTUISessionState), Fields: fields}},
			Actions:  actions,
		})
	}
	fields = append(fields, commandField{Key: i18n.T(i18n.KeyTUIEffortAvailableLabel), Value: joinReasoningEffortLabels(efforts)})
	levelsSummary := i18n.T(i18n.KeyTUIEffortLevelsMany, len(efforts))
	if len(efforts) == 1 {
		levelsSummary = i18n.T(i18n.KeyTUIEffortLevelsOne)
	}
	return renderCommandCardTranscript(commandCard{
		Title:    i18n.T(i18n.KeyTUIEffortTitle),
		Summary:  []string{i18n.T(i18n.KeyTUIEffortActiveSummary, effortDisplayLabel(m.effortDisplay())), levelsSummary},
		Sections: []commandCardSection{{Title: i18n.T(i18n.KeyTUISessionState), Fields: fields}},
		Actions:  actions,
	})
}

func joinReasoningEffortLabels(efforts []modelregistry.ReasoningEffort) string {
	values := make([]string, 0, len(efforts))
	for _, effort := range efforts {
		values = append(values, effortDisplayLabel(string(effort)))
	}
	return strings.Join(values, ", ")
}

func (m model) effortModelID(id string) string {
	if !strings.EqualFold(strings.TrimSpace(id), "default") {
		return id
	}
	models := m.discoveredModelsForActiveProvider()
	for _, candidate := range []string{id, m.agentCurrentModelID()} {
		for _, live := range models {
			if strings.EqualFold(live.ID, candidate) && len(live.ReasoningEfforts) > 0 {
				return live.ID
			}
		}
	}
	for _, live := range models {
		if len(live.ReasoningEfforts) > 0 {
			return live.ID
		}
	}
	return id
}

func (m model) currentEffort() modelregistry.ReasoningEffort {
	if m.reasoningEffort == "" {
		return ""
	}
	_, effort := providermodeldiscovery.ResolveReasoningEffort(m.modelCatalog, m.providerProfile, m.effortModelID(m.modelName), m.discoveredModelsForActiveProvider(), m.reasoningEffort)
	if effort == modelregistry.ReasoningEffortNone {
		return ""
	}
	return effort
}

func (m model) effortSubstitutionNotice() string {
	current := m.currentEffort()
	if current == m.reasoningEffort {
		return ""
	}
	requested := effortDisplayLabel(string(m.reasoningEffort))
	if current == "" {
		return i18n.T(i18n.KeyTUIEffortSubstNoLevel, m.displayModelID(m.modelName), requested)
	}
	return i18n.T(i18n.KeyTUIEffortSubstUnsupported, requested, m.displayModelID(m.modelName), effortDisplayLabel(string(current)))
}

func (m model) announceEffortSubstitution() model {
	notice := m.effortSubstitutionNotice()
	if notice == m.effortNoticeShown {
		return m
	}
	m.effortNoticeShown = notice
	if notice != "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: notice})
	}
	return m
}

func (m model) reconcileEffortForModelSwitch(entryKnown bool) (model, bool) {
	if saved, ok := m.savedEffortPreference(); ok {
		m.reasoningEffort = saved
		return m, false
	}
	effort, known := providermodeldiscovery.EffortModel(m.modelCatalog, m.providerProfile, m.effortModelID(m.modelName), m.discoveredModelsForActiveProvider())
	efforts := effort.Offered()
	if (entryKnown || known) && m.reasoningEffort != "" && !reasoningEffortAllowed(efforts, m.reasoningEffort) {
		m.reasoningEffort = ""
		return m, true
	}
	return m, false
}

func (m model) effortDisplay() string {
	if current := m.currentEffort(); current != "" {
		return string(current)
	}
	return "auto"
}

func (m model) effortPreference() string {
	if m.reasoningEffort == "" {
		return "auto"
	}
	return string(m.reasoningEffort)
}

func (m model) cycleReasoningEffort() (model, tea.Cmd) {
	efforts := m.panelReasoningEfforts()
	if len(efforts) == 0 {
		return m, nil
	}
	m.requestedEffort = ""
	next := reasoningEffortIndex(efforts, m.currentEffort()) + 1
	if next == len(efforts) {
		m.reasoningEffort = ""
		m = m.persistSessionModelSelection()
		return m, nil
	}
	m.reasoningEffort = efforts[next]
	m = m.persistSessionModelSelection()
	return m, nil
}

func (m model) stepReasoningEffort(delta int) (model, tea.Cmd) {
	efforts := m.panelReasoningEfforts()
	if len(efforts) == 0 {
		return m, nil
	}
	m.requestedEffort = ""
	index := reasoningEffortIndex(efforts, m.currentEffort())
	if delta > 0 {
		if index+1 >= len(efforts) {
			return m, nil
		}
		m.reasoningEffort = efforts[index+1]
		return m, nil
	}
	if index <= 0 {
		if index == 0 {
			m.reasoningEffort = ""
		}
		return m, nil
	}
	m.reasoningEffort = efforts[index-1]
	return m, nil
}

func (m model) effortCommandDraft(input string, command parsedCommand) (parsedCommand, composerState, []composerPastePreview, bool) {
	if command.kind != commandEffort && command.kind != commandModel && command.kind != commandConfig {
		return command, composerState{}, nil, false
	}
	trimmed := strings.TrimLeftFunc(input, unicode.IsSpace)
	lead := utf8.RuneCountInString(input[:strings.Index(input, trimmed)])
	trimmedRunes := []rune(trimmed)
	firstEnd := len(trimmedRunes)
	for i, r := range trimmedRunes {
		if r == '\n' {
			firstEnd = i
			break
		}
	}
	hasNewline := firstEnd < len(trimmedRunes)
	firstLine := trimmedRunes[:firstEnd]
	rest := ""
	if hasNewline {
		rest = string(trimmedRunes[firstEnd+1:])
	}
	fields := strings.Fields(string(firstLine))
	if len(fields) == 0 {
		return command, composerState{}, nil, false
	}
	name := fields[0]
	afterName := firstLine[len([]rune(name)):]
	spaces := 0
	for spaces < len(afterName) && (afterName[spaces] == ' ' || afterName[spaces] == '\t') {
		spaces++
	}
	argRunes := afterName[spaces:]
	argStart := len([]rune(name)) + spaces
	arg := string(argRunes)
	offset := lead + len(firstLine) + 1
	remainder := rest
	switch command.kind {
	case commandEffort:
		if arg == "" || effortArgRecognized(arg) {
			if !hasNewline {
				return command, composerState{}, nil, false
			}
		} else if level, consumed, ok := splitEffortLevelWord(arg); ok {
			remStart := consumed
			for remStart < len(argRunes) && (argRunes[remStart] == ' ' || argRunes[remStart] == '\t') {
				remStart++
			}
			if remStart < len(argRunes) {
				remainder = string(argRunes[remStart:])
				if hasNewline {
					remainder += "\n" + rest
				}
				offset = lead + argStart + remStart
			} else if !hasNewline {
				return command, composerState{}, nil, false
			}
			arg = level
		} else {
			remainder = arg
			if hasNewline {
				remainder += "\n" + rest
			}
			offset = lead + argStart
			arg = ""
		}
	case commandConfig:
		lowerArg := strings.ToLower(arg)
		if arg == "" || lowerArg == "recaps on" || lowerArg == "recaps off" {
			if !hasNewline {
				return command, composerState{}, nil, false
			}
		} else if phrase, consumed, ok := splitConfigPhrase(lowerArg); ok {
			remStart := consumed
			for remStart < len(argRunes) && (argRunes[remStart] == ' ' || argRunes[remStart] == '\t') {
				remStart++
			}
			if remStart < len(argRunes) {
				remainder = string(argRunes[remStart:])
				if hasNewline {
					remainder += "\n" + rest
				}
				offset = lead + argStart + remStart
			} else if !hasNewline {
				return command, composerState{}, nil, false
			}
			arg = phrase
		} else {
			remainder = arg
			if hasNewline {
				remainder += "\n" + rest
			}
			offset = lead + argStart
			arg = ""
		}
	default:
		if !hasNewline {
			return command, composerState{}, nil, false
		}
	}
	if strings.TrimSpace(remainder) == "" {
		return command, composerState{}, nil, false
	}
	command.text = arg
	orig := m.currentComposerState()
	remainLen := utf8.RuneCountInString(remainder)
	state := composerState{text: remainder, cursor: clamp(orig.cursor-offset, 0, remainLen)}
	var previews []composerPastePreview
	for _, preview := range validComposerPastePreviews(orig, m.composerPastePreviews) {
		preview.start -= offset
		preview.end -= offset
		if preview.start < 0 {
			preview.start = 0
		}
		if preview.end > remainLen {
			preview.end = remainLen
		}
		if preview.start >= preview.end {
			continue
		}
		previews = append(previews, preview)
	}
	normalizeComposerPastePreviews(previews)
	return command, state, previews, true
}

func effortArgRecognized(arg string) bool {
	normalized := strings.TrimSpace(strings.ToLower(canonicalEffortInput(strings.TrimSpace(arg))))
	return normalized == "auto" || normalized == "list" || modelregistry.ValidReasoningEffort(modelregistry.ReasoningEffort(normalized))
}

func splitEffortLevelWord(arg string) (string, int, bool) {
	candidates := []string{"muito alto", "automático", "automatico", "persistente", "minimal", "persistent", "mínimo", "minimo", "máximo", "maximo", "medium", "médio", "medio", "baixo", "ultra", "xhigh", "alto", "auto", "list", "none", "high", "max", "low"}
	runes := []rune(arg)
	lower := []rune(strings.ToLower(arg))
	for _, candidate := range candidates {
		cand := []rune(candidate)
		if len(lower) <= len(cand) || len(runes) < len(cand) {
			continue
		}
		match := true
		for i, r := range cand {
			if lower[i] != r {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if next := lower[len(cand)]; next == ' ' || next == '\t' || next == '\n' {
			return string(runes[:len(cand)]), len(cand), true
		}
	}
	return "", 0, false
}

func splitConfigPhrase(lowerArg string) (string, int, bool) {
	runes := []rune(lowerArg)
	for _, candidate := range []string{"recaps on", "recaps off"} {
		cand := []rune(candidate)
		if len(runes) <= len(cand) {
			continue
		}
		match := true
		for i, r := range cand {
			if runes[i] != r {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if next := runes[len(cand)]; next == ' ' || next == '\t' || next == '\n' {
			return candidate, len(cand), true
		}
	}
	return "", 0, false
}

func reasoningEffortAllowed(efforts []modelregistry.ReasoningEffort, want modelregistry.ReasoningEffort) bool {
	for _, effort := range efforts {
		if effort == want {
			return true
		}
	}
	return false
}

func reasoningEffortIndex(efforts []modelregistry.ReasoningEffort, want modelregistry.ReasoningEffort) int {
	for index, effort := range efforts {
		if effort == want {
			return index
		}
	}
	return -1
}

func canonicalResponseStyleInput(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "equilibrado":
		return "balanced"
	case "conciso":
		return "concise"
	case "explicativo":
		return "explanatory"
	case "revisão", "revisao":
		return "review"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func responseStyleLabel(value string) string {
	switch value {
	case "balanced":
		return i18n.T(i18n.KeyTUIStyleLabelBalanced)
	case "concise":
		return i18n.T(i18n.KeyTUIStyleLabelConcise)
	case "explanatory":
		return i18n.T(i18n.KeyTUIStyleLabelExplanatory)
	case "review":
		return i18n.T(i18n.KeyTUIStyleLabelReview)
	default:
		return value
	}
}

func (m model) handleStyleCommand(args string) (model, string, error) {
	raw := strings.TrimSpace(args)
	arg := canonicalResponseStyleInput(raw)
	if arg == "" || arg == "list" {
		return m, m.styleText(), nil
	}
	if !responseStyleAllowed(arg) {
		return m, i18n.T(i18n.KeyTUIStyleUnknown, raw), nil
	}
	m.responseStyle = arg
	saveErr := m.saveResponseStyle()
	lines := []string{
		i18n.T(i18n.KeyTUIStyleTitle),
		i18n.T(i18n.KeyTUIStyleActiveLine, responseStyleLabel(m.responseStyle)),
	}
	switch {
	case saveErr != nil:
		lines = append(lines, i18n.T(i18n.KeyTUIStyleSaveFailedNote, saveErr.Error()))
	case strings.TrimSpace(m.userConfigPath) == "":
		lines = append(lines, i18n.T(i18n.KeyTUIStyleSessionOnlyNote))
	default:
		lines = append(lines, i18n.T(i18n.KeyTUIStyleSavedLine, responseStyleLabel(m.responseStyle)))
	}
	return m, strings.Join(lines, "\n"), saveErr
}

func (m model) styleAppliedNotice() string {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return i18n.T(i18n.KeyTUIStyleSessionOnlyLine, responseStyleLabel(m.responseStyle))
	}
	return i18n.T(i18n.KeyTUIStyleSavedLine, responseStyleLabel(m.responseStyle))
}

func (m model) saveResponseStyle() error {
	if strings.TrimSpace(m.userConfigPath) == "" {
		return nil
	}
	_, err := config.SetResponseStyle(m.userConfigPath, m.responseStyle)
	return err
}

func (m model) styleResultNotice(saveErr error) (string, transientNoticeTone) {
	if saveErr != nil {
		return i18n.T(i18n.KeyTUIStyleNotSavedLine, responseStyleLabel(m.responseStyle), shortErrorText(saveErr)), transientNoticeWarning
	}
	return m.styleAppliedNotice(), transientNoticeSuccess
}

func shortErrorText(err error) string {
	msg := strings.TrimSpace(err.Error())
	if i := strings.Index(msg, "\n"); i >= 0 {
		msg = strings.TrimSpace(msg[:i])
	}
	return msg
}

func (m model) styleText() string {
	return renderCommandOutput(commandOutput{
		Title:  i18n.T(i18n.KeyTUIStyleTitle),
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T(i18n.KeyTUISessionState),
			Lines: []string{
				i18n.T(i18n.KeyTUIStyleActiveLine, responseStyleLabel(m.responseStyle)),
				i18n.T(i18n.KeyTUIStyleAvailableLine),
			},
		}},
		Hints: []string{i18n.T(i18n.KeyTUIStyleHint)},
	})
}

func defaultedResponseStyle(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if responseStyleAllowed(value) {
		return value
	}
	return defaultResponseStyle
}

func (m model) handleSelfCorrectCommand(args string) (model, string) {
	args = strings.TrimSpace(strings.ToLower(args))
	switch args {
	case "", "status":
		return m, m.selfCorrectText()
	case "on", "tests", "full":
		m.selfCorrectTests = true
	case "off", "lsp":
		m.selfCorrectTests = false
	default:
		return m, i18n.T("tui.notice.selfCorrect.usage")
	}
	return m, m.selfCorrectText()
}

func (m model) selfCorrectText() string {
	depth := i18n.T("tui.notice.selfCorrect.depthLSP")
	hint := i18n.T("tui.notice.selfCorrect.hintDefault")
	if m.megaBrain {
		depth = i18n.T("tui.notice.selfCorrect.depthMegaBrain")
		hint = i18n.T("tui.notice.selfCorrect.hintMegaBrain")
	} else if m.selfCorrectTests {
		depth = i18n.T("tui.notice.selfCorrect.depthTests")
	}
	return renderCommandOutput(commandOutput{
		Title:  i18n.T("tui.notice.selfCorrect.title"),
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T("tui.notice.selfCorrect.sectionState"),
			Lines: []string{
				i18n.T("tui.notice.selfCorrect.verificationLine", depth),
				i18n.T("tui.notice.selfCorrect.autoFixLine"),
			},
		}},
		Hints: []string{hint},
	})
}

func (m model) handleMegaBrainCommand(args string) (model, string) {
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "", "on":
		m.megaBrain = true
	case "off":
		m.megaBrain = false
	case "status":
	default:
		return m, i18n.T(i18n.KeyTUISessionMegaUsage)
	}
	if m.megaBrain {
		return m, i18n.T(i18n.KeyTUISessionMegaOn)
	}
	return m, i18n.T(i18n.KeyTUISessionMegaOff)
}

func responseStyleAllowed(value string) bool {
	for _, style := range responseStyles {
		if value == style {
			return true
		}
	}
	return false
}

func (m model) handleCompactCommand(args string) (model, string, string, tea.Cmd) {
	args = strings.TrimSpace(strings.ToLower(args))
	if args == "status" {
		text, cardState := m.compactText(false)
		return m, text, cardState, nil
	}
	if args != "" && args != "now" {
		return m, i18n.T("tui.notice.compact.usage"), "", nil
	}
	if m.compactInFlight {
		text, cardState := m.compactText(true)
		return m, text, cardState, nil
	}
	m.compactRequests++
	m.lastCompactError = ""
	m.lastCompactResult = nil
	if m.sessionCompactor == nil && !m.hasSessionBackedCompactor() {
		text, cardState := m.compactText(true)
		return m, text, cardState, nil
	}
	m.compactInFlight = true
	m.compactFrame = 0
	text, cardState := m.compactText(true)
	return m, text, cardState, tea.Batch(m.runCompact(), m.spinner.Tick)
}

func (m model) runCompact() tea.Cmd {
	request := m.compactRequest()
	if m.sessionCompactor != nil {
		compactor := m.sessionCompactor
		ctx := m.ctx
		return func() tea.Msg {
			result, err := compactor.CompactSession(ctx, request)
			return compactResultMsg{result: result, err: err}
		}
	}
	return func() tea.Msg {
		next, result, summaryUsage, err := m.compactActiveSession()
		if err != nil {
			return compactResultMsg{err: err}
		}
		msg := compactResultMsg{
			result:             result,
			activeSession:      next.activeSession,
			sessionEvents:      append([]sessions.Event{}, next.sessionEvents...),
			transcript:         append([]transcriptRow{}, next.transcript...),
			hasSessionSnapshot: true,
		}
		if summaryUsage.TotalTokens() > 0 {
			msg.compactionUsage = summaryUsage
			msg.compactionModel = request.ModelName
			msg.hasCompactionUsage = true
		}
		return msg
	}
}

func (m model) handleRewindCommand(args string) (model, string) {
	if m.sessionStore == nil || m.activeSession.SessionID == "" {
		return m, i18n.T("tui.notice.rewind.noSession")
	}
	if m.pending {
		return m, i18n.T("tui.notice.rewind.busy")
	}
	if m.compactInFlight {
		return m, i18n.T(i18n.KeyTUISessionRewindCompacting)
	}
	if len(m.flushRunIDs) > 0 {
		return m, i18n.T("tui.notice.rewind.flushing")
	}
	arg := strings.TrimSpace(strings.ToLower(args))
	target, err := m.resolveRewindTarget(arg)
	if err != nil {
		return m, i18n.T("tui.notice.rewind.errorPrefix", err.Error())
	}
	report, err := m.sessionStore.ApplyRewind(m.activeSession.SessionID, m.cwd, target)
	if err != nil {
		return m, i18n.T("tui.notice.rewind.errorPrefix", err.Error())
	}
	m.continuation = turnContinuation{}
	if m.sessionStore != nil && m.activeSession.SessionID != "" {
		_ = m.sessionStore.InvalidateContinuation(m.activeSession.SessionID)
	}

	if meta, getErr := m.sessionStore.Get(m.activeSession.SessionID); getErr == nil {
		m.activeSession = *meta
	}
	events, readErr := m.sessionStore.ReadEvents(m.activeSession.SessionID)
	if readErr != nil {
		m.sessionEvents = nil
		return m, i18n.T("tui.notice.rewind.reloadFailed", target, readErr.Error())
	}
	m.sessionEvents = append([]sessions.Event{}, events...)
	m = m.rewriteSnapshotFromEvents()
	rows := initialTranscript()
	rows = appendTranscriptRowsDedup(rows, transcriptRowsFromSessionEvents(events))
	rows = withMediaImageRows(rows, m.cwd)
	m.transcript = rows
	m.resetFlushFrontier(i18n.T("tui.notice.rewind.frontier"))

	summary := i18n.T("tui.notice.rewind.summary", target, report.FilesRestored, report.FilesDeleted, len(report.Skipped))
	if len(report.Skipped) > 0 {
		summary += i18n.T("tui.notice.rewind.skippedSuffix", strings.Join(report.Skipped, ", "))
	}
	return m, summary
}

func (m model) resolveRewindTarget(arg string) (int, error) {
	events, err := m.sessionStore.ReadEvents(m.activeSession.SessionID)
	if err != nil {
		return 0, err
	}
	if arg == "" || arg == "latest" {
		lastCheckpoint := 0
		for _, ev := range events {
			if ev.Type == sessions.EventSessionCheckpoint && ev.Sequence > lastCheckpoint {
				lastCheckpoint = ev.Sequence
			}
		}
		if lastCheckpoint == 0 {
			return 0, fmt.Errorf("%s", i18n.T("tui.notice.rewind.noCheckpoints"))
		}
		return lastCheckpoint - 1, nil
	}
	seq, err := strconv.Atoi(arg)
	if err != nil || seq < 0 {
		return 0, fmt.Errorf("%s", i18n.T("tui.notice.rewind.usage"))
	}
	return seq, nil
}

func (m model) compactText(requested bool) (string, string) {
	if m.compactInFlight {
		return m.compactRunningText(), compactCardStateRunning
	}
	if requested && m.lastCompactResult != nil {
		return compactCompleteText(*m.lastCompactResult), compactCardStateComplete
	}
	status := commandStatusInfo
	if requested {
		status = commandStatusWarning
		if m.lastCompactResult != nil {
			status = commandStatusOK
		}
		if m.lastCompactError != "" {
			status = commandStatusBlocked
		}
	}
	request := m.compactRequest()
	sections := []commandSection{
		{
			Title: i18n.T("tui.notice.compact.sectionState"),
			Lines: []string{
				i18n.T("tui.notice.modelSwitch.compactionLine", contextCompactionStatus(m.compactionStatus())),
				i18n.T("tui.notice.compact.requestedLine", boolText(m.compactRequests > 0)),
				i18n.T("tui.notice.compact.modelLine", displayValue(request.ModelName, i18n.T("tui.final.modelView.none"))),
				i18n.T("tui.notice.compact.contextWindowLine", compactContextWindowText(request.ContextWindow)),
				i18n.T("tui.notice.compact.autoCompactionLine", m.autoCompactSummary()),
				i18n.T("tui.notice.compact.estimatedTranscript", request.EstimatedTokens),
				i18n.T("tui.notice.compact.visibleRows", request.VisibleTranscriptRows),
				m.compactabilityText(request),
			},
		},
	}
	if m.lastCompactResult != nil {
		sections = append(sections, commandSection{
			Title: i18n.T("tui.notice.compact.sectionResult"),
			Lines: compactResultLines(*m.lastCompactResult),
		})
	} else if m.lastCompactError != "" {
		sections = append(sections, commandSection{
			Title: i18n.T("tui.notice.compact.sectionResult"),
			Lines: []string{
				i18n.T("tui.notice.compact.compactedLine", boolText(false)),
				i18n.T("tui.notice.compact.errorLine", m.lastCompactError),
			},
		})
	} else if requested && m.sessionCompactor == nil {
		sections = append(sections, commandSection{
			Title: i18n.T("tui.notice.compact.sectionResult"),
			Lines: []string{
				i18n.T("tui.notice.compact.compactedLine", boolText(false)),
				i18n.T("tui.notice.compact.reasonUnavailable"),
			},
		})
	}
	return renderCommandOutput(commandOutput{
		Title:    i18n.T("tui.notice.compact.title"),
		Status:   status,
		Sections: sections,
		Hints:    []string{i18n.T("tui.notice.compact.hint")},
	}), ""
}

func (m model) compactRunningText() string {
	return strings.Join([]string{
		i18n.T("tui.notice.compact.runningTitle"),
		i18n.T("tui.notice.compact.runningBody"),
		m.compactAnimationLine(),
	}, "\n")
}

func compactCompleteText(result CompactResult) string {
	lines := []string{
		i18n.T("tui.notice.compact.completeTitle"),
		i18n.T("tui.notice.compact.completeSaved"),
		i18n.T("tui.notice.compact.completeReady"),
	}
	if result.Compacted && result.BeforeTokens > 0 && result.AfterTokens > 0 && result.AfterTokens < result.BeforeTokens {
		lines = append(lines, i18n.T("tui.notice.compact.completeReduced", formatContextWindow(result.BeforeTokens-result.AfterTokens)))
	}
	return strings.Join(lines, "\n")
}

func (m model) compactionStatus() string {
	if m.compactInFlight {
		return "compacting context"
	}
	if m.lastCompactResult != nil {
		if m.lastCompactResult.Compacted {
			return "compacted manually"
		}
		return "manual compactor completed without changes"
	}
	if m.lastCompactError != "" {
		return "manual compaction failed"
	}
	if m.compactRequests > 0 {
		return "requested, awaiting manual compactor"
	}
	return "not compacted"
}

func (m model) compactRequest() CompactRequest {
	return CompactRequest{
		SessionID:             strings.TrimSpace(m.activeSession.SessionID),
		ModelName:             strings.TrimSpace(m.modelName),
		ContextWindow:         m.modelContextWindow(m.modelName),
		SessionEventCount:     len(m.sessionEvents),
		EstimatedTokens:       estimateTranscriptTokens(m.transcript),
		VisibleTranscriptRows: len(m.transcript),
		CompactRequests:       m.compactRequests,
	}
}

func (m model) compactabilityText(request CompactRequest) string {
	if m.sessionCompactor == nil && !m.hasSessionBackedCompactor() {
		return i18n.T("tui.notice.compact.ableUnavailable")
	}
	if m.sessionCompactor == nil && request.SessionEventCount <= tuiCompactionPreserveLast {
		return i18n.T("tui.notice.compact.ableNotEnough")
	}
	if request.ContextWindow <= 0 {
		return i18n.T("tui.notice.compact.ableUnknownWindow")
	}
	if request.EstimatedTokens <= 0 {
		return i18n.T("tui.notice.compact.ableEmpty")
	}
	return i18n.T("tui.notice.compact.ableYes")
}

func (m model) hasSessionBackedCompactor() bool {
	return m.sessionStore != nil && strings.TrimSpace(m.activeSession.SessionID) != ""
}

func (m model) compactActiveSession() (model, CompactResult, qgruntime.Usage, error) {
	if m.sessionStore == nil || strings.TrimSpace(m.activeSession.SessionID) == "" {
		return m, CompactResult{}, qgruntime.Usage{}, fmt.Errorf("%s", i18n.T("tui.notice.compact.noActiveSession"))
	}
	beforeEvents := append([]sessions.Event{}, m.sessionEvents...)
	beforeTokens := estimateTranscriptTokens(m.transcript)
	plan, err := m.sessionStore.PlanCompaction(m.activeSession.SessionID, sessions.CompactionOptions{
		PreserveLast: tuiCompactionPreserveLast,
		SkipPrompt:   true,
	})
	if err != nil {
		return m, CompactResult{}, qgruntime.Usage{}, err
	}
	if plan.CompactableCount == 0 {
		return m, CompactResult{
			Compacted:    false,
			BeforeTokens: beforeTokens,
			AfterTokens:  beforeTokens,
			Summary:      i18n.T("tui.notice.compact.notEnoughHistory"),
		}, qgruntime.Usage{}, nil
	}

	rawEvents, err := m.sessionStore.ReadEvents(m.activeSession.SessionID)
	if err != nil {
		return m, CompactResult{}, qgruntime.Usage{}, fmt.Errorf("read session events for compaction: %w", err)
	}
	compactableEvents, err := sessionEventsForRefs(rawEvents, plan.CompactableEvents)
	if err != nil {
		return m, CompactResult{}, qgruntime.Usage{}, err
	}
	summaryResult, summaryUsage, err := m.summarizeCompactionPlan(plan, sessions.CompactionMessages(compactableEvents))
	if err != nil {
		return m, CompactResult{}, qgruntime.Usage{}, err
	}
	plan.PromptChars = len(agent.CompactionSummaryInstructions) + summaryResult.ProjectedChars
	plan.Truncated = summaryResult.Truncated
	if _, err := m.sessionStore.RecordCompaction(m.activeSession.SessionID, sessions.RecordCompactionInput{
		Plan:    plan,
		Summary: summaryResult.SummaryText,
	}); err != nil {
		return m, CompactResult{}, qgruntime.Usage{}, err
	}
	if meta, err := m.sessionStore.Get(m.activeSession.SessionID); err == nil && meta != nil {
		m.activeSession = *meta
	}
	events, err := m.sessionStore.ReadRehydratedEvents(m.activeSession.SessionID)
	if err != nil {
		m.sessionEvents = nil
		return m, CompactResult{}, qgruntime.Usage{}, fmt.Errorf("reload compacted session: %w", err)
	}
	m.sessionEvents = append([]sessions.Event{}, events...)
	rows := initialTranscript()
	rows = appendTranscriptRowsDedup(rows, transcriptRowsFromSessionEvents(events))
	rows = withMediaImageRows(rows, m.cwd)
	m.transcript = rows
	m.resetFlushFrontier(i18n.T(i18n.KeyTUISessionMarkerCompacted))

	return m, CompactResult{
		Compacted:    len(events) < len(beforeEvents)+1,
		BeforeTokens: beforeTokens,
		AfterTokens:  estimateTranscriptTokens(m.transcript),
		Summary:      summaryResult.SummaryText,
	}, summaryUsage, nil
}

func sessionEventsForRefs(events []sessions.Event, refs []sessions.EventRef) ([]sessions.Event, error) {
	byID := make(map[string]sessions.Event, len(events))
	for _, event := range events {
		byID[event.ID] = event
	}
	selected := make([]sessions.Event, 0, len(refs))
	for _, ref := range refs {
		event, ok := byID[ref.ID]
		if !ok || event.Sequence != ref.Sequence || event.Type != ref.Type {
			return nil, fmt.Errorf("%s", i18n.T("tui.notice.compact.sessionChanged"))
		}
		selected = append(selected, event)
	}
	return selected, nil
}

func (m model) summarizeCompactionPlan(plan sessions.CompactionPlan, messages []qgruntime.Message) (agent.CompactionSummaryResult, qgruntime.Usage, error) {
	var promptChars int
	var summaryUsage qgruntime.Usage
	result, err := agent.SummarizeCompactionMessages(messages, func(projected []qgruntime.Message) (string, error) {
		if m.provider == nil {
			return deterministicCompactionSummary(plan), nil
		}
		requestMessages := agent.CompactionSummaryRequestMessages(projected)
		promptChars = compactionRequestChars(requestMessages)
		stream, streamErr := m.provider.StreamCompletion(m.ctx, qgruntime.CompletionRequest{
			Messages: requestMessages,
		})
		if streamErr != nil {
			return "", fmt.Errorf("summarize compacted session: %w", streamErr)
		}
		collected := qgruntime.CollectStream(m.ctx, stream)
		if collected.Error != "" {
			return "", fmt.Errorf("summarize compacted session: %s", collected.Error)
		}
		summaryUsage = collected.Usage
		summaryUsage.Summarizer = true
		result := strings.TrimSpace(collected.Text)
		if result == "" {
			return "", fmt.Errorf("summarize compacted session: empty summary")
		}
		return result, nil
	})
	if err != nil {
		return result, qgruntime.Usage{}, err
	}
	if promptChars > 0 {
		result.ProjectedChars = promptChars - len(agent.CompactionSummaryInstructions)
	}
	return result, summaryUsage, nil
}

func compactionRequestChars(messages []qgruntime.Message) int {
	total := 0
	for _, message := range messages {
		total += len(message.Content)
		for _, call := range message.ToolCalls {
			total += len(call.Name) + len(call.Arguments)
		}
	}
	return total
}

func deterministicCompactionSummary(plan sessions.CompactionPlan) string {
	lines := []string{
		fmt.Sprintf("Compacted earlier session context: %d event(s) summarized, %d recent event(s) preserved.", plan.CompactableCount, plan.PreservedCount),
	}
	if len(plan.CompactableEvents) > 0 {
		first := plan.CompactableEvents[0]
		last := plan.CompactableEvents[len(plan.CompactableEvents)-1]
		lines = append(lines, fmt.Sprintf("Compacted range: #%d %s through #%d %s.", first.Sequence, first.Type, last.Sequence, last.Type))
	}
	if len(plan.PreservedEvents) > 0 {
		first := plan.PreservedEvents[0]
		last := plan.PreservedEvents[len(plan.PreservedEvents)-1]
		lines = append(lines, fmt.Sprintf("Preserved recent range: #%d %s through #%d %s.", first.Sequence, first.Type, last.Sequence, last.Type))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func compactContextWindowText(window int) string {
	if window <= 0 {
		return i18n.T("tui.notice.doctor.unknown")
	}
	return formatContextWindow(window) + " tokens"
}

func estimateTranscriptTokens(rows []transcriptRow) int {
	total := 0
	for _, row := range rows {
		text := row.text + "\n" + row.detail + "\n" + row.tool + "\n" + row.arg
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		total += agent.ApproxTextTokens(text) + 4
	}
	return total
}

func compactResultLines(result CompactResult) []string {
	lines := []string{
		i18n.T("tui.notice.compact.compactedLine", boolText(result.Compacted)),
	}
	if result.BeforeTokens > 0 {
		lines = append(lines, i18n.T("tui.notice.compact.beforeTokens", result.BeforeTokens))
	}
	if result.AfterTokens > 0 {
		lines = append(lines, i18n.T("tui.notice.compact.afterTokens", result.AfterTokens))
	}
	if summary := strings.TrimSpace(result.Summary); summary != "" {
		lines = append(lines, i18n.T("tui.notice.compact.summaryLine", summary))
	}
	return lines
}

func (m model) compactAnimationLine() string {
	frame := compactFrames[m.compactFrame%len(compactFrames)]
	return i18n.T("tui.notice.compact.runningAnim", frame)
}

func (m model) setCompactStatusRow(text string, cardState string) model {
	row := transcriptRow{kind: rowSystem, id: compactStatusRowID, detail: cardState, text: text}
	for i := len(m.transcript) - 1; i >= 0; i-- {
		if m.transcript[i].id == compactStatusRowID {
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

func (m model) recordCompactionUsage(modelID string, event qgruntime.Usage) (model, bool) {
	callModelID := strings.TrimSpace(event.ModelID)
	if callModelID == "" {
		callModelID = strings.TrimSpace(modelID)
	}
	if callModelID == "" {
		callModelID = strings.TrimSpace(m.modelName)
	}
	if callModelID == "" {
		return m, false
	}
	event.Summarizer = true
	var info qgaccount.ModelInfo
	if found := m.apiModel(callModelID); found != nil {
		info = *found
	}
	receipt := callUsageRow(0, m.compactRequests, callModelID, event, info)
	m.transcript = appendTranscriptRow(m.transcript, receipt)
	m, usageRows := m.recordUsageEvent(callModelID, event, receipt)
	for _, row := range usageRows {
		m.transcript = appendTranscriptRow(m.transcript, row)
	}
	payload := usage.EventUsagePayload(event)
	payload["model"] = callModelID
	payload["summarizer"] = true
	payload["call_id"] = receipt.id
	payload["call_label"] = receipt.text
	payload["call_tokens"] = receipt.meta["tokens"]
	payload["cost_exact"] = receipt.meta["amount"]
	payload["cost_currency"] = receipt.meta["currency"]
	payload["call_elapsed_ns"] = event.Elapsed.Nanoseconds()
	var err error
	m, err = m.appendSessionEvent(sessions.EventUsage, payload)
	if err != nil {
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: i18n.T(i18n.KeyTUISessionWriteFailed, err.Error())})
	}
	var goalChanged bool
	if normalized, _, normErr := usage.Normalize(event); normErr == nil && normalized.TotalTokens > 0 {
		m, goalChanged = m.accountGoalTokens(normalized.TotalTokens)
	}
	return m, goalChanged
}

func (m model) recordUsageEvent(modelID string, event qgruntime.Usage, receipt transcriptRow) (model, []transcriptRow) {
	if m.usageTracker == nil || strings.TrimSpace(modelID) == "" {
		return m, nil
	}
	normalized, runtimeUsage, err := usage.Normalize(event)
	if err != nil {
		return m, []transcriptRow{{kind: rowError, text: i18n.T("tui.notice.compact.usageError", err.Error())}}
	}
	if receipt.meta != nil && receipt.meta["agent"] == "1" {
		normalized.IsAgent = true
	}
	if event.ModelID != "" {
		modelID = event.ModelID
	}
	m.summarizerRecordedLast = event.Summarizer
	if !event.Summarizer {
		m.lastUsage = normalized
		if receipt.meta == nil {
			receipt.meta = map[string]string{"model": modelID}
		}
		if _, ok := receipt.meta["model"]; !ok {
			receipt.meta["model"] = modelID
		}
		m.lastUsageReceipt = receipt
		m.lastUsageSeen = true
		m.meterLive = true
		m.postCompactTokens = 0
		m.hasPostCompactTokens = false
	}
	callsBefore := len(m.cacheCalls)
	if !event.Summarizer {
		m = m.trackCacheUsage(normalized, receipt, callsBefore)
	}
	if record, err := m.usageTracker.Record(usage.RecordInput{
		ModelID: modelID,
		Usage:   runtimeUsage,
		Source:  "tui",
	}); err != nil {
		if isUnpricedUsageError(err) {
			m.unpricedRequests++
			m.unpricedTokens += normalized.TotalTokens
			return m, nil
		}
		return m, []transcriptRow{{kind: rowError, text: i18n.T("tui.notice.compact.usageError", err.Error())}}
	} else if record.Cost.Currency == "" {
		m.unpricedRequests++
		m.unpricedTokens += normalized.TotalTokens
		return m, nil
	}
	return m, nil
}

func compactedContextTokens(messages []qgruntime.Message, events []sessions.Event, fallback int) int {
	if len(messages) > 0 {
		if n := agent.MeasureContext(messages, nil, 0).MessageTokens; n > 0 {
			return n
		}
	}
	if len(events) > 0 {
		rebuilt := sessions.RepairOrphanToolCalls(sessions.ReconstructContinuationMessages(events))
		if n := agent.MeasureContext(rebuilt, nil, 0).MessageTokens; n > 0 {
			return n
		}
	}
	if fallback > 0 {
		return fallback
	}
	return 0
}

func (m model) contextFootprintTokens() int {
	if m.hasPostCompactTokens {
		return m.postCompactTokens
	}
	if m.lastUsageSeen && m.lastUsage.TotalTokens > 0 {
		return m.lastUsage.TotalTokens
	}
	return 0
}

func (m model) latestUsageTokens(summary usage.Summary) int {
	if m.hasPostCompactTokens && m.postCompactTokens > 0 {
		return m.postCompactTokens
	}
	if m.lastUsageSeen && m.lastUsage.TotalTokens > 0 {
		return m.lastUsage.TotalTokens
	}
	if !m.summarizerRecordedLast && summary.LastRecord != nil && summary.LastRecord.Usage.TotalTokens > 0 {
		return summary.LastRecord.Usage.TotalTokens
	}
	if !m.hasPostCompactTokens && !m.summarizerRecordedLast {
		return m.unpricedTokens
	}
	return 0
}

func isUnpricedUsageError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"unknown qg model",
		"missing model input pricing rate",
		"missing model output pricing rate",
		"invalid model cached input pricing rate",
		"no model cost tier covers",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func (m model) usageSummaryText() string {
	if m.usageTracker == nil {
		return i18n.T(i18n.KeyTUISessionUsageUnavailable)
	}
	summary := m.usageTracker.Summary()
	if summary.RecordCount == 0 && m.unpricedRequests == 0 {
		return i18n.T(i18n.KeyTUISessionUsageNoneYet)
	}
	if summary.RecordCount == 0 {
		return formatUnpricedUsage(m.unpricedRequests, m.unpricedTokens)
	}
	if m.unpricedRequests == 0 {
		return usage.FormatSummary(summary)
	}
	return usage.FormatSummary(summary) + "; " + formatUnpricedUsage(m.unpricedRequests, m.unpricedTokens)
}

func (m model) cacheEfficiencyText() string {
	if m.usageTracker == nil {
		return i18n.T(i18n.KeyTUISessionUsageUnavailable)
	}
	summary := m.usageTracker.Summary()
	if summary.InputTokens <= 0 {
		return "n/a"
	}
	text := usage.FormatCacheEfficiency(summary)
	if summary.RecordCount > 5 && summary.CacheHitRate() < 0.5 {
		text += i18n.T(i18n.KeyTUISessionCacheLowSuffix)
	}
	return text
}

func formatUnpricedUsage(requests int, tokens int) string {
	if requests == 1 {
		return i18n.T(i18n.KeyTUISessionUnpricedOne, requests, tokens)
	}
	return i18n.T(i18n.KeyTUISessionUnpricedMany, requests, tokens)
}
