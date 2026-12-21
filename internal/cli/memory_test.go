package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/memory"
)

func memoryTestDeps(t *testing.T) (appDeps, string, string) {
	t.Helper()
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	deps := defaultAppDeps()
	deps.getwd = func() (string, error) { return workspace, nil }
	deps.memoryStore = func() memory.Store { return memory.Store{ConfigDir: cfgDir} }
	return deps, cfgDir, workspace
}

func TestMemoryCLITextLifecycle(t *testing.T) {
	deps, cfgDir, _ := memoryTestDeps(t)

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := runWithDeps(args, &stdout, &stderr, deps)
		return code, stdout.String(), stderr.String()
	}

	code, out, errOut := run("memory")
	if code != exitSuccess {
		t.Fatalf("memory list exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "User memory") || !strings.Contains(out, "Project memory") || !strings.Contains(out, "(empty)") {
		t.Fatalf("empty list output = %q", out)
	}

	code, out, errOut = run("memory", "add", "Use", "make", "lint")
	if code != exitSuccess {
		t.Fatalf("memory add exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "Added to project memory: Use make lint") {
		t.Fatalf("add project output = %q", out)
	}

	code, out, errOut = run("mem", "add", "--user", "Prefer concise output")
	if code != exitSuccess {
		t.Fatalf("mem add --user exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "Added to user memory: Prefer concise output") {
		t.Fatalf("add user output = %q", out)
	}

	code, out, errOut = run("memory", "list")
	if code != exitSuccess {
		t.Fatalf("memory list exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"1. Prefer concise output", "1. Use make lint"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = run("memory", "path")
	if code != exitSuccess {
		t.Fatalf("memory path exit = %d, stderr = %s", code, errOut)
	}
	wantUserPath := filepath.Join(cfgDir, "qg", "memory", "user.md")
	if !strings.Contains(out, "user: "+wantUserPath) || !strings.Contains(out, "project: ") {
		t.Fatalf("path output = %q", out)
	}

	code, out, errOut = run("memory", "rm", "1")
	if code != exitSuccess {
		t.Fatalf("memory rm exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "Removed #1 from project memory: Use make lint") {
		t.Fatalf("rm output = %q", out)
	}

	code, out, errOut = run("memory", "clear", "--user")
	if code != exitSuccess {
		t.Fatalf("memory clear --user exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "Cleared user memory") {
		t.Fatalf("clear output = %q", out)
	}
}

func TestMemoryCLIJSONLifecycle(t *testing.T) {
	deps, cfgDir, _ := memoryTestDeps(t)

	run := func(args ...string) (int, []byte, string) {
		var stdout, stderr bytes.Buffer
		code := runWithDeps(args, &stdout, &stderr, deps)
		return code, stdout.Bytes(), stderr.String()
	}

	code, out, errOut := run("memory", "add", "--json", "Project rule")
	if code != exitSuccess {
		t.Fatalf("add --json exit = %d, stderr = %s", code, errOut)
	}
	var addResp struct {
		Scope string `json:"scope"`
		Path  string `json:"path"`
		Entry string `json:"entry"`
	}
	if err := json.Unmarshal(out, &addResp); err != nil {
		t.Fatalf("unmarshal add json: %v\n%s", err, string(out))
	}
	if addResp.Scope != "project" || addResp.Entry != "Project rule" || addResp.Path == "" {
		t.Fatalf("unexpected add json: %+v", addResp)
	}

	code, _, errOut = run("memory", "add", "--user", "--json", "User rule")
	if code != exitSuccess {
		t.Fatalf("add --user --json exit = %d, stderr = %s", code, errOut)
	}

	code, out, errOut = run("memory", "list", "--json")
	if code != exitSuccess {
		t.Fatalf("list --json exit = %d, stderr = %s", code, errOut)
	}
	var listResp memoryListPayload
	if err := json.Unmarshal(out, &listResp); err != nil {
		t.Fatalf("unmarshal list json: %v\n%s", err, string(out))
	}
	if listResp.User == nil || len(listResp.User.Entries) != 1 || listResp.User.Entries[0] != "User rule" {
		t.Fatalf("unexpected user list json: %+v", listResp.User)
	}
	if listResp.Project == nil || len(listResp.Project.Entries) != 1 || listResp.Project.Entries[0] != "Project rule" {
		t.Fatalf("unexpected project list json: %+v", listResp.Project)
	}

	code, out, errOut = run("memory", "path", "--json")
	if code != exitSuccess {
		t.Fatalf("path --json exit = %d, stderr = %s", code, errOut)
	}
	var pathResp memoryPathPayload
	if err := json.Unmarshal(out, &pathResp); err != nil {
		t.Fatalf("unmarshal path json: %v\n%s", err, string(out))
	}
	wantUserPath := filepath.Join(cfgDir, "qg", "memory", "user.md")
	if pathResp.User != wantUserPath || pathResp.Project == "" {
		t.Fatalf("unexpected path json: %+v", pathResp)
	}

	code, out, errOut = run("memory", "rm", "--json", "1")
	if code != exitSuccess {
		t.Fatalf("rm --json exit = %d, stderr = %s", code, errOut)
	}
	var rmResp struct {
		Scope   string `json:"scope"`
		Index   int    `json:"index"`
		Removed string `json:"removed"`
	}
	if err := json.Unmarshal(out, &rmResp); err != nil {
		t.Fatalf("unmarshal rm json: %v\n%s", err, string(out))
	}
	if rmResp.Scope != "project" || rmResp.Index != 1 || rmResp.Removed != "Project rule" {
		t.Fatalf("unexpected rm json: %+v", rmResp)
	}

	code, out, errOut = run("memory", "clear", "--user", "--json")
	if code != exitSuccess {
		t.Fatalf("clear --user --json exit = %d, stderr = %s", code, errOut)
	}
	var clearResp struct {
		Scope   string `json:"scope"`
		Cleared bool   `json:"cleared"`
	}
	if err := json.Unmarshal(out, &clearResp); err != nil {
		t.Fatalf("unmarshal clear json: %v\n%s", err, string(out))
	}
	if clearResp.Scope != "user" || !clearResp.Cleared {
		t.Fatalf("unexpected clear json: %+v", clearResp)
	}
}

func TestMemoryCLIHelpErrorsAndCompletions(t *testing.T) {
	deps, _, _ := memoryTestDeps(t)

	for _, args := range [][]string{
		{"memory", "--help"},
		{"memory", "-h"},
		{"memory", "help"},
		{"memory", "add", "--help"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(args, &stdout, &stderr, deps); code != exitSuccess {
			t.Fatalf("%v exit = %d, stderr = %s", args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "qg memory") {
			t.Fatalf("%v help missing usage: %q", args, stdout.String())
		}
	}

	for _, args := range [][]string{
		{"memory", "bogus"},
		{"memory", "add"},
		{"memory", "add", "--user", "--project", "x"},
		{"memory", "rm"},
		{"memory", "rm", "0"},
		{"memory", "rm", "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(args, &stdout, &stderr, deps); code != exitUsage {
			t.Fatalf("%v exit = %d, want %d (stderr=%q)", args, code, exitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"completions", "bash"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("completions bash exit = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{"memory", "memory add", "memory rm", "memory clear", "memory path"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("bash completions missing %q", want)
		}
	}
}
