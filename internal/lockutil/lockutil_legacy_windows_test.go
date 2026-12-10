//go:build windows

package lockutil

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestLegacyWindowsLockRangeConflictsWithLegacyProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLegacyWindowsLockRangeHelperProcess$")
	cmd.Env = append(os.Environ(), "QG_LOCKUTIL_LEGACY_HELPER=1", "QG_LOCKUTIL_LEGACY_PATH="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.TrimSpace(ready) != "ready" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("helper readiness = %q, err %v", ready, err)
	}
	lock, err := TryAcquireFileLock(path, WithLegacyLockCompatibility())
	if !errors.Is(err, ErrLockHeld) {
		if lock != nil {
			_ = lock.Release()
		}
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("legacy-range acquire with a legacy holder = %v, want ErrLockHeld", err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper exit: %v", err)
	}
}

func TestLegacyWindowsLockRangeHelperProcess(t *testing.T) {
	if os.Getenv("QG_LOCKUTIL_LEGACY_HELPER") != "1" {
		return
	}
	file, err := os.OpenFile(os.Getenv("QG_LOCKUTIL_LEGACY_PATH"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var overlapped windows.Overlapped
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &overlapped); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	if _, err := fmt.Fprintln(os.Stdout, "ready"); err != nil {
		os.Exit(4)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	runtime.KeepAlive(file)
}
