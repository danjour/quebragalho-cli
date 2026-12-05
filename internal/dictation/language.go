package dictation

import (
	"slices"
	"strings"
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
	s := strings.TrimSpace(locale)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "_-"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(s)
	if len(s) != 2 {
		return ""
	}
	if s[0] < 'a' || s[0] > 'z' || s[1] < 'a' || s[1] > 'z' {
		return ""
	}
	return s
}

func DictationLanguage(configured string) string {
	if c := strings.TrimSpace(configured); c != "" {
		return c
	}
	return SystemLanguage()
}
