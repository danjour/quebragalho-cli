package tui

import (
	"fmt"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediajobs"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

type videoJobEventMsg struct {
	event mediajobs.Event
}

type videoNoteBox struct {
	mu    sync.Mutex
	notes []string
}

func newVideoNoteBox() *videoNoteBox {
	return &videoNoteBox{}
}

func (b *videoNoteBox) push(note string) {
	if b == nil || strings.TrimSpace(note) == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.notes = append(b.notes, strings.TrimSpace(note))
}

func (b *videoNoteBox) drain() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.notes) == 0 {
		return nil
	}
	out := b.notes
	b.notes = nil
	return out
}

func (m model) activeVideoJobs() []mediajobs.Snapshot {
	if m.videoJobs == nil {
		return nil
	}
	return m.videoJobs.Active()
}

func (m model) videoJobsActive() bool {
	return len(m.activeVideoJobs()) > 0
}

func (m model) videoJobsLine(width int) string {
	active := m.activeVideoJobs()
	if len(active) == 0 {
		return ""
	}
	var line string
	if len(active) == 1 {
		name := active[0].Display
		if strings.TrimSpace(name) == "" {
			name = active[0].Model
		}
		line = i18n.T(i18n.TUIVideoJobLineOne, active[0].Progress, name)
		if active[0].Status == "downloading" {
			line = i18n.T(i18n.TUIVideoJobLineDownloading, name)
		}
	} else {
		peak := 0
		for _, job := range active {
			if job.Progress > peak {
				peak = job.Progress
			}
		}
		line = i18n.T(i18n.TUIVideoJobLineMany, len(active), peak)
	}
	return fitStyledLine(line, width)
}

func (m model) handleVideoJobEvent(event mediajobs.Event) (model, tea.Cmd) {
	switch event.Kind {
	case mediajobs.EventProgress, mediajobs.EventCreated:
		if event.Kind == mediajobs.EventCreated {
			m.transcript = appendTranscriptRow(m.transcript, transcriptRow{
				kind: rowSystem,
				text: i18n.T(i18n.TUIVideoGenerating, videoEventModel(event), event.JobID),
			})
			m = m.persistVideoMilestone(fmt.Sprintf("Gerando vídeo com %s (job %s).", videoEventModelPT(event), event.JobID))
		}
		return m, nil
	case mediajobs.EventCompleted:
		caption := videoCompletionCaption(event)
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, text: caption})
		m = m.persistVideoMilestone(videoCompletionCaptionPT(event))
		m.videoNotes.push(fmt.Sprintf("O vídeo terminou e foi salvo em %s (job %s). Mostre o caminho ao usuário.", event.Path, event.JobID))
		return m, nil
	case mediajobs.EventFailed:
		text := i18n.T(i18n.TUIVideoFailed, event.JobID, strings.TrimSpace(event.Message))
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowError, text: text})
		m = m.persistVideoMilestone(fmt.Sprintf("Vídeo falhou (job %s): %s", event.JobID, strings.TrimSpace(event.Message)))
		m.videoNotes.push(fmt.Sprintf("O vídeo (job %s) falhou: %s Avise o usuário.", event.JobID, strings.TrimSpace(event.Message)))
		return m, nil
	case mediajobs.EventCancelled:
		text := i18n.T(i18n.TUIVideoCanceled, event.JobID)
		m.transcript = appendTranscriptRow(m.transcript, transcriptRow{kind: rowSystem, text: text})
		m = m.persistVideoMilestone(fmt.Sprintf("Vídeo cancelado (job %s); a reserva foi devolvida.", event.JobID))
		return m, nil
	default:
		return m, nil
	}
}

func (m model) persistVideoMilestone(text string) model {
	if strings.TrimSpace(text) == "" {
		return m
	}
	next, err := m.appendSessionEvent(sessions.EventMessage, map[string]any{"role": "system", "content": text})
	if err != nil {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendError, text: i18n.T(i18n.TUIVideoSessionSaveError, err)})
		return m
	}
	return next
}

