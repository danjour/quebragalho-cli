package sessions

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type ExecMode string

const (
	ModeNew    ExecMode = "new"
	ModeResume ExecMode = "resume"
	ModeFork   ExecMode = "fork"
)

type ExecError struct {
	message string
}

func (err ExecError) Error() string {
	return err.message
}

type PrepareExecOptions struct {
	Store            *Store
	SessionID        string
	Title            string
	Cwd              string
	ModelID          string
	Provider         string
	ProviderName     string
	ProviderAccounts map[string]string
	ReasoningEffort  string
	Tag              string
	Depth            int
	CallingSessionID string
	CallingToolUseID string
	AgentName        string
	TaskID           string
	Resume           string
	ResumeLatest     bool
	Fork             string
}

type PreparedExec struct {
	Mode          ExecMode
	Session       Metadata
	ContextEvents []Event
	Store         *Store
}

// Child sessions stay out of the ordinary resume picker. Only a specialist
// resuming its own parent's task can request their history.
func (m *Metadata) CanResumeExec(tag, parentID string) bool {
	return IsResumableKind(m.SessionKind) ||
		(m.SessionKind == SessionKindChild && m.Tag == "specialist" && tag == m.Tag &&
			m.ParentSessionID != "" && parentID == m.ParentSessionID)
}

// SpecialistRoute never interprets the transport (e.g. openai) as a profile.
// Older metadata can only be disambiguated by a saved continuation.
func (store *Store) SpecialistRoute(session Metadata) (provider, model string, err error) {
	provider, model = session.ProviderName, session.ModelID
	if provider == "" {
		snap, err := store.ReadContinuation(session.SessionID)
		if err != nil {
			return "", "", fmt.Errorf("read original specialist route: %w", err)
		}
		if snap != nil {
			provider, model = strings.TrimSpace(snap.Provider), strings.TrimSpace(snap.ModelID)
		}
	}
	if provider == "" || model == "" {
		return "", "", fmt.Errorf("cannot determine original provider and model for specialist session %q", session.SessionID)
	}
	return provider, model, nil
}

func PrepareExec(options PrepareExecOptions) (PreparedExec, error) {
	resumeID := strings.TrimSpace(options.Resume)
	forkID := strings.TrimSpace(options.Fork)
	if (resumeID != "" || options.ResumeLatest) && forkID != "" {
		return PreparedExec{}, ExecError{"Use either --resume or --fork, not both."}
	}

	store := options.Store
	if store == nil {
		store = NewStore(StoreOptions{})
	}

	if forkID != "" {
		parent, err := store.Get(forkID)
		if err != nil {
			return PreparedExec{}, err
		}
		if parent == nil {
			return PreparedExec{}, ExecError{"QG session not found: " + forkID}
		}
		contextEvents, err := readExecContextEvents(store, parent.SessionID)
		if err != nil {
			return PreparedExec{}, err
		}
		session, err := store.Fork(parent.SessionID, ForkInput{
			SessionID:        options.SessionID,
			Title:            envstr.FirstNonEmpty(options.Title, forkTitle(parent.Title)),
			Cwd:              options.Cwd,
			ModelID:          options.ModelID,
			Provider:         options.Provider,
			ProviderName:     options.ProviderName,
			ProviderAccounts: options.ProviderAccounts,
			ReasoningEffort:  options.ReasoningEffort,
		})
		if err != nil {
			return PreparedExec{}, err
		}
		return PreparedExec{Mode: ModeFork, Session: session, ContextEvents: contextEvents, Store: store}, nil
	}

	if resumeID != "" || options.ResumeLatest {
		sessionID := resumeID
		if sessionID == "" && options.ResumeLatest {
			latest, err := store.LatestResumable()
			if err != nil {
				return PreparedExec{}, err
			}
			if latest == nil {
				return PreparedExec{}, ExecError{"No QG sessions available to resume."}
			}
			sessionID = latest.SessionID
		}
		session, err := store.Get(sessionID)
		if err != nil {
			return PreparedExec{}, err
		}
		if session == nil {
			return PreparedExec{}, ExecError{"QG session not found: " + sessionID}
		}
		if !session.CanResumeExec(options.Tag, options.CallingSessionID) {
			return PreparedExec{}, ExecError{"QG session is not resumable: " + sessionID}
		}
		if session.SessionKind == SessionKindChild {
			provider, model, err := store.SpecialistRoute(*session)
			if err != nil {
				return PreparedExec{}, err
			}
			// A deleted profile can turn "profile/model" into a gateway ID on
			// the default provider. Check the actual route before reading history.
			if !strings.EqualFold(provider, options.ProviderName) || model != options.ModelID {
				return PreparedExec{}, ExecError{"Original specialist provider or model unavailable: " + sessionID}
			}
		}
		contextEvents, err := readExecContextEvents(store, session.SessionID)
		if err != nil {
			return PreparedExec{}, err
		}
		return PreparedExec{Mode: ModeResume, Session: *session, ContextEvents: contextEvents, Store: store}, nil
	}

	createInput := CreateInput{
		SessionID:       options.SessionID,
		Title:           options.Title,
		Cwd:             options.Cwd,
		ModelID:         options.ModelID,
		Provider:        options.Provider,
		ProviderName:    options.ProviderName,
		ReasoningEffort: options.ReasoningEffort,
		Tag:             options.Tag,
		Depth:           options.Depth,
	}
	if strings.TrimSpace(options.CallingSessionID) != "" {
		parentSessionID := strings.TrimSpace(options.CallingSessionID)
		parent, err := store.Get(parentSessionID)
		if err != nil {
			return PreparedExec{}, err
		}
		if parent == nil {
			return PreparedExec{}, ExecError{"QG parent session not found: " + parentSessionID}
		}
		createInput.SessionKind = SessionKindChild
		createInput.ParentSessionID = parent.SessionID
		createInput.RootSessionID = envstr.FirstNonEmpty(parent.RootSessionID, parent.SessionID)
		createInput.ProviderName = envstr.FirstNonEmpty(createInput.ProviderName, parent.ProviderName)
		createInput.ProviderAccounts = cloneProviderAccounts(firstNonEmptyProviderAccounts(options.ProviderAccounts, parent.ProviderAccounts))
		createInput.ReasoningEffort = envstr.FirstNonEmpty(createInput.ReasoningEffort, parent.ReasoningEffort)
		createInput.AgentName = strings.TrimSpace(options.AgentName)
		createInput.TaskID = strings.TrimSpace(envstr.FirstNonEmpty(options.TaskID, options.SessionID))
		createInput.SpawnedFromEventID = strings.TrimSpace(options.CallingToolUseID)
	}
	session, err := store.Create(createInput)
	if err != nil {
		return PreparedExec{}, err
	}
	return PreparedExec{Mode: ModeNew, Session: session, ContextEvents: []Event{}, Store: store}, nil
}

