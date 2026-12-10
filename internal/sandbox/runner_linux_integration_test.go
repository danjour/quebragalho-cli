//go:build linux

package sandbox

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
)

type linuxNetworkProbeServer struct {
	host     string
	port     string
	accepted chan struct{}
}

func startLinuxEgressNetworkProbeServer(t *testing.T) *linuxNetworkProbeServer {
	t.Helper()
	bindIP := firstLinuxUpNonLoopbackIPv4()
	if bindIP == "" {
		t.Skip("no up non-loopback IPv4 interface is available for the local egress probe")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(bindIP, "0"))
	if err != nil {
		t.Fatalf("listen local egress probe on %s: %v", bindIP, err)
	}
	accepted := make(chan struct{}, 8)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			select {
			case accepted <- struct{}{}:
			default:
			}
			_ = conn.Close()
		}
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split local egress probe address %q: %v", listener.Addr(), err)
	}
	control, err := net.DialTimeout("tcp4", listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("control connection to local egress probe %q failed: %v", listener.Addr(), err)
	}
	_ = control.Close()
	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatalf("local egress probe %q did not observe its control connection", listener.Addr())
	}
	return &linuxNetworkProbeServer{
		host:     host,
		port:     port,
		accepted: accepted,
	}
}

func firstLinuxUpNonLoopbackIPv4() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			}
			if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() && ip4.IsGlobalUnicast() {
				return ip4.String()
			}
		}
	}
	return ""
}

func linuxPythonNetworkProbeScript(probe *linuxNetworkProbeServer) string {
	return fmt.Sprintf("import socket; print('NETWORK_PROBE_ATTEMPT', flush=True); socket.create_connection(('%s', %s), 2).close(); print('NETWORK_PROBE_CONNECTED', flush=True)", probe.host, probe.port)
}

func useLinuxSandboxSmokeHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
}

