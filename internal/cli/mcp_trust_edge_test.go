package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func writeProjectMCPConfig(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".qg"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"mcp":{"servers":{"proj":{"type":"stdio","command":"proj-cmd"}}}}`
	if err := os.WriteFile(filepath.Join(dir, ".qg", "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func breakTrustStore(t *testing.T) {
	t.Helper()
	configRoot := setTrustConfigRoot(t)
	if err := os.MkdirAll(filepath.Join(configRoot, "qg", "trust.json"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestResolveOAuthServerValidationErrorReturnsZeroSkip(t *testing.T) {
	deps := appDeps{getwd: func() (string, error) { return t.TempDir(), nil }}
	_, skip, err := resolveOAuthServer(deps, "bad name with spaces")
	if err == nil {
		t.Fatal("invalid server name must error")
	}
	if skip.excludedProjectConfig || skip.trustCheckErrored {
		t.Fatalf("a validation error must return a qg skip, got %+v", skip)
	}
}

func TestResolveOAuthServerGetwdErrorPropagates(t *testing.T) {
	deps := appDeps{getwd: func() (string, error) { return "", errors.New("boom") }}
	_, _, err := resolveOAuthServer(deps, "remote")
	if err == nil || !strings.Contains(err.Error(), "failed to resolve workspace") {
		t.Fatalf("getwd error must propagate, got %v", err)
	}
}

func TestRunMCPOAuthLoginStoreErrorNotice(t *testing.T) {
	breakTrustStore(t)
	cwd := t.TempDir()
	writeProjectMCPConfig(t, cwd)
	deps := appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveMCPConfig: func(_ string, excludeProject bool) (config.MCPConfig, error) {
			servers := map[string]config.MCPServerConfig{}
			if !excludeProject {
				servers["proj"] = config.MCPServerConfig{Type: "http", URL: "https://x.invalid", Auth: "oauth"}
			}
			return config.MCPConfig{Servers: servers}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "oauth", "login", "proj"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatal("login must fail closed on a trust-store read error")
	}
	if got := errBuf.String(); !strings.Contains(got, "could not be read") || !strings.Contains(got, "não está configurado") {
		t.Fatalf("store-error login must emit the store-errored notice AND not-configured, got %q", got)
	}
}

func TestRunMCPCheckStoreErrorNotice(t *testing.T) {
	breakTrustStore(t)
	cwd := t.TempDir()
	writeProjectMCPConfig(t, cwd)
	deps := appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveMCPConfig: func(_ string, excludeProject bool) (config.MCPConfig, error) {
			servers := map[string]config.MCPServerConfig{}
			if !excludeProject {
				servers["proj"] = config.MCPServerConfig{Type: "stdio", Command: "proj-cmd"}
			}
			return config.MCPConfig{Servers: servers}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "check", "proj"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatal("mcp check must fail closed on a trust-store read error")
	}
	if got := errBuf.String(); !strings.Contains(got, "could not be read") {
		t.Fatalf("mcp check store-error must emit the store-errored notice, got %q", got)
	}
}

func TestRunMCPOAuthLoginNoticeCoFiresWithNonOAuthError(t *testing.T) {
	setTrustConfigRoot(t)
	cwd := t.TempDir()
	writeProjectMCPConfig(t, cwd)
	deps := appDeps{
		getwd: func() (string, error) { return cwd, nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"foo": {Type: "http", URL: "https://foo.invalid"},
			}}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "oauth", "login", "foo"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatal("login on a non-oauth server must fail")
	}
	got := errBuf.String()
	if !strings.Contains(got, "oauth") {
		t.Fatalf("want the not-oauth error, got %q", got)
	}
	if !strings.Contains(got, "qg trust") {
		t.Fatalf("expected the advisory trust notice to co-fire (accepted behavior), got %q", got)
	}
}

func TestResolveOAuthServerResolveConfigErrorPropagates(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{}, errors.New("resolve boom")
		},
	}
	_, _, err := resolveOAuthServer(deps, "remote")
	if err == nil || !strings.Contains(err.Error(), "resolve boom") {
		t.Fatalf("resolveMCPConfig error must propagate, got %v", err)
	}
}

func TestResolveOAuthServerNormalizeErrorPropagates(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"remote": {Type: "stdio"},
			}}, nil
		},
	}
	_, _, err := resolveOAuthServer(deps, "remote")
	if err == nil || !strings.Contains(err.Error(), "requires command") {
		t.Fatalf("NormalizeConfig error must propagate, got %v", err)
	}
}

func TestRunMCPCheckDisabledServer(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"proj": {Type: "stdio", Command: "c", Disabled: true},
			}}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "check", "proj"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatal("mcp check on a disabled server must fail")
	}
	if got := errBuf.String(); !strings.Contains(got, "está desativado") {
		t.Fatalf("want disabled error, got %q", got)
	}
}

func TestRunMCPCheckNormalizeError(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"proj": {Type: "stdio"},
			}}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "check", "proj"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatal("mcp check on a malformed server must fail")
	}
	if got := errBuf.String(); !strings.Contains(got, "requires command") {
		t.Fatalf("want normalize error, got %q", got)
	}
}

func TestRunMCPCheckReportsUnreachableServer(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"broken": {Type: "stdio", Command: "qg-definitely-not-a-real-binary-xyz"},
			}}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "check", "broken"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatalf("mcp check must fail for a server that did not start; stdout=%q stderr=%q", out.String(), errBuf.String())
	}
	if got := out.String(); strings.Contains(got, "Ferramentas disponíveis") {
		t.Fatalf("mcp check reported a failed server as reachable: %q", got)
	}
	if got := errBuf.String(); !strings.Contains(got, "não está acessível") {
		t.Fatalf("want an unreachable error naming the server, got %q", got)
	}
}

func TestRunMCPCheckReportsUnreachableServerJSON(t *testing.T) {
	setTrustConfigRoot(t)
	deps := appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveMCPConfig: func(_ string, _ bool) (config.MCPConfig, error) {
			return config.MCPConfig{Servers: map[string]config.MCPServerConfig{
				"broken": {Type: "stdio", Command: "qg-definitely-not-a-real-binary-xyz"},
			}}, nil
		},
	}
	var out, errBuf bytes.Buffer
	if code := runWithDeps([]string{"mcp", "check", "broken", "--json"}, &out, &errBuf, deps); code == exitSuccess {
		t.Fatalf("mcp check --json must fail for a server that did not start; stdout=%q stderr=%q", out.String(), errBuf.String())
	}
	var payload struct {
		ServerName string `json:"serverName"`
		Status     string `json:"status"`
		Error      string `json:"error"`
		ToolCount  int    `json:"toolCount"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode mcp check --json output %q: %v", out.String(), err)
	}
	if payload.ServerName != "broken" {
		t.Fatalf("serverName = %q, want the server that was checked", payload.ServerName)
	}
	if payload.Status != "unreachable" {
		t.Fatalf("status = %q, want %q", payload.Status, "unreachable")
	}
	if !strings.Contains(payload.Error, "not reachable") {
		t.Fatalf("error = %q, want it to say the server is not reachable", payload.Error)
	}
	if payload.ToolCount != 0 {
		t.Fatalf("toolCount = %d, want it absent from an unreachable payload", payload.ToolCount)
	}
}