func videoCancelReportText(report mediajobs.CancelReport) string {
	var parts []string
	if len(report.Cancelled) > 0 {
		parts = append(parts, i18n.T(i18n.TUIVideoReportCanceled, len(report.Cancelled)))
	}
	if len(report.Downloading) > 0 {
		parts = append(parts, i18n.T(i18n.TUIVideoReportDownloading, len(report.Downloading), strings.Join(report.Downloading, ", ")))
	}
	for _, failure := range report.Failed {
		parts = append(parts, i18n.T(i18n.TUIVideoReportCancelFailed, failure.JobID, strings.TrimSpace(failure.Err.Error())))
	}
	if len(parts) == 0 {
		return i18n.T(i18n.TUIVideoReportNone)
	}
	return strings.Join(parts, " ")
}

func videoQuitWarning(report mediajobs.CancelReport) string {
	var parts []string
	if len(report.Downloading) > 0 {
		parts = append(parts, i18n.T(i18n.TUIVideoQuitCharged, strings.Join(report.Downloading, ", ")))
	}
	for _, failure := range report.Failed {
		parts = append(parts, i18n.T(i18n.TUIVideoQuitCancelFailed, failure.JobID, strings.TrimSpace(failure.Err.Error())))
	}
	return strings.Join(parts, " ")
}

func videoCompletionCaption(event mediajobs.Event) string {
	path := strings.ReplaceAll(strings.TrimSpace(event.Path), "\n", " ")
	model := strings.ReplaceAll(strings.TrimSpace(firstNonEmpty(event.Display, event.Model)), "\n", " ")
	cost := ""
	if raw := strings.TrimSpace(event.CostBRL); raw != "" {
		if formatted, err := qgaccount.FormatBRL(raw); err == nil {
			cost = formatted
		}
	}
	switch {
	case model != "" && cost != "":
		return i18n.T(i18n.TUIVideoSavedModelCost, path, model, cost)
	case model != "":
		return i18n.T(i18n.TUIVideoSavedModel, path, model)
	case cost != "":
		return i18n.T(i18n.TUIVideoSavedCost, path, cost)
	default:
		return i18n.T(i18n.TUIVideoSaved, path)
	}
}

func videoCompletionCaptionPT(event mediajobs.Event) string {
	var caption strings.Builder
	caption.WriteString("Vídeo salvo em ")
	caption.WriteString(strings.ReplaceAll(strings.TrimSpace(event.Path), "\n", " "))
	if model := strings.TrimSpace(firstNonEmpty(event.Display, event.Model)); model != "" {
		caption.WriteString(" · modelo ")
		caption.WriteString(strings.ReplaceAll(model, "\n", " "))
	}
	if cost := strings.TrimSpace(event.CostBRL); cost != "" {
		if formatted, err := qgaccount.FormatBRL(cost); err == nil {
			caption.WriteString(" · custo ")
			caption.WriteString(formatted)
		}
	}
	return caption.String()
}

func videoEventModel(event mediajobs.Event) string {
	return videoEventModelWith(event, i18n.T(i18n.TUIVideoModelFallback))
}

func videoEventModelPT(event mediajobs.Event) string {
	return videoEventModelWith(event, "o modelo de vídeo")
}

func videoEventModelWith(event mediajobs.Event, fallback string) string {
	if strings.TrimSpace(event.Display) != "" {
		return strings.TrimSpace(event.Display)
	}
	if strings.TrimSpace(event.Model) != "" {
		return strings.TrimSpace(event.Model)
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (m model) drainVideoNotesForWire() []qgruntime.Message {
	var out []qgruntime.Message
	for _, note := range m.videoNotes.drain() {
		out = append(out, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: note})
	}
	return out
}

func wireVideoNotesIntoOptions(m *model, options *agent.Options) {
	if m == nil || m.videoNotes == nil || options == nil {
		return
	}
	notes := m.drainVideoNotesForWire()
	if len(notes) > 0 {
		options.ExtraUserMessages = append(notes, options.ExtraUserMessages...)
	}
	if m.videoJobs != nil {
		box := m.videoNotes
		options.SystemInterleave = func() []qgruntime.Message {
			var out []qgruntime.Message
			for _, note := range box.drain() {
				out = append(out, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: note})
			}
			return out
		}
	}
}