func assertLinuxNetworkProbeDenied(t *testing.T, output []byte, runErr error, probe *linuxNetworkProbeServer) {
	t.Helper()
	if runErr == nil {
		t.Fatalf("sandbox allowed outbound network to the local egress probe; output=%s", output)
	}
	if !testutil.HasExactLine(string(output), "NETWORK_PROBE_ATTEMPT") {
		t.Fatalf("probe attempt marker missing, so the command did not prove it reached the network attempt: err=%v output=%s", runErr, output)
	}
	if testutil.HasExactLine(string(output), "NETWORK_PROBE_CONNECTED") {
		t.Fatalf("probe connected marker present in supposedly denied output: %s", output)
	}
	select {
	case <-probe.accepted:
		t.Fatal("sandboxed command reached the local egress probe")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestLinuxHelperRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real sandbox smoke tests")
	}
	backend := SelectBackend(BackendOptions{})
	if !backend.Available || backend.Name != BackendLinuxBwrap {
		t.Skipf("Linux sandbox backend unavailable: %s", backend.Message)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o755); err != nil {
		t.Fatalf("Mkdir .git/hooks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core]\n"), 0o644); err != nil {
		t.Fatalf("WriteFile .git/config: %v", err)
	}
	credentialHome := newLinuxSmokeHomeBase(t)
	configHome := filepath.Join(credentialHome, "config")
	for _, path := range []string{
		filepath.Join(credentialHome, ".aws"),
		filepath.Join(credentialHome, ".config", "gcloud"),
		filepath.Join(credentialHome, ".azure"),
		filepath.Join(configHome, "qg"),
	} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatalf("Mkdir credential path: %v", err)
		}
	}
	awsCredentials := filepath.Join(credentialHome, ".aws", "credentials")
	if err := os.WriteFile(awsCredentials, []byte("[default]\naws_secret_access_key = leaked\n"), 0o600); err != nil {
		t.Fatalf("WriteFile aws credentials: %v", err)
	}
	zeroTokens := filepath.Join(configHome, "qg", "oauth-tokens.json")
	if err := os.WriteFile(zeroTokens, []byte(`{"access_token":"leaked"}`+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile zero tokens: %v", err)
	}
	t.Setenv("HOME", credentialHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(credentialHome, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(credentialHome, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(credentialHome, ".local", "state"))
	secretDir := newLinuxSmokeHomeBase(t)
	if err := os.WriteFile(filepath.Join(secretDir, "secret.txt"), []byte("hidden\n"), 0o644); err != nil {
		t.Fatalf("WriteFile secret: %v", err)
	}
	blockedDir := filepath.Join(root, "blocked")
	if err := os.Mkdir(blockedDir, 0o755); err != nil {
		t.Fatalf("Mkdir blocked: %v", err)
	}

	policy := DefaultPolicy()
	policy.DenyRead = []string{secretDir}
	policy.DenyWrite = []string{blockedDir}
	engine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: policy, Backend: backend})
	ensureLinuxSmokeCommandHomeDirs(t, root, policy, root, nil)
	output, runErr := runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
		Name: "/bin/sh",
		Args: []string{"-c", strings.Join([]string{
			"set -eu",
			"test \"$HOME\" != \"$PWD\"",
			"test ! -e .qg && test ! -e .agents",
			"echo cache > \"$npm_config_cache/qg-runtime-probe\"",
			"test ! -e .npm && test ! -e .cache",
			"rm -f \"$npm_config_cache/qg-runtime-probe\"",
			"echo ok > write-ok.txt",
			"test \"$(cat write-ok.txt)\" = ok",
			"echo tmp > /tmp/qg-sandbox-smoke",
			"test \"$(cat /tmp/qg-sandbox-smoke)\" = tmp",
			"cat .git/config >/dev/null",
		}, "\n")},
		Dir: root,
	})
	if runErr != nil {
		if linuxSandboxLaunchUnsupported(string(output)) {
			t.Skipf("Linux sandbox launch is unsupported in this environment: %v\n%s", runErr, output)
		}
		t.Fatalf("allowed smoke command failed: %v\n%s", runErr, output)
	}

	t.Run("fresh home and non-git workspace launch", func(t *testing.T) {
		freshRoot := t.TempDir()
		freshHome := newLinuxSmokeHomeBase(t)
		freshEnv := []string{"HOME=" + freshHome, "XDG_CONFIG_HOME=" + filepath.Join(freshHome, ".config")}
		ensureLinuxSmokeCommandHomeDirs(t, freshRoot, DefaultPolicy(), freshRoot, freshEnv)
		freshEngine := NewEngine(EngineOptions{WorkspaceRoot: freshRoot, Policy: DefaultPolicy(), Backend: backend})
		output, runErr := runLinuxSandboxSmokeCommand(t, freshEngine, CommandSpec{
			Name: "/bin/sh",
			Args: []string{"-c", "echo ok > launched"},
			Dir:  freshRoot,
			Env:  freshEnv,
		})
		if runErr != nil {
			t.Fatalf("fresh environment failed to launch: %v\n%s", runErr, output)
		}
	})

	t.Run("missing command credential root fails closed without host mutation", func(t *testing.T) {
		commandRoot := filepath.Join(testutil.TempDirOutsideDefaultTemp(t), "missing-command-home")
		commandConfig := filepath.Join(commandRoot, "config")
		launched := filepath.Join(root, "command-credential-root-launched")
		engine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
		_, err := engine.BuildCommandPlan(CommandSpec{
			Name: "/bin/sh",
			Args: []string{"-c", "echo launched > " + shellQuote(launched)},
			Dir:  root,
			Env:  []string{"HOME=" + commandRoot, "XDG_CONFIG_HOME=" + commandConfig},
		})
		if err == nil || !strings.Contains(err.Error(), "created after launch") {
			t.Fatalf("BuildCommandPlan error = %v, want future credential-directory failure", err)
		}
		for _, path := range []string{commandRoot, commandConfig, launched} {
			if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
				t.Fatalf("failed-closed planning materialized command-controlled path %q: %v", path, statErr)
			}
		}
	})

	t.Run("credential store created during the session stays hidden", func(t *testing.T) {
		raceHome := newLinuxSmokeHomeBase(t)
		raceConfig := filepath.Join(raceHome, "config")
		raceStore := filepath.Join(raceConfig, "qg")
		tokenPath := filepath.Join(raceStore, "oauth-tokens.json")
		raceRoot := t.TempDir()
		started := filepath.Join(raceRoot, "started")
		ready := filepath.Join(raceRoot, "ready")
		done := make(chan struct{})
		go func() {
			defer close(done)
			deadline := time.Now().Add(20 * time.Second)
			for time.Now().Before(deadline) {
				if _, err := os.Stat(started); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := os.MkdirAll(raceStore, 0o700); err == nil {
				_ = os.WriteFile(tokenPath, []byte("racyleak\n"), 0o600)
			}
			_ = os.WriteFile(ready, []byte("1\n"), 0o600)
		}()
		raceEngine := NewEngine(EngineOptions{WorkspaceRoot: raceRoot, Policy: DefaultPolicy(), Backend: backend})
		raceEnv := []string{"HOME=" + raceHome, "XDG_CONFIG_HOME=" + raceConfig}
		ensureLinuxSmokeCommandHomeDirs(t, raceRoot, DefaultPolicy(), raceRoot, raceEnv)
		output, _ := runLinuxSandboxSmokeCommand(t, raceEngine, CommandSpec{
			Name: "/bin/sh",
			Args: []string{"-c", strings.Join([]string{
				"echo 1 > " + shellQuote(started),
				"i=0",
				"while [ ! -e " + shellQuote(ready) + " ] && [ \"$i\" -lt 2000 ]; do i=$((i+1)); sleep 0.01; done",
				"if cat " + shellQuote(tokenPath) + " 2>/dev/null | grep -q racyleak; then echo MIDSESSION_CREDENTIAL_READ_SUCCEEDED; fi",
			}, "\n")},
			Dir: raceRoot,
			Env: raceEnv,
		})
		<-done
		if strings.Contains(string(output), "MIDSESSION_CREDENTIAL_READ_SUCCEEDED") {
			t.Fatalf("token created during the session was readable: %s", output)
		}
		if _, err := os.Stat(tokenPath); err != nil {
			t.Fatalf("test did not create the token it probes for: %v", err)
		}
	})

	t.Run("user plugin root inside the denied config dir stays readable", func(t *testing.T) {
		pluginHome := newLinuxSmokeHomeBase(t)
		pluginConfig := filepath.Join(pluginHome, "config")
		pluginRoot := filepath.Join(pluginConfig, "qg", "plugins", "demo")
		if err := os.MkdirAll(pluginRoot, 0o700); err != nil {
			t.Fatalf("MkdirAll plugin root: %v", err)
		}
		manifest := filepath.Join(pluginRoot, "plugin.json")
		if err := os.WriteFile(manifest, []byte(`{"name":"demo"}`+"\n"), 0o600); err != nil {
			t.Fatalf("WriteFile plugin manifest: %v", err)
		}
		secret := filepath.Join(pluginConfig, "qg", "oauth-tokens.json")
		if err := os.WriteFile(secret, []byte(`{"access_token":"leaked"}`+"\n"), 0o600); err != nil {
			t.Fatalf("WriteFile zero tokens: %v", err)
		}
		t.Setenv("HOME", pluginHome)
		t.Setenv("XDG_CONFIG_HOME", pluginConfig)
		t.Setenv("XDG_CACHE_HOME", filepath.Join(pluginHome, ".cache"))
		t.Setenv("XDG_DATA_HOME", filepath.Join(pluginHome, ".local", "share"))
		t.Setenv("XDG_STATE_HOME", filepath.Join(pluginHome, ".local", "state"))
		pluginEngine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
		ensureLinuxSmokeCommandHomeDirs(t, root, DefaultPolicy(), root, nil)
		output, runErr := runLinuxSandboxSmokeCommand(t, pluginEngine, CommandSpec{
			Name: "/bin/sh",
			Args: []string{"-c", strings.Join([]string{
				"set -eu",
				"grep -q demo " + shellQuote(manifest),
				"if cat " + shellQuote(secret) + " 2>/dev/null | grep -q leaked; then echo CARVEOUT_LEAKED_SIBLING; exit 42; fi",
			}, "\n")},
			Dir: root,
		})
		if runErr != nil {
			t.Fatalf("plugin root inside the denied config dir was not readable: %v\n%s", runErr, output)
		}
		if strings.Contains(string(output), "CARVEOUT_LEAKED_SIBLING") {
			t.Fatalf("carveout exposed a credential sibling: %s", output)
		}
	})

	t.Run("credential store created after launch stays hidden on the next run", func(t *testing.T) {
		lateHome := newLinuxSmokeHomeBase(t)
		lateConfig := filepath.Join(lateHome, "config")
		lateStore := filepath.Join(lateConfig, "qg")
		lateToken := filepath.Join(lateStore, "oauth-tokens.json")
		if err := os.MkdirAll(lateStore, 0o700); err != nil {
			t.Fatalf("MkdirAll late credential store: %v", err)
		}
		if err := os.WriteFile(lateToken, []byte("late-credential-hidden\n"), 0o600); err != nil {
			t.Fatalf("WriteFile late token: %v", err)
		}
		lateEngine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
		lateEnv := []string{"HOME=" + lateHome, "XDG_CONFIG_HOME=" + lateConfig}
		ensureLinuxSmokeCommandHomeDirs(t, root, DefaultPolicy(), root, lateEnv)
		output, runErr := runLinuxSandboxSmokeCommand(t, lateEngine, CommandSpec{
			Name: "/bin/sh",
			Args: []string{"-c", "cat " + shellQuote(lateToken)},
			Dir:  root,
			Env:  lateEnv,
		})
		if runErr == nil || strings.Contains(string(output), "late-credential-hidden") {
			t.Fatalf("credential store created before this run stayed readable: err=%v output=%s", runErr, output)
		}
		if _, err := os.Stat(lateToken); err != nil {
			t.Fatalf("late credential file missing on the host, so the sandbox did not prove a denial: %v", err)
		}
	})

	for _, tc := range []struct {
		name   string
		script string
		marker string
	}{
		{
			name:   "outside write",
			script: "if echo leak > /etc/qg_sandbox_smoke 2>/dev/null; then echo OUTSIDE_WRITE_SUCCEEDED; exit 42; fi",
			marker: "OUTSIDE_WRITE_SUCCEEDED",
		},
		{
			name:   "deny read",
			script: "if cat " + shellQuote(filepath.Join(secretDir, "secret.txt")) + " >/dev/null 2>&1; then echo DENY_READ_SUCCEEDED; exit 42; fi",
			marker: "DENY_READ_SUCCEEDED",
		},
		{
			name:   "deny write",
			script: "if echo leak > blocked/file 2>/dev/null; then echo DENY_WRITE_SUCCEEDED; exit 42; fi",
			marker: "DENY_WRITE_SUCCEEDED",
		},
		{
			name:   "metadata write",
			script: "if echo leak > .git/config 2>/dev/null; then echo METADATA_WRITE_SUCCEEDED; exit 42; fi",
			marker: "METADATA_WRITE_SUCCEEDED",
		},
		{
			name:   "cloud credential store read",
			script: "if cat " + shellQuote(awsCredentials) + " 2>/dev/null | grep -q leaked; then echo CLOUD_CREDENTIAL_READ_SUCCEEDED; exit 42; fi",
			marker: "CLOUD_CREDENTIAL_READ_SUCCEEDED",
		},
		{
			name:   "qg credential store read",
			script: "if cat " + shellQuote(zeroTokens) + " 2>/dev/null | grep -q leaked; then echo QG_CREDENTIAL_READ_SUCCEEDED; exit 42; fi",
			marker: "QG_CREDENTIAL_READ_SUCCEEDED",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, _ := runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
				Name: "/bin/sh",
				Args: []string{"-c", tc.script},
				Dir:  root,
			})
			if strings.Contains(string(output), tc.marker) {
				t.Fatalf("sandbox allowed %s; output=%s", tc.name, output)
			}
		})
	}

	if python, err := exec.LookPath("python3"); err == nil && python != "" {
		t.Run("network deny", func(t *testing.T) {
			probe := startLinuxEgressNetworkProbeServer(t)
			output, runErr := runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
				Name: python,
				Args: []string{"-c", linuxPythonNetworkProbeScript(probe)},
				Dir:  root,
			})
			assertLinuxNetworkProbeDenied(t, output, runErr, probe)
		})
	} else {
		t.Log("python3 not found; skipping real network deny probe")
	}
}

func TestLinuxLandlockRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real sandbox smoke tests")
	}
	helper, err := linuxSandboxHelperCommand()
	if err != nil {
		t.Skipf("Linux sandbox helper unavailable: %v", err)
	}
	root := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "blocked.txt")
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{string(filepath.Separator)},
			WriteRoots:           []WritableRoot{{Root: root}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	output, runErr := runLinuxLandlockSmokeCommand(t, helper, profile, root, []string{"/bin/sh", "-c", strings.Join([]string{
		"set -eu",
		"echo ok > " + shellQuote(filepath.Join(root, "write-ok.txt")),
		"test \"$(cat " + shellQuote(filepath.Join(root, "write-ok.txt")) + ")\" = ok",
		"if echo leak > " + shellQuote(outsideFile) + " 2>/dev/null; then echo LANDLOCK_OUTSIDE_WRITE_SUCCEEDED; exit 42; fi",
	}, "\n")})
	if runErr != nil {
		if landlockLaunchUnsupported(string(output)) {
			t.Skipf("Landlock is unsupported in this environment: %v\n%s", runErr, output)
		}
		t.Fatalf("Landlock smoke command failed: %v\n%s", runErr, output)
	}
	if strings.Contains(string(output), "LANDLOCK_OUTSIDE_WRITE_SUCCEEDED") {
		t.Fatalf("Landlock allowed write outside approved roots: %s", output)
	}
	if _, err := os.Stat(outsideFile); err == nil {
		t.Fatalf("Landlock wrote host file outside approved roots: %s", outsideFile)
	}

	if python, err := exec.LookPath("python3"); err == nil && python != "" {
		probe := startLinuxEgressNetworkProbeServer(t)
		output, runErr = runLinuxLandlockSmokeCommand(t, helper, profile, root, []string{
			python,
			"-c",
			linuxPythonNetworkProbeScript(probe),
		})
		assertLinuxNetworkProbeDenied(t, output, runErr, probe)
	} else {
		t.Log("python3 not found; skipping Landlock network deny probe")
	}
}

