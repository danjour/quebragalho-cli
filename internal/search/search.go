package search

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

const (
	IndexFileName  = "search-index.json"
	indexSchema    = 2
	defaultLimit   = 20
	defaultContext = 80
)

type Options struct {
	Store        *sessions.Store
	RootDir      string
	Limit        int
	ContextChars int
	SessionID    string
	Type         sessions.EventType
	Reindex      bool
	Now          func() time.Time
}

type EventSummary struct {
	ID        string             `json:"id"`
	Sequence  int                `json:"sequence"`
	Type      sessions.EventType `json:"type"`
	CreatedAt string             `json:"createdAt"`
}

type Hit struct {
	Session sessions.Metadata `json:"session"`
	Event   EventSummary      `json:"event"`
	Context string            `json:"context"`
	Match   Match             `json:"match"`
}

type Match struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type Result struct {
	Query            string `json:"query"`
	NormalizedQuery  string `json:"normalizedQuery"`
	RootDir          string `json:"rootDir"`
	SearchedSessions int    `json:"searchedSessions"`
	SkippedSessions  int    `json:"skippedSessions,omitempty"`
	TotalHits        int    `json:"totalHits"`
	Hits             []Hit  `json:"hits"`
}

type Index struct {
	SchemaVersion     int          `json:"schemaVersion"`
	SessionID         string       `json:"sessionId"`
	SessionUpdatedAt  string       `json:"sessionUpdatedAt"`
	SessionEventCount int          `json:"sessionEventCount"`
	GeneratedAt       string       `json:"generatedAt"`
	Entries           []IndexEntry `json:"entries"`
}

type IndexEntry struct {
	SessionID string             `json:"sessionId"`
	EventID   string             `json:"eventId"`
	Sequence  int                `json:"sequence"`
	Type      sessions.EventType `json:"type"`
	CreatedAt string             `json:"createdAt"`
	Text      string             `json:"text"`
	EndOffset int64              `json:"endOffset,omitempty"`
}

func Sessions(query string, options Options) (Result, error) {
	normalized := NormalizeQuery(query)
	store := options.Store
	if store == nil {
		store = sessions.NewStore(sessions.StoreOptions{RootDir: options.RootDir})
	}
	limit := normalizeLimit(options.Limit)
	contextChars := normalizeContext(options.ContextChars)
	if normalized == "" || limit == 0 {
		return Result{Query: query, NormalizedQuery: normalized, RootDir: store.RootDir, Hits: []Hit{}}, nil
	}
	sessionList, err := resolveSessions(store, strings.TrimSpace(options.SessionID))
	if err != nil {
		return Result{}, err
	}
	terms := splitTerms(normalized)
	now := options.Now
	if now == nil {
		now = time.Now
	}
	result := Result{
		Query:            query,
		NormalizedQuery:  normalized,
		RootDir:          store.RootDir,
		SearchedSessions: len(sessionList),
		Hits:             []Hit{},
	}
	for _, session := range sessionList {
		index, err := LoadIndex(store, session, LoadOptions{Reindex: options.Reindex, Now: now})
		if err != nil {
			result.SkippedSessions++
			continue
		}
		for _, entry := range index.Entries {
			if options.Type != "" && entry.Type != options.Type {
				continue
			}
			match, ok := findMatch(entry.Text, normalized, terms)
			if !ok {
				continue
			}
			result.Hits = append(result.Hits, Hit{
				Session: session,
				Event: EventSummary{
					ID:        entry.EventID,
					Sequence:  entry.Sequence,
					Type:      entry.Type,
					CreatedAt: entry.CreatedAt,
				},
				Context: buildContext(entry.Text, match.Start, match.End, contextChars),
				Match:   match,
			})
			if len(result.Hits) >= limit {
				result.TotalHits = len(result.Hits)
				return result, nil
			}
		}
	}
	result.TotalHits = len(result.Hits)
	return result, nil
}

type LoadOptions struct {
	Reindex bool
	Now     func() time.Time
}

func LoadIndex(store *sessions.Store, session sessions.Metadata, options LoadOptions) (Index, error) {
	if !options.Reindex {
		index, ok := readIndex(store, session)
		if ok && current(index, session) {
			return index, nil
		}
		if ok {
			if extended, err := extendIndex(store, session, index, options.Now); err == nil {
				return extended, nil
			}
		}
	}
	return RebuildIndex(store, session, options.Now)
}

