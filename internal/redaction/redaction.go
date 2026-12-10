package redaction

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	RedactedSecret    = "[REDACTED]"
	CircularReference = "[Circular]"
	maxDepthDefault   = 16
)

type Options struct {
	Replacement        string
	ExtraSensitiveKeys []string
	ExtraSecretValues  []string
	MaxDepth           int
}

type RedactedError struct {
	Name    string         `json:"name"`
	Message string         `json:"message"`
	Stack   string         `json:"stack,omitempty"`
	Fields  map[string]any `json:"fields,omitempty"`
}

var sensitiveKeys = map[string]struct{}{
	"access_token":          {},
	"anthropic_api_key":     {},
	"api_key":               {},
	"apikey":                {},
	"auth_token":            {},
	"authorization":         {},
	"aws_secret_access_key": {},
	"aws_session_token":     {},
	"bearer":                {},
	"bearer_token":          {},
	"client_secret":         {},
	"cookie":                {},
	"credential":            {},
	"credentials":           {},
	"gemini_api_key":        {},
	"github_token":          {},
	"gitlab_token":          {},
	"google_api_key":        {},
	"id_token":              {},
	"jwt":                   {},
	"npm_token":             {},
	"oauth_token":           {},
	"openai_api_key":        {},
	"passphrase":            {},
	"password":              {},
	"private_key":           {},
	"proxy_authorization":   {},
	"refresh_token":         {},
	"secret":                {},
	"session_token":         {},
	"set_cookie":            {},
	"token":                 {},
	"x_api_key":             {},
	"qg_api_key":            {},
}

var openaiKeyPattern = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`)

type textSecret struct {
	markers []string
	re      *regexp.Regexp
}

var textSecretPatterns = []textSecret{
	{[]string{"sk-ant-"}, regexp.MustCompile(`\bsk-ant-(?:api\d{2}-)?[A-Za-z0-9_-]{20,}`)},
	{[]string{"github_pat_"}, regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{22,}`)},
	{[]string{"gh"}, regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}`)},
	{[]string{"glpat-"}, regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{12,}`)},
	{[]string{"AIza"}, regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35,}`)},
	{[]string{"xox"}, regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`)},
	{[]string{"AKIA", "ASIA"}, regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}`)},
	{[]string{"eyJ"}, regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	{[]string{"eyJ"}, regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
}

var (
	privateKeyPattern       = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
	jsonStringPattern       = regexp.MustCompile(`("([^"\\]*(?:\\.[^"\\]*)*)"\s*:\s*)"([^"\\]*(?:\\.[^"\\]*)*)"`)
	assignPattern           = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_.-]*)(\s*=\s*)(?:"([^"]*)"|'([^']*)'|([^\s&]+))`)
	headerPattern           = regexp.MustCompile(`(?i)\b(authorization|proxy-authorization)\s*:\s*(?:(bearer|basic|token|apikey|api-key|digest|negotiate|oauth|aws4-hmac-sha256)\s+)?([^\r\n]+)`)
	secretHeader            = regexp.MustCompile(`(?i)\b(x-api-key|api-key|cookie|set-cookie)\s*:\s*([^\r\n]+)`)
	apiKeyAssignmentPattern = regexp.MustCompile(`(?i)(api[_-]?key)(["']?\s*[:=]\s*|\s+)(["']?)([^\s"',)]+)`)
	bareBearerPattern       = regexp.MustCompile(`(?i)\b(bearer)(\s+)(["']?)([A-Za-z0-9._~+/=-]+)`)
	queryPattern            = regexp.MustCompile(`([?&])([^=&#\s]+)=([^&#\s]+)`)
)

func IsSensitiveKey(key string, options Options) bool {
	normalized := normalizeKey(key)
	if normalized == "" {
		return false
	}
	if _, ok := sensitiveKeys[normalized]; ok {
		return true
	}
	for _, extra := range options.ExtraSensitiveKeys {
		if normalizeKey(extra) == normalized {
			return true
		}
	}
	return keyLooksSensitive(normalized)
}

func isSensitiveValueKey(key string, options Options) bool {
	if IsSensitiveKey(key, options) {
		return true
	}
	return normalizeKey(key) == "pwd"
}

var secretKeySegments = map[string]struct{}{
	"password":    {},
	"passwd":      {},
	"passphrase":  {},
	"secret":      {},
	"credential":  {},
	"credentials": {},
	"apikey":      {},
}

var compactSensitiveSuffixes = []string{
	"apikey",
	"clientsecret",
	"accesstoken",
	"refreshtoken",
	"idtoken",
	"privatekey",
}

