package config

import "github.com/quebragalho-dev/quebragalho-cli/internal/redaction"

func redactSecrets(value string, knownSecrets ...string) string {
	return redaction.RedactString(value, redaction.Options{ExtraSecretValues: knownSecrets})
}