func RebuildIndex(store *sessions.Store, session sessions.Metadata, now func() time.Time) (Index, error) {
	if now == nil {
		now = time.Now
	}
	records, err := store.ReadEventRecords(session.SessionID, 0)
	if err != nil {
		return Index{}, err
	}
	index := Index{
		SchemaVersion:     indexSchema,
		SessionID:         session.SessionID,
		SessionUpdatedAt:  session.UpdatedAt,
		SessionEventCount: session.EventCount,
		GeneratedAt:       now().UTC().Format(time.RFC3339),
		Entries:           make([]IndexEntry, 0, len(records)),
	}
	for _, record := range records {
		index.Entries = append(index.Entries, indexEntry(session.SessionID, record))
	}
	if err := writeIndex(store, index); err != nil {
		return Index{}, err
	}
	return index, nil
}

func extendIndex(store *sessions.Store, session sessions.Metadata, index Index, now func() time.Time) (Index, error) {
	if now == nil {
		now = time.Now
	}
	if index.SchemaVersion != indexSchema || index.SessionID != session.SessionID {
		return Index{}, fmt.Errorf("qg search index cannot be extended")
	}
	lastSequence := 0
	startOffset := int64(0)
	anchorID := ""
	anchorEndOffset := int64(0)
	if len(index.Entries) > 0 {
		last := index.Entries[len(index.Entries)-1]
		lastSequence = last.Sequence
		anchorID = last.EventID
		anchorEndOffset = last.EndOffset
		if len(index.Entries) > 1 {
			startOffset = index.Entries[len(index.Entries)-2].EndOffset
		}
		if startOffset < 0 || anchorEndOffset <= startOffset {
			return Index{}, fmt.Errorf("qg search index cannot be extended")
		}
	}
	if index.SessionEventCount != lastSequence || session.EventCount <= lastSequence {
		return Index{}, fmt.Errorf("qg search index cannot be extended")
	}
	records, err := store.ReadEventRecords(session.SessionID, startOffset)
	if err != nil {
		return Index{}, err
	}
	if len(records) == 0 {
		return Index{}, fmt.Errorf("qg search index cannot be extended")
	}
	newRecords := records
	if len(index.Entries) > 0 {
		anchor := records[0]
		last := index.Entries[len(index.Entries)-1]
		if anchor.Event.ID != anchorID || anchor.Event.Sequence != lastSequence || anchor.EndOffset != anchorEndOffset ||
			anchor.Event.Type != last.Type || anchor.Event.CreatedAt != last.CreatedAt ||
			ExtractText(redactedPayload(anchor.Event.Payload)) != last.Text {
			return Index{}, fmt.Errorf("qg search index cannot be extended")
		}
		newRecords = records[1:]
	}
	if len(newRecords) == 0 || newRecords[len(newRecords)-1].Event.Sequence != session.EventCount {
		return Index{}, fmt.Errorf("qg search index cannot be extended")
	}
	for index, record := range newRecords {
		if record.Event.Sequence != lastSequence+1+index {
			return Index{}, fmt.Errorf("qg search index cannot be extended")
		}
	}
	extended := index
	extended.SessionUpdatedAt = session.UpdatedAt
	extended.SessionEventCount = session.EventCount
	extended.GeneratedAt = now().UTC().Format(time.RFC3339)
	extended.Entries = append([]IndexEntry{}, index.Entries...)
	for _, record := range newRecords {
		extended.Entries = append(extended.Entries, indexEntry(session.SessionID, record))
	}
	if err := writeIndex(store, extended); err != nil {
		return Index{}, err
	}
	return extended, nil
}

func indexEntry(sessionID string, record sessions.EventRecord) IndexEntry {
	event := record.Event
	return IndexEntry{
		SessionID: sessionID,
		EventID:   event.ID,
		Sequence:  event.Sequence,
		Type:      event.Type,
		CreatedAt: event.CreatedAt,
		Text:      ExtractText(redactedPayload(event.Payload)),
		EndOffset: record.EndOffset,
	}
}

