package keyring

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fakeExit struct{ code int }

func (e fakeExit) Error() string { return "exit status" }
func (e fakeExit) ExitCode() int { return e.code }

type fakeKeyring struct {
	goos      string
	data      map[string]string
	lastStdin string
	lastArgs  []string
}

func newFake(goos string) *fakeKeyring {
	return &fakeKeyring{goos: goos, data: map[string]string{}}
}

func (f *fakeKeyring) keyring() *Keyring { return &Keyring{run: f.run, goos: f.goos} }

func flagValue(args []string, flag string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func attrValue(args []string, attr string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == attr {
			return args[i+1]
		}
	}
	return ""
}

func key(service, account string) string { return service + "\x00" + account }

func splitSecurityLine(line string) []string {
	var args []string
	var cur strings.Builder
	inArg, escaped := false, false
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case escaped:
			cur.WriteByte(c)
			escaped = false
		case c == '\\':
			escaped = true
			inArg = true
		case quote != 0:
			if c != quote {
				cur.WriteByte(c)
				continue
			}
			args = append(args, cur.String())
			cur.Reset()
			inArg, quote = false, 0
		case c == '"' || c == '\'':
			quote = c
			inArg = true
		case c == ' ' || c == '\t':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, cur.String())
	}
	return args
}

func (f *fakeKeyring) run(_ context.Context, name string, stdin []byte, args ...string) ([]byte, error) {
	f.lastStdin = string(stdin)
	f.lastArgs = append([]string{name}, args...)
	if len(args) == 0 {
		return nil, fakeExit{1}
	}
	switch f.goos {
	case "darwin":
		cmdArgs := args
		if args[0] == "-i" {
			line, _, _ := strings.Cut(string(stdin), "\n")
			cmdArgs = splitSecurityLine(line)
			if len(cmdArgs) == 0 {
				return nil, fakeExit{1}
			}
		}
		svc, acct := flagValue(cmdArgs, "-s"), flagValue(cmdArgs, "-a")
		switch cmdArgs[0] {
		case "add-generic-password":
			f.data[key(svc, acct)] = flagValue(cmdArgs, "-w")
			return nil, nil
		case "find-generic-password":
			if v, ok := f.data[key(svc, acct)]; ok {
				return []byte(v + "\n"), nil
			}
			return nil, fakeExit{44}
		case "delete-generic-password":
			if _, ok := f.data[key(svc, acct)]; ok {
				delete(f.data, key(svc, acct))
				return nil, nil
			}
			return nil, fakeExit{44}
		}
	case "linux":
		svc, acct := attrValue(args, "service"), attrValue(args, "account")
		switch args[0] {
		case "store":
			f.data[key(svc, acct)] = string(stdin)
			return nil, nil
		case "lookup":
			if v, ok := f.data[key(svc, acct)]; ok {
				return []byte(v), nil
			}
			return nil, fakeExit{1}
		case "clear":
			delete(f.data, key(svc, acct))
			return nil, nil
		}
	}
	return nil, fakeExit{1}
}

func TestKeyringGetSurfacesNonNotFoundError(t *testing.T) {
	k := &Keyring{
		goos: "darwin",
		run: func(_ context.Context, _ string, _ []byte, _ ...string) ([]byte, error) {
			return nil, fakeExit{1}
		},
	}
	if _, ok, err := k.Get("qg", "tokens"); err == nil || ok {
		t.Fatalf("a non-44 exit must surface as an error, got ok=%v err=%v", ok, err)
	}
}

