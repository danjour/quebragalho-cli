//go:build darwin

package tools

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
)

type localNetworkProbeServer struct {
	host     string
	port     string
	accepted chan struct{}
}

func useNetworkDenialTestHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
}

type networkProbeAcceptListener struct {
	net.Listener
	accepted chan<- struct{}
}

func (listener networkProbeAcceptListener) Accept() (net.Conn, error) {
	conn, err := listener.Listener.Accept()
	if err == nil {
		select {
		case listener.accepted <- struct{}{}:
		default:
		}
	}
	return conn, err
}

func startLocalNetworkProbeServer(t *testing.T, bindIP string) *localNetworkProbeServer {
	t.Helper()
	listener, err := net.Listen("tcp4", net.JoinHostPort(bindIP, "0"))
	if err != nil {
		t.Fatalf("listen local network probe on %s: %v", bindIP, err)
	}
	accepted := make(chan struct{}, 8)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})}
	t.Cleanup(func() {
		_ = server.Close()
	})
	go func() {
		_ = server.Serve(networkProbeAcceptListener{Listener: listener, accepted: accepted})
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split local network probe address %q: %v", listener.Addr(), err)
	}
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
	response, err := client.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatalf("control request to local network probe %q failed: %v", listener.Addr(), err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("control request to local network probe %q status = %d, want %d", listener.Addr(), response.StatusCode, http.StatusNoContent)
	}
	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatalf("local network probe %q did not observe its control connection", listener.Addr())
	}
	return &localNetworkProbeServer{
		host:     host,
		port:     port,
		accepted: accepted,
	}
}

func startEgressNetworkProbeServer(t *testing.T) *localNetworkProbeServer {
	t.Helper()
	if ip := firstUpNonLoopbackIPv4(); ip != "" {
		return startLocalNetworkProbeServer(t, ip)
	}
	t.Log("no up non-loopback IPv4 interface found; using a loopback local probe")
	return startLocalNetworkProbeServer(t, "127.0.0.1")
}

func firstUpNonLoopbackIPv4() string {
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

func (probe *localNetworkProbeServer) url(host string) string {
	return "http://" + net.JoinHostPort(host, probe.port)
}

func (probe *localNetworkProbeServer) assertNoConnections(t *testing.T) {
	t.Helper()
	select {
	case <-probe.accepted:
		t.Fatal("sandboxed command reached the local network probe")
	case <-time.After(50 * time.Millisecond):
	}
}

func assertNetworkProbeDenied(t *testing.T, result Result, probe *localNetworkProbeServer) {
	t.Helper()
	if result.Status != StatusError {
		t.Fatalf("denied network must fail, got %s: %s", result.Status, result.Output)
	}
	outcome := result.ExecutionOutcome
	if outcome == nil || outcome.Denial == nil {
		t.Fatalf("denied network must carry a structured denial, got outcome %#v", outcome)
	}
	if outcome.Denial.Capability.Kind != execution.CapabilityExternalNetwork {
		t.Fatalf("denial capability = %q, want external_network", outcome.Denial.Capability.Kind)
	}
	if !testutil.HasExactLine(result.Output, "NETWORK_PROBE_ATTEMPT") {
		t.Fatalf("probe attempt marker missing, so the command did not prove it reached the network attempt: %q", result.Output)
	}
	if testutil.HasExactLine(result.Output, "NETWORK_PROBE_CONNECTED") {
		t.Fatalf("probe connected marker present in supposedly denied output: %q", result.Output)
	}
	probe.assertNoConnections(t)
}

func pythonNetworkProbeCommand(python string, url string) string {
	return fmt.Sprintf("%s -c \"import urllib.request; print('NETWORK_PROBE_ATTEMPT', flush=True); urllib.request.build_opener(urllib.request.ProxyHandler({})).open('%s', timeout=5); print('NETWORK_PROBE_CONNECTED', flush=True)\"", python, url)
}

func pythonSocketProbeCommand(python string, host string, port string) string {
	return fmt.Sprintf("%s -c \"import socket; print('NETWORK_PROBE_ATTEMPT', flush=True); socket.create_connection(('%s', %s), timeout=5).close(); print('NETWORK_PROBE_CONNECTED', flush=True)\"", python, host, port)
}

func nodeNetworkProbeCommand(url string) string {
	return fmt.Sprintf("HTTP_PROXY= HTTPS_PROXY= http_proxy= https_proxy= ALL_PROXY= all_proxy= node -e \"console.log('NETWORK_PROBE_ATTEMPT'); fetch('%s').then(r=>console.log('NETWORK_PROBE_CONNECTED')).catch(e=>{console.error(e); process.exit(1)})\"", url)
}

func TestBashNetworkDenialPromptsRetry(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skipf("python3 unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	probe := startEgressNetworkProbeServer(t)
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": pythonSocketProbeCommand("python3", probe.host, probe.port),
	}, engine)
	assertNetworkProbeDenied(t, result, probe)
}

