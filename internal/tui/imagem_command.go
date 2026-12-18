package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func (m model) handleImagemCommand(arg string) (model, tea.Cmd) {
	if m.pending || m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIMediaBusy, "/imagem"),
		})
		return m, nil
	}
	models := m.imagemCatalogModels()
	if len(models) == 0 {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIImagemUnavailable),
		})
		return m, nil
	}
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: imagemModelList(models),
		})
		return m, nil
	}
	entry, description, ok := matchImagemModel(models, trimmed)
	if !ok {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIImagemUnknownModel, strconv.Quote(trimmedSplitFirst(trimmed)), imagemModelOptions(models)),
		})
		return m, nil
	}
	if strings.TrimSpace(description) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIImagemDescribeExample, imagemModelRef(entry)),
		})
		return m, nil
	}
	if strings.TrimSpace(entry.Price1KBRL) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: i18n.T(i18n.TUIImagemNoPrice, imagemModelLabel(entry), imagemModelOptions(models)),
		})
		return m, nil
	}
	return m.launchPrompt(imagemTurnText(entry, strings.TrimSpace(description)))
}

func (m model) imagemCatalogModels() []agent.MediaModel {
	if m.mediaCatalog == nil {
		return nil
	}
	var out []agent.MediaModel
	for _, entry := range m.mediaCatalog.Models() {
		if entry.Kind == "" || entry.Kind == agent.MediaKindImage {
			out = append(out, entry)
		}
	}
	return out
}

func matchImagemModel(models []agent.MediaModel, args string) (agent.MediaModel, string, bool) {
	var best agent.MediaModel
	bestLen := 0
	found := false
	trimmed := strings.TrimSpace(args)
	normInput := imagemNormArg(trimmed)
	for _, entry := range models {
		for _, ref := range imagemModelRefs(entry) {
			refTrimmed := strings.TrimSpace(ref)
			if refTrimmed == "" {
				continue
			}
			normRef := imagemNormArg(refTrimmed)
			if _, ok := cutImagemWord(normInput, normRef); !ok {
				continue
			}
			if len(refTrimmed) > bestLen {
				best, bestLen, found = entry, len(refTrimmed), true
			}
		}
	}
	if !found {
		return agent.MediaModel{}, "", false
	}
	description := strings.TrimSpace(trimmed[bestLen:])
	return best, description, true
}

func imagemNormArg(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "-", " "))
}

func cutImagemWord(input, ref string) (string, bool) {
	if input == ref {
		return "", true
	}
	rest, ok := strings.CutPrefix(input, ref)
	if !ok || rest == "" {
		return "", false
	}
	if next := rest[0]; next == '.' || next == '_' ||
		(next >= '0' && next <= '9') || (next >= 'a' && next <= 'z') ||
		(next >= 'A' && next <= 'Z') {
		return "", false
	}
	return rest, true
}

func imagemModelRefs(entry agent.MediaModel) []string {
	refs := make([]string, 0, len(entry.DisplayNames)+1)
	if strings.TrimSpace(entry.ID) != "" {
		refs = append(refs, strings.TrimSpace(entry.ID))
	}
	for _, name := range entry.DisplayNames {
		if strings.TrimSpace(name) != "" {
			refs = append(refs, strings.TrimSpace(name))
		}
	}
	return refs
}

func imagemTurnText(entry agent.MediaModel, description string) string {
	return "Use o " + imagemModelLabel(entry) + " e gere a seguinte imagem: " + description
}

func imagemModelLabel(entry agent.MediaModel) string {
	for _, name := range entry.DisplayNames {
		if strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name) + " (" + strings.TrimSpace(entry.ID) + ")"
		}
	}
	return strings.TrimSpace(entry.ID)
}

func imagemModelRef(entry agent.MediaModel) string {
	if strings.TrimSpace(entry.ID) != "" {
		return strings.TrimSpace(entry.ID)
	}
	for _, name := range entry.DisplayNames {
		if strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return ""
}

func imagemModelList(models []agent.MediaModel) string {
	var list strings.Builder
	list.WriteString(i18n.T(i18n.TUIImagemListHeader))
	for _, entry := range models {
		list.WriteString("\n• ")
		list.WriteString(imagemModelLabel(entry))
		list.WriteString(" — ")
		if strings.TrimSpace(entry.Price1KBRL) == "" {
			list.WriteString(i18n.T(i18n.TUIMediaPriceNotPublished))
			continue
		}
		price, err := qgaccount.FormatBRL(entry.Price1KBRL)
		if err != nil {
			list.WriteString(i18n.T(i18n.TUIMediaPriceNotPublished))
			continue
		}
		list.WriteString(i18n.T(i18n.TUIImagemPricePerImage, price))
	}
	list.WriteString(i18n.T(i18n.TUIImagemListFooter))
	return list.String()
}

func imagemModelOptions(models []agent.MediaModel) string {
	options := make([]string, 0, len(models))
	for _, entry := range models {
		if label := imagemModelLabel(entry); label != "" {
			options = append(options, label)
		}
	}
	text := i18n.T(i18n.TUIMediaOptions, strings.Join(options, "; "))
	if len(models) > 0 {
		text += i18n.T(i18n.TUIImagemOptionsExample, imagemModelRef(models[0]))
	}
	return text
}

func trimmedSplitFirst(s string) string {
	if fields := strings.Fields(strings.TrimSpace(s)); len(fields) > 0 {
		return fields[0]
	}
	return strings.TrimSpace(s)
}
