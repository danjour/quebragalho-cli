package tui

import (
	"context"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func characterizePickerKind(kind pickerKind) string {
	switch kind {
	case pickerModel:
		return "model"
	case pickerEffort:
		return "effort"
	case pickerSession:
		return "session"
	case pickerTheme:
		return "theme"
	case pickerSkill:
		return "skill"
	case pickerSTTModel:
		return "stt-model"
	case pickerSTTDownload:
		return "stt-download"
	case pickerUsage:
		return "usage"
	case pickerConfig:
		return "config"
	case pickerStyle:
		return "style"
	default:
		return "unknown-" + strconv.Itoa(int(kind))
	}
}

func characterizeLastTranscriptRows(m model, count int) string {
	rows := make([]transcriptRow, 0, count)
	for index := len(m.transcript) - 1; index >= 0 && len(rows) < count; index-- {
		if m.transcript[index].kind == rowWelcome {
			continue
		}
		rows = append([]transcriptRow{m.transcript[index]}, rows...)
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, characterizeRowKind(row.kind)+":"+characterizationCompact(row.text))
	}
	return strings.Join(parts, ";")
}

func characterizeSlashOutcome(log *characterizationLog, label string, m model, cmd tea.Cmd, execute bool) {
	picker := "<nil>"
	if m.picker != nil {
		picker = characterizePickerKind(m.picker.kind) + ":" + strconv.Itoa(len(m.picker.items))
	}
	log.add("slash %s picker=%s mcp_manager=%t btw_active=%t session_kind=%s exiting=%t compact_in_flight=%t compact_requests=%d pending=%t cmd=%t rows=[%s]",
		label, picker, m.mcpManager != nil, m.btw.active, m.activeSession.SessionKind, m.exiting, m.compactInFlight, m.compactRequests, m.pending, cmd != nil, characterizeLastTranscriptRows(m, 2))
	if cmd != nil && execute {
		msg := cmd()
		log.add("slash %s command-message type=%T", label, msg)
	}
}

func TestTUISlashCommandCharacterization(t *testing.T) {
	log := newCharacterizationLog(t)
	run := func(label string, input string, configure func(*model), execute bool) {
		h := newTUIRunCharacterization(t, nil, nil, configure)
		updated, cmd := h.model.dispatchCommand(parseCommand(input))
		m, ok := updated.(model)
		if !ok {
			t.Fatalf("%s model type = %T", input, updated)
		}
		characterizeSlashOutcome(log, label, m, cmd, execute)
	}
	run("/model", "/model", func(m *model) {
		m.providerProfile = config.ProviderProfile{CatalogID: "qg"}
		m.providerName = "qg"
		m.modelName = "muse-spark-1.3-contributor"
		m.modelPickerLiveByProvider = map[string][]providermodeldiscovery.Model{"qg": {{ID: m.modelName, Source: "live", APIModel: &qgaccount.ModelInfo{ID: m.modelName}}}}
	}, false)
	run("/mcp", "/mcp", nil, false)
	run("/compact", "/compact", func(m *model) {
		m.sessionCompactor = compactSessionFunc(func(context.Context, CompactRequest) (CompactResult, error) {
			return CompactResult{Compacted: true, BeforeTokens: 10, AfterTokens: 4, Summary: "small"}, nil
		})
	}, false)
	run("/btw", "/btw", nil, false)
	run("/exit", "/exit", nil, true)
	assertCharacterizationGolden(t, "slash-commands", log)
}
