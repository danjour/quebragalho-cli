package permissionjudge

import (
	"os/exec"
	"strings"
	"testing"
)

func TestParseLiteralShellHiddenSegmentsEverywhere(t *testing.T) {
	root := grammarWorkspace(t)
	cases := []string{
		"ls .config",
		"cat .claude/settings.local.json",
		"head .config/x",
		"wc -l .hidden",
		"grep -n foo .hidden",
		"find .config -name x",
		"cat README.md < .hidden",
		"go test ./.hidden/...",
		"pytest .hidden/t.py",
		"git diff --stat -- .hidden/x",
	}
	binaries := map[string]string{"rg": "rg", "go": "go", "pytest": "pytest", "git": "git"}
	for _, script := range cases {
		t.Run(script, func(t *testing.T) {
			program := strings.SplitN(script, " ", 2)[0]
			if binary, ok := binaries[program]; ok {
				if _, err := exec.LookPath(binary); err != nil {
					t.Skip(binary + " binary not available")
				}
			}
			_, err := ParseLiteralShell(script, root, ".")
			if err == nil {
				t.Fatalf("%q accepted", script)
			}
			if !strings.Contains(err.Error(), "oculto") {
				t.Fatalf("%q rejection = %q, want hidden segment", script, err.Error())
			}
		})
	}
	if _, err := exec.LookPath("rg"); err == nil {
		_, err := ParseLiteralShell("rg -n foo .hidden", root, ".")
		if err == nil || !strings.Contains(err.Error(), "oculto") {
			t.Fatalf("rg hidden rejection = %v", err)
		}
	}
}
