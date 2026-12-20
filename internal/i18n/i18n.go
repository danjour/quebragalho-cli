package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

type Lang string

const (
	PTBR Lang = "pt-BR"
	EN   Lang = "en"
)

type Key string

var current atomic.Value

func init() {
	current.Store(PTBR)
}

var catalogs = map[Lang]map[Key]string{
	PTBR: {},
	EN:   {},
}

func Language() Lang {
	if lang, ok := current.Load().(Lang); ok && lang != "" {
		return lang
	}
	return PTBR
}

func SetLanguage(lang Lang) {
	current.Store(normalizeLang(lang))
}

func normalizeLang(lang Lang) Lang {
	if mapped, ok := langFromValue(string(lang)); ok {
		return mapped
	}
	return PTBR
}

func langFromValue(value string) (Lang, bool) {
	code := interfaceLanguageFromLocale(value)
	if code == "" {
		return "", false
	}
	if code == "pt" {
		return PTBR, true
	}
	return EN, true
}

func langFromCode(code string) Lang {
	if code == "pt" {
		return PTBR
	}
	if code == "" {
		return PTBR
	}
	return EN
}

func T(key Key, args ...any) string {
	return TextForLang(Language(), key, args...)
}

func TextForLang(lang Lang, key Key, args ...any) string {
	text, ok := catalogs[lang][key]
	if !ok {
		text, ok = catalogs[PTBR][key]
	}
	if !ok {
		return string(key)
	}
	if len(args) > 0 {
		return fmt.Sprintf(text, args...)
	}
	return text
}

type LocalizedError struct {
	Key Key
}

func (e LocalizedError) Error() string {
	return T(e.Key)
}

func Resolve(configured string, getenv func(string) string) Lang {
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, value := range []string{configured, getenv("QG_LANG")} {
		trimmed := strings.TrimSpace(strings.ToLower(value))
		if trimmed == "" || trimmed == "auto" {
			continue
		}
		if lang, ok := langFromValue(trimmed); ok {
			return lang
		}
	}
	if code := systemLanguageFrom(getenv, osPreferredLanguage, interfaceLanguageFromLocale); code != "" {
		return langFromCode(code)
	}
	return PTBR
}
