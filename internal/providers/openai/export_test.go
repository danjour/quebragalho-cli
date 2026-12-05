package openai

import (
	"errors"
	"strings"
)

func ValidateAccount(account string) error {
	if strings.TrimSpace(account) == "" {
		return errors.New("openai codex: account id is empty")
	}
	return nil
}
