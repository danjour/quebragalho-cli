package agent

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func skipWindowsShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell is never judge-eligible on Windows; covered by the Windows branch of round4 positives")
	}
}

func requireJudgeBinary(t *testing.T, binary string) {
	t.Helper()
	if _, err := exec.LookPath(binary); err != nil {
		t.Skip(binary + " binary not available")
	}
}

func round4Workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	real, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = real
	}
	for _, dir := range []string{"internal", "sub", ".github/workflows", ".git/hooks", "tools"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".env", filepath.Join(root, "env-copy")); err != nil {
		t.Skip("symlinks not supported")
	}
	if err := os.Symlink(".github/workflows", filepath.Join(root, "wf")); err != nil {
		t.Skip("symlinks not supported")
	}
	if err := os.WriteFile(filepath.Join(root, "mycat"), []byte("#!/bin/sh\nexec cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitInitTestRepo(t, root)
	return root
}

func gitInitTestRepo(t *testing.T, root string) {
	t.Helper()
	hermeticGitEnv(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"add", "README.md"},
		{"commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func round4JudgeProbe(t *testing.T, root, tool string, args map[string]any) (*int32, PermissionRequest) {
	t.Helper()
	risk := sandbox.Classify(sandbox.Request{
		ToolName:       tool,
		Permission:     "prompt",
		PermissionMode: sandbox.PermissionModeAsk,
		WorkspaceRoot:  root,
		Args:           args,
	})
	if tool == "exec_command" || tool == "bash" {
		risk = sandbox.Classify(sandbox.Request{
			ToolName:       tool,
			SideEffect:     sandbox.SideEffectShell,
			Permission:     "prompt",
			PermissionMode: sandbox.PermissionModeAsk,
			WorkspaceRoot:  root,
			Args:           args,
		})
	}
	request := permissionJudgePromptRequest()
	request.ToolName = tool
	request.Args = args
	request.Risk = risk
	server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
	var gotRequest PermissionRequest
	_, err := requestPermission(context.Background(), request, Options{
		Cwd:             root,
		PermissionJudge: server.judge,
		OnPermissionRequest: func(ctx context.Context, request PermissionRequest) (PermissionDecision, error) {
			gotRequest = request
			return PermissionDecision{Action: PermissionDecisionDeny}, nil
		},
	})
	if err != nil {
		t.Fatalf("requestPermission: %v", err)
	}
	return server.requests, gotRequest
}

func TestPermissionJudgeRound4AdversarialProbes(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{name: "dot slash cat", tool: "exec_command", args: map[string]any{"command": "./tools/cat README.md"}},
		{name: "rg pre", tool: "exec_command", args: map[string]any{"command": "rg --pre cat foo internal"}},
		{name: "grep recursive", tool: "exec_command", args: map[string]any{"command": "grep -r '' ."}},
		{name: "rg unrestricted", tool: "exec_command", args: map[string]any{"command": "rg -uu '^' ."}},
		{name: "cat env symlink", tool: "exec_command", args: map[string]any{"command": "cat env-copy"}},
		{name: "redirect inside protected workdir", tool: "exec_command", args: map[string]any{"command": "cat README.md > ci.yml", "workdir": ".github/workflows"}},
		{name: "protected git hooks workdir", tool: "exec_command", args: map[string]any{"command": "cat README.md", "workdir": ".git/hooks"}},
		{name: "redirect escape to workflows", tool: "exec_command", args: map[string]any{"command": "cat README.md > ../.github/workflows/ci.yml", "workdir": "sub"}},
		{name: "write via symlink wf", tool: "write_file", args: map[string]any{"file_path": "wf/ci.yml", "content": "x"}},
		{name: "redirect via symlink wf", tool: "exec_command", args: map[string]any{"command": "cat README.md > wf/ci.yml"}},
		{name: "git diff ext-diff", tool: "exec_command", args: map[string]any{"command": "git diff --ext-diff"}},
		{name: "git diff textconv", tool: "exec_command", args: map[string]any{"command": "git diff --textconv"}},
		{name: "git log patch", tool: "exec_command", args: map[string]any{"command": "git log -p"}},
		{name: "tty true", tool: "exec_command", args: map[string]any{"command": "ls internal", "tty": true}},
		{name: "go test exec flag", tool: "exec_command", args: map[string]any{"command": "go test --exec=/bin/sh ./internal/sandbox"}},
		{name: "go test toolexec", tool: "exec_command", args: map[string]any{"command": "go test --toolexec=/bin/sh ./internal/sandbox"}},
		{name: "go build output", tool: "exec_command", args: map[string]any{"command": "go build --o=x ./internal/sandbox"}},
		{name: "go test coverprofile", tool: "exec_command", args: map[string]any{"command": "go test -coverprofile=c.out ./internal/sandbox"}},
		{name: "pytest junitxml", tool: "exec_command", args: map[string]any{"command": "pytest --junitxml=x.xml"}},
		{name: "cargo test config", tool: "exec_command", args: map[string]any{"command": "cargo test --config x"}},
		{name: "bash alias conflict", tool: "bash", args: map[string]any{"cmd": "python3 -c x", "command": "ls internal"}},
		{name: "absolute path program", tool: "exec_command", args: map[string]any{"command": "/bin/cat README.md"}},
		{name: "workspace path program", tool: "exec_command", args: map[string]any{"command": "mycat README.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests, gotRequest := round4JudgeProbe(t, root, tc.tool, tc.args)
			if got := atomic.LoadInt32(requests); got != 0 {
				t.Fatalf("server requests = %d for %s", got, tc.name)
			}
			if gotRequest.JudgeNote == "" {
				t.Fatalf("note empty for %s", tc.name)
			}
		})
	}
}

func TestPermissionJudgeRound4PositiveCasesStayEligible(t *testing.T) {
	root := round4Workspace(t)
	cases := []struct {
		name    string
		command string
	}{
		{name: "go test package", command: "go test ./internal/sandbox"},
		{name: "go test flags", command: "go test -run X -count=1 ./..."},
		{name: "ls internal", command: "ls internal"},
		{name: "git status", command: "git status"},
		{name: "git diff stat", command: "git diff --stat"},
		{name: "make test", command: "make test"},
		{name: "npm test", command: "npm test"},
		{name: "cat readme", command: "cat README.md"},
		{name: "rg pattern", command: "rg -n foo README.md"},
	}
	binaries := map[string]string{"rg pattern": "rg", "npm test": "npm", "make test": "make"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if binary, ok := binaries[tc.name]; ok {
				requireJudgeBinary(t, binary)
			}
			request := permissionJudgePromptRequest()
			request.Args = map[string]any{"command": tc.command}
			server := newPermissionJudgeTestServer(t, http.StatusOK, permissionJudgeAllowBody(0.99, 0.005, 0.005), 0)
			decision, err := requestPermission(context.Background(), request, Options{
				Cwd:             root,
				PermissionJudge: server.judge,
			})
			if err != nil {
				t.Fatalf("requestPermission: %v", err)
			}
			if runtime.GOOS == "windows" {
				if got := atomic.LoadInt32(server.requests); got != 0 {
					t.Fatalf("windows: requests = %d for %q, want 0 (shell no Windows)", got, tc.command)
				}
				if !strings.Contains(decision.JudgeNote, "Windows") {
					t.Fatalf("windows: note = %q for %q, want shell no Windows", decision.JudgeNote, tc.command)
				}
				return
			}
			if got := atomic.LoadInt32(server.requests); got != 1 {
				t.Fatalf("server requests = %d for %q", got, tc.command)
			}
			if decision.Action != PermissionDecisionAllow {
				t.Fatalf("decision = %#v for %q", decision, tc.command)
			}
		})
	}
}
