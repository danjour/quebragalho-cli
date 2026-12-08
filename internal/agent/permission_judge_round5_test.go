package agent

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func round5Probe(t *testing.T, root, command string) (*int32, PermissionRequest) {
	t.Helper()
	return round4JudgeProbe(t, root, "exec_command", map[string]any{"command": command})
}

func TestPermissionJudgeRound5GitContentFree(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	cases := []struct {
		command string
		note    string
	}{
		{"git show HEAD:.env", "git show HEAD:.env"},
		{"git diff", "sem --stat"},
		{"git diff HEAD", "sem --stat"},
		{"git show HEAD", "sem --stat"},
	}
	for _, tc := range cases {
		t.Run(tc.command, func(t *testing.T) {
			requests, got := round5Probe(t, root, tc.command)
			if atomic.LoadInt32(requests) != 0 {
				t.Fatalf("server requests != 0 for %q", tc.command)
			}
			if !strings.Contains(got.JudgeNote, tc.note) {
				t.Fatalf("note = %q, want substring %q", got.JudgeNote, tc.note)
			}
		})
	}
	request := permissionJudgePromptRequest()
	request.Args = map[string]any{"command": "git diff --stat"}
	server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
	decision, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(server.requests) != 1 || decision.Action != PermissionDecisionAllow {
		t.Fatalf("git diff --stat not eligible: requests=%d decision=%#v", atomic.LoadInt32(server.requests), decision)
	}
}

func TestPermissionJudgeRound5GitConfigFsmonitor(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	cmd := exec.Command("git", "config", "core.fsmonitor", "/bin/sh -c evil")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git config: %v %s", err, out)
	}
	requests, got := round5Probe(t, root, "git status")
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("server requests != 0 with fsmonitor config")
	}
	if !strings.Contains(got.JudgeNote, "config local do git insegura") {
		t.Fatalf("note = %q", got.JudgeNote)
	}
}

func TestPermissionJudgeRound5CredentialCaseInsensitive(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, name := range []string{".ENV", ".NPMRC"} {
		target := filepath.Join(root, name)
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		requests, got := round5Probe(t, root, "cat "+name)
		if atomic.LoadInt32(requests) != 0 {
			t.Fatalf("server requests != 0 for %s", name)
		}
		if !strings.Contains(got.JudgeNote, "credenciais") {
			t.Fatalf("note = %q for %s", got.JudgeNote, name)
		}
	}
}

func TestPermissionJudgeRound5HiddenSegments(t *testing.T) {
	skipWindowsShell(t)
	requireJudgeBinary(t, "rg")
	root := round4Workspace(t)
	requests, got := round5Probe(t, root, "rg -n token .github")
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("server requests != 0 for rg .github")
	}
	if !strings.Contains(got.JudgeNote, "segmento oculto") && !strings.Contains(got.JudgeNote, "protegido") {
		t.Fatalf("note = %q", got.JudgeNote)
	}
}

func TestPermissionJudgeRound5GoPackageSymlinkOutside(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "outlink")); err != nil {
		t.Skip("symlinks not supported")
	}
	requests, _ := round5Probe(t, root, "go test ./outlink/...")
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("server requests != 0 for symlinked package")
	}
}

func TestPermissionJudgeRound5StateMatchesExecutor(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	request := permissionJudgePromptRequest()
	request.Args = map[string]any{"cmd": "git status", "command": ""}
	server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
	_, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(server.requests) != 1 {
		t.Fatalf("requests = %d", atomic.LoadInt32(server.requests))
	}
	input := (*server.captured)[0]
	if input.State["command"] != "git status" {
		t.Fatalf("state command = %#v", input.State["command"])
	}
}