func TestKeyringRoundTripDarwin(t *testing.T) {
	k := newFake("darwin").keyring()
	if err := k.Set("qg", "tokens", "blob-AAA"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok, err := k.Get("qg", "tokens")
	if err != nil || !ok {
		t.Fatalf("Get: ok=%v err=%v", ok, err)
	}
	if got != "blob-AAA" {
		t.Fatalf("Get = %q, want blob-AAA", got)
	}
	existed, err := k.Delete("qg", "tokens")
	if err != nil || !existed {
		t.Fatalf("Delete: existed=%v err=%v", existed, err)
	}
	if _, ok, _ := k.Get("qg", "tokens"); ok {
		t.Fatal("token should be gone after delete")
	}
}

func TestKeyringRoundTripDarwinUsesStdin(t *testing.T) {
	f := newFake("darwin")
	k := f.keyring()
	if err := k.Set("qg", "tokens", "blob-CCC"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	wantStdin := "add-generic-password -U -s \"qg\" -a \"tokens\" -w \"blob-CCC\"\n"
	if f.lastStdin != wantStdin {
		t.Fatalf("secret not sent via stdin correctly: stdin=%q, want=%q", f.lastStdin, wantStdin)
	}
	wantArgs := []string{"security", "-i"}
	if len(f.lastArgs) != len(wantArgs) || f.lastArgs[0] != wantArgs[0] || f.lastArgs[1] != wantArgs[1] {
		t.Fatalf("argv = %v, want %v", f.lastArgs, wantArgs)
	}
	got, ok, err := k.Get("qg", "tokens")
	if err != nil || !ok || got != "blob-CCC" {
		t.Fatalf("Get = %q ok=%v err=%v", got, ok, err)
	}
	existed, err := k.Delete("qg", "tokens")
	if err != nil || !existed {
		t.Fatalf("Delete: existed=%v err=%v", existed, err)
	}
}

func TestKeyringSetRejectsMultilineSecretOnDarwin(t *testing.T) {
	for _, secret := range []string{"line1\nline2", "line1\r\nline2", "trailing\n"} {
		f := newFake("darwin")
		k := f.keyring()
		if err := k.Set("qg", "tokens", secret); err == nil {
			t.Fatalf("Set(%q) = nil error, want rejection of the embedded newline", secret)
		}
		if f.lastArgs != nil {
			t.Fatalf("Set(%q) should be rejected before invoking security, got args=%v", secret, f.lastArgs)
		}
	}
}

func TestKeyringDarwinQuotesSpecialCharacters(t *testing.T) {
	for _, secret := range []string{
		`spa ced`,
		`quo"te`,
		`back\slash`,
		`sin'gle`,
		`mi"x'ed \" \\ end\`,
		` leading and trailing `,
	} {
		f := newFake("darwin")
		k := f.keyring()
		if err := k.Set("qg", "tokens", secret); err != nil {
			t.Fatalf("Set(%q): %v", secret, err)
		}
		got, ok, err := k.Get("qg", "tokens")
		if err != nil || !ok || got != secret {
			t.Fatalf("Get after Set(%q) = %q ok=%v err=%v", secret, got, ok, err)
		}
	}
}

func TestKeyringSetRejectsOversizedSecretOnDarwin(t *testing.T) {
	f := newFake("darwin")
	k := f.keyring()
	if err := k.Set("qg", "tokens", strings.Repeat("a", 4000)); err != nil {
		t.Fatalf("Set(4000 bytes): %v", err)
	}
	f = newFake("darwin")
	k = f.keyring()
	if err := k.Set("qg", "tokens", strings.Repeat("a", 5000)); err == nil {
		t.Fatal("Set(5000 bytes) = nil error, want rejection of the oversized line")
	}
	if f.lastArgs != nil {
		t.Fatalf("oversized Set should be rejected before invoking security, got args=%v", f.lastArgs)
	}
}

func TestKeyringSetAllowsMultilineSecretOnLinux(t *testing.T) {
	f := newFake("linux")
	k := f.keyring()
	secret := "line1\nline2"
	if err := k.Set("qg", "tokens", secret); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok, err := k.Get("qg", "tokens")
	if err != nil || !ok || got != secret {
		t.Fatalf("Get = %q ok=%v err=%v, want %q", got, ok, err, secret)
	}
}

func TestKeyringRoundTripLinuxUsesStdin(t *testing.T) {
	f := newFake("linux")
	k := f.keyring()
	if err := k.Set("qg", "tokens", "blob-BBB"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if f.lastStdin != "blob-BBB" {
		t.Fatalf("secret not sent via stdin: stdin=%q", f.lastStdin)
	}
	for _, a := range f.lastArgs {
		if strings.Contains(a, "blob-BBB") {
			t.Fatalf("secret leaked into argv: %v", f.lastArgs)
		}
	}
	got, ok, err := k.Get("qg", "tokens")
	if err != nil || !ok || got != "blob-BBB" {
		t.Fatalf("Get = %q ok=%v err=%v", got, ok, err)
	}
	existed, err := k.Delete("qg", "tokens")
	if err != nil || !existed {
		t.Fatalf("Delete: existed=%v err=%v", existed, err)
	}
}

func TestKeyringGetMissingIsNotError(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		k := newFake(goos).keyring()
		if _, ok, err := k.Get("qg", "absent"); err != nil || ok {
			t.Fatalf("[%s] Get(absent) = ok=%v err=%v, want false/nil", goos, ok, err)
		}
		if existed, err := k.Delete("qg", "absent"); err != nil || existed {
			t.Fatalf("[%s] Delete(absent) = existed=%v err=%v, want false/nil", goos, existed, err)
		}
	}
}

func TestKeyringUnsupportedPlatform(t *testing.T) {
	k := &Keyring{run: newFake("windows").run, goos: "windows"}
	if k.Available() {
		t.Fatal("windows should report unavailable")
	}
	if err := k.Set("qg", "tokens", "x"); err == nil {
		t.Fatal("Set on unsupported platform should error")
	}
	if _, _, err := k.Get("qg", "tokens"); err == nil {
		t.Fatal("Get on unsupported platform should error")
	}
	if _, err := k.Delete("qg", "tokens"); err == nil {
		t.Fatal("Delete on unsupported platform should error")
	}
}

func TestKeyringValidation(t *testing.T) {
	k := newFake("darwin").keyring()
	if err := k.Set("", "a", "s"); err == nil {
		t.Fatal("empty service should error")
	}
	if err := k.Set("svc", "", "s"); err == nil {
		t.Fatal("empty account should error")
	}
}

func TestKeyringMissingBinaryError(t *testing.T) {
	k := &Keyring{goos: "linux", run: func(context.Context, string, []byte, ...string) ([]byte, error) {
		return nil, &exec.Error{Name: "secret-tool", Err: exec.ErrNotFound}
	}}
	if err := k.Set("qg", "tokens", "x"); err == nil || !strings.Contains(err.Error(), "secret-tool") {
		t.Fatalf("missing-binary Set error = %v, want mention of secret-tool", err)
	}
	if _, ok, err := k.Get("qg", "tokens"); err == nil || ok {
		t.Fatalf("missing-binary Get = ok=%v err=%v, want error", ok, err)
	}
}

func TestAvailable(t *testing.T) {
	if !(newFake("darwin").keyring().Available()) {
		t.Fatal("darwin should be available")
	}
	if !(newFake("linux").keyring().Available()) {
		t.Fatal("linux should be available")
	}
}

func TestMaxSecretLenMatchesTheDarwinSetBoundary(t *testing.T) {
	k := newFake("darwin").keyring()
	budget, bounded := k.MaxSecretLen("qg", "oauth-tokens")
	if !bounded {
		t.Fatal("MaxSecretLen reported darwin as unbounded")
	}
	if err := newFake("darwin").keyring().Set("qg", "oauth-tokens", strings.Repeat("a", budget)); err != nil {
		t.Errorf("Set(budget=%d bytes): %v, want acceptance at the boundary", budget, err)
	}
	if err := newFake("darwin").keyring().Set("qg", "oauth-tokens", strings.Repeat("a", budget+1)); err == nil {
		t.Errorf("Set(%d bytes) succeeded, want rejection one byte past the budget", budget+1)
	}
}

func TestMaxSecretLenShrinksWithTheAccountName(t *testing.T) {
	k := newFake("darwin").keyring()
	short, _ := k.MaxSecretLen("qg", "oauth-tokens")
	long, _ := k.MaxSecretLen("qg", "oauth-tokens.a.63")
	if want := short - len(".a.63"); long != want {
		t.Fatalf("MaxSecretLen for the longer account = %d, want %d", long, want)
	}
	if err := newFake("darwin").keyring().Set("qg", "oauth-tokens.a.63", strings.Repeat("a", long+1)); err == nil {
		t.Error("Set one byte past the longer account's budget succeeded")
	}
}

func TestMaxSecretLenUnboundedOffDarwin(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		if n, bounded := newFake(goos).keyring().MaxSecretLen("qg", "oauth-tokens"); bounded || n != 0 {
			t.Errorf("MaxSecretLen on %s = (%d, %v), want (0, false)", goos, n, bounded)
		}
	}
}

func TestKeyringLinuxProcessContractWithRealExecRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process-script keyring contract runs on Unix runners")
	}
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	log := filepath.Join(dir, "argv.log")
	tool := filepath.Join(dir, "secret-tool")
	script := `#!/bin/sh
printf '%s\n' "$*" >> ` + shellQuoteTest(log) + `
state=` + shellQuoteTest(state) + `
case "$1" in
store)
  [ "$2" = --label ] && [ "$3" = qg ] && [ "$4" = service ] && [ "$6" = account ] || exit 2
  secret=$(cat)
  printf '%s\037%s\037%s\n' "$5" "$7" "$secret" >> "$state"
  ;;
lookup)
  [ "$2" = service ] && [ "$4" = account ] || exit 2
  while IFS=$(printf '\037') read -r service account secret; do
    if [ "$service" = "$3" ] && [ "$account" = "$5" ]; then printf '%s' "$secret"; exit 0; fi
  done < "$state" 2>/dev/null
  exit 1
  ;;
clear)
  [ "$2" = service ] && [ "$4" = account ] || exit 2
  if [ -f "$state" ]; then
    while IFS=$(printf '\037') read -r service account secret; do
      if [ "$service" != "$3" ] || [ "$account" != "$5" ]; then printf '%s\037%s\037%s\n' "$service" "$account" "$secret"; fi
    done < "$state" > "$state.tmp"
    mv "$state.tmp" "$state"
  fi
  ;;
*)
  exit 2
  ;;
