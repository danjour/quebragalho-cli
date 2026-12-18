//go:build !windows && !darwin

package i18n

func OSPreferredLanguage() string {
	return ""
}
