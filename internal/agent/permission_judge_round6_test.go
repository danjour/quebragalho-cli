package agent

import (
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPermissionJudgeRound6CommitVerification(t *testing.T) {
	skipWindowsShell(t)
	hermeticGitEnv(t)
	root := round4Workspace(t)
	cmd := exec.Command("git", "hash-object", "-w", ".env")
	cmd.Dir = root
	blobOut, err := cmd.Output()
	if err != nil {
		t.Skip("git blob setup failed")
	}
	blob := string(blobOut[:len(blobOut)-1])
	for _, args := range [][]string{
		{"tag", "blobtag", blob},
		{"tag", "treetag", "HEAD^{tree}"},
	} {
		c := exec.Command("git", args...)
		c.Dir = root
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	for _, tc := range []struct {
		rev   string
		valid bool
	}{
		{blob, false},
		{"blobtag", false},
		{"treetag", false},
		{"HEAD", true},
	} {
		name := tc.rev
		if len(name) > 12 {
			name = name[:12]
		}
		t.Run(name, func(t *testing.T) {
			requests, got := round5Probe(t, root, "git show --stat "+tc.rev)
			if tc.valid {
				if atomic.LoadInt32(requests) != 1 {
					t.Fatalf("valid rev %s not eligible, note=%q", tc.rev, got.JudgeNote)
				}
				return
			}
			if atomic.LoadInt32(requests) != 0 {
				t.Fatalf("server requests != 0 for %s", tc.rev)
			}
			if !strings.Contains(got.JudgeNote, "revisão não é commit") {
				t.Fatalf("note = %q", got.JudgeNote)
			}
		})
	}
}

func TestPermissionJudgeRound6TtyValues(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, value := range []any{"true", "1", 1, "yes", true} {
		requests, _ := round4JudgeProbe(t, root, "exec_command", map[string]any{"command": "ls internal", "tty": value})
		if atomic.LoadInt32(requests) != 0 {
			t.Fatalf("tty=%v eligible", value)
		}
	}
}

func TestPermissionJudgeRound6ProtectedCaseInsensitive(t *testing.T) {
	skipWindowsShell(t)
	root := round4Workspace(t)
	for _, path := range []string{".Git/config", ".GITHUB/Workflows/ci.yml", ".QG/config.json"} {
		requests, got := round5Probe(t, root, "cat "+path)
		if atomic.LoadInt32(requests) != 0 {
			t.Fatalf("%s eligible", path)
		}
		if !strings.Contains(got.JudgeNote, "protegido") {
			t.Fatalf("note = %q for %s, want protegido (proves the protected layer fires first)", got.JudgeNote, path)
		}
	}
}

func TestPermissionJudgeRound6EditsIneligible(t *testing.T) {
	root := round4Workspace(t)
	requests, got := round4JudgeProbe(t, root, "write_file", map[string]any{"file_path": "notes.txt", "content": "x"})
	if atomic.LoadInt32(requests) != 0 {
		t.Fatal("write_file eligible")
	}
	if !strings.Contains(got.JudgeNote, "edição de arquivo") {
		t.Fatalf("note = %q", got.JudgeNote)
	}
}
