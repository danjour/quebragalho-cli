package tui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/privatedir"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

const (
	promptHistoryMaxEntries      = 500
	promptHistoryPreviewMaxWidth = 80
	// promptHistoryLockWait bounds how long a save waits for another session to release the history lock.
	promptHistoryLockWait = 250 * time.Millisecond
	promptHistoryLockPoll = 10 * time.Millisecond
)

type promptHistoryRecord struct {
	Text string `json:"text"`
}

// DefaultPromptHistoryPath returns the history file for workspaceRoot. An empty
// workspace has no history and no error; an error means the state directory
// could not be resolved, so history is unavailable for this session.
func DefaultPromptHistoryPath(workspaceRoot string) (string, error) {
	canonical := canonicalPromptHistoryWorkspace(workspaceRoot)
	if canonical == "" {
		return "", nil
	}
	stateHome, err := userdirs.StateHome(userdirs.MapEnvironment(nil), userdirs.StateModeMCPApprovals)
	if err != nil {
		return "", fmt.Errorf("prompt history: %w", err)
	}
	if strings.TrimSpace(stateHome) == "" {
		return "", errors.New("prompt history: state directory is empty")
	}
	sum := sha256.Sum256([]byte(canonical))
	return filepath.Join(stateHome, "qg", "history", hex.EncodeToString(sum[:8])+".jsonl"), nil
}

func canonicalPromptHistoryWorkspace(workspaceRoot string) string {
	if strings.TrimSpace(workspaceRoot) == "" {
		return ""
	}
	// Trim only to detect empty input: a trailing space can be part of a real directory name.
	abs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		abs = filepath.Clean(workspaceRoot)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	clean := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		clean = strings.ToLower(clean)
	}
	return clean
}

// promptHistoryExcludedCommand reports whether input is /logout or /btw, which
// must not reach disk. It uses the dispatch parser, so separators and aliases
// match what the TUI actually runs.
func promptHistoryExcludedCommand(input string) bool {
	switch parseCommand(input).kind {
	case commandLogout, commandBTW:
		return true
	}
	return false
}

func sanitizePromptHistoryEntry(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if promptHistoryExcludedCommand(trimmed) {
		return "", false
	}
	redacted := strings.TrimSpace(redaction.RedactString(trimmed, redaction.Options{}))
	if redacted == "" {
		return "", false
	}
	return redacted, true
}

func normalizePromptHistory(entries []string) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, minInt(len(entries), promptHistoryMaxEntries))
	for _, raw := range entries {
		entry, ok := sanitizePromptHistoryEntry(raw)
		if !ok {
			continue
		}
		if len(out) > 0 && out[len(out)-1] == entry {
			continue
		}
		out = append(out, entry)
	}
	if len(out) > promptHistoryMaxEntries {
		out = out[len(out)-promptHistoryMaxEntries:]
	}
	if len(out) == 0 {
		return nil
	}
	return append([]string(nil), out...)
}

// readPromptHistoryFile is a seam so tests can simulate unreadable history files.
var readPromptHistoryFile = os.ReadFile

// loadPromptHistory returns no entries and no error when the file does not exist yet.
func loadPromptHistory(path string) ([]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	data, err := readPromptHistoryFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read prompt history: %w", err)
	}
	if len(data) == 0 {
		return nil, nil
	}
	lines := bytes.Split(data, []byte("\n"))
	raw := make([]string, 0, len(lines))
	for _, line := range lines {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var rec promptHistoryRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}
		raw = append(raw, rec.Text)
	}
	return normalizePromptHistory(raw), nil
}

// appendPromptHistory adds entries to the history file under an inter-process
// lock. Inside the lock it re-reads the file, so entries from other sessions
// survive. It writes nothing when the file cannot be read, and it gives up
// after promptHistoryLockWait so the UI never stalls on another session.
func appendPromptHistory(path string, entries []string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if err := privatedir.Ensure(filepath.Dir(path)); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), promptHistoryLockWait)
	defer cancel()
	lock, err := lockutil.AcquireFileLockWithRetry(ctx, promptHistoryLockPoll, path+".lock")
	if err != nil {
		return fmt.Errorf("lock prompt history: %w", err)
	}
	err = rewritePromptHistory(path, entries)
	if releaseErr := lock.Release(); err == nil && releaseErr != nil {
		err = fmt.Errorf("unlock prompt history: %w", releaseErr)
	}
	return err
}

func rewritePromptHistory(path string, entries []string) error {
	current, err := loadPromptHistory(path)
	if err != nil {
		return err
	}
	normalized := normalizePromptHistory(append(current, entries...))
	var buf bytes.Buffer
	for _, entry := range normalized {
		encoded, err := json.Marshal(promptHistoryRecord{Text: entry})
		if err != nil {
			continue
		}
		buf.Write(encoded)
		buf.WriteByte('\n')
	}
	return fsutil.WriteFileAtomically(path, buf.Bytes(), 0o600)
}

func formatPromptHistoryPreview(text string, maxWidth int) string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.ReplaceAll(normalized, "\n", " ↵ ")
	normalized = strings.TrimSpace(normalized)
	if maxWidth <= 0 {
		maxWidth = promptHistoryPreviewMaxWidth
	}
	return truncateDisplayWidth(normalized, maxWidth)
}

func (m model) promptHistoryPreviewWidth() int {
	if m.width <= 0 {
		return promptHistoryPreviewMaxWidth
	}
	overlayWidth := minInt(m.width, pickerOverlayMaxWidth)
	if overlayWidth < pickerOverlayMinWidth {
		overlayWidth = m.width
	}
	budget := overlayWidth - 6
	if budget < 16 {
		budget = 16
	}
	if budget > promptHistoryPreviewMaxWidth {
		budget = promptHistoryPreviewMaxWidth
	}
	return budget
}

func (m model) newPromptHistoryPicker() *commandPicker {
	if len(m.inputHistory) == 0 {
		return nil
	}
	previewWidth := m.promptHistoryPreviewWidth()
	seen := make(map[string]struct{}, len(m.inputHistory))
	items := make([]pickerItem, 0, len(m.inputHistory))
	for i := len(m.inputHistory) - 1; i >= 0; i-- {
		entry := strings.TrimSpace(m.inputHistory[i])
		if entry == "" {
			continue
		}
		if _, dup := seen[entry]; dup {
			continue
		}
		seen[entry] = struct{}{}
		items = append(items, pickerItem{
			Label: formatPromptHistoryPreview(entry, previewWidth),
			Value: entry,
		})
	}
	if len(items) == 0 {
		return nil
	}
	return &commandPicker{
		kind:      pickerKindHistory,
		title:     i18n.T("tui.history.title"),
		header:    i18n.T("tui.history.hint"),
		items:     items,
		allItems:  append([]pickerItem{}, items...),
		selected:  0,
		searching: true,
	}
}

func (m model) openPromptHistoryPicker() model {
	m.clearSuggestions()
	picker := m.newPromptHistoryPicker()
	if picker == nil {
		return m.appendSystemNotice(i18n.T("tui.history.empty"))
	}
	m.picker = picker
	return m
}

func (m model) applyPromptHistorySelection(prompt string) model {
	if prompt == "" {
		return m
	}
	previews := m.historyPastes[prompt]
	m = m.restoreComposerText(prompt, previews)
	m.historyIdx = len(m.inputHistory)
	m.historyDraft = ""
	m.historyDraftPaste = nil
	m.recomputeSuggestions()
	return m
}