func TestBashNetworkDenialPromptsRetryOverHostname(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skipf("python3 unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	probe := startLocalNetworkProbeServer(t, "127.0.0.1")
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": pythonNetworkProbeCommand("python3", probe.url("localhost")),
	}, engine)
	assertNetworkProbeDenied(t, result, probe)
}

func TestBashNetworkDenialNodeFetch(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	probe := startLocalNetworkProbeServer(t, "127.0.0.1")
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": nodeNetworkProbeCommand(probe.url("localhost")),
	}, engine)
	assertNetworkProbeDenied(t, result, probe)
}

func TestBashNetworkDenialSystemPython(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	if _, err := exec.LookPath("/usr/bin/python3"); err != nil {
		t.Skipf("/usr/bin/python3 unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	probe := startLocalNetworkProbeServer(t, "127.0.0.1")
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": pythonNetworkProbeCommand("/usr/bin/python3", probe.url("localhost")),
	}, engine)
	assertNetworkProbeDenied(t, result, probe)
}

func TestBashNetworkDenialShellNc(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	if _, err := exec.LookPath("/usr/bin/nc"); err != nil {
		t.Skipf("/usr/bin/nc unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	probe := startEgressNetworkProbeServer(t)
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": fmt.Sprintf("sh -c 'echo NETWORK_PROBE_ATTEMPT; /usr/bin/nc -z -w2 %s %s && echo NETWORK_PROBE_CONNECTED; echo nc=$?; sleep 1'", probe.host, probe.port),
	}, engine)
	outcome := result.ExecutionOutcome
	if outcome == nil || outcome.Denial == nil {
		t.Fatalf("denied network must carry a structured denial, got outcome %#v", outcome)
	}
	if outcome.Denial.Capability.Kind != execution.CapabilityExternalNetwork {
		t.Fatalf("denial capability = %q, want external_network", outcome.Denial.Capability.Kind)
	}
	if !testutil.HasExactLine(result.Output, "NETWORK_PROBE_ATTEMPT") {
		t.Fatalf("probe attempt marker missing, so the command did not prove it reached the network attempt: %q", result.Output)
	}
	if testutil.HasExactLine(result.Output, "NETWORK_PROBE_CONNECTED") {
		t.Fatalf("probe connected marker present in supposedly denied output: %q", result.Output)
	}
	probe.assertNoConnections(t)
}

func TestBashNetworkDenialFallbackOutputSignature(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        sandbox.DefaultPolicy(),
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": "sh -c 'echo Could not resolve host: example.com >&2; exit 1'",
	}, engine)
	if result.Status != StatusError {
		t.Fatalf("failed command must fail, got %s: %s", result.Status, result.Output)
	}
	outcome := result.ExecutionOutcome
	if outcome == nil || outcome.Denial == nil {
		t.Fatalf("output fallback must carry a structured denial, got outcome %#v", outcome)
	}
	if outcome.Denial.Capability.Kind != execution.CapabilityExternalNetwork {
		t.Fatalf("denial capability = %q, want external_network", outcome.Denial.Capability.Kind)
	}
}

func TestBashNetworkDenialFallbackTagSeen(t *testing.T) {
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	backend := sandbox.SelectBackend(sandbox.BackendOptions{})
	if !backend.Available || backend.Name != sandbox.BackendMacOSSeatbelt {
		t.Skipf("host sandbox backend is not seatbelt: %s", backend.Message)
	}
	policy := sandbox.DefaultPolicy()
	policy.MonitorDenials = true
	useNetworkDenialTestHome(t)
	root := t.TempDir()
	engine := sandbox.NewEngine(sandbox.EngineOptions{
		WorkspaceRoot: root,
		Policy:        policy,
		Backend:       backend,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tool := NewScopedBashTool(root, nil).(interface {
		RunWithSandbox(context.Context, map[string]any, *sandbox.Engine) Result
	})
	result := tool.RunWithSandbox(ctx, map[string]any{
		"command": "sh -c 'echo Could not resolve host: example.com >&2; touch /etc/crivo-fallback-tagseen; exit 1'",
	}, engine)
	if result.Status != StatusError {
		t.Fatalf("failed command must fail, got %s: %s", result.Status, result.Output)
	}
	outcome := result.ExecutionOutcome
	if outcome != nil && outcome.Denial != nil &&
		outcome.Denial.Capability.Kind == execution.CapabilityExternalNetwork {
		t.Fatalf("observed tag outcome must never fall back to a network denial, got %#v", outcome.Denial)
	}
}