func writeIndex(store *sessions.Store, index Index) error {
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return fmt.Errorf("encode QG search index: %w", err)
	}
	if err := fsutil.WriteFileAtomically(indexPath(store, index.SessionID), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write QG search index: %w", err)
	}
	return nil
}

func FormatResult(result Result) string {
	query := redaction.RedactString(strings.TrimSpace(result.Query), redaction.Options{})
	if len(result.Hits) == 0 {
		return i18n.T(i18n.FinalSearchNoMatch, query, searchedSessionsText(result.SearchedSessions))
	}
	lines := []string{i18n.T(i18n.FinalSearchHeader, foundHitsText(result.TotalHits), query)}
	for index, hit := range result.Hits {
		title := ""
		if hit.Session.Title != "" {
			title = " - " + redaction.RedactString(hit.Session.Title, redaction.Options{})
		}
		lines = append(lines, fmt.Sprintf("%d. %s #%d %s%s", index+1, redaction.RedactString(hit.Session.SessionID, redaction.Options{}), hit.Event.Sequence, redaction.RedactString(string(hit.Event.Type), redaction.Options{}), title))
		context := strings.Join(strings.Fields(redaction.RedactString(hit.Context, redaction.Options{})), " ")
		if context != "" {
			lines = append(lines, "   "+context)
		}
		details := []string{}
		if hit.Session.Cwd != "" {
			details = append(details, "cwd: "+redaction.RedactString(hit.Session.Cwd, redaction.Options{}))
		}
		if hit.Session.ModelID != "" {
			details = append(details, i18n.T(i18n.FinalSearchModel, redaction.RedactString(hit.Session.ModelID, redaction.Options{})))
		}
		if hit.Session.Provider != "" {
			details = append(details, i18n.T(i18n.FinalSearchProvider, redaction.RedactString(hit.Session.Provider, redaction.Options{})))
		}
		details = append(details, i18n.T(i18n.FinalSearchUpdated, redaction.RedactString(hit.Session.UpdatedAt, redaction.Options{})))
		lines = append(lines, "   "+strings.Join(details, " | "))
	}
	return strings.Join(lines, "\n")
}

func RedactResult(result Result) Result {
	options := redaction.Options{}
	redacted := result
	redacted.Query = redaction.RedactString(redacted.Query, options)
	redacted.NormalizedQuery = redaction.RedactString(redacted.NormalizedQuery, options)
	redacted.RootDir = redaction.RedactString(redacted.RootDir, options)
	redacted.Hits = make([]Hit, len(result.Hits))
	for index, hit := range result.Hits {
		redacted.Hits[index] = Hit{
			Session: redactMetadata(hit.Session, options),
			Event:   redactEventSummary(hit.Event, options),
			Context: redaction.RedactString(hit.Context, options),
			Match:   hit.Match,
		}
	}
	return redacted
}

func redactMetadata(session sessions.Metadata, options redaction.Options) sessions.Metadata {
	session.SessionID = redaction.RedactString(session.SessionID, options)
	session.Title = redaction.RedactString(session.Title, options)
	session.Cwd = redaction.RedactString(session.Cwd, options)
	session.ModelID = redaction.RedactString(session.ModelID, options)
	session.Provider = redaction.RedactString(session.Provider, options)
	session.ParentSessionID = redaction.RedactString(session.ParentSessionID, options)
	session.ForkedFromEventID = redaction.RedactString(session.ForkedFromEventID, options)
	session.CreatedAt = redaction.RedactString(session.CreatedAt, options)
	session.UpdatedAt = redaction.RedactString(session.UpdatedAt, options)
	session.LastEventType = sessions.EventType(redaction.RedactString(string(session.LastEventType), options))
	return session
}

func redactEventSummary(event EventSummary, options redaction.Options) EventSummary {
	event.ID = redaction.RedactString(event.ID, options)
	event.Type = sessions.EventType(redaction.RedactString(string(event.Type), options))
	event.CreatedAt = redaction.RedactString(event.CreatedAt, options)
	return event
}

func NormalizeQuery(query string) string {
	return strings.ToLower(strings.Join(strings.Fields(query), " "))
}