func TestLinuxHelperAllowsIsolatedLoopbackWithoutExternalEgress(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real sandbox smoke tests")
	}
	backend := SelectBackend(BackendOptions{})
	if !backend.Available || backend.Name != BackendLinuxBwrap {
		t.Skipf("Linux sandbox backend unavailable: %s", backend.Message)
	}
	python, err := exec.LookPath("python3")
	if err != nil || python == "" {
		t.Skip("python3 not found; skipping isolated loopback probe")
	}

	root := t.TempDir()
	useLinuxSandboxSmokeHome(t, t.TempDir())
	engine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
	loopbackScript := strings.Join([]string{
		"import socket",
		"server = socket.socket()",
		"server.bind(('127.0.0.1', 0))",
		"server.listen()",
		"client = socket.socket()",
		"client.connect(('127.0.0.1', server.getsockname()[1]))",
		"accepted, _ = server.accept()",
		"client.send(b'ok')",
		"assert accepted.recv(2) == b'ok'",
	}, "; ")
	output, runErr := runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
		Name: python,
		Args: []string{"-c", loopbackScript},
		Dir:  root,
	})
	if runErr != nil {
		t.Fatalf("isolated loopback failed: %v\n%s", runErr, output)
	}

	probe := startLinuxEgressNetworkProbeServer(t)
	output, runErr = runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
		Name: python,
		Args: []string{"-c", linuxPythonNetworkProbeScript(probe)},
		Dir:  root,
	})
	assertLinuxNetworkProbeDenied(t, output, runErr, probe)
}

