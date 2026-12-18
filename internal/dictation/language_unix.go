//go:build !windows

package dictation

import (
	"os"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

var localeEnv = os.Getenv

var osPreferredLanguage = i18n.OSPreferredLanguage

func SystemLanguage() string {
	return i18n.SystemLanguageFrom(localeEnv, osPreferredLanguage)
}
