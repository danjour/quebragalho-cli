package i18n

import (
	"os"
	"strings"
)

func LanguageFromLocale(locale string) string {
	return languageCodeFromLocale(locale, false)
}

func interfaceLanguageFromLocale(locale string) string {
	code := languageCodeFromLocale(locale, true)
	if code == "zh" && isTraditionalChinese(locale) {
		return "zh-hant"
	}
	return code
}

func isTraditionalChinese(locale string) bool {
	s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(locale), "_", "-"))
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	traditional := false
	for _, part := range strings.Split(s, "-")[1:] {
		switch part {
		case "hans":
			return false
		case "hant", "tw", "hk", "mo":
			traditional = true
		}
	}
	return traditional
}

func languageCodeFromLocale(locale string, allowThreeLetter bool) string {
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
	validLen := len(s) == 2 || (allowThreeLetter && len(s) == 3)
	if !validLen {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return ""
		}
	}
	return s
}

var osPreferredLanguage = OSPreferredLanguage

func SystemLanguage() string {
	return SystemLanguageFrom(os.Getenv, osPreferredLanguage)
}

func SystemLanguageFrom(getenv func(string) string, osPreferred func() string) string {
	return systemLanguageFrom(getenv, osPreferred, LanguageFromLocale)
}

func systemLanguageFrom(getenv func(string) string, osPreferred func() string, parse func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if osPreferred == nil {
		osPreferred = osPreferredLanguage
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES"} {
		if lang := parse(getenv(key)); lang != "" {
			return lang
		}
	}
	if lang := parse(osPreferred()); lang != "" {
		return lang
	}
	return parse(getenv("LANG"))
}
