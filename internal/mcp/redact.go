package mcp

import (
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var mcpURLPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)

func sanitizeMCPErrorText(text string) string {
	if !strings.Contains(text, "http") {
		return text
	}
	return mcpURLPattern.ReplaceAllStringFunc(text, redactURLForError)
}

const minRedactableSecretLen = 8

func (server Server) Redact(text string) string {
	if len(server.Secrets) == 0 || text == "" {
		return text
	}
	names := make([]string, 0, len(server.Secrets))
	for name := range server.Secrets {
		names = append(names, name)
	}
	sort.Slice(names, func(left, right int) bool {
		return len(server.Secrets[names[left]]) > len(server.Secrets[names[right]])
	})
	for _, name := range names {
		value := server.Secrets[name]
		// A per-run server's ${VAR} values are redacted whatever their length:
		// the host handed them over for this run only and expects none echoed.
		if len(value) < minRedactableSecretLen && !server.RunScoped {
			continue
		}
		for _, form := range []string{value, url.PathEscape(value), url.QueryEscape(value)} {
			if form == "" {
				continue
			}
			text = strings.ReplaceAll(text, form, "${"+name+"}")
		}
	}
	return text
}

type redactedError struct {
	text string
	err  error
}

func (err *redactedError) Error() string { return err.text }
func (err *redactedError) Unwrap() error { return err.err }

func redactError(server Server, err error) error {
	if err == nil {
		return nil
	}
	redacted := server.Redact(err.Error())
	if redacted == err.Error() {
		return err
	}
	return &redactedError{text: redacted, err: err}
}

var mcpVarRefPattern = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*\}`)

func redactURLForError(raw string) string {
	// A ${VAR} reference traded back by Redact must survive the
	// parse/serialize round-trip below: url.String percent-encodes braces,
	// which would turn the readable reference into $%7B...%7D. Shelter the
	// references behind URL-safe placeholders and restore them after.
	sheltered := raw
	var refs []string
	if !strings.Contains(raw, "__QGREF__") {
		sheltered = mcpVarRefPattern.ReplaceAllStringFunc(raw, func(match string) string {
			refs = append(refs, match)
			return "__QGREF__" + strconv.Itoa(len(refs)-1) + "__"
		})
	}
	parsed, err := url.Parse(strings.TrimRight(sheltered, ".,;!)"))
	trail := sheltered[len(strings.TrimRight(sheltered, ".,;!)")):]
	if err != nil || parsed.Host == "" {
		return "[URL redactada]" + trail
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	out := parsed.String()
	if strings.TrimSpace(out) == "" {
		return "[URL redactada]" + trail
	}
	for index, ref := range refs {
		out = strings.ReplaceAll(out, "__QGREF__"+strconv.Itoa(index)+"__", ref)
	}
	return out + trail
}

func sanitizedMCPRequestError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	redacted := redactURLForError(urlErr.URL)
	if redacted == urlErr.URL {
		return err
	}
	return &url.Error{Op: urlErr.Op, URL: redacted, Err: urlErr.Err}
}