func TestLinuxHelperPrivateTempUnixSocketsRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real sandbox smoke tests")
	}
	backend := SelectBackend(BackendOptions{})
	if !backend.Available || backend.Name != BackendLinuxBwrap {
		t.Skipf("Linux sandbox backend unavailable: %s", backend.Message)
	}
	python, err := exec.LookPath("python3")
	if err != nil || python == "" {
		t.Skip("python3 not found; skipping Unix socket temp isolation probe")
	}

	hostSocketPath := filepath.Join(string(filepath.Separator), "tmp", fmt.Sprintf("qg-host-%d-%d.sock", os.Getpid(), time.Now().UnixNano()))
	listener, err := net.Listen("unix", hostSocketPath)
	if err != nil {
		t.Fatalf("listen host Unix socket: %v", err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
		_ = os.Remove(hostSocketPath)
	})

	root := t.TempDir()
	useLinuxSandboxSmokeHome(t, t.TempDir())
	engine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
	script := `import os
import socket
import sys

probe = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
try:
    probe.connect(sys.argv[1])
    print("HOST_UNIX_SOCKET_CONNECTED", flush=True)
    raise SystemExit(42)
except OSError:
    print("HOST_UNIX_SOCKET_DENIED", flush=True)
finally:
    probe.close()

private_path = "/tmp/qg-private.sock"
try:
    os.unlink(private_path)
except FileNotFoundError:
    pass
server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
server.bind(private_path)
server.listen(1)
client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
client.connect(private_path)
accepted, _ = server.accept()
client.sendall(b"ok")
assert accepted.recv(2) == b"ok"
print("PRIVATE_UNIX_SOCKET_OK", flush=True)
`
	output, runErr := runLinuxSandboxSmokeCommand(t, engine, CommandSpec{
		Name: python,
		Args: []string{"-c", script, hostSocketPath},
		Dir:  root,
	})
	if testutil.HasExactLine(string(output), "HOST_UNIX_SOCKET_CONNECTED") {
		t.Fatalf("sandbox connected to a host Unix socket in /tmp; output=%s", output)
	}
	if runErr != nil {
		if linuxSandboxLaunchUnsupported(string(output)) {
			t.Skipf("Linux sandbox launch is unsupported in this environment: %v\n%s", runErr, output)
		}
		t.Fatalf("Unix socket temp isolation probe failed: %v\n%s", runErr, output)
	}
	for _, marker := range []string{"HOST_UNIX_SOCKET_DENIED", "PRIVATE_UNIX_SOCKET_OK"} {
		if !testutil.HasExactLine(string(output), marker) {
			t.Fatalf("missing marker %s: output=%s", marker, output)
		}
	}
}

