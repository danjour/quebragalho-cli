//go:build linux

package sandbox

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestUnixSocketBlockSurvivesThreadMigration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	out, err := runProbeChild(t, "unixsock-probe", []string{probeEnvControl + "=1"})
	if err != nil || !strings.Contains(out, "control-socket-ok") {
		t.Fatalf("control socket must succeed without a filter: err=%v out=%s", err, out)
	}
	for i := 0; i < 8; i++ {
		out, err = runProbeChild(t, "unixsock-thread-apply", nil)
		if probeSkippedForUnavailableSeccomp(t, out, err) {
			t.Skipf("seccomp unavailable: %s", out)
		}
		if err != nil || !strings.Contains(out, "socket-denied") {
			t.Fatalf("iteration %d: AF_UNIX socket must stay denied across thread migration: err=%v out=%s", i, err, out)
		}
	}
}

func TestIsolatedNetworkGuardSurvivesThreadMigration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	out, err := runProbeChild(t, "isoguard-probe", []string{probeEnvControl + "=1"})
	if err != nil || !strings.Contains(out, "control-readv-ok") {
		t.Fatalf("control readv must succeed without a filter: err=%v out=%s", err, out)
	}
	for i := 0; i < 8; i++ {
		out, err = runProbeChild(t, "isoguard-thread-apply", nil)
		if probeSkippedForUnavailableSeccomp(t, out, err) {
			t.Skipf("seccomp unavailable: %s", out)
		}
		if err != nil || !strings.Contains(out, "readv-denied") {
			t.Fatalf("iteration %d: process_vm_readv must stay denied across thread migration: err=%v out=%s", i, err, out)
		}
	}
}
