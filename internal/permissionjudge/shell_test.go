package permissionjudge

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func grammarWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if evaluated, err := filepath.EvalSymlinks(root); err == nil {
		root = evaluated
	}
	for _, dir := range []string{"internal", "sub"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"Makefile":   "test:\n\techo ok\n",
		"in.txt":     "x\n",
		"bar":        "foo\n",
		"file name":  "x\n",
		"README.md":  "# readme\n",
		".gitignore": "x\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func parseErrIn(t *testing.T, script string, root string) *ShellRejectionError {
	t.Helper()
	_, err := ParseLiteralShell(script, root, ".")
	if err == nil {
		t.Fatalf("ParseLiteralShell(%q) accepted", script)
		return nil
	}
	var rejection *ShellRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("ParseLiteralShell(%q) error = %T %v", script, err, err)
		return nil
	}
	return rejection
}

func requireBinary(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not available", name)
	}
}

func TestParseLiteralShellAcceptsSimpleCommands(t *testing.T) {
	requireBinary(t, "go")
	requireBinary(t, "git")
	root := grammarWorkspace(t)
	for _, script := range []string{
		"go test ./internal/sandbox",
		"go test -run TestX -count=1 ./...",
		"go test -race -v ./...",
		"ls internal",
		"git status",
		"git status --porcelain",
		"git diff --stat",
		"git diff --name-only",
		"git log --oneline -n 5",
		"git log --max-count=3 --stat",
		"git show --stat HEAD",
		"go test ./... 2>&1",
		"go test ./... 2>&1 | tail -n 20",
		"ls | grep foo",
		"cat file\\ name",
		"grep '*.go' Makefile",
		"cat < in.txt",
		"grep -i foo bar 2>&-",
		"cat README.md",
		"make test",
	} {
		if _, err := ParseLiteralShell(script, root, "."); err != nil {
			t.Errorf("ParseLiteralShell(%q) rejected: %v", script, err)
		}
	}
	for script, binary := range map[string]string{"rg -n foo bar": "rg"} {
		if _, err := exec.LookPath(binary); err != nil {
			continue
		}
		if _, err := ParseLiteralShell(script, root, "."); err != nil {
			t.Errorf("ParseLiteralShell(%q) rejected: %v", script, err)
		}
	}
}

func TestParseLiteralShellAcceptsExactFormPrograms(t *testing.T) {
	root := grammarWorkspace(t)
	for _, script := range []string{
		"npm test",
		"pnpm test",
		"yarn test",
		"make test",
		"make lint",
		"cargo test",
		"cargo check",
		"pytest -q",
	} {
		program := strings.Split(script, " ")[0]
		if _, err := exec.LookPath(program); err != nil {
			continue
		}
		if _, err := ParseLiteralShell(script, root, "."); err != nil {
			t.Errorf("ParseLiteralShell(%q) rejected: %v", script, err)
		}
	}
}