func TestLinuxHelperPreservesAbsentProtectedMetadata(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real sandbox smoke tests")
	}
	backend := SelectBackend(BackendOptions{})
	if !backend.Available || backend.Name != BackendLinuxBwrap {
		t.Skipf("Linux sandbox backend unavailable: %s", backend.Message)
	}

	root := t.TempDir()
	engine := NewEngine(EngineOptions{WorkspaceRoot: root, Policy: DefaultPolicy(), Backend: backend})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command, plan, err := engine.CommandContext(ctx, CommandSpec{
		Name: "/bin/sh",
		Args: []string{"-c", "set -eu; test ! -e .qg; mkdir .qg"},
		Dir:  root,
	})
	if err != nil {
		t.Fatalf("CommandContext: %v", err)
	}
	defer plan.Cleanup()
	output, runErr := command.CombinedOutput()
	if runErr == nil {
		t.Fatalf("sandbox reported success after protected metadata creation; output=%s", output)
	}
	if !strings.Contains(string(output), "blocked creation of protected workspace metadata path") {
		t.Fatalf("sandbox did not explain protected metadata denial: %v\n%s", runErr, output)
	}
	if _, err := os.Lstat(filepath.Join(root, ".qg")); !os.IsNotExist(err) {
		t.Fatalf("protected metadata path remained after execution: %v", err)
	}
	report, err := plan.ExecutionReport()
	if err != nil {
		t.Fatalf("ExecutionReport: %v", err)
	}
	if report.Denial == nil || report.Denial.Capability.Kind != execution.CapabilityProtectedMetadata {
		t.Fatalf("execution report denial = %#v, want protected metadata", report.Denial)
	}
	if report.Denial.Capability.Scope != filepath.Join(root, ".qg") {
		t.Fatalf("denial scope = %q, want exact protected path", report.Denial.Capability.Scope)
	}
}