func compactSuffixAtSegmentBoundary(normalized, compact, suffix string) bool {
	if !strings.HasSuffix(compact, suffix) {
		return false
	}
	start := len(compact) - len(suffix)
	if start == 0 {
		return true
	}
	compactIndex := 0
	for index := 0; index < len(normalized); index++ {
		if normalized[index] != '_' {
			compactIndex++
			continue
		}
		if compactIndex == start {
			return true
		}
	}
	return false
}

func keyLooksSensitive(normalized string) bool {
	compact := strings.ReplaceAll(normalized, "_", "")
	for _, suffix := range compactSensitiveSuffixes {
		if compactSuffixAtSegmentBoundary(normalized, compact, suffix) {
			return true
		}
	}
	segments := strings.Split(normalized, "_")
	for i, seg := range segments {
		if _, ok := secretKeySegments[seg]; ok {
			return true
		}
		if seg == "token" && i > 0 && i == len(segments)-1 {
			switch segments[i-1] {
			case "valid", "invalid", "paid":
				continue
			}
			return true
		}
		if seg == "key" && i > 0 {
			switch segments[i-1] {
			case "api", "private":
				return true
			}
		}
	}
	return false
}

func RedactString(value string, options Options) string {
	replacement := replacement(options)
	redacted := value
	if len(options.ExtraSecretValues) > 0 {
		secrets := append([]string{}, options.ExtraSecretValues...)
		sort.SliceStable(secrets, func(i, j int) bool {
			return len(secrets[i]) > len(secrets[j])
		})
		for _, secret := range secrets {
			if strings.TrimSpace(secret) != "" {
				redacted = strings.ReplaceAll(redacted, secret, replacement)
			}
		}
	}

	if strings.Contains(redacted, "-----BEGIN") {
		redacted = privateKeyPattern.ReplaceAllString(redacted, replacement)
	}
	redacted = headerPattern.ReplaceAllStringFunc(redacted, func(match string) string {
		groups := headerPattern.FindStringSubmatch(match)
		if len(groups) < 4 || !looksLikeAssignedSecretLiteral(strings.TrimSpace(groups[3])) {
			return match
		}
		if groups[2] != "" {
			return groups[1] + ": " + groups[2] + " " + replacement
		}
		return groups[1] + ": " + replacement
	})
	redacted = secretHeader.ReplaceAllStringFunc(redacted, func(match string) string {
		groups := secretHeader.FindStringSubmatch(match)
		if len(groups) < 3 || !looksLikeAssignedSecretLiteral(strings.TrimSpace(groups[2])) {
			return match
		}
		return groups[1] + ": " + replacement
	})
	if strings.Contains(redacted, `"`) {
		redacted = jsonStringPattern.ReplaceAllStringFunc(redacted, func(match string) string {
			parts := jsonStringPattern.FindStringSubmatch(match)
			if len(parts) < 4 || !shouldRedactTextValueForKey(parts[2], parts[3], true, false, options) {
				return match
			}
			return parts[1] + `"` + replacement + `"`
		})
	}
	if strings.Contains(redacted, "=") {
		redacted = assignPattern.ReplaceAllStringFunc(redacted, func(match string) string {
			parts := assignPattern.FindStringSubmatch(match)
			if len(parts) < 6 {
				return match
			}
			value, quoted := assignedPatternValue(parts)
			if !shouldRedactTextValueForKey(parts[1], value, quoted, true, options) {
				return match
			}
			if parts[3] != "" {
				return parts[1] + parts[2] + `"` + replacement + `"`
			}
			if parts[4] != "" {
				return parts[1] + parts[2] + `'` + replacement + `'`
			}
			return parts[1] + parts[2] + replacement
		})
	}
	redacted = apiKeyAssignmentPattern.ReplaceAllStringFunc(redacted, func(match string) string {
		parts := apiKeyAssignmentPattern.FindStringSubmatch(match)
		if len(parts) < 5 || !looksLikeTokenLiteral(parts[4], parts[3] != "") {
			return match
		}
		return parts[1] + parts[2] + parts[3] + replacement
	})
	redacted = bareBearerPattern.ReplaceAllStringFunc(redacted, func(match string) string {
		parts := bareBearerPattern.FindStringSubmatch(match)
		if len(parts) < 5 || !looksLikeTokenLiteral(parts[4], parts[3] != "") {
			return match
		}
		return parts[1] + parts[2] + parts[3] + replacement
	})
	redacted = redactURLPasswords(redacted, replacement)
	if strings.Contains(redacted, "=") {
		redacted = queryPattern.ReplaceAllStringFunc(redacted, func(match string) string {
			parts := queryPattern.FindStringSubmatch(match)
			if len(parts) < 4 || !shouldRedactTextValueForKey(parts[2], parts[3], false, false, options) {
				return match
			}
			return parts[1] + parts[2] + "=" + replacement
		})
	}
	if strings.Contains(redacted, "sk-") {
		redacted = openaiKeyPattern.ReplaceAllStringFunc(redacted, func(match string) string {
			if !knownOpenAIKeyPrefix(match) && !secretMatchHasDigit(match) {
				return match
			}
			return replacement
		})
	}
	for _, pattern := range textSecretPatterns {
		if !containsAnyMarker(redacted, pattern.markers) {
			continue
		}
		redacted = pattern.re.ReplaceAllString(redacted, replacement)
	}
	return redacted
}

