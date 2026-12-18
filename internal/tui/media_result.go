package tui

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func mediaCaptionFromMeta(meta map[string]string) (string, bool) {
	path := strings.TrimSpace(meta[tools.MediaPathMetaKey])
	if path == "" {
		return "", false
	}
	path = strings.ReplaceAll(path, "\n", " ")
	model := strings.ReplaceAll(strings.TrimSpace(meta[tools.MediaModelMetaKey]), "\n", " ")
	cost := mediaCostText(meta)
	switch {
	case model != "" && cost != "":
		return i18n.T(i18n.TUIMediaImageSavedModelCost, path, model, cost), true
	case model != "":
		return i18n.T(i18n.TUIMediaImageSavedModel, path, model), true
	case cost != "":
		return i18n.T(i18n.TUIMediaImageSavedCost, path, cost), true
	default:
		return i18n.T(i18n.TUIMediaImageSaved, path), true
	}
}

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
