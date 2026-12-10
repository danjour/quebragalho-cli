//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	seccompTestRoleEnv   = "QG_SECCOMP_TEST_ROLE"
	seccompTestMarkerEnv = "QG_SECCOMP_TEST_MARKER"
	seccompLauncherRole  = "deny-prctl-launcher"
	seccompTargetRole    = "target"
)

func TestMain(m *testing.M) {
	switch os.Getenv(seccompTestRoleEnv) {
	case seccompLauncherRole:
		runSeccompTestLauncher()
	case seccompTargetRole:
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestSeccompApplyFailureFailsClosed(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	home := t.TempDir()
	marker := filepath.Join(home, "command-executed")
	pathValue := os.Getenv("PATH")
	if pathValue == "" {
		pathValue = "/usr/bin:/bin"
	}
	cmd := exec.Command(exe)
	cmd.Env = []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"PATH=" + pathValue,
		seccompTestRoleEnv + "=" + seccompLauncherRole,
		seccompTestMarkerEnv + "=" + marker,
	}
	output, runErr := cmd.CombinedOutput()
	if seccompTestUnavailable(runErr, string(output)) {
		t.Skipf("seccomp unavailable for the failure-path probe: %s", output)
	}
	if runErr == nil {
		t.Fatalf("qg-seccomp executed the command after the filter failure; output=%s", output)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("qg-seccomp probe error = %v, want process exit; output=%s", runErr, output)
	}
	if exitErr.ExitCode() != 125 {
		t.Fatalf("qg-seccomp exit code = %d, want fail-closed 125; output=%s", exitErr.ExitCode(), output)
	}
	if !strings.Contains(string(output), "qg-seccomp: não foi possível aplicar o bloqueio obrigatório de sockets Unix") {
		t.Fatalf("qg-seccomp stderr = %q, want clear Portuguese failure", output)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("command marker exists after filter failure: stat=%v output=%s", err, output)
	}
}

func runSeccompTestLauncher() {
	if err := installPrctlDenyFilter(); err != nil {
		fmt.Fprintln(os.Stderr, "seccomp-test-launcher: "+err.Error())
		if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) {
			fmt.Fprintln(os.Stderr, "seccomp-unavailable")
			os.Exit(3)
		}
		os.Exit(4)
	}
	env := setSeccompTestEnv(os.Environ(), seccompTestRoleEnv, seccompTargetRole)
	argv := []string{
		os.Args[0],
		"/bin/sh",
		"-c",
		"printf executed > \"$QG_SECCOMP_TEST_MARKER\"",
	}
	if err := syscall.Exec(os.Args[0], argv, env); err != nil {
		fmt.Fprintln(os.Stderr, "seccomp-test-launcher: exec target: "+err.Error())
		os.Exit(4)
	}
}

func installPrctlDenyFilter() error {
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("set no_new_privs: %w", err)
	}
	filters := []unix.SockFilter{
		{Code: 0x20, K: 0},
		{Code: 0x15, Jt: 0, Jf: 1, K: unix.SYS_PRCTL},
		{Code: 0x06, K: 0x00050000 | 1},
		{Code: 0x06, K: 0x7FFF0000},
	}
	prog := unix.SockFprog{
		Len:    uint16(len(filters)),
		Filter: &filters[0],
	}
	if err := unix.Prctl(unix.PR_SET_SECCOMP, uintptr(unix.SECCOMP_MODE_FILTER), uintptr(unsafe.Pointer(&prog)), 0, 0); err != nil {
		return fmt.Errorf("load prctl-deny filter: %w", err)
	}
	return nil
}

func setSeccompTestEnv(env []string, key string, value string) []string {
	prefix := key + "="
	out := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+value)
}

func seccompTestUnavailable(err error, output string) bool {
	exitErr, ok := err.(*exec.ExitError)
	return ok && exitErr.ExitCode() == 3 && strings.Contains(output, "seccomp-unavailable")
}