func containsAnyMarker(text string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func knownOpenAIKeyPrefix(match string) bool {
	return strings.HasPrefix(match, "sk-proj-") ||
		strings.HasPrefix(match, "sk-svcacct-") ||
		strings.HasPrefix(match, "sk-admin-")
}

func secretMatchHasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

var identifierChainPattern = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(?:\.[A-Za-z_$][A-Za-z0-9_$]*)+$`)

func assignedPatternValue(parts []string) (string, bool) {
	if parts[3] != "" {
		return parts[3], true
	}
	if parts[4] != "" {
		return parts[4], true
	}
	return parts[5], false
}

func shouldRedactTextValueForKey(key, value string, quoted bool, strictAPIKey bool, options Options) bool {
	if !IsSensitiveKey(key, options) || !looksLikeAssignedSecretLiteral(value) {
		return false
	}
	if strictAPIKey && isAPIKeyName(normalizeKey(key)) {
		return looksLikeTokenLiteral(value, quoted)
	}
	return true
}

func isAPIKeyName(normalized string) bool {
	return normalized == "apikey" || normalized == "api_key" ||
		strings.HasSuffix(normalized, "_apikey") || strings.HasSuffix(normalized, "_api_key")
}

func looksLikeAssignedSecretLiteral(value string) bool {
	return value != "" && !looksLikePlaceholderValue(value) && !looksLikeCodeExpression(value)
}

func looksLikeTokenLiteral(value string, quoted bool) bool {
	if value == "" || looksLikePlaceholderValue(value) || looksLikeCodeExpression(value) {
		return false
	}
	if !secretMatchHasLetter(value) {
		return false
	}
	if quoted {
		if len(value) < 16 || !tokenChars(value, true) {
			return false
		}
		return secretMatchHasDigit(value) || strings.ContainsAny(value, "-_")
	}
	return len(value) >= 20 && tokenChars(value, false) && secretMatchHasDigit(value)
}

func secretMatchHasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func tokenChars(value string, quoted bool) bool {
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			continue
		}
		if quoted && (r == '.' || r == '+' || r == '/' || r == '=' || r == '~') {
			continue
		}
		return false
	}
	return true
}

func looksLikeCodeExpression(value string) bool {
	if strings.ContainsAny(value, "(){}[]$") {
		return true
	}
	return identifierChainPattern.MatchString(value)
}

func looksLikePlaceholderValue(value string) bool {
	lower := strings.ToLower(strings.Trim(value, "\"'"))
	fields := strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, field := range fields {
		switch field {
		case "your", "placeholder", "example", "sample", "dummy", "replace", "changeme", "change", "insert", "todo":
			return true
		}
	}
	return false
}

func RedactValue(value any, options Options) any {
	return redactReflect(reflect.ValueOf(value), redactionContext{
		options:     options,
		replacement: replacement(options),
		maxDepth:    maxDepth(options),
		seen:        map[uintptr]struct{}{},
	}, 0)
}

func RedactError(err error, options Options) RedactedError {
	if err == nil {
		return RedactedError{Name: "Error", Message: ""}
	}
	redacted := RedactedError{
		Name:    errorName(err),
		Message: RedactString(err.Error(), options),
	}
	fields := exportedFields(reflect.ValueOf(err), options)
	if len(fields) > 0 {
		redacted.Fields = fields
	}
	var stackTracer interface{ StackTrace() fmt.Stringer }
	if errors.As(err, &stackTracer) {
		redacted.Stack = RedactString(stackTracer.StackTrace().String(), options)
	}
	return redacted
}

func ErrorMessage(err error, options Options) string {
	return RedactError(err, options).Message
}

type redactionContext struct {
	options     Options
	replacement string
	maxDepth    int
	seen        map[uintptr]struct{}
}

func redactReflect(value reflect.Value, context redactionContext, depth int) any {
	if !value.IsValid() {
		return nil
	}
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if depth >= context.maxDepth {
		return "[MaxDepth]"
	}

	switch value.Kind() {
	case reflect.String:
		return RedactString(value.String(), context.options)
	case reflect.Bool:
		return value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return value.Uint()
	case reflect.Float32, reflect.Float64:
		return value.Float()
	case reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		ptr := value.Pointer()
		if _, ok := context.seen[ptr]; ok {
			return CircularReference
		}
		context.seen[ptr] = struct{}{}
		out := redactReflect(value.Elem(), context, depth+1)
		delete(context.seen, ptr)
		return out
	case reflect.Map:
		if value.IsNil() {
			return nil
		}
		ptr := value.Pointer()
		if _, ok := context.seen[ptr]; ok {
			return CircularReference
		}
		context.seen[ptr] = struct{}{}
		out := make(map[string]any, value.Len())
		iter := value.MapRange()
		for iter.Next() {
			key := fmt.Sprint(redactReflect(iter.Key(), context, depth+1))
			if isSensitiveValueKey(key, context.options) {
				out[key] = context.replacement
				continue
			}
			out[key] = redactReflect(iter.Value(), context, depth+1)
		}
		delete(context.seen, ptr)
		return out
	case reflect.Slice, reflect.Array:
		out := make([]any, value.Len())
		for index := 0; index < value.Len(); index++ {
			out[index] = redactReflect(value.Index(index), context, depth+1)
		}
		return out
	case reflect.Struct:
		if value.CanInterface() {
			if err, ok := value.Interface().(error); ok {
				return RedactError(err, context.options)
			}
		}
		out := make(map[string]any, value.NumField())
		valueType := value.Type()
		for index := 0; index < value.NumField(); index++ {
			field := valueType.Field(index)
			if field.PkgPath != "" {
				continue
			}
			name := field.Name
			if tag := field.Tag.Get("json"); tag != "" {
				name = strings.Split(tag, ",")[0]
				if name == "-" {
					continue
				}
			}
			if isSensitiveValueKey(name, context.options) {
				out[name] = context.replacement
				continue
			}
			out[name] = redactReflect(value.Field(index), context, depth+1)
		}
		return out
	default:
		if value.CanInterface() {
			return value.Interface()
		}
		return fmt.Sprint(value)
	}
}

func exportedFields(value reflect.Value, options Options) map[string]any {
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]any{}
	context := redactionContext{
		options:     options,
		replacement: replacement(options),
		maxDepth:    maxDepth(options),
		seen:        map[uintptr]struct{}{},
	}
	valueType := value.Type()
	for index := 0; index < value.NumField(); index++ {
		field := valueType.Field(index)
		if field.PkgPath != "" {
			continue
		}
		name := field.Name
		if isSensitiveValueKey(name, options) {
			fields[name] = context.replacement
		} else {
			fields[name] = redactReflect(value.Field(index), context, 1)
		}
	}
	return fields
}

func errorName(err error) string {
	name := reflect.TypeOf(err).String()
	if name == "" {
		return "Error"
	}
	return name
}

func replacement(options Options) string {
	if options.Replacement != "" {
		return options.Replacement
	}
	return RedactedSecret
}

func maxDepth(options Options) int {
	if options.MaxDepth > 0 {
		return options.MaxDepth
	}
	return maxDepthDefault
}

func normalizeKey(key string) string {
	key = strings.TrimSpace(key)
	var builder strings.Builder
	var lastUnderscore bool
	var prev rune
	var hasPrev bool
	for _, r := range key {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if hasPrev && !lastUnderscore && unicode.IsLower(prev) && unicode.IsUpper(r) {
				builder.WriteByte('_')
			}
			builder.WriteRune(unicode.ToLower(r))
			lastUnderscore = false
			prev = r
			hasPrev = true
			continue
		}
		if !lastUnderscore {
			builder.WriteByte('_')
			lastUnderscore = true
		}
		hasPrev = false
	}
	return strings.Trim(builder.String(), "_")
}

var urlWithCredsPattern = regexp.MustCompile(`\b(?:https?|wss?|ftp)://[^\s]+`)

func redactURLPasswords(value string, replacement string) string {
	if !strings.Contains(value, "://") {
		return value
	}
	return urlWithCredsPattern.ReplaceAllStringFunc(value, func(candidate string) string {
		parsed, err := url.Parse(candidate)
		if err != nil || parsed.User == nil {
			return candidate
		}
		if _, hasPassword := parsed.User.Password(); !hasPassword {
			return candidate
		}
		parsed.User = url.UserPassword(parsed.User.Username(), replacement)
		return parsed.String()
	})
}
