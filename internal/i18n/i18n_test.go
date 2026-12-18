package i18n

import (
	"slices"
	"strings"
	"testing"
)

func TestResolveLanguage(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		env        map[string]string
		osPref     string
		want       Lang
	}{
		{name: "config pt beats QG_LANG and LC_ALL", configured: "pt", env: map[string]string{"QG_LANG": "en", "LC_ALL": "en_US.UTF-8"}, want: PTBR},
		{name: "config en beats QG_LANG", configured: "en", env: map[string]string{"QG_LANG": "pt", "LC_ALL": "pt_BR.UTF-8"}, want: EN},
		{name: "config auto follows QG_LANG", configured: "auto", env: map[string]string{"QG_LANG": "en-US", "LC_ALL": "pt_BR.UTF-8"}, want: EN},
		{name: "config empty follows QG_LANG", env: map[string]string{"QG_LANG": "pt-BR", "LC_ALL": "en_US.UTF-8"}, want: PTBR},
		{name: "QG_LANG beats LC_ALL", env: map[string]string{"QG_LANG": "pt", "LC_ALL": "en_US.UTF-8", "LANG": "en_US.UTF-8"}, want: PTBR},
		{name: "LC_ALL beats LC_MESSAGES OS and LANG", env: map[string]string{"LC_ALL": "pt_BR.UTF-8", "LC_MESSAGES": "en_US.UTF-8", "LANG": "fr_FR.UTF-8"}, osPref: "en-US", want: PTBR},
		{name: "LC_MESSAGES beats OS and LANG", env: map[string]string{"LC_MESSAGES": "en_US.UTF-8", "LANG": "pt_BR.UTF-8"}, osPref: "pt-BR", want: EN},
		{name: "OS preference beats LANG", env: map[string]string{"LANG": "en_US.UTF-8"}, osPref: "pt-BR", want: PTBR},
		{name: "LANG is the last system source", env: map[string]string{"LANG": "en_US.UTF-8"}, want: EN},
		{name: "unknown LANG falls back to en", env: map[string]string{"LANG": "es_ES.UTF-8"}, want: EN},
		{name: "unknown LC_ALL falls back to en", env: map[string]string{"LC_ALL": "es_ES.UTF-8", "LANG": "pt_BR.UTF-8"}, want: EN},
		{name: "C in LC_ALL falls through to LANG", env: map[string]string{"LC_ALL": "C", "LANG": "en_US.UTF-8"}, want: EN},
		{name: "nothing detected is pt-BR", want: PTBR},
		{name: "C is pt-BR", env: map[string]string{"LANG": "C"}, want: PTBR},
		{name: "POSIX is pt-BR", env: map[string]string{"LC_ALL": "POSIX", "LANG": "POSIX"}, want: PTBR},
	}
	old := osPreferredLanguage
	defer func() { osPreferredLanguage = old }()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			osPreferredLanguage = func() string { return tc.osPref }
			getenv := func(key string) string { return tc.env[key] }
			if got := Resolve(tc.configured, getenv); got != tc.want {
				t.Errorf("Resolve(%q, %v) = %q, want %q", tc.configured, tc.env, got, tc.want)
			}
		})
	}
}

func TestCatalogsComplete(t *testing.T) {
	keys := map[Key]bool{}
	for _, lang := range []Lang{PTBR, EN} {
		for key := range catalogs[lang] {
			keys[key] = true
		}
	}
	for key := range keys {
		ptText, ptOK := catalogs[PTBR][key]
		enText, enOK := catalogs[EN][key]
		if !ptOK {
			t.Errorf("key %q missing in pt-BR", key)
		}
		if !enOK {
			t.Errorf("key %q missing in en", key)
		}
		if strings.TrimSpace(ptText) == "" {
			t.Errorf("key %q has empty pt-BR text", key)
		}
		if strings.TrimSpace(enText) == "" {
			t.Errorf("key %q has empty en text", key)
		}
		if ptOK && enOK && !slices.Equal(formatVerbs(ptText), formatVerbs(enText)) {
			t.Errorf("key %q format verbs differ: pt-BR %q has %v, en %q has %v", key, ptText, formatVerbs(ptText), enText, formatVerbs(enText))
		}
	}
}

func formatVerbs(text string) []string {
	var verbs []string
	for i := 0; i < len(text); i++ {
		if text[i] != '%' {
			continue
		}
		if i+1 < len(text) && text[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		index := ""
		if j < len(text) && text[j] == '[' {
			if end := strings.IndexByte(text[j:], ']'); end >= 0 {
				index = text[j : j+end+1]
				j += end + 1
			}
		}
		for j < len(text) && strings.ContainsRune("#0+- ", rune(text[j])) {
			j++
		}
		for j < len(text) && (text[j] == '*' || (text[j] >= '0' && text[j] <= '9')) {
			j++
		}
		if j < len(text) && text[j] == '.' {
			j++
			for j < len(text) && (text[j] == '*' || (text[j] >= '0' && text[j] <= '9')) {
				j++
			}
		}
		if j >= len(text) {
			break
		}
		verbs = append(verbs, index+string(text[j]))
		i = j
	}
	slices.Sort(verbs)
	return verbs
}

func TestTFallback(t *testing.T) {
	previous := Language()
	defer SetLanguage(previous)

	onlyPT := Key("test.only_pt")
	both := Key("test.both")
	catalogs[PTBR][onlyPT] = "olá %s"
	catalogs[PTBR][both] = "olá %s"
	catalogs[EN][both] = "hello %s"
	defer func() {
		delete(catalogs[PTBR], onlyPT)
		delete(catalogs[PTBR], both)
		delete(catalogs[EN], both)
	}()

	SetLanguage(EN)
	if got := T(onlyPT, "mundo"); got != "olá mundo" {
		t.Errorf("T(%q) in en without en text = %q, want pt-BR fallback %q", onlyPT, got, "olá mundo")
	}
	if got := T(both, "world"); got != "hello world" {
		t.Errorf("T(%q) in en = %q, want %q", both, got, "hello world")
	}
	if got := T(Key("test.missing_everywhere")); got != "test.missing_everywhere" {
		t.Errorf("T(missing) = %q, want the key itself", got)
	}

	SetLanguage(PTBR)
	if got := T(both, "mundo"); got != "olá mundo" {
		t.Errorf("T(%q) in pt-BR = %q, want %q", both, got, "olá mundo")
	}
}
