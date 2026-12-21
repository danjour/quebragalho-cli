package tui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/lockutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func TestPromptHistorySaveLoadRoundTripAndRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history", "workspace.jsonl")

	secretOpenAI := "sk-proj-abcdefghijklmnopqrstuvwxyz123456"
	secretGitHub := "ghp_1234567890abcdefghijklmnopqrstuvwxyzABCD"
	multiline := "first line\nsecond line\nthird line"

	entries := []string{
		"",
		"   \t\n  ",
		"alpha",
		"alpha",
		multiline,
		"/logout",
		"  /LOGOUT  ",
		"beta",
		"beta",
		"alpha",
		"use key " + secretOpenAI + " and token " + secretGitHub,
	}

	if err := appendPromptHistory(path, entries); err != nil {
		t.Fatalf("savePromptHistory: %v", err)
	}

	rawBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	rawContent := string(rawBytes)
	if strings.Contains(rawContent, secretOpenAI) {
		t.Fatalf("history file leaked OpenAI secret: %s", rawContent)
	}
	if strings.Contains(rawContent, secretGitHub) {
		t.Fatalf("history file leaked GitHub secret: %s", rawContent)
	}
	if !strings.Contains(rawContent, redaction.RedactedSecret) {
		t.Fatalf("expected redacted marker %q in history file: %s", redaction.RedactedSecret, rawContent)
	}

	loaded := mustLoadPromptHistory(t, path)
	want := []string{
		"alpha",
		multiline,
		"beta",
		"alpha",
		"use key " + redaction.RedactedSecret + " and token " + redaction.RedactedSecret,
	}
	if !slices.Equal(loaded, want) {
		t.Fatalf("loaded = %#v, want %#v", loaded, want)
	}
}

func TestPromptHistoryCap500Newest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "capped.jsonl")

	entries := make([]string, 0, 550)
	for i := 0; i < 550; i++ {
		entries = append(entries, fmt.Sprintf("prompt-%04d", i))
	}

	if err := appendPromptHistory(path, entries); err != nil {
		t.Fatalf("savePromptHistory: %v", err)
	}

	loaded := mustLoadPromptHistory(t, path)
	if len(loaded) != promptHistoryMaxEntries {
		t.Fatalf("len(loaded) = %d, want %d", len(loaded), promptHistoryMaxEntries)
	}
	if loaded[0] != "prompt-0050" {
		t.Fatalf("oldest kept = %q, want %q", loaded[0], "prompt-0050")
	}
	if loaded[len(loaded)-1] != "prompt-0549" {
		t.Fatalf("newest kept = %q, want %q", loaded[len(loaded)-1], "prompt-0549")
	}
}

func TestPromptHistoryCorruptJSONLLinesTolerated(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corrupt.jsonl")

	payload := strings.Join([]string{
		`{"text":"first prompt"}`,
		`not valid json at all`,
		`{"text":`,
		``,
		`{"text":"line one\nline two"}`,
		`{"text":"/logout"}`,
		`{"text":"   "}`,
		`{"text":"third prompt"}`,
	}, "\n") + "\n"

	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	loaded := mustLoadPromptHistory(t, path)
	want := []string{"first prompt", "line one\nline two", "third prompt"}
	if !slices.Equal(loaded, want) {
		t.Fatalf("loaded = %#v, want %#v", loaded, want)
	}
}

func TestPromptHistoryNeverPersistsLogoutOrBTW(t *testing.T) {
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	first := newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})
	// strings.Fields splits on U+00A0, so these reach the command parser as
	// /logout and /btw; the filter has to agree with it.
	for _, input := range []string{
		"/logout\u00a0agora",
		"/btw what is the answer",
		"/BTW\u00a0hello",
		"keep me",
	} {
		first.rememberInput(input)
	}

	second := newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})
	if want := []string{"keep me"}; !slices.Equal(second.inputHistory, want) {
		t.Fatalf("reloaded inputHistory = %#v, want %#v", second.inputHistory, want)
	}
}