func readExecContextEvents(store *Store, sessionID string) ([]Event, error) {
	contextEvents, err := store.ReadRehydratedEvents(sessionID)
	if err == nil {
		return contextEvents, nil
	}
	rawEvents, rawErr := store.ReadEvents(sessionID)
	if rawErr != nil {
		return nil, err
	}
	log.Printf("qg sessions: failed to rehydrate compaction events for %s; falling back to raw events: %v", sessionID, err)
	return rawEvents, nil
}

const (
	execContextTotalBudgetBytes        = 48 * 1024
	execContextLastAssistantLimitBytes = 24 * 1024
	execContextLastAssistantEdgeBytes  = 12 * 1024
	execContextEventLimitBytes         = 2 * 1024
	execContextEventEdgeBytes          = 1 * 1024
)

func FormatExecPrompt(prompt string, prepared PreparedExec) string {
	if prepared.Mode == ModeNew || len(prepared.ContextEvents) == 0 {
		return prompt
	}
	events := promptContextEvents(prepared.ContextEvents)

	lastAssistant := -1
	firstUser := -1
	for index, event := range events {
		if event.Type != EventMessage {
			continue
		}
		role := payloadRole(event.Payload)
		if role == "assistant" {
			lastAssistant = index
		}
		if role == "user" && firstUser == -1 {
			firstUser = index
		}
	}

	lines := make([]string, len(events))
	sizes := make([]int, len(events))
	for index, event := range events {
		label, body := execContextLabelAndBody(event, index == lastAssistant)
		line := fmt.Sprintf("- #%d %s: %s", event.Sequence, label, body)
		lines[index] = line
		sizes[index] = len(line)
	}
	kept := selectExecContext(len(events), firstUser, lastAssistant, sizes)

	out := make([]string, 0, len(events)+1)
	gap := 0
	flushGap := func() {
		if gap > 0 {
			out = append(out, fmt.Sprintf("- … [%d events omitted] …", gap))
			gap = 0
		}
	}
	for index := range events {
		if !kept[index] {
			gap++
			continue
		}
		flushGap()
		out = append(out, lines[index])
	}
	flushGap()
	label := "Continuing"
	sessionID := prepared.Session.SessionID
	if prepared.Mode == ModeFork {
		label = "Forked from"
		if prepared.Session.ParentSessionID != "" {
			sessionID = prepared.Session.ParentSessionID
		}
	}
	return strings.Join([]string{
		fmt.Sprintf("%s QG session %s.", label, sessionID),
		"Previous session context:",
		strings.Join(out, "\n"),
		"",
		"Current user request:",
		prompt,
	}, "\n")
}