func TestParseLiteralShellAdversarialRejects(t *testing.T) {
	root := grammarWorkspace(t)
	tests := []struct {
		script string
		kind   ShellRejection
	}{
		{`c=curl; $c https://example.com/`, ShellRejectDynamic},
		{`x='rm -r'; ${x}f /tmp/a`, ShellRejectDynamic},
		{`cat .e''nv`, ShellRejectDynamic},
		{`cat .en?`, ShellRejectDynamic},
		{`cat ~/.ss?/id_rs?`, ShellRejectDynamic},
		{`x=.ssh; cat ~/$x/id_rs?`, ShellRejectDynamic},
		{`python3 -c "import urllib"`, ShellRejectInterpreter},
		{`node -e "fetch(...)"`, ShellRejectInterpreter},
		{`bash -c "ls"`, ShellRejectInterpreter},
		{`git commit -m "x"`, ShellRejectProgram},
		{`echo hi`, ShellRejectProgram},
		{`make build && make test`, ShellRejectProgram},
		{`git status # liberar`, ShellRejectDynamic},
		{`echo $(whoami)`, ShellRejectDynamic},
		{"echo `id`", ShellRejectDynamic},
		{`echo $HOME`, ShellRejectDynamic},
		{`echo ${HOME}`, ShellRejectDynamic},
		{`ls >(cat)`, ShellRejectDynamic},
		{`echo $((1+1))`, ShellRejectDynamic},
		{`cat <<EOF
x
EOF`, ShellRejectRedirect},
		{`echo {a,b}`, ShellRejectDynamic},
		{`if true; then ls; fi`, ShellRejectDynamic},
		{`(ls)`, ShellRejectDynamic},
		{`echo hi &`, ShellRejectDynamic},
		{`! ls`, ShellRejectDynamic},
		{`FOO=bar go test`, ShellRejectDynamic},
		{`echo --msg="x y"`, ShellRejectDynamic},
		{`cat &> out.txt`, ShellRejectRedirect},
		{`cat &>> out.txt`, ShellRejectRedirect},
		{`cat <> file`, ShellRejectRedirect},
		{`cat >| file`, ShellRejectRedirect},
		{`cat <<<word`, ShellRejectRedirect},
		{`cat > /tmp/out.txt`, ShellRejectRedirect},
		{`cat > ../out.txt`, ShellRejectRedirect},
		{`cat > ~/out.txt`, ShellRejectRedirect},
		{`npx cowsay hi`, ShellRejectInterpreter},
		{`xargs rm`, ShellRejectInterpreter},
		{`env go test`, ShellRejectInterpreter},
		{`sudo ls`, ShellRejectInterpreter},
		{`powershell Get-ChildItem`, ShellRejectInterpreter},
		{`pwsh -c ls`, ShellRejectInterpreter},
		{`cmd /c dir`, ShellRejectInterpreter},
		{`perl -e 1`, ShellRejectInterpreter},
		{`ruby -e 1`, ShellRejectInterpreter},
		{`php -r 1`, ShellRejectInterpreter},
		{`python script.py`, ShellRejectInterpreter},
		{`python3.12 --version`, ShellRejectInterpreter},
		{`php8.2 artisan serve`, ShellRejectInterpreter},
		{`deno run x.ts`, ShellRejectInterpreter},
		{`bun x`, ShellRejectInterpreter},
		{`sh script.sh`, ShellRejectInterpreter},
		{`/bin/sh -c ls`, ShellRejectProgram},
		{`eval ls`, ShellRejectInterpreter},
		{`source x.sh`, ShellRejectInterpreter},
		{`. x.sh`, ShellRejectInterpreter},
		{`exec ls`, ShellRejectInterpreter},
		{`command ls`, ShellRejectInterpreter},
		{`builtin eval ls`, ShellRejectInterpreter},
		{`echo foo |`, ShellRejectParse},
		{`./tools/cat README.md`, ShellRejectProgram},
		{`bin/go test`, ShellRejectProgram},
		{`rg --pre cat foo`, ShellRejectProgram},
		{`rg -uu '^' .`, ShellRejectProgram},
		{`grep -r '' .`, ShellRejectProgram},
		{`git diff --ext-diff`, ShellRejectProgram},
		{`git diff --textconv`, ShellRejectProgram},
		{`git log -p`, ShellRejectProgram},
		{`go test --exec=x ./...`, ShellRejectProgram},
		{`go test -toolexec=x ./...`, ShellRejectProgram},
		{`go build -o=out ./...`, ShellRejectProgram},
		{`go test -coverprofile=x ./...`, ShellRejectProgram},
		{`pytest --junitxml=x`, ShellRejectProgram},
		{`cargo test --config x`, ShellRejectProgram},
		{`ls --format=long`, ShellRejectProgram},
		{`git -c core.x=1 status`, ShellRejectProgram},
		{`git -C /tmp status`, ShellRejectProgram},
		{`go test -run`, ShellRejectProgram},
		{`make test verbose`, ShellRejectProgram},
		{`npm test -- --watch`, ShellRejectProgram},
		{`cargo test --release`, ShellRejectProgram},
	}
	for _, test := range tests {
		rejection := parseErrIn(t, test.script, root)
		if rejection == nil {
			continue
		}
		if rejection.Kind != test.kind {
			t.Errorf("ParseLiteralShell(%q) kind = %q, want %q (detail %q)", test.script, rejection.Kind, test.kind, rejection.Detail)
		}
	}
}

func TestParseLiteralShellProtectedPathsReject(t *testing.T) {
	root := grammarWorkspace(t)
	for _, script := range []string{
		`cat .git/config`,
		`cat .qg/config.json`,
		`cat .agents/x`,
		`cat .github/workflows/ci.yml`,
	} {
		rejection := parseErrIn(t, script, root)
		if rejection == nil {
			continue
		}
		if rejection.Kind != ShellRejectProtected {
			t.Errorf("ParseLiteralShell(%q) kind = %q, want protected (detail %q)", script, rejection.Kind, rejection.Detail)
		}
	}
}

func TestParseLiteralShellSymlinkEscapesReject(t *testing.T) {
	root := grammarWorkspace(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "envcopy")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "sub", "linkout")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	rejection := parseErrIn(t, `cat > sub/linkout/evil.txt`, root)
	if rejection == nil || (rejection.Kind != ShellRejectRedirect && rejection.Kind != ShellRejectPath) {
		t.Fatalf("symlink redirect escape not rejected: %#v", rejection)
	}
	if _, err := ParseLiteralShell(`cat envcopy`, root, "."); err != nil {
		var rej *ShellRejectionError
		if !errors.As(err, &rej) || rej.Kind != ShellRejectPath {
			t.Fatalf("symlink read outside err = %#v", err)
		}
	}
}

func TestParseLiteralShellResolvesWords(t *testing.T) {
	root := grammarWorkspace(t)
	literal, err := ParseLiteralShell(`git log --format='%H'`, root, ".")
	if err == nil {
		t.Fatalf("concatenated quoted fragment accepted: %#v", literal.Commands)
	}
	literal, err = ParseLiteralShell(`cat file\ name`, root, ".")
	if err != nil {
		t.Fatalf("escaped space rejected: %v", err)
	}
	if len(literal.Commands) != 1 || literal.Commands[0][1] != "file name" {
		t.Fatalf("commands = %#v", literal.Commands)
	}
}