func TestPromptHistoryReadFailureWarnsAndNeverReplacesFile(t *testing.T) {
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	if err := os.WriteFile(historyPath, []byte(`{"text":"old prompt"}`+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	readPromptHistoryFile = func(string) ([]byte, error) { return nil, fs.ErrPermission }
	t.Cleanup(func() { readPromptHistoryFile = os.ReadFile })

	m := newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})
	if !transcriptHasSystemRow(m, i18n.T("tui.history.loadFailed")) {
		t.Fatalf("expected load-failure notice in transcript, got %+v", m.transcript)
	}
	if len(m.inputHistory) != 0 {
		t.Fatalf("inputHistory = %#v, want empty when the file is unreadable", m.inputHistory)
	}
	m.rememberInput("new prompt")

	readPromptHistoryFile = os.ReadFile
	raw, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(raw), "old prompt") {
		t.Fatalf("unreadable history was replaced; file now: %s", raw)
	}
}

func transcriptHasSystemRow(m model, text string) bool {
	for _, row := range m.transcript {
		if row.kind == rowSystem && strings.Contains(row.text, text) {
			return true
		}
	}
	return false
}

func TestPromptHistoryEmptyPathNoOp(t *testing.T) {
	if got, err := loadPromptHistory(""); err != nil || got != nil {
		t.Fatalf("loadPromptHistory empty = %#v, want nil", got)
	}
	if err := appendPromptHistory("", []string{"hello"}); err != nil {
		t.Fatalf("appendPromptHistory empty = %v, want nil", err)
	}
	m := newModel(context.Background(), Options{})
	if m.promptHistoryPath != "" {
		t.Fatalf("default model promptHistoryPath = %q, want empty", m.promptHistoryPath)
	}
	if len(m.inputHistory) != 0 {
		t.Fatalf("default model inputHistory = %#v, want empty", m.inputHistory)
	}
}

func TestDefaultPromptHistoryPath(t *testing.T) {
	if got := historyPathFor(t, ""); got != "" {
		t.Fatalf("DefaultPromptHistoryPath empty = %q, want empty", got)
	}
	if got := historyPathFor(t, "   "); got != "" {
		t.Fatalf("DefaultPromptHistoryPath whitespace = %q, want empty", got)
	}

	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)
	t.Setenv("LOCALAPPDATA", stateDir)

	workspace := t.TempDir()
	p1 := historyPathFor(t, workspace)
	// Build the unnormalized spelling by hand: filepath.Join would clean "."
	// away before the function under test sees it.
	p2 := historyPathFor(t, workspace+string(filepath.Separator)+".")
	if p1 == "" {
		t.Fatal("DefaultPromptHistoryPath returned empty for valid workspace")
	}
	if p1 != p2 {
		t.Fatalf("canonical paths differed: %q vs %q", p1, p2)
	}
	wantDir := filepath.Join(stateDir, "qg", "history")
	if filepath.Dir(p1) != wantDir {
		t.Fatalf("dir = %q, want %q", filepath.Dir(p1), wantDir)
	}
	base := filepath.Base(p1)
	if !strings.HasSuffix(base, ".jsonl") || len(strings.TrimSuffix(base, ".jsonl")) != 16 {
		t.Fatalf("filename = %q, want 16-char hex + .jsonl", base)
	}
}

func TestDefaultPromptHistoryPathKeepsTrailingSpaceInWorkspaceName(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)
	t.Setenv("LOCALAPPDATA", stateDir)

	// Nonexistent directories on purpose, so no symlink resolution applies.
	base := t.TempDir()
	plain := historyPathFor(t, filepath.Join(base, "proj"))
	spaced := historyPathFor(t, filepath.Join(base, "proj")+" ")
	if plain == "" || spaced == "" {
		t.Fatalf("DefaultPromptHistoryPath returned empty: plain=%q spaced=%q", plain, spaced)
	}
	if runtime.GOOS == "windows" {
		// Win32 path normalization drops trailing spaces, so both spellings name
		// the same directory there and must share a history file.
		if plain != spaced {
			t.Fatalf("Windows spellings of one directory got different history files: %q vs %q", plain, spaced)
		}
		return
	}
	if plain == spaced {
		t.Fatalf("workspaces %q and %q share history file %q", "proj", "proj ", plain)
	}
}

