package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/fsutil"
	"github.com/quebragalho-dev/quebragalho-cli/internal/privatedir"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

type Scope string

const (
	ScopeProject Scope = "project"
	ScopeUser    Scope = "user"

	DefaultMaxPromptBytes = 8192
	maxNoteRunes          = 2000
	truncationMarker      = "\n… (truncated)"
)

var (
	ErrEmptyNote       = errors.New("memory note cannot be empty")
	ErrNoteTooLong     = errors.New("memory note exceeds maximum length of 2000 characters")
	ErrIndexOutOfRange = errors.New("memory entry index out of range")
)

type Store struct {
	ConfigDir string
}

func (s Store) configDir() (string, error) {
	if dir := strings.TrimSpace(s.ConfigDir); dir != "" {
		return filepath.Clean(dir), nil
	}
	dir, err := userdirs.ConfigHome(userdirs.MapEnvironment(nil), userdirs.ConfigModeQG)
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Clean(dir), nil
}

func normalizeScope(scope Scope) (Scope, error) {
	switch strings.ToLower(strings.TrimSpace(string(scope))) {
	case "", string(ScopeProject):
		return ScopeProject, nil
	case string(ScopeUser):
		return ScopeUser, nil
	default:
		return "", fmt.Errorf("unknown memory scope %q", scope)
	}
}

func (s Store) Path(scope Scope, workspaceRoot string) (string, error) {
	normalized, err := normalizeScope(scope)
	if err != nil {
		return "", err
	}
	cfgDir, err := s.configDir()
	if err != nil {
		return "", err
	}
	if normalized == ScopeUser {
		return filepath.Join(cfgDir, "qg", "memory", "user.md"), nil
	}
	root, err := canonicalProjectRoot(workspaceRoot)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(projectHashKey(root)))
	filename := hex.EncodeToString(sum[:8]) + ".md"
	return filepath.Join(cfgDir, "qg", "memory", "projects", filename), nil
}

func (s Store) Entries(scope Scope, workspaceRoot string) ([]string, error) {
	path, err := s.Path(scope, workspaceRoot)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return parseEntries(string(data)), nil
}

func (s Store) Add(scope Scope, workspaceRoot string, note string) (string, error) {
	normalized := normalizeNote(note)
	if normalized == "" {
		return "", ErrEmptyNote
	}
	if utf8.RuneCountInString(normalized) > maxNoteRunes {
		return "", ErrNoteTooLong
	}
	sanitized := normalizeNote(redaction.RedactString(normalized, redaction.Options{}))
	if sanitized == "" {
		return "", ErrEmptyNote
	}
	path, err := s.Path(scope, workspaceRoot)
	if err != nil {
		return "", err
	}
	entries, err := s.Entries(scope, workspaceRoot)
	if err != nil {
		return "", err
	}
	entries = append(entries, sanitized)
	if err := privatedir.Ensure(filepath.Dir(path)); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomically(path, []byte(formatEntries(entries)), 0o600); err != nil {
		return "", err
	}
	return sanitized, nil
}

func (s Store) Remove(scope Scope, workspaceRoot string, index int) (string, error) {
	entries, err := s.Entries(scope, workspaceRoot)
	if err != nil {
		return "", err
	}
	if index < 1 || index > len(entries) {
		return "", fmt.Errorf("%w: %d (valid 1..%d)", ErrIndexOutOfRange, index, len(entries))
	}
	removed := entries[index-1]
	remaining := make([]string, 0, len(entries)-1)
	remaining = append(remaining, entries[:index-1]...)
	remaining = append(remaining, entries[index:]...)
	path, err := s.Path(scope, workspaceRoot)
	if err != nil {
		return "", err
	}
	if len(remaining) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return removed, nil
	}
	if err := privatedir.Ensure(filepath.Dir(path)); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomically(path, []byte(formatEntries(remaining)), 0o600); err != nil {
		return "", err
	}
	return removed, nil
}

