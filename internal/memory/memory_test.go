package memory

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func TestStoreAddListRemoveClear(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	store := Store{ConfigDir: cfgDir}

	entries, err := store.Entries(ScopeProject, workspace)
	if err != nil {
		t.Fatalf("Entries empty: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected empty entries, got %v", entries)
	}

	saved1, err := store.Add(ScopeProject, workspace, "Use go test -race\nfor verification")
	if err != nil {
		t.Fatalf("Add 1: %v", err)
	}
	if saved1 != "Use go test -race for verification" {
		t.Fatalf("saved1 = %q", saved1)
	}

	saved2, err := store.Add(ScopeProject, workspace, "Avoid comments in Go files")
	if err != nil {
		t.Fatalf("Add 2: %v", err)
	}
	if saved2 != "Avoid comments in Go files" {
		t.Fatalf("saved2 = %q", saved2)
	}

	entries, err = store.Entries(ScopeProject, workspace)
	if err != nil {
		t.Fatalf("Entries after add: %v", err)
	}
	want := []string{"Use go test -race for verification", "Avoid comments in Go files"}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %#v, want %#v", entries, want)
	}

	path, err := store.Path(ScopeProject, workspace)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat memory file: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("file perm = %o, want 0600", perm)
		}
	}

	removed, err := store.Remove(ScopeProject, workspace, 1)
	if err != nil {
		t.Fatalf("Remove 1: %v", err)
	}
	if removed != want[0] {
		t.Fatalf("removed = %q, want %q", removed, want[0])
	}

	entries, err = store.Entries(ScopeProject, workspace)
	if err != nil {
		t.Fatalf("Entries after remove: %v", err)
	}
	if !reflect.DeepEqual(entries, []string{want[1]}) {
		t.Fatalf("entries after remove = %#v, want %#v", entries, []string{want[1]})
	}

	if _, err := store.Remove(ScopeProject, workspace, 0); !errors.Is(err, ErrIndexOutOfRange) {
		t.Fatalf("Remove 0 err = %v, want ErrIndexOutOfRange", err)
	}
	if _, err := store.Remove(ScopeProject, workspace, 2); !errors.Is(err, ErrIndexOutOfRange) {
		t.Fatalf("Remove 2 err = %v, want ErrIndexOutOfRange", err)
	}

	if _, err := store.Remove(ScopeProject, workspace, 1); err != nil {
		t.Fatalf("Remove last: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected file removed when last entry deleted, stat err = %v", err)
	}

	if _, err := store.Add(ScopeProject, workspace, "temporary note"); err != nil {
		t.Fatalf("Add before clear: %v", err)
	}
	if err := store.Clear(ScopeProject, workspace); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if err := store.Clear(ScopeProject, workspace); err != nil {
		t.Fatalf("Clear idempotent: %v", err)
	}
	entries, err = store.Entries(ScopeProject, workspace)
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries after clear = %v, err = %v", entries, err)
	}
}

func TestStoreUserVsProjectScopes(t *testing.T) {
	cfgDir := t.TempDir()
	ws1 := t.TempDir()
	ws2 := t.TempDir()
	store := Store{ConfigDir: cfgDir}

	if _, err := store.Add(ScopeUser, ws1, "Prefer concise answers"); err != nil {
		t.Fatalf("Add user: %v", err)
	}
	if _, err := store.Add(ScopeProject, ws1, "Project 1 uses PostgreSQL"); err != nil {
		t.Fatalf("Add project 1: %v", err)
	}
	if _, err := store.Add(ScopeProject, ws2, "Project 2 uses SQLite"); err != nil {
		t.Fatalf("Add project 2: %v", err)
	}

	userPath1, err := store.Path(ScopeUser, ws1)
	if err != nil {
		t.Fatalf("Path user 1: %v", err)
	}
	userPath2, err := store.Path(ScopeUser, ws2)
	if err != nil {
		t.Fatalf("Path user 2: %v", err)
	}
	if userPath1 != userPath2 {
		t.Fatalf("user paths differ: %q vs %q", userPath1, userPath2)
	}
	if !strings.HasSuffix(filepath.ToSlash(userPath1), "/qg/memory/user.md") {
		t.Fatalf("unexpected user path: %q", userPath1)
	}

	projPath1, err := store.Path(ScopeProject, ws1)
	if err != nil {
		t.Fatalf("Path project 1: %v", err)
	}
	projPath2, err := store.Path(ScopeProject, ws2)
	if err != nil {
		t.Fatalf("Path project 2: %v", err)
	}
	if projPath1 == projPath2 {
		t.Fatalf("distinct projects shared path %q", projPath1)
	}

	gotUser, err := store.Entries(ScopeUser, ws2)
	if err != nil || !reflect.DeepEqual(gotUser, []string{"Prefer concise answers"}) {
		t.Fatalf("user entries from ws2 = %v, err = %v", gotUser, err)
	}
	gotProj1, err := store.Entries(ScopeProject, ws1)
	if err != nil || !reflect.DeepEqual(gotProj1, []string{"Project 1 uses PostgreSQL"}) {
		t.Fatalf("ws1 project entries = %v, err = %v", gotProj1, err)
	}
	gotProj2, err := store.Entries(ScopeProject, ws2)
	if err != nil || !reflect.DeepEqual(gotProj2, []string{"Project 2 uses SQLite"}) {
		t.Fatalf("ws2 project entries = %v, err = %v", gotProj2, err)
	}
}

