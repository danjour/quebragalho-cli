package dictation

import (
	"slices"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func LanguageRank(v ModelVariant, lang string) int {
	if lang == "" {
		return 1
	}
	if v.Language != "" {
		if v.Language == lang {
			return 0
		}
		return 2
	}
	if v.Languages == nil || slices.Contains(v.Languages, lang) {
		return 1
	}
	return 2
}

func LanguageFromLocale(locale string) string {
	return i18n.LanguageFromLocale(locale)
}

func DictationLanguage(configured string) string {
	if c := strings.TrimSpace(configured); c != "" {
		return c
	}
	return SystemLanguage()
}