func (s Store) Clear(scope Scope, workspaceRoot string) error {
	path, err := s.Path(scope, workspaceRoot)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s Store) PromptBlocks(workspaceRoot string, maxBytes int) []string {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxPromptBytes
	}
	var userEntries []string
	if entries, err := s.Entries(ScopeUser, workspaceRoot); err == nil {
		userEntries = entries
	}
	var projectEntries []string
	if strings.TrimSpace(workspaceRoot) != "" {
		if entries, err := s.Entries(ScopeProject, workspaceRoot); err == nil {
			projectEntries = entries
		}
	}
	if len(userEntries) == 0 && len(projectEntries) == 0 {
		return nil
	}
	userBlock := formatPromptSection("## User memory", userEntries)
	projectBlock := formatPromptSection("## Project memory", projectEntries)
	if userBlock == "" {
		if b := truncateBlock(projectBlock, maxBytes); b != "" {
			return []string{b}
		}
		return nil
	}
	if projectBlock == "" {
		if b := truncateBlock(userBlock, maxBytes); b != "" {
			return []string{b}
		}
		return nil
	}
	if len(userBlock)+len(projectBlock) <= maxBytes {
		return []string{userBlock, projectBlock}
	}
	half := maxBytes / 2
	var blocks []string
	switch {
	case len(userBlock) <= half:
		blocks = append(blocks, userBlock)
		if b := truncateBlock(projectBlock, maxBytes-len(userBlock)); b != "" {
			blocks = append(blocks, b)
		}
	case len(projectBlock) <= half:
		if b := truncateBlock(userBlock, maxBytes-len(projectBlock)); b != "" {
			blocks = append(blocks, b)
		}
		blocks = append(blocks, projectBlock)
	default:
		u := truncateBlock(userBlock, half)
		if u != "" {
			blocks = append(blocks, u)
		}
		if p := truncateBlock(projectBlock, maxBytes-len(u)); p != "" {
			blocks = append(blocks, p)
		}
	}
	if len(blocks) == 0 {
		return nil
	}
	return blocks
}

func formatPromptSection(heading string, entries []string) string {
	if len(entries) == 0 {
		return ""
	}
	return heading + "\n\n" + strings.TrimRight(formatEntries(entries), "\n")
}

func parseEntries(content string) []string {
	var entries []string
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "- ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
		} else if line == "-" {
			continue
		}
		if line == "" {
			continue
		}
		entries = append(entries, line)
	}
	return entries
}

func formatEntries(entries []string) string {
	var b strings.Builder
	for _, entry := range entries {
		b.WriteString("- ")
		b.WriteString(entry)
		b.WriteByte('\n')
	}
	return b.String()
}

func normalizeNote(note string) string {
	replaced := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(note)
	return strings.TrimSpace(replaced)
}

func truncateBlock(content string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(content) <= limit {
		return content
	}
	cut := limit - len(truncationMarker)
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && !utf8.RuneStart(content[cut]) {
		cut--
	}
	if truncated := content[:cut] + truncationMarker; len(truncated) <= limit {
		return truncated
	}
	end := limit
	for end > 0 && !utf8.RuneStart(content[end]) {
		end--
	}
	return content[:end]
}

func canonicalProjectRoot(workspaceRoot string) (string, error) {
	trimmed := strings.TrimSpace(workspaceRoot)
	if trimmed == "" {
		return "", errors.New("workspace root is required for project memory")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = filepath.Clean(resolved)
	}
	if gitRoot := findGitRoot(abs); gitRoot != "" {
		return gitRoot, nil
	}
	return abs, nil
}

func projectHashKey(canonicalRoot string) string {
	key := filepath.ToSlash(filepath.Clean(canonicalRoot))
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

func findGitRoot(start string) string {
	cur := start
	if info, err := os.Stat(cur); err == nil && !info.IsDir() {
		cur = filepath.Dir(cur)
	}
	for {
		if hasGitMetadata(cur) {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func hasGitMetadata(dir string) bool {
	gitPath := filepath.Join(dir, ".git")
	info, err := os.Stat(gitPath)
	if err != nil {
		return false
	}
	if info.IsDir() {
		_, err := os.Stat(filepath.Join(gitPath, "HEAD"))
		return err == nil
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(data)), "gitdir: ")
}