func TestCtrlRHistoryPickerSearchEnterAndEsc(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "gpt-4o"})
	m.width = 96
	m.height = 36
	multiline := "refactor auth\nadd tests"
	longPrompt := strings.Repeat("abcdefghij", 12)
	m.inputHistory = []string{"first prompt", "second prompt", "first prompt", multiline, longPrompt}
	m.historyIdx = len(m.inputHistory)

	m = typeRunes(t, m, "draft text")
	if m.composerValue() != "draft text" {
		t.Fatalf("initial composer = %q, want %q", m.composerValue(), "draft text")
	}

	updated, cmd := m.Update(testKeyCtrl('r'))
	if cmd != nil {
		t.Fatalf("Ctrl+R should not emit a command, got %v", cmd)
	}
	m = updated.(model)
	if m.picker == nil || m.picker.kind != pickerKindHistory {
		t.Fatalf("expected pickerKindHistory, got %+v", m.picker)
	}
	if !m.picker.searching {
		t.Fatal("history picker must open with searching=true")
	}
	wantOrder := []string{longPrompt, multiline, "first prompt", "second prompt"}
	if len(m.picker.items) != len(wantOrder) {
		t.Fatalf("len(items) = %d, want %d: %+v", len(m.picker.items), len(wantOrder), m.picker.items)
	}
	for i, wantVal := range wantOrder {
		if m.picker.items[i].Value != wantVal {
			t.Fatalf("item[%d].Value = %q, want %q", i, m.picker.items[i].Value, wantVal)
		}
	}
	if strings.Contains(m.picker.items[1].Label, "\n") || !strings.Contains(m.picker.items[1].Label, " ↵ ") {
		t.Fatalf("multiline label = %q, want single line with ' ↵ '", m.picker.items[1].Label)
	}
	if lipgloss.Width(m.picker.items[0].Label) > promptHistoryPreviewMaxWidth {
		t.Fatalf("long preview width = %d, want <= %d", lipgloss.Width(m.picker.items[0].Label), promptHistoryPreviewMaxWidth)
	}

	updated, _ = m.Update(testKey(tea.KeyEsc))
	m = updated.(model)
	if m.picker != nil {
		t.Fatal("Esc must close history picker")
	}
	if m.composerValue() != "draft text" {
		t.Fatalf("Esc must not modify composer, got %q", m.composerValue())
	}

	updated, _ = m.Update(testKeyCtrl('r'))
	m = updated.(model)
	m = typeRunes(t, m, "auth")
	if m.picker == nil || m.picker.query != "auth" {
		t.Fatalf("query = %q, want %q", m.picker.query, "auth")
	}
	if len(m.picker.items) != 1 || m.picker.items[0].Value != multiline {
		t.Fatalf("filtered items = %+v, want only %q", m.picker.items, multiline)
	}

	rowsBefore := len(m.transcript)
	updated, cmd = m.Update(testKey(tea.KeyEnter))
	m = updated.(model)
	if cmd != nil {
		t.Fatalf("Enter in history picker must not submit, got cmd %v", cmd)
	}
	if m.picker != nil {
		t.Fatal("Enter must close history picker")
	}
	if m.pending {
		t.Fatal("Enter in history picker must not start a run")
	}
	if len(m.transcript) != rowsBefore {
		t.Fatalf("Enter in history picker must not append transcript rows: before=%d after=%d", rowsBefore, len(m.transcript))
	}
	if m.composerValue() != multiline {
		t.Fatalf("composerValue = %q, want %q", m.composerValue(), multiline)
	}
	if state := m.currentComposerState(); state.cursor != utf8.RuneCountInString(multiline) {
		t.Fatalf("cursor = %d, want %d", state.cursor, utf8.RuneCountInString(multiline))
	}
}

func TestCtrlREmptyHistoryShowsNotice(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "gpt-4o"})
	updated, _ := m.Update(testKeyCtrl('r'))
	next := updated.(model)
	if next.picker != nil {
		t.Fatalf("Ctrl+R with empty history should not open a picker, got %+v", next.picker)
	}
	want := i18n.T("tui.history.empty")
	found := false
	for _, row := range next.transcript {
		if row.kind == rowSystem && strings.Contains(row.text, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected system notice %q in transcript, got %+v", want, next.transcript)
	}
}

