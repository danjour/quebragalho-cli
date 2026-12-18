package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediajobs"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func (m model) handleVideoCommand(arg string) (model, tea.Cmd) {
	if m.pending || m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIMediaBusy, "/video"),
		})
		return m, nil
	}
	trimmed := strings.TrimSpace(arg)
	if first, _ := splitVideoHead(trimmed); strings.EqualFold(first, "cancelar") {
		return m.handleVideoCancel(strings.TrimSpace(trimmed[len(first):]))
	}
	models := m.videoCatalogModels()
	if len(models) == 0 {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoUnavailable),
		})
		return m, nil
	}
	if trimmed == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: videoModelList(models, m.activeVideoJobs()),
		})
		return m, nil
	}
	entry, description, ok := matchImagemModel(models, trimmed)
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoUnknownModel, strconv.Quote(trimmedSplitFirst(trimmed)), videoModelOptions(models)),
		})
		return m, nil
	}
	if strings.TrimSpace(description) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoDescribeExample, imagemModelRef(entry)),
		})
		return m, nil
	}
	if strings.TrimSpace(entry.PricePerSecondBRL) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoNoPrice, imagemModelLabel(entry), videoModelOptions(models)),
		})
		return m, nil
	}
	return m.launchPrompt(videoTurnText(entry, strings.TrimSpace(description)))
}

func splitVideoHead(arg string) (string, string) {
	fields := strings.Fields(arg)
	if len(fields) == 0 {
		return "", ""
	}
	return fields[0], strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), fields[0]))
}

func (m model) videoCatalogModels() []agent.MediaModel {
	if m.mediaCatalog == nil {
		return nil
	}
	var out []agent.MediaModel
	for _, entry := range m.mediaCatalog.Models() {
		if entry.Kind == agent.MediaKindVideo {
			out = append(out, entry)
		}
	}
	return out
}

func (m model) handleVideoCancel(arg string) (model, tea.Cmd) {
	active := m.activeVideoJobs()
	if len(active) == 0 {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoNoneInProgress),
		})
		return m, nil
	}
	trimmed := strings.TrimSpace(arg)
	if trimmed != "" && !strings.EqualFold(trimmed, "tudo") {
		if id := matchVideoJobID(active, trimmed); id != "" {
			return m.cancelOneVideo(id)
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoUnknownJob, trimmed, videoJobIDs(active)),
		})
		return m, nil
	}
	if len(active) > 1 && !strings.EqualFold(trimmed, "tudo") {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIVideoManyInProgress, len(active)),
		})
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report := m.videoJobs.CancelAll(ctx)
	m.transcript = reduceTranscript(m.transcript, transcriptAction{
		kind: actionAppendSystem,
		text: videoCancelReportText(report),
	})
	return m, nil
}

func (m model) cancelOneVideo(id string) (model, tea.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.videoJobs.Cancel(ctx, id); err != nil {
		text := i18n.T(i18n.TUIVideoCancelError, id, err)
		if errors.Is(err, mediajobs.ErrJobAlreadyReady) {
			text = i18n.T(i18n.TUIVideoAlreadyReady, id)
		}
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendError,
			text: text,
		})
		return m, nil
	}
	m.transcript = reduceTranscript(m.transcript, transcriptAction{
		kind: actionAppendSystem,
		text: i18n.T(i18n.TUIVideoCanceled, id),
	})
	return m, nil
}

func matchVideoJobID(active []mediajobs.Snapshot, ref string) string {
	for _, job := range active {
		if strings.EqualFold(strings.TrimSpace(job.JobID), strings.TrimSpace(ref)) {
			return job.JobID
		}
	}
	return ""
}

func videoJobIDs(active []mediajobs.Snapshot) string {
	ids := make([]string, 0, len(active))
	for _, job := range active {
		ids = append(ids, job.JobID)
	}
	return strings.Join(ids, ", ")
}

func videoTurnText(entry agent.MediaModel, description string) string {
	return "Use o " + imagemModelLabel(entry) + " e gere o seguinte vídeo: " + description
}

func videoModelList(models []agent.MediaModel, active []mediajobs.Snapshot) string {
	var list strings.Builder
	list.WriteString(i18n.T(i18n.TUIVideoListHeader))
	for _, entry := range models {
		list.WriteString("\n• ")
		list.WriteString(imagemModelLabel(entry))
		list.WriteString(" — ")
		if strings.TrimSpace(entry.PricePerSecondBRL) == "" {
			list.WriteString(i18n.T(i18n.TUIMediaPriceNotPublished))
			continue
		}
		price, err := qgaccount.FormatBRL(entry.PricePerSecondBRL)
		if err != nil {
			list.WriteString(i18n.T(i18n.TUIMediaPriceNotPublished))
			continue
		}
		list.WriteString(i18n.T(i18n.TUIVideoPricePerSecond, price))
	}
	if len(active) > 0 {
		list.WriteString(i18n.T(i18n.TUIVideoInProgressList))
		for _, job := range active {
			name := strings.TrimSpace(job.Display)
			if name == "" {
				name = strings.TrimSpace(job.Model)
			}
			fmt.Fprintf(&list, "\n• %s (job %s) — %d%%", name, job.JobID, job.Progress)
		}
	}
	list.WriteString(i18n.T(i18n.TUIVideoListFooter))
	return list.String()
}

func videoModelOptions(models []agent.MediaModel) string {
	options := make([]string, 0, len(models))
	for _, entry := range models {
		if label := imagemModelLabel(entry); label != "" {
			options = append(options, label)
		}
	}
	text := i18n.T(i18n.TUIMediaOptions, strings.Join(options, "; "))
	if len(models) > 0 {
		text += i18n.T(i18n.TUIVideoOptionsExample, imagemModelRef(models[0]))
	}
	return text
}