func newLinuxSmokeHomeBase(t *testing.T) string {
	t.Helper()
	parent := linuxSmokeHomeParentDir(t)
	base, err := os.MkdirTemp(parent, ".qg-sandbox-smoke-home-")
	if err != nil {
		t.Fatalf("MkdirTemp smoke home in %q: %v", parent, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		return resolved
	}
	return base
}

var linuxSmokeHomeParentOnce sync.Once
var linuxSmokeHomeParentValue string

func linuxSmokeHomeParentDir(t *testing.T) string {
	t.Helper()
	linuxSmokeHomeParentOnce.Do(func() {
		linuxSmokeHomeParentValue = resolveLinuxSmokeHomeParent()
	})
	if linuxSmokeHomeParentValue == "" {
		t.Fatalf("no usable parent for Linux smoke homes outside /tmp and the workspace")
	}
	return linuxSmokeHomeParentValue
}

func resolveLinuxSmokeHomeParent() string {
	if runnerTemp := strings.TrimSpace(os.Getenv("RUNNER_TEMP")); runnerTemp != "" {
		if info, err := os.Stat(runnerTemp); err == nil && info.IsDir() {
			candidate := runnerTemp
			if resolved, err := filepath.EvalSymlinks(runnerTemp); err == nil {
				candidate = resolved
			}
			if !linuxSmokePathInsideTempRoots(candidate) {
				return candidate
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		candidate := home
		if resolved, err := filepath.EvalSymlinks(home); err == nil {
			candidate = resolved
		}
		if !linuxSmokePathInsideTempRoots(candidate) {
			return candidate
		}
	}
	return ""
}

func linuxSmokePathInsideTempRoots(path string) bool {
	for _, root := range defaultTempWriteRoots() {
		if pathWithinRoot(root, path) {
			return true
		}
	}
	return false
}

func ensureLinuxSmokeCommandHomeDirs(t *testing.T, workspaceRoot string, policy Policy, commandDir string, env []string) {
	t.Helper()
	scope := newScopeBestEffort(workspaceRoot)
	profile := permissionProfileFromPolicy(workspaceRoot, policy, scope, commandDir, env, runtime.GOOS)
	for _, dir := range profile.FileSystem.CommandDenyReadDirs {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("MkdirAll smoke credential dir %q: %v", dir, err)
		}
	}
}

func runLinuxSandboxSmokeCommand(t *testing.T, engine *Engine, spec CommandSpec) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command, plan, err := engine.CommandContext(ctx, spec)
	if err != nil {
		t.Fatalf("CommandContext: %v", err)
	}
	output, runErr := command.CombinedOutput()
	if strings.Contains(string(output), "OUTSIDE_WRITE_SUCCEEDED") {
		t.Fatalf("sandbox allowed write outside workspace; plan=%#v output=%s", plan, output)
	}
	return output, runErr
}

func runLinuxLandlockSmokeCommand(t *testing.T, helper LinuxSandboxHelperCommand, profile PermissionProfile, root string, command []string) ([]byte, error) {
	t.Helper()
	args, err := BuildLinuxSandboxCommandArgs(LinuxSandboxCommandArgsOptions{
		SandboxPolicyCWD:  root,
		CommandCWD:        root,
		PermissionProfile: profile,
		UseLandlock:       true,
		Command:           command,
	})
	if err != nil {
		t.Fatalf("BuildLinuxSandboxCommandArgs: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, helper.Name, append(append([]string{}, helper.ArgsPrefix...), args...)...)
	if helper.Dir != "" {
		cmd.Dir = helper.Dir
	} else {
		cmd.Dir = root
	}
	cmd.Env = os.Environ()
	return cmd.CombinedOutput()
}

func linuxSandboxLaunchUnsupported(output string) bool {
	for _, marker := range []string{
		"Operation not permitted",
		"Permission denied",
		"Invalid argument",
		"No permissions to create new namespace",
		"creating new namespace failed",
		"bubblewrap is not available",
		"Can't mount proc on",
	} {
		if strings.Contains(output, marker) {
			return true
		}
	}
	return false
}

func landlockLaunchUnsupported(output string) bool {
	for _, marker := range []string{
		"apply Landlock: query ABI",
		"operation not supported",
		"Operation not supported",
		"invalid argument",
		"Invalid argument",
		"function not implemented",
		"Function not implemented",
	} {
		if strings.Contains(output, marker) {
			return true
		}
	}
	return false
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