func ExtractText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64, float32, int, int64, bool:
		return fmt.Sprint(typed)
	case []any:
		parts := []string{}
		for _, item := range typed {
			if text := ExtractText(item); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, " ")
	case map[string]any:
		parts := []string{}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			parts = append(parts, key)
			item := typed[key]
			if text := ExtractText(item); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, " ")
	default:
		return fmt.Sprint(typed)
	}
}

func resolveSessions(store *sessions.Store, sessionID string) ([]sessions.Metadata, error) {
	if sessionID == "" {
		return store.List()
	}
	session, err := store.Get(sessionID)
	if err != nil {
		return []sessions.Metadata{}, err
	}
	if session == nil {
		return []sessions.Metadata{}, fmt.Errorf("qg session not found: %s", sessionID)
	}
	return []sessions.Metadata{*session}, nil
}

func readIndex(store *sessions.Store, session sessions.Metadata) (Index, bool) {
	data, err := os.ReadFile(indexPath(store, session.SessionID))
	if err != nil {
		return Index{}, false
	}
	var index Index
	if err := json.Unmarshal(data, &index); err != nil {
		return Index{}, false
	}
	return index, true
}

func current(index Index, session sessions.Metadata) bool {
	return index.SchemaVersion == indexSchema &&
		index.SessionID == session.SessionID &&
		index.SessionUpdatedAt == session.UpdatedAt &&
		index.SessionEventCount == session.EventCount &&
		len(index.Entries) == session.EventCount
}

func redactedPayload(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return redaction.RedactString(string(raw), redaction.Options{})
	}
	return redaction.RedactValue(payload, redaction.Options{})
}

func findMatch(text string, query string, terms []string) (Match, bool) {
	lowered, offsets := lowerWithOffsets(text)
	mapBack := func(start, end int) Match {
		return Match{Start: offsets[start], End: offsets[end]}
	}
	if index := strings.Index(lowered, query); index >= 0 {
		return mapBack(index, index+len(query)), true
	}
	first := -1
	last := -1
	for _, term := range terms {
		index := strings.Index(lowered, term)
		if index < 0 {
			return Match{}, false
		}
		if first < 0 || index < first {
			first = index
		}
		if end := index + len(term); end > last {
			last = end
		}
	}
	if first < 0 {
		return Match{}, false
	}
	return mapBack(first, last), true
}

func lowerWithOffsets(text string) (string, []int) {
	var lowered strings.Builder
	lowered.Grow(len(text))
	offsets := make([]int, 0, len(text)+1)
	for index, glyph := range text {
		lower := unicode.ToLower(glyph)
		for range utf8.RuneLen(lower) {
			offsets = append(offsets, index)
		}
		lowered.WriteRune(lower)
	}
	offsets = append(offsets, len(text))
	return lowered.String(), offsets
}

func buildContext(text string, start int, end int, contextChars int) string {
	left := snapRuneStart(text, start-contextChars)
	right := snapRuneStart(text, end+contextChars)
	return strings.TrimSpace(text[left:right])
}

func snapRuneStart(text string, index int) int {
	if index <= 0 {
		return 0
	}
	if index >= len(text) {
		return len(text)
	}
	for index > 0 && !utf8.RuneStart(text[index]) {
		index--
	}
	return index
}

func splitTerms(query string) []string {
	if query == "" {
		return nil
	}
	return strings.Fields(query)
}

func normalizeLimit(limit int) int {
	if limit == 0 {
		return defaultLimit
	}
	if limit < 0 {
		return 0
	}
	return limit
}

func normalizeContext(contextChars int) int {
	if contextChars == 0 {
		return defaultContext
	}
	if contextChars < 0 {
		return 0
	}
	return contextChars
}

func indexPath(store *sessions.Store, sessionID string) string {
	return filepath.Join(store.RootDir, sessionID, IndexFileName)
}

func searchedSessionsText(value int) string {
	if value == 1 {
		return i18n.T(i18n.FinalSearchSearchedOne)
	}
	return i18n.T(i18n.FinalSearchSearchedOther, value)
}

func foundHitsText(total int) string {
	if total == 1 {
		return i18n.T(i18n.FinalSearchFoundOne)
	}
	return i18n.T(i18n.FinalSearchFoundOther, total)
}