func TestCtrlRBlockedWhenModalsOrSubchatActive(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*model)
	}{
		{
			name: "permission",
			setup: func(m *model) {
				m.pendingPermission = &pendingPermissionPrompt{
					request: agent.PermissionRequest{ToolName: "bash"},
				}
			},
		},
		{
			name: "askUser",
			setup: func(m *model) {
				m.pendingAskUser = &pendingAskUserPrompt{
					request: agent.AskUserRequest{
						Questions: []agent.AskUserQuestion{{Question: "Continue?"}},
					},
					states: []askUserAnswerState{{}},
				}
			},
		},
		{
			name: "specReview",
			setup: func(m *model) {
				m.pendingSpecReview = &pendingSpecReviewPrompt{}
			},
		},
		{
			name: "onboarding",
			setup: func(m *model) {
				m.setup.visible = true
			},
		},
		{
			name: "subchat",
			setup: func(m *model) {
				m.subchat.active = true
			},
		},
		{
			name: "existingPicker",
			setup: func(m *model) {
				m.picker = &commandPicker{kind: pickerSession, items: []pickerItem{{Label: "s1", Value: "s1"}}}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newModel(context.Background(), Options{ModelName: "gpt-4o"})
			m.inputHistory = []string{"alpha", "beta"}
			m.historyIdx = len(m.inputHistory)
			tc.setup(&m)

			updated, _ := m.Update(testKeyCtrl('r'))
			next := updated.(model)
			if next.picker != nil && next.picker.kind == pickerKindHistory {
				t.Fatalf("Ctrl+R must not open history picker while %s is active", tc.name)
			}
		})
	}
}

func TestPromptHistoryPersistsAcrossModelRestarts(t *testing.T) {
	historyPath := filepath.Join(t.TempDir(), "state", "history.jsonl")
	secretToken := "sk-ant-api03-secretvalue1234567890abcdef"

	first := newModel(context.Background(), Options{
		ModelName:         "gpt-4o",
		PromptHistoryPath: historyPath,
	})
	first.rememberInput("fix flaky test")
	first.rememberInput("fix flaky test")
	first.rememberInput("multi\nline\nprompt")
	first.rememberInput("/logout")
	first.rememberInput("token " + secretToken)

	second := newModel(context.Background(), Options{
		ModelName:         "gpt-4o",
		PromptHistoryPath: historyPath,
	})
	want := []string{
		"fix flaky test",
		"multi\nline\nprompt",
		"token " + redaction.RedactedSecret,
	}
	if !slices.Equal(second.inputHistory, want) {
		t.Fatalf("reloaded inputHistory = %#v, want %#v", second.inputHistory, want)
	}
	if second.historyIdx != len(want) {
		t.Fatalf("reloaded historyIdx = %d, want %d", second.historyIdx, len(want))
	}

	updated, _ := second.Update(testKeyCtrl('r'))
	opened := updated.(model)
	if opened.picker == nil || opened.picker.kind != pickerKindHistory {
		t.Fatalf("expected history picker after restart, got %+v", opened.picker)
	}
	if len(opened.picker.items) != len(want) {
		t.Fatalf("picker item count = %d, want %d", len(opened.picker.items), len(want))
	}
	if opened.picker.items[0].Value != want[2] {
		t.Fatalf("newest item = %q, want %q", opened.picker.items[0].Value, want[2])
	}

	raw, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), secretToken) {
		t.Fatalf("persisted file leaked raw secret: %s", string(raw))
	}
}

func TestHelpOverlayIncludesCtrlRHistoryShortcut(t *testing.T) {
	m := newModel(context.Background(), Options{ModelName: "gpt-4o"})
	m.width = 90
	m.height = 42
	m.helpOverlay = true
	view := plainRender(t, m.View())
	for _, want := range []string{"Ctrl+R", i18n.T("tui.keybindings.chat.history")} {
		if !strings.Contains(view, want) {
			t.Fatalf("help overlay missing %q:\n%s", want, view)
		}
	}
}

func mustLoadPromptHistory(t *testing.T, path string) []string {
	t.Helper()
	loaded, err := loadPromptHistory(path)
	if err != nil {
		t.Fatalf("loadPromptHistory: %v", err)
	}
	return loaded
}

func TestPromptHistoryBusyLockDefersWriteWithinBound(t *testing.T) {
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	held, err := lockutil.TryAcquireFileLock(historyPath + ".lock")
	if err != nil {
		t.Fatalf("TryAcquireFileLock: %v", err)
	}

	m := newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})
	start := time.Now()
	m.rememberInput("while locked")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("rememberInput blocked for %v while another session held the lock", elapsed)
	}
	if raw, _ := os.ReadFile(historyPath); strings.Contains(string(raw), "while locked") {
		t.Fatalf("entry was written while another session held the lock: %s", raw)
	}

	if err := held.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	m.rememberInput("after unlock")
	want := []string{"while locked", "after unlock"}
	if got := mustLoadPromptHistory(t, historyPath); !slices.Equal(got, want) {
		t.Fatalf("history = %#v, want %#v", got, want)
	}
}

