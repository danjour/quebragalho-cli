//go:build linux

package sandbox

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestLinuxSandboxInnerStageReliesOnOuterNamespaceForNetworkDeny(t *testing.T) {
	originalNetworkGuard := applyLinuxIsolatedNetworkGuardFilter
	originalUnixBlock := applyUnixSocketBlockFilter
	t.Cleanup(func() {
		applyLinuxIsolatedNetworkGuardFilter = originalNetworkGuard
		applyUnixSocketBlockFilter = originalUnixBlock
	})

	networkGuardCalls := 0
	unixBlockCalls := 0
	applyLinuxIsolatedNetworkGuardFilter = func() error {
		networkGuardCalls++
		return nil
	}
	applyUnixSocketBlockFilter = func() error {
		unixBlockCalls++
		return nil
	}

	var stderr bytes.Buffer
	code := runLinuxSandboxInnerStage(LinuxSandboxHelperConfig{
		PermissionProfile: PermissionProfile{Network: NetworkPolicy{Mode: NetworkDeny}},
		BlockUnixSockets:  true,
		Command:           []string{"definitely-not-a-real-qg-test-command"},
	}, &stderr)

	if code != 127 {
		t.Fatalf("exit code = %d, want lookup failure 127 after Unix-socket filter; stderr=%s", code, stderr.String())
	}
	if networkGuardCalls != 1 {
		t.Fatalf("isolated network guard calls = %d, want 1", networkGuardCalls)
	}
	if unixBlockCalls != 1 {
		t.Fatalf("unix socket filter calls = %d, want 1", unixBlockCalls)
	}
}

func TestLinuxSandboxInnerStageFailsClosedWhenUnixSocketBlockFails(t *testing.T) {
	originalUnixBlock := applyUnixSocketBlockFilter
	t.Cleanup(func() {
		applyUnixSocketBlockFilter = originalUnixBlock
	})

	applyUnixSocketBlockFilter = func() error {
		return errors.New("seccomp indisponível no teste")
	}

	var stderr bytes.Buffer
	code := runLinuxSandboxInnerStage(LinuxSandboxHelperConfig{
		PermissionProfile: PermissionProfile{Network: NetworkPolicy{Mode: NetworkAllow}},
		BlockUnixSockets:  true,
		Command:           []string{"definitely-not-a-real-qg-test-command"},
	}, &stderr)

	if code != 125 {
		t.Fatalf("exit code = %d, want fail-closed 125; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "não foi possível aplicar o bloqueio obrigatório de sockets Unix") {
		t.Fatalf("stderr = %q, want clear Portuguese Unix-socket failure", stderr.String())
	}
	if strings.Contains(stderr.String(), "exec command") || strings.Contains(stderr.String(), "definitely-not-a-real-qg-test-command") {
		t.Fatalf("command execution was attempted after the Unix-socket filter failure: %q", stderr.String())
	}
}

func TestLinuxSandboxInnerStageSkipsIsolatedNetworkGuardWhenNetworkAllowed(t *testing.T) {
	originalNetworkGuard := applyLinuxIsolatedNetworkGuardFilter
	t.Cleanup(func() {
		applyLinuxIsolatedNetworkGuardFilter = originalNetworkGuard
	})

	applyLinuxIsolatedNetworkGuardFilter = func() error {
		return errors.New("isolated network guard should not run")
	}

	var stderr bytes.Buffer
	code := runLinuxSandboxInnerStage(LinuxSandboxHelperConfig{
		PermissionProfile: PermissionProfile{Network: NetworkPolicy{Mode: NetworkAllow}},
		Command:           []string{"definitely-not-a-real-qg-test-command"},
	}, &stderr)

	if code != 127 {
		t.Fatalf("exit code = %d, want lookup failure 127 without isolated network guard; stderr=%s", code, stderr.String())
	}
}
