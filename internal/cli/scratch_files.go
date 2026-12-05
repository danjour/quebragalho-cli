package cli

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type scratchFileBaseline map[string]bool

func scratchFileSnapshot(workspaceRoot string) scratchFileBaseline {
	untracked, ok := gitUntrackedFiles(workspaceRoot)
	if !ok {
		return nil
	}
	baseline := make(scratchFileBaseline, len(untracked))
	for _, path := range untracked {
		if scratchLikePath(path) {
			baseline[path] = true
		}
	}
	return baseline
}

func scratchFileWarning(workspaceRoot string, baseline scratchFileBaseline) string {
	if baseline == nil {
		return ""
	}
	untracked, ok := gitUntrackedFiles(workspaceRoot)
	if !ok {
		return ""
	}

	var scratchFiles []string
	for _, path := range untracked {
		if baseline[path] || !scratchLikePath(path) {
			continue
		}
		baseline[path] = true
		scratchFiles = append(scratchFiles, path)
	}
	if len(scratchFiles) == 0 {
		return ""
	}

	displayPaths := make([]string, len(scratchFiles))
	for i, path := range scratchFiles {
		displayPaths[i] = filepath.ToSlash(path)
	}
	plural := "s"
	if len(displayPaths) == 1 {
		plural = ""
	}
	return "This run left " + strconv.Itoa(len(displayPaths)) + " new scratch/debug-like file" + plural + " untracked in git: " +
		strings.Join(displayPaths, ", ") + ". Review before committing/staging."
}

func gitUntrackedFiles(workspaceRoot string) ([]string, bool) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "git", "-C", workspaceRoot, "status", "--porcelain", "-z", "--untracked-files=all").Output()
	if err != nil {
		return nil, false
	}

	var untracked []string
	for _, entry := range strings.Split(string(output), "\x00") {
		if !strings.HasPrefix(entry, "?? ") {
			continue
		}
		relative := strings.TrimPrefix(entry, "?? ")
		untracked = append(untracked, relative)
	}
	return untracked, true
}

func scratchLikePath(path string) bool {
	name := strings.ToLower(filepath.Base(filepath.ToSlash(path)))
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, "scratch") || strings.HasPrefix(name, "debug") || strings.HasPrefix(name, "tmp") || strings.HasPrefix(name, "temp") || strings.HasPrefix(name, "repro") {
		return true
	}
	for _, marker := range []string{"scratch", "debug", "tmp", "temp", "repro", "fix_test"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}