esac
`
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	k := &Keyring{run: execRunner, goos: "linux"}
	if err := k.Set("svc", "acct", "real-process-secret"); err != nil {
		t.Fatalf("Set through execRunner: %v", err)
	}
	got, ok, err := k.Get("svc", "acct")
	if err != nil || !ok || got != "real-process-secret" {
		t.Fatalf("Get through execRunner = %q ok=%v err=%v", got, ok, err)
	}
	existed, err := k.Delete("svc", "acct")
	if err != nil || !existed {
		t.Fatalf("Delete through execRunner existed=%v err=%v", existed, err)
	}
	if _, ok, err := k.Get("svc", "acct"); err != nil || ok {
		t.Fatalf("deleted key ok=%v err=%v", ok, err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"store --label qg service svc account acct",
		"lookup service svc account acct",
		"clear service svc account acct",
	} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("secret-tool argv log missing %q:\n%s", want, data)
		}
	}
}

func shellQuoteTest(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func TestKeyringRealBackendRoundTrip(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no supported real OS keyring backend on this platform")
	}
	tool := "secret-tool"
	if runtime.GOOS == "darwin" {
		tool = "security"
	}
	if _, err := exec.LookPath(tool); err != nil {
		t.Skipf("real keyring backend unavailable: %s is not installed", tool)
	}
	k := New()
	service := "qg-test-real-backend"
	account := fmt.Sprintf("acct-%d-%d", os.Getpid(), time.Now().UnixNano())
	if err := k.Set(service, account, "real-backend-probe"); err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "cannot autolaunch") || strings.Contains(lower, "couldn't connect") || strings.Contains(lower, "could not connect") || strings.Contains(lower, "org.freedesktop.secrets") || strings.Contains(lower, "interaction not allowed") {
			t.Skipf("real keyring service unavailable in this runner: %v", err)
		}
		t.Fatalf("Set on real backend: %v", err)
	}
	t.Cleanup(func() { _, _ = k.Delete(service, account) })
	got, ok, err := k.Get(service, account)
	if err != nil || !ok || got != "real-backend-probe" {
		t.Fatalf("Get on real backend = %q ok=%v err=%v", got, ok, err)
	}
	existed, err := k.Delete(service, account)
	if err != nil || !existed {
		t.Fatalf("Delete on real backend existed=%v err=%v", existed, err)
	}
}