func TestStoreSubdirResolvesToSameGitProjectRoot(t *testing.T) {
	cfgDir := t.TempDir()
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(repoRoot, "internal", "pkg", "deep")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	store := Store{ConfigDir: cfgDir}
	rootPath, err := store.Path(ScopeProject, repoRoot)
	if err != nil {
		t.Fatalf("Path root: %v", err)
	}
	subPath, err := store.Path(ScopeProject, subDir)
	if err != nil {
		t.Fatalf("Path subdir: %v", err)
	}
	if rootPath != subPath {
		t.Fatalf("subdir path %q != repo root path %q", subPath, rootPath)
	}

	if _, err := store.Add(ScopeProject, subDir, "Saved from nested dir"); err != nil {
		t.Fatalf("Add from subdir: %v", err)
	}
	entries, err := store.Entries(ScopeProject, repoRoot)
	if err != nil || !reflect.DeepEqual(entries, []string{"Saved from nested dir"}) {
		t.Fatalf("entries from root = %v, err = %v", entries, err)
	}
}

func TestStoreAddValidationAndSecretRedaction(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	store := Store{ConfigDir: cfgDir}

	if _, err := store.Add(ScopeProject, workspace, "   \n\t  "); !errors.Is(err, ErrEmptyNote) {
		t.Fatalf("empty note err = %v, want ErrEmptyNote", err)
	}
	tooLong := strings.Repeat("a", maxNoteRunes+1)
	if _, err := store.Add(ScopeProject, workspace, tooLong); !errors.Is(err, ErrNoteTooLong) {
		t.Fatalf("too long note err = %v, want ErrNoteTooLong", err)
	}

	secretNote := "Use key sk-proj-abcdefghijklmnopqrstuvwxyz1234 and token ghp_1234567890abcdefghijklmnopqrstuvwxyz for staging"
	saved, err := store.Add(ScopeProject, workspace, secretNote)
	if err != nil {
		t.Fatalf("Add secret note: %v", err)
	}
	for _, leaked := range []string{
		"sk-proj-abcdefghijklmnopqrstuvwxyz1234",
		"ghp_1234567890abcdefghijklmnopqrstuvwxyz",
	} {
		if strings.Contains(saved, leaked) {
			t.Fatalf("saved note leaked secret %q: %q", leaked, saved)
		}
	}
	if !strings.Contains(saved, redaction.RedactedSecret) {
		t.Fatalf("expected redaction marker in %q", saved)
	}

	path, err := store.Path(ScopeProject, workspace)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-proj-") || strings.Contains(string(raw), "ghp_") {
		t.Fatalf("memory file on disk leaked secret: %s", string(raw))
	}
}

func TestStorePromptBlocksEmptyAndPopulatedAndTruncated(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	store := Store{ConfigDir: cfgDir}

	if blocks := store.PromptBlocks(workspace, 0); blocks != nil {
		t.Fatalf("empty store PromptBlocks = %#v, want nil", blocks)
	}

	if _, err := store.Add(ScopeUser, workspace, "Always respond concisely"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(ScopeProject, workspace, "Run make lint before committing"); err != nil {
		t.Fatal(err)
	}

	blocks := store.PromptBlocks(workspace, DefaultMaxPromptBytes)
	if len(blocks) != 2 {
		t.Fatalf("PromptBlocks len = %d, want 2: %#v", len(blocks), blocks)
	}
	if !strings.HasPrefix(blocks[0], "## User memory\n\n- Always respond concisely") {
		t.Fatalf("unexpected user block: %q", blocks[0])
	}
	if !strings.HasPrefix(blocks[1], "## Project memory\n\n- Run make lint before committing") {
		t.Fatalf("unexpected project block: %q", blocks[1])
	}

	for i := 0; i < 10; i++ {
		if _, err := store.Add(ScopeUser, workspace, strings.Repeat("é", 120)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Add(ScopeProject, workspace, strings.Repeat("中", 120)); err != nil {
			t.Fatal(err)
		}
	}
	const smallLimit = 256
	truncated := store.PromptBlocks(workspace, smallLimit)
	if len(truncated) == 0 {
		t.Fatal("expected non-empty truncated blocks")
	}
	totalBytes := 0
	for _, b := range truncated {
		if !utf8.ValidString(b) {
			t.Fatalf("truncated block is not valid UTF-8: %q", b)
		}
		totalBytes += len(b)
	}
	if totalBytes > smallLimit {
		t.Fatalf("total prompt bytes = %d, exceeds limit %d", totalBytes, smallLimit)
	}
	joined := strings.Join(truncated, "\n")
	if !strings.Contains(joined, truncationMarker) {
		t.Fatalf("expected truncation marker in %q", joined)
	}
}

func TestStoreEntriesParsesPlainAndBulletLines(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	store := Store{ConfigDir: cfgDir}
	path, err := store.Path(ScopeProject, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	content := "\n- bullet one\r\nplain two\n   \n-\n  -   bullet three  \n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Entries(ScopeProject, workspace)
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	want := []string{"bullet one", "plain two", "bullet three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries = %#v, want %#v", got, want)
	}
}