func TestPromptHistoryConcurrentSessionsKeepAllEntries(t *testing.T) {
	historyPath := filepath.Join(t.TempDir(), "history.jsonl")
	const sessions, perSession = 4, 10
	models := make([]model, sessions)
	for i := range models {
		models[i] = newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})
	}

	var wg sync.WaitGroup
	for i := range models {
		wg.Add(1)
		go func(s int) {
			defer wg.Done()
			for j := 0; j < perSession; j++ {
				models[s].rememberInput(fmt.Sprintf("session-%d-prompt-%02d", s, j))
			}
		}(i)
	}
	wg.Wait()
	// A save that hit a busy lock stays pending; flush once the goroutines are done.
	for i := range models {
		models[i].flushPromptHistory()
	}

	got := mustLoadPromptHistory(t, historyPath)
	if len(got) != sessions*perSession {
		t.Fatalf("len(history) = %d, want %d: %#v", len(got), sessions*perSession, got)
	}
	seen := make(map[string]bool, len(got))
	for _, entry := range got {
		seen[entry] = true
	}
	for s := 0; s < sessions; s++ {
		for j := 0; j < perSession; j++ {
			if want := fmt.Sprintf("session-%d-prompt-%02d", s, j); !seen[want] {
				t.Fatalf("lost entry %q; history = %#v", want, got)
			}
		}
	}
}

func TestPromptHistorySaveFailureWarnsOnceAndRetriesPending(t *testing.T) {
	historyDir := filepath.Join(t.TempDir(), "history")
	historyPath := filepath.Join(historyDir, "history.jsonl")
	if err := os.MkdirAll(historyDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	m := newModel(context.Background(), Options{ModelName: "gpt-4o", PromptHistoryPath: historyPath})

	// Turn the history directory into a file so every save fails.
	if err := os.RemoveAll(historyDir); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := os.WriteFile(historyDir, []byte("blocker"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	warning := i18n.T("tui.history.saveFailed")
	m.rememberInput("first")
	m.rememberInput("second")
	if n := countSystemRows(m, warning); n != 1 {
		t.Fatalf("save-failure warning shown %d times, want exactly 1", n)
	}
	if strings.Contains(warning, "first") || strings.Contains(warning, "second") {
		t.Fatalf("warning leaks prompt text: %q", warning)
	}

	// Restore the directory, then repeat the last prompt. Deduplication must not
	// drop the entries that failed earlier.
	if err := os.Remove(historyDir); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := os.MkdirAll(historyDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	m.rememberInput("second")
	want := []string{"first", "second"}
	if got := mustLoadPromptHistory(t, historyPath); !slices.Equal(got, want) {
		t.Fatalf("history = %#v, want %#v after retry", got, want)
	}
}

func countSystemRows(m model, text string) int {
	n := 0
	for _, row := range m.transcript {
		if row.kind == rowSystem && strings.Contains(row.text, text) {
			n++
		}
	}
	return n
}

func TestDefaultPromptHistoryPathReportsUnavailableStateDir(t *testing.T) {
	for _, name := range []string{"XDG_STATE_HOME", "LOCALAPPDATA", "USERPROFILE", "HOME"} {
		t.Setenv(name, "")
	}
	got, err := DefaultPromptHistoryPath(t.TempDir())
	if err == nil {
		t.Fatalf("DefaultPromptHistoryPath with no state directory = %q, nil error; want an error", got)
	}
	if got != "" {
		t.Fatalf("path = %q, want empty when the state directory is unavailable", got)
	}
}

func TestPromptHistoryUnavailableWarnsAtStartup(t *testing.T) {
	m := newModel(context.Background(), Options{
		ModelName:        "gpt-4o",
		PromptHistoryErr: errors.New("resolve user state directory: set XDG_STATE_HOME or HOME"),
	})
	if !transcriptHasSystemRow(m, i18n.T("tui.history.unavailable")) {
		t.Fatalf("expected unavailable-history notice, got %+v", m.transcript)
	}
	if m.promptHistoryPath != "" {
		t.Fatalf("promptHistoryPath = %q, want empty", m.promptHistoryPath)
	}
}

func historyPathFor(t *testing.T, workspace string) string {
	t.Helper()
	path, err := DefaultPromptHistoryPath(workspace)
	if err != nil {
		t.Fatalf("DefaultPromptHistoryPath(%q): %v", workspace, err)
	}
	return path
}