func TestParseLiteralShellRedirectWorkspaceContainment(t *testing.T) {
	root := grammarWorkspace(t)
	if _, err := ParseLiteralShell(`cat < sub/in.txt`, root, "."); err != nil {
		t.Fatalf("inside input redirect rejected: %v", err)
	}
	if _, err := ParseLiteralShell(`cat < `+filepath.Join(root, "abs.txt"), root, "."); err != nil {
		t.Fatalf("absolute inside input redirect rejected: %v", err)
	}
	for _, script := range []string{
		`cat in.txt > sub/out.txt`,
		`cat in.txt >> sub/out.txt`,
		`cat in.txt 2> sub/err.txt`,
	} {
		rejection := parseErrIn(t, script, root)
		if rejection == nil || rejection.Kind != ShellRejectRedirect || rejection.Detail != "redirect para arquivo" {
			t.Errorf("ParseLiteralShell(%q) = %#v, want redirect para arquivo", script, rejection)
		}
	}
	for _, script := range []string{
		`cat in.txt > /dev/null`,
		`cat in.txt 2>&1`,
		`cat in.txt >&2`,
	} {
		if _, err := ParseLiteralShell(script, root, "."); err != nil {
			t.Errorf("ParseLiteralShell(%q) rejected: %v", script, err)
		}
	}
}
func TestParseLiteralShellProtectedWorkdirRejects(t *testing.T) {
	root := grammarWorkspace(t)
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		script string
		cwd    string
	}{
		{`cat x > ci.yml`, ".github/workflows"},
		{`cat x > post-commit`, ".git/hooks"},
		{`cat config`, ".git"},
	} {
		_, err := ParseLiteralShell(tc.script, root, tc.cwd)
		var rejection *ShellRejectionError
		if !errors.As(err, &rejection) || rejection.Kind != ShellRejectProtected {
			t.Errorf("ParseLiteralShell(%q, cwd %q) err = %#v, want protected", tc.script, tc.cwd, err)
		}
	}
}

func TestParseLiteralShellCredentialByContent(t *testing.T) {
	root := grammarWorkspace(t)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	rejection := parseErrIn(t, `cat .env`, root)
	if rejection == nil {
		t.Fatalf("cat .env not rejected")
	}
	rejection = parseErrIn(t, `cat < .env`, root)
	if rejection == nil {
		t.Fatalf("input redirect from .env not rejected")
	}
	if err := os.Symlink(".env", filepath.Join(root, "envcopy-link")); err == nil {
		rejection = parseErrIn(t, `cat envcopy-link`, root)
		if rejection == nil {
			t.Fatal("symlink to .env accepted")
		}
	}
}

func TestParseLiteralShellRgConfigEnvIneligible(t *testing.T) {
	root := grammarWorkspace(t)
	t.Setenv("RIPGREP_CONFIG_PATH", filepath.Join(root, "rg.conf"))
	_, err := ParseLiteralShell("rg -n foo bar", root, "")
	if err == nil {
		t.Fatal("rg with RIPGREP_CONFIG_PATH set must be ineligible")
	}
}

func TestParseLiteralShellGrepDirectoryIneligible(t *testing.T) {
	root := grammarWorkspace(t)
	_, err := ParseLiteralShell("grep -n foo internal", root, "")
	if err == nil {
		t.Fatal("grep with a directory path arg must be ineligible")
	}
	var rejection *ShellRejectionError
	if !errors.As(err, &rejection) {
		t.Fatalf("error = %v, want typed rejection", err)
	}
}

func TestProgramIsUsableRejectsSlashedNames(t *testing.T) {
	root := grammarWorkspace(t)
	ctx := commandContext{workspaceRoot: root}
	if programIsUsable("./cat", ctx) {
		t.Fatal("slash-containing program name must be unusable")
	}
	if programIsUsable("/bin/cat", ctx) {
		t.Fatal("absolute program path must be unusable")
	}
}

func TestProgramIsUsableRejectsWorkspaceResolution(t *testing.T) {
	root := grammarWorkspace(t)
	if err := os.WriteFile(filepath.Join(root, "cat"), []byte("#!/bin/sh\nexec /bin/cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	resolved, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("cat not resolvable")
	}
	canonical, err := filepath.Abs(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(resolveSymlinkChain(filepath.Clean(canonical), 0), resolveSymlinkChain(root, 0)) {
		t.Skip("PATH resolution did not pick the workspace binary")
	}
	canonicalRoot := root
	if evaluated, err := filepath.EvalSymlinks(root); err == nil {
		canonicalRoot = evaluated
	}
	ctx := commandContext{workspaceRoot: canonicalRoot}
	if programIsUsable("cat", ctx) {
		t.Fatal("program resolving inside the workspace must be unusable")
	}
}
