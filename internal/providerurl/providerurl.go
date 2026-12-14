package providerurl

import (
	"net/netip"
	"net/url"
	"strings"
)

type Problem string

const (
	Malformed   Problem = "malformed"
	Credentials Problem = "credentials"
	NoHost      Problem = "no-host"
	Query       Problem = "query"
	Insecure    Problem = "insecure"
)

type Error struct {
	Problem Problem
}

func (e *Error) Error() string {
	switch e.Problem {
	case Credentials:
		return "a URL base não pode ter usuário e senha (usuário:senha@)"
	case NoHost:
		return "a URL base precisa de um host, por exemplo https://gateway.example.com/v1"
	case Query:
		return "a URL base não pode ter query string nem fragmento"
	case Insecure:
		return "a URL base precisa usar https (http só vale para localhost e redes privadas)"
	default:
		return "URL base inválida (exemplo: https://gateway.example.com/v1)"
	}
}

// SameOrigin requires both scheme and authority to match before forwarding credentials.
func SameOrigin(left, right *url.URL) bool {
	return strings.EqualFold(left.Scheme, right.Scheme) && strings.EqualFold(left.Host, right.Host)
}

func Validate(raw string) error {
	return validate(raw, true)
}

// ValidateTransport applies the resolver's transport policy: HTTPS everywhere,
// plain HTTP only for localhost and private networks. It intentionally leaves
// credentials and query strings alone so existing gateway configs keep loading.
func ValidateTransport(raw string) error {
	return validate(raw, false)
}

func validate(raw string, strict bool) error {
	parsed, err := url.Parse(raw)
	switch {
	case err != nil:
		return &Error{Problem: Malformed}
	case strict && parsed.User != nil:
		return &Error{Problem: Credentials}
	case parsed.Hostname() == "":
		return &Error{Problem: NoHost}
	case strict && (parsed.RawQuery != "" || parsed.Fragment != ""):
		return &Error{Problem: Query}
	case parsed.Scheme == "https":
		return nil
	case parsed.Scheme == "http" && IsLocal(raw):
		return nil
	default:
		return &Error{Problem: Insecure}
	}
}

func IsLocal(baseURL string) bool {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.IsLoopback() || addr.IsPrivate()
	}
	return false
}
