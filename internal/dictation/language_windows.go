//go:build windows

package dictation

import (
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

func SystemLanguage() string {
	return i18n.LanguageFromLocale(i18n.OSPreferredLanguage())
}