func execContextLabelAndBody(event Event, isLastAssistant bool) (string, string) {
	if event.Type == EventMessage {
		role := payloadRole(event.Payload)
		if role == "" {
			return string(event.Type), limitWithOmission(normalizePayloadText(event.Payload), execContextEventLimitBytes, execContextEventEdgeBytes, execContextEventEdgeBytes)
		}
		full := messageContentText(event.Payload)
		if isLastAssistant {
			return role, limitWithOmission(full, execContextLastAssistantLimitBytes, execContextLastAssistantEdgeBytes, execContextLastAssistantEdgeBytes)
		}
		return role, limitWithOmission(full, execContextEventLimitBytes, execContextEventEdgeBytes, execContextEventEdgeBytes)
	}
	return string(event.Type), limitWithOmission(normalizePayloadText(event.Payload), execContextEventLimitBytes, execContextEventEdgeBytes, execContextEventEdgeBytes)
}

func selectExecContext(count, firstUser, lastAssistant int, sizes []int) []bool {
	kept := make([]bool, count)
	pinned := func(index int) bool {
		return index == firstUser || index == lastAssistant
	}
	total := 0
	for index, size := range sizes {
		if pinned(index) {
			kept[index] = true
			total += size
		}
	}
	if total > execContextTotalBudgetBytes {
		return kept
	}
	for index := count - 1; index >= 0; index-- {
		if kept[index] {
			continue
		}
		if total+sizes[index] > execContextTotalBudgetBytes {
			break
		}
		kept[index] = true
		total += sizes[index]
	}
	return kept
}

func messageContentText(payload json.RawMessage) string {
	if len(payload) == 0 {
		return normalizePayloadText(payload)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return normalizePayloadText(payload)
	}
	raw, ok := fields["content"]
	if !ok {
		return normalizePayloadText(payload)
	}
	var content string
	if err := json.Unmarshal(raw, &content); err == nil {
		return strings.Join(strings.Fields(content), " ")
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return normalizePayloadText(payload)
	}
	var texts []string
	for _, part := range parts {
		var block struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(part, &block); err != nil {
			continue
		}
		if block.Type == "text" && block.Text != "" {
			texts = append(texts, block.Text)
		}
	}
	return strings.Join(strings.Fields(strings.Join(texts, "")), " ")
}

func normalizePayloadText(payload any) string {
	text := extractText(payload)
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		data, err := json.Marshal(payload)
		if err != nil {
			return "{}"
		}
		text = string(data)
	}
	return text
}

func limitWithOmission(text string, limit, headSize, tailSize int) string {
	if len(text) <= limit {
		return text
	}
	head := truncateUTF8(text, headSize)
	tail := tailSliceUTF8(text, tailSize)
	omitted := len(text) - len(head) - len(tail)
	if omitted < 0 {
		omitted = 0
	}
	return head + fmt.Sprintf("… [%d bytes omitted] …", omitted) + tail
}

func tailSliceUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	start := len(s) - n
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}

// Nothing names the files, so the next turn re-reads them from scratch (#913).
func promptContextEvents(events []Event) []Event {
	const maxPromptContextEvents = 80
	const maxPromptContextTailEvents = 24

	lastSpoken := -1
	for index, event := range events {
		if event.Type == EventMessage && payloadRole(event.Payload) == "assistant" {
			lastSpoken = index
		}
	}

	conversation := make([]Event, 0, len(events))
	tail := make([]Event, 0, maxPromptContextTailEvents)
	for index, event := range events {
		switch event.Type {
		case EventMessage, EventCompaction, EventSessionFork, EventSessionChild, EventSpecialistStart, EventSpecialistStop, EventError:
			conversation = append(conversation, event)
		case EventToolCall:
			if index > lastSpoken {
				tail = append(tail, toolCallIdentity(event))
			}
		case EventToolResult:
			if index > lastSpoken {
				tail = append(tail, toolResultOutcome(event))
			}
		}
	}
	if len(conversation) == 0 && len(tail) == 0 {
		conversation = append(conversation, events...)
	}
	if len(conversation) > maxPromptContextEvents {
		conversation = conversation[len(conversation)-maxPromptContextEvents:]
	}
	tailBudget := min(maxPromptContextTailEvents, maxPromptContextEvents-len(conversation))
	if tailBudget < 0 {
		tailBudget = 0
	}
	if len(tail) > tailBudget {
		tail = tail[len(tail)-tailBudget:]
	}
	if len(tail) == 0 {
		return conversation
	}
	merged := make([]Event, 0, len(conversation)+len(tail))
	merged = append(merged, conversation...)
	merged = append(merged, tail...)
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].Sequence < merged[j].Sequence })
	return merged
}

