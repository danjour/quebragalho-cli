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

func TestPermissionJudgeRound7HiddenEverywhere(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	cases := []struct {
		command string
		note    string
	}{
		{"cat .claude/settings.local.json", "oculto"},
		{"head .config/x", "oculto"},
		{"cat README.md < .hidden", "oculto"},
		{"go test ./.hidden/...", "oculto"},
		{"git diff --stat -- .hidden/x", "oculto"},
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
}

func TestPermissionJudgeRound7RedirectPolicy(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, command := range []string{"cat README.md > Makefile", "cat /dev/null > package.json"} {
		t.Run(command, func(t *testing.T) {
			requests, got := round5Probe(t, root, command)
			if atomic.LoadInt32(requests) != 0 {
				t.Fatalf("server requests != 0 for %q", command)
			}
			if got.JudgeNote == "" {
				t.Fatalf("note empty for %q", command)
			}
		})
	}
	t.Run("exact reason redirect", func(t *testing.T) {
		_, got := round5Probe(t, root, "cat README.md > Makefile")
		if !strings.Contains(got.JudgeNote, "redirect para arquivo") {
			t.Fatalf("note = %q, want redirect para arquivo", got.JudgeNote)
		}
	})
	for _, command := range []string{"go test ./... 2>&1", "ls > /dev/null"} {
		t.Run(command, func(t *testing.T) {
			request := permissionJudgePromptRequest()
			request.Args = map[string]any{"command": command}
			server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
			decision, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
			if err != nil {
				t.Fatal(err)
			}
			if atomic.LoadInt32(server.requests) != 1 || decision.Action != PermissionDecisionAllow {
				t.Fatalf("%q not eligible: requests=%d decision=%#v", command, atomic.LoadInt32(server.requests), decision)
			}
		})
	}
}

func TestPermissionJudgeRound7GitLogCountFlag(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, command := range []string{"git log --oneline -n 5", "git log -n 5 HEAD"} {
		t.Run(command, func(t *testing.T) {
			request := permissionJudgePromptRequest()
			request.Args = map[string]any{"command": command}
			server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
			decision, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
			if err != nil {
				t.Fatal(err)
			}
			if atomic.LoadInt32(server.requests) != 1 || decision.Action != PermissionDecisionAllow {
				t.Fatalf("%q not eligible: requests=%d decision=%#v", command, atomic.LoadInt32(server.requests), decision)
			}
		})
	}
}

func TestParseGitVersion(t *testing.T) {
	cases := []struct {
		output       string
		major, minor int
		wantErr      bool
	}{
		{"git version 2.39.3", 2, 39, false},
		{"git version 2.30.0", 2, 30, false},
		{"git version 2.29.2", 2, 29, false},
		{"git version 2.30.0.290.g55c877d7e5", 2, 30, false},
		{"git version 1.8.3.1", 1, 8, false},
		{"garbage", 0, 0, true},
	}
	for _, tc := range cases {
		major, minor, err := parseGitVersion(tc.output)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q: expected error", tc.output)
			}
			continue
		}
		if err != nil || major != tc.major || minor != tc.minor {
			t.Errorf("%q: got %d.%d err=%v, want %d.%d", tc.output, major, minor, err, tc.major, tc.minor)
		}
	}
}

func TestPermissionJudgeRound7TtyFalseStaysEligible(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	request := permissionJudgePromptRequest()
	request.Args = map[string]any{"command": "ls internal", "tty": false}
	server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
	decision, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(server.requests) != 1 || decision.Action != PermissionDecisionAllow {
		t.Fatalf("tty:false not eligible: requests=%d decision=%#v", atomic.LoadInt32(server.requests), decision)
	}
}

func TestPermissionJudgeRound7PytestHiddenSegment(t *testing.T) {
	skipWindowsShell(t)
	if _, err := exec.LookPath("pytest"); err != nil {
		t.Skip("pytest binary not available")
	}
	root := round4Workspace(t)
	requests, got := round5Probe(t, root, "pytest .hidden/t.py")
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("server requests != 0 for pytest hidden")
	}
	if !strings.Contains(got.JudgeNote, "oculto") {
		t.Fatalf("note = %q", got.JudgeNote)
	}
}

func TestDetectGitVersionFloorWithFakeBinary(t *testing.T) {
	skipWindowsShell(t)
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{"2.29.2", false},
		{"2.30.0", true},
		{"2.39.3", true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			dir := t.TempDir()
			script := "#!/bin/sh\necho 'git version " + tc.version + "'\n"
			if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			major, minor, err := detectGitVersion()
			if err != nil {
				t.Fatalf("detectGitVersion: %v", err)
			}
			if got := gitVersionAtLeast(major, minor, 2, 30); got != tc.want {
				t.Fatalf("gitVersionAtLeast(%d, %d, 2, 30) = %v, want %v", major, minor, got, tc.want)
			}
		})
	}
}
