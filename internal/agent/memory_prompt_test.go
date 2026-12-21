package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/memory"
)

func TestBuildSystemPromptOmitsMemoryWhenEmpty(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	defer withSystemPromptTestUserConfigDirFunc(t, func() (string, error) { return cfgDir, nil })()

	prompt := buildSystemPrompt(Options{Cwd: workspace})
	if strings.Contains(prompt, "## User memory") {
		t.Fatalf("empty memory unexpectedly included user memory section")
	}
	if strings.Contains(prompt, "## Project memory") {
		t.Fatalf("empty memory unexpectedly included project memory section")
	}
}

func TestBuildSystemPromptIncludesUserAndProjectMemory(t *testing.T) {
	cfgDir := t.TempDir()
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(repoRoot, "pkg", "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	defer withSystemPromptTestUserConfigDirFunc(t, func() (string, error) { return cfgDir, nil })()

	store := memory.Store{ConfigDir: cfgDir}
	if _, err := store.Add(memory.ScopeUser, repoRoot, "Prefer short answers"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(memory.ScopeProject, repoRoot, "Always run make lint"); err != nil {
		t.Fatal(err)
	}

	prompt := buildSystemPrompt(Options{Cwd: subDir})
	for _, want := range []string{
		"## User memory",
		"- Prefer short answers",
		"## Project memory",
		"- Always run make lint",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
}
