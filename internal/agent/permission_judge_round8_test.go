package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func round8CredentialWorkspace(t *testing.T) string {
	t.Helper()
	root := round4Workspace(t)
	for name, content := range map[string]string{
		"id_rsa":         "KEY",
		"credentials":    "CREDS",
		"cert.pem":       "PEM",
		"sub/id_ed25519": "KEY2",
		"sub/notes.txt":  "notes",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestPermissionJudgeRound8RgRecursiveNeverEligible(t *testing.T) {
	skipWindowsShell(t)
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip("posix only")
	}
	root := round8CredentialWorkspace(t)
	for _, command := range []string{`rg -n '^' .`, `rg -n '^'`, `rg -n foo sub`} {
		t.Run(command, func(t *testing.T) {
			if _, lookErr := exec.LookPath("rg"); lookErr != nil {
				t.Skip("rg binary not available")
			}
			requests, got := round5Probe(t, root, command)
			if atomic.LoadInt32(requests) != 0 {
				t.Fatalf("server requests != 0 for %q", command)
			}
			if !strings.Contains(got.JudgeNote, "rg recursivo") {
				t.Fatalf("note = %q for %q, want rg recursivo", got.JudgeNote, command)
			}
		})
	}
}

func TestPermissionJudgeRound8RgFileOperandStaysEligible(t *testing.T) {
	skipWindowsShell(t)
	if _, lookErr := exec.LookPath("rg"); lookErr != nil {
		t.Skip("rg binary not available")
	}
	root := round8CredentialWorkspace(t)
	request := permissionJudgePromptRequest()
	request.Args = map[string]any{"command": "rg -n foo README.md"}
	server := newPermissionJudgeTestServer(t, 200, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
	decision, err := requestPermission(context.Background(), request, Options{Cwd: root, PermissionJudge: server.judge})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(server.requests) != 1 || decision.Action != PermissionDecisionAllow {
		t.Fatalf("rg file operand not eligible: requests=%d decision=%#v", atomic.LoadInt32(server.requests), decision)
	}
}

func TestPermissionJudgeRound8HiddenDirectLayers(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, tc := range []struct {
		name    string
		command string
	}{
		{"ls hidden", "ls .config"},
		{"grep hidden", "grep -n foo .hidden"},
		{"rg hidden file", "rg -n foo .hidden"},
		{"find hidden", "find .config -name x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.HasPrefix(tc.command, "rg ") {
				requireJudgeBinary(t, "rg")
			}
			requests, got := round5Probe(t, root, tc.command)
			if atomic.LoadInt32(requests) != 0 {
				t.Fatalf("server requests != 0 for %q", tc.command)
			}
			if !strings.Contains(got.JudgeNote, "oculto") {
				t.Fatalf("note = %q for %q, want oculto", got.JudgeNote, tc.command)
			}
		})
	}
}

func TestPermissionJudgeRound8HiddenWorkdir(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	requests, got := round4JudgeProbe(t, root, "exec_command", map[string]any{"cmd": "ls", "workdir": ".config"})
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("server requests != 0 for hidden workdir")
	}
	if !strings.Contains(got.JudgeNote, "oculto") {
		t.Fatalf("note = %q, want oculto", got.JudgeNote)
	}
}

func TestPermissionJudgeAbsoluteWorkdirGitEligible(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	absWorkdir, err := filepath.EvalSymlinks(filepath.Join(root, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	requests, got := round4JudgeProbe(t, root, "exec_command", map[string]any{"cmd": "git status", "workdir": absWorkdir})
	if atomic.LoadInt32(requests) != 1 {
		t.Fatalf("absolute workdir git status: requests=%d note=%q", atomic.LoadInt32(requests), got.JudgeNote)
	}
}
