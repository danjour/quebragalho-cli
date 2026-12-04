package tui

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// media_result.go renders media-generation results (generate_image) inline in
// the transcript. The tool delivers everything through the shared Meta
// contract (tools.MediaPathMetaKey and siblings) plus the image bytes in
// Result.Images for the model; the TUI derives a one-line Portuguese caption
// from Meta so the card shows the saved file, the model, and the final cost
// even when the tool's own Output stays in English for the model. The saved
// path is plain text, so the existing transcript file-link machinery
// (file_links.go) already makes it clickable to open the image.
//
// The caption is gated on the tool name (tools.GenerateImageToolName): any
// other tool carrying media Meta keys stays caption-free.

// mediaCaptionFromMeta builds the Portuguese caption for a media result card
// from the shared Meta contract. It reports false when Meta carries no saved
// media path. Missing model or cost pieces are omitted rather than rendered
// blank; the caption is always a single line (paths and model names come from
// the tool, never with newlines).
func mediaCaptionFromMeta(meta map[string]string) (string, bool) {
	path := strings.TrimSpace(meta[tools.MediaPathMetaKey])
	if path == "" {
		return "", false
	}
	path = strings.ReplaceAll(path, "\n", " ")
	var caption strings.Builder
	caption.WriteString("Imagem salva em ")
	caption.WriteString(path)
	if model := strings.TrimSpace(meta[tools.MediaModelMetaKey]); model != "" {
		caption.WriteString(" · modelo ")
		caption.WriteString(strings.ReplaceAll(model, "\n", " "))
	}
	if cost := mediaCostText(meta); cost != "" {
		caption.WriteString(" · custo ")
		caption.WriteString(cost)
	}
	return caption.String(), true
}

// mediaCostText formats the final cost from the Meta decimal in reais, exactly
// like the approval card (qgaccount.FormatBRL: "0.42" → "R$ 0,42"). A cost
// the formatter rejects is omitted rather than shown raw.
func mediaCostText(meta map[string]string) string {
	brl := strings.TrimSpace(meta[tools.MediaCostBRLMetaKey])
	if brl == "" {
		return ""
	}
	formatted, err := qgaccount.FormatBRL(brl)
	if err != nil {
		return ""
	}
	return formatted
}

// withMediaCaption prepends the Portuguese media caption to a tool result card
// body, but only for the media-generation tool: results from any other tool
// keep their detail untouched even when their Meta carries media keys. It is
// idempotent: a detail that already opens with the caption (live row
// re-applied on resume) is returned unchanged, so the caption never
// duplicates.
func withMediaCaption(toolName, detail string, meta map[string]string) string {
	if toolName != tools.GenerateImageToolName {
		return detail
	}
	caption, ok := mediaCaptionFromMeta(meta)
	if !ok {
		return detail
	}
	if detail == caption || strings.HasPrefix(detail, caption+"\n") {
		return detail
	}
	if strings.TrimSpace(detail) == "" {
		return caption
	}
	return caption + "\n" + detail
}
