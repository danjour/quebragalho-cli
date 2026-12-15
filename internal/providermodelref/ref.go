// Package providermodelref is the single parser for provider/model references
// (for example "openrouter/openai/gpt-5.6-sol") used by --model, specialist
// manifests and swarm definitions.
//
// The first path segment names a provider only when it matches a configured
// provider. Model IDs that merely contain a slash, such as "openai/gpt-5.6-sol"
// on a provider that is not called "openai", stay whole.
package providermodelref

import (
	"regexp"
	"strings"
)

// ValidProviderName checks syntax only; a gateway prefix need not be configured.
func ValidProviderName(name string) bool {
	return providerNamePattern.MatchString(name)
}

var providerNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type Ref struct {
	// Provider is the configured provider name, empty when the reference is a
	// bare model.
	Provider string
	Model    string
}

// Cut splits raw at its first slash without consulting any configuration. Use
// it only where the configured providers are unknown (manifest validation);
// everywhere else use Resolve.
func Cut(raw string) (head string, rest string, ok bool) {
	head, rest, ok = strings.Cut(strings.TrimSpace(raw), "/")
	head, rest = strings.TrimSpace(head), strings.TrimSpace(rest)
	if !ok || head == "" || rest == "" {
		return "", "", false
	}
	return head, rest, true
}

// Resolve splits raw against the configured provider names (case-insensitive,
// returning the configured spelling).
func Resolve(raw string, providerNames []string) Ref {
	model := strings.TrimSpace(raw)
	head, rest, ok := Cut(model)
	if !ok {
		return Ref{Model: model}
	}
	for _, name := range providerNames {
		if name = strings.TrimSpace(name); name != "" && strings.EqualFold(head, name) {
			return Ref{Provider: name, Model: rest}
		}
	}
	return Ref{Model: model}
}

// Format is the inverse of Resolve. Without a provider it returns the bare
// model, so callers never invent a provider they do not know.
func Format(provider, model string) string {
	provider, model = strings.TrimSpace(provider), strings.TrimSpace(model)
	if provider == "" || model == "" {
		return model
	}
	return provider + "/" + model
}