var toolCallIdentityKeys = map[string]bool{
	"path": true, "file": true, "file_path": true, "filepath": true, "filename": true,
	"dir": true, "directory": true, "cwd": true, "workdir": true,
	"pattern": true, "glob": true, "query": true, "regex": true, "expression": true,
	"match": true,
	"url":   true, "name": true,
	"offset": true, "limit": true,
	"start_line": true, "end_line": true, "max_lines": true,
	"byte_offset": true, "byte_limit": true,
}

var toolCallIdentityKeysByTool = map[string]map[string]bool{
	"grep": {"search": true},
}

func retainedIdentityValue(value any) (any, bool) {
	switch typed := value.(type) {
	case string:
		return redaction.RedactString(typed, redaction.Options{}), true
	case float64, int, int64, bool, json.Number:
		return typed, true
	default:
		return nil, false
	}
}

func toolCallIdentityKeyAllowed(toolName, key string) bool {
	lowered := strings.ToLower(key)
	if toolCallIdentityKeys[lowered] {
		return true
	}
	return toolCallIdentityKeysByTool[strings.ToLower(strings.TrimSpace(toolName))][lowered]
}

var toolCallIdentityFields = []string{"id", "toolCallId", "name"}

func toolCallIdentity(event Event) Event {
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(event.Payload, &decoded); err != nil {
		event.Payload = json.RawMessage(`{}`)
		return event
	}
	projected := map[string]json.RawMessage{}
	for _, field := range toolCallIdentityFields {
		if value, present := decoded[field]; present {
			projected[field] = value
		}
	}
	toolName := ""
	if raw, present := decoded["name"]; present {
		_ = json.Unmarshal(raw, &toolName)
	}
	kept := map[string]any{}
	if raw, present := decoded["arguments"]; present {
		var argumentsText string
		if err := json.Unmarshal(raw, &argumentsText); err == nil {
			var arguments map[string]any
			if err := json.Unmarshal([]byte(argumentsText), &arguments); err == nil {
				for key, value := range arguments {
					if !toolCallIdentityKeyAllowed(toolName, key) {
						continue
					}
					if retained, ok := retainedIdentityValue(value); ok {
						kept[key] = retained
					}
				}
			}
		}
	}
	if len(kept) > 0 {
		if reduced, err := json.Marshal(kept); err == nil {
			if quoted, err := json.Marshal(string(reduced)); err == nil {
				projected["arguments"] = quoted
			}
		}
	}
	rebuilt, err := json.Marshal(projected)
	if err != nil {
		event.Payload = json.RawMessage(`{}`)
		return event
	}
	event.Payload = json.RawMessage(rebuilt)
	return event
}

func toolResultOutcome(event Event) Event {
	var decoded struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(event.Payload, &decoded); err != nil {
		event.Payload = json.RawMessage(`{}`)
		return event
	}
	trimmed, err := json.Marshal(map[string]string{
		"name":   decoded.Name,
		"status": decoded.Status,
	})
	if err != nil {
		event.Payload = json.RawMessage(`{}`)
		return event
	}
	event.Payload = json.RawMessage(trimmed)
	return event
}

func payloadRole(payload json.RawMessage) string {
	if len(payload) == 0 {
		return ""
	}
	var decoded struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return ""
	}
	return strings.TrimSpace(decoded.Role)
}

func forkTitle(title string) string {
	if title == "" {
		return ""
	}
	return title + " (fork)"
}

func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func extractText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.RawMessage:
		var decoded any
		if err := json.Unmarshal(typed, &decoded); err == nil {
			return extractText(decoded)
		}
		return string(typed)
	case float64, bool, int:
		return fmt.Sprint(typed)
	case []any:
		parts := []string{}
		for _, item := range typed {
			if text := extractText(item); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, " ")
	case map[string]any:
		if summary, ok := typed["summary"].(string); ok && strings.TrimSpace(summary) != "" {
			return summary
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			if text := extractText(typed[key]); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, " ")
	default:
		return ""
	}
}
