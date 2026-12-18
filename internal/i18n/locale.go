package i18n

import (
	"os"
	"strings"
)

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

var osPreferredLanguage = OSPreferredLanguage

func SystemLanguage() string {
	return SystemLanguageFrom(os.Getenv, osPreferredLanguage)
}

func SystemLanguageFrom(getenv func(string) string, osPreferred func() string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if osPreferred == nil {
		osPreferred = osPreferredLanguage
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES"} {
		if lang := LanguageFromLocale(getenv(key)); lang != "" {
			return lang
		}
	}
	if lang := LanguageFromLocale(osPreferred()); lang != "" {
		return lang
	}
	return LanguageFromLocale(getenv("LANG"))
}
