package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

// imagem_command.go implements /imagem: the direct door to image generation.
// A bare /imagem lists the catalog's image models (name, id, 1K price in
// reais) and explains how to ask. /imagem <modelo> <descrição> submits a
// human turn that names the model, so the explicit-model gate accepts it and
// the per-generation approval with price and balance still appears — the
// command itself is the explicit request, never a bypass. Everything renders
// in Portuguese and nothing here touches the network: model, display name and
// price come from the already-loaded agent.MediaCatalog.

func (m model) handleImagemCommand(arg string) (model, tea.Cmd) {
	if m.pending || m.compactInFlight {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "Uma resposta está em andamento. Cancele com Esc e tente o /imagem de novo.",
		})
		return m, nil
	}
	models := m.imagemCatalogModels()
	if len(models) == 0 {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "Geração de imagem indisponível no momento: sem conta do QG com acesso aos modelos de imagem, ou o catálogo ainda está carregando. Confira o login (`qg login`) e tente /imagem de novo em instantes.",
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
			text: "Modelo de imagem desconhecido: " + strconv.Quote(trimmedSplitFirst(trimmed)) + ". " + imagemModelOptions(models),
		})
		return m, nil
	}
	if strings.TrimSpace(description) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "Descreva a imagem depois do modelo. Exemplo: /imagem " + imagemModelRef(entry) + " um farol ao entardecer.",
		})
		return m, nil
	}
	if strings.TrimSpace(entry.Price1KBRL) == "" {
		m.transcript = reduceTranscript(m.transcript, transcriptAction{
			kind: actionAppendSystem,
			text: "O modelo " + imagemModelLabel(entry) + " não tem preço publicado para gerar em 1K; sem preço, o qg não gera. " + imagemModelOptions(models),
		})
		return m, nil
	}
	return m.launchPrompt(imagemTurnText(entry, strings.TrimSpace(description)))
}

// imagemCatalogModels returns the loaded image catalog (kind == image),
// or nil while the background fetch has not published (or found no image
// models). Entries without a kind predate the video catalog and count as
// image, preserving the pre-video behavior. The gate fails closed on the
// same emptiness, so the command and the gate always agree on what exists.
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

// matchImagemModel matches the longest catalog id or display name prefixing
// args (case-insensitive), so multi-word display names ("GPT Image 2.6")
// match before their first word is mistaken for the model. The remainder is
// the description. It reports false when no entry prefixes args.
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
			// Compare normalized (case, hyphen/space), but slice with the
			// ORIGINAL length: hyphen→space is byte-preserving, so the
			// original length indexes the original string. Lowercasing is
			// length-stable for the ASCII ids and display names the catalog
			// carries.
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
	// Cut the matched prefix in the ORIGINAL spelling; the word boundary
	// above guarantees the next byte starts a new word (or ends the args),
	// so "gpt-image-2" never steals "gpt-image-2.5" — longest match wins
	// among true word-boundary candidates.
	description := strings.TrimSpace(trimmed[bestLen:])
	return best, description, true
}

// imagemNormArg normalizes a model spelling for comparison: lowercase with
// hyphen and space equal, like the explicit-model gate.
func imagemNormArg(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "-", " "))
}

// cutImagemWord cuts a normalized model ref off the front of normalized args
// on a word boundary: the ref must match exactly to the end, or stop where
// the next byte cannot extend an identifier (anything but a letter, digit,
// dot or underscore). Without this, "gpt-image-2" would steal "gpt-image-2.5"
// — the Coruja's wrong-model case.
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

// imagemModelRefs lists every spelling a catalog entry answers to: the id
// plus each display name.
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

// imagemTurnText builds the human turn the command submits: it names the
// model by display name AND id so the explicit-model gate token-matches
// either spelling, then carries the description verbatim.
func imagemTurnText(entry agent.MediaModel, description string) string {
	return "Use o " + imagemModelLabel(entry) + " e gere a seguinte imagem: " + description
}

// imagemModelLabel renders one entry as "Display (id)", or the bare id when
// the catalog published no display name.
func imagemModelLabel(entry agent.MediaModel) string {
	for _, name := range entry.DisplayNames {
		if strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name) + " (" + strings.TrimSpace(entry.ID) + ")"
		}
	}
	return strings.TrimSpace(entry.ID)
}

// imagemModelRef renders the shortest spelling to type for examples: the id.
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

// imagemModelList renders the bare-/imagem answer: every model with its 1K
// reais price, then how to ask.
func imagemModelList(models []agent.MediaModel) string {
	var list strings.Builder
	list.WriteString("Modelos de imagem (preço por imagem em 1K):")
	for _, entry := range models {
		list.WriteString("\n• ")
		list.WriteString(imagemModelLabel(entry))
		list.WriteString(" — ")
		if strings.TrimSpace(entry.Price1KBRL) == "" {
			list.WriteString("preço não publicado")
			continue
		}
		price, err := qgaccount.FormatBRL(entry.Price1KBRL)
		if err != nil {
			list.WriteString("preço não publicado")
			continue
		}
		list.WriteString(price + " por imagem")
	}
	list.WriteString("\nPara gerar, nomeie o modelo: /imagem <modelo> <descrição>. Cada geração pede sua aprovação com o preço e o saldo antes de gastar.")
	return list.String()
}

// imagemModelOptions renders the unknown-model answer: the valid options plus
// one example, so the user can retry naming a real model.
func imagemModelOptions(models []agent.MediaModel) string {
	options := make([]string, 0, len(models))
	for _, entry := range models {
		if label := imagemModelLabel(entry); label != "" {
			options = append(options, label)
		}
	}
	text := "Opções: " + strings.Join(options, "; ") + "."
	if len(models) > 0 {
		text += " Exemplo: /imagem " + imagemModelRef(models[0]) + " um farol ao entardecer."
	}
	return text
}

// trimmedSplitFirst returns the first whitespace-delimited token of s, for
// quoting what the user typed as the supposed model.
func trimmedSplitFirst(s string) string {
	if fields := strings.Fields(strings.TrimSpace(s)); len(fields) > 0 {
		return fields[0]
	}
	return strings.TrimSpace(s)
}
