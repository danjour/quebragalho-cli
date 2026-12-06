package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

func writeSkillFixture(t *testing.T, dir string, name string, content string) {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", skillDir, err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
}

func isolateCLIAgentsHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func linkSkillFixtureDir(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		symlinkErr := os.Symlink(target, link)
		if symlinkErr == nil {
			return
		}
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err == nil {
			return
		} else {
			t.Skipf("cannot create a directory link (symlink: %v; junction: %v %s)", symlinkErr, err, out)
		}
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a directory symlink: %v", err)
	}
}

func TestRunSkillsListText(t *testing.T) {
	isolateCLIAgentsHome(t)
	dir := t.TempDir()
	writeSkillFixture(t, dir, "confirmation-policy", "---\nname: confirmation-policy\ndescription: Ask before risky actions.\n---\nbody")

	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return dir },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"confirmation-policy", "Ask before risky actions."} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRunSkillsListWarnsOnDuplicateNames(t *testing.T) {
	isolateCLIAgentsHome(t)
	dir := t.TempDir()
	writeSkillFixture(t, dir, "alpha", "---\nname: shared\ndescription: First.\n---\nbody")
	writeSkillFixture(t, dir, "beta", "---\nname: shared\ndescription: Second.\n---\nbody")

	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return dir },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if !strings.Contains(stderr.String(), `skill duplicada "shared"`) {
		t.Fatalf("expected a duplicate-skill warning on stderr, got: %q", stderr.String())
	}
}

func TestRunSkillsDefaultsToList(t *testing.T) {
	isolateCLIAgentsHome(t)
	dir := t.TempDir()
	writeSkillFixture(t, dir, "demo", "body")

	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return dir },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "demo") {
		t.Fatalf("output missing demo:\n%s", stdout.String())
	}
}

func TestRunSkillsListJSON(t *testing.T) {
	isolateCLIAgentsHome(t)
	dir := t.TempDir()
	writeSkillFixture(t, dir, "demo", "---\nname: demo\ndescription: a demo\n---\nbody")

	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list", "--json"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return dir },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	var payload struct {
		Skills []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Path        string `json:"path"`
			Content     string `json:"content"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if len(payload.Skills) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(payload.Skills))
	}
	if payload.Skills[0].Name != "demo" || payload.Skills[0].Description != "a demo" {
		t.Fatalf("unexpected skill: %#v", payload.Skills[0])
	}
	if payload.Skills[0].Path == "" {
		t.Fatalf("path should be present")
	}
}

func TestRunSkillsEmptyDir(t *testing.T) {
	isolateCLIAgentsHome(t)
	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return filepath.Join(t.TempDir(), "missing") },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if !strings.Contains(strings.ToLower(stdout.String()), "nenhuma skill encontrada") {
		t.Fatalf("expected a no-skills message, got:\n%s", stdout.String())
	}
}

func TestRunSkillsListIncludesAgentsOnlySkill(t *testing.T) {
	home := isolateCLIAgentsHome(t)
	agents := filepath.Join(home, ".agents", "skills")
	writeSkillFixture(t, agents, "agents-only", "---\nname: agents-only\ndescription: Shared multi-agent skill.\n---\nbody")

	primary := t.TempDir()
	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return primary },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "agents-only") {
		t.Fatalf("list should include agents-only skill:\n%s", out)
	}
	if !strings.Contains(out, agents) {
		t.Fatalf("list should show agents path:\n%s", out)
	}
}

func TestRunSkillsListIncludesLinkedAgentsSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	agents := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(agents, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writeSkillFixture(t, outside, "linked-agents", "---\nname: linked-agents\ndescription: Linked shared skill.\n---\nbody")
	linkSkillFixtureDir(t, filepath.Join(outside, "linked-agents"), filepath.Join(agents, "shortcut"))

	primary := t.TempDir()
	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return primary },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "linked-agents") || !strings.Contains(out, "Linked shared skill.") {
		t.Fatalf("list should include the linked agents skill:\n%s", out)
	}
	if !strings.Contains(out, filepath.Join(agents, "shortcut")) {
		t.Fatalf("list should show the shortcut path, not the target:\n%s", out)
	}
}

func TestRunSkillsListPrimaryShadowsAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	agents := filepath.Join(home, ".agents", "skills")
	primary := t.TempDir()
	writeSkillFixture(t, primary, "shared", "---\nname: shared\ndescription: From primary.\n---\nbody")
	writeSkillFixture(t, agents, "shared", "---\nname: shared\ndescription: From agents.\n---\nbody")

	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skills", "list"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return primary },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "From primary") {
		t.Fatalf("primary should win list description:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), primary) {
		t.Fatalf("primary path should be shown:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), `skill duplicada "shared"`) {
		t.Fatalf("expected cross-root duplicate warning, got: %q", stderr.String())
	}
}

func TestRunSkillInfoResolvesAgentsOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	agents := filepath.Join(home, ".agents", "skills")
	writeSkillFixture(t, agents, "agents-info", "---\nname: agents-info\ndescription: Agents info.\n---\nbody")

	primary := t.TempDir()
	var stdout, stderr bytes.Buffer
	exit := runWithDeps([]string{"skill", "info", "agents-info"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return primary },
	})
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "agents-info") || !strings.Contains(out, "Agents info.") {
		t.Fatalf("info missing agents skill:\n%s", out)
	}
	if strings.Contains(out, "origem:") || strings.Contains(out, "hash:") {
		t.Fatalf("agents-only info must not invent lock metadata:\n%s", out)
	}
	if !strings.Contains(out, agents) {
		t.Fatalf("info should show agents path:\n%s", out)
	}
}

func TestRunSkillsDoesNotLaunchTUI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	launchCalled := false
	_ = runWithDeps([]string{"skills"}, &stdout, &stderr, appDeps{
		skillsDir: func() string { return t.TempDir() },
		runTUI: func(ctx context.Context, options tui.Options) int {
			launchCalled = true
			return 0
		},
	})
	if launchCalled {
		t.Fatalf("TUI launcher should not be called for skills command")
	}
}
