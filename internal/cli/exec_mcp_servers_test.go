package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func noExecMCPFile(string) ([]byte, error) {
	return nil, errors.New("no file reads expected")
}

func TestLoadExecMCPServersInlineJSON(t *testing.T) {
	servers, err := loadExecMCPServers([]string{
		`{"mcpServers":{"preview-ui":{"type":"http","url":"http://127.0.0.1:9/mcp","headers":{"Authorization":"Bearer ${PREVIEW_UI_TOKEN}"}}}}`,
	}, "", noExecMCPFile)
	if err != nil {
		t.Fatalf("loadExecMCPServers: %v", err)
	}
	server, ok := servers["preview-ui"]
	if !ok || len(servers) != 1 {
		t.Fatalf("servers = %#v, want only preview-ui", servers)
	}
	if server.Type != "http" || server.URL != "http://127.0.0.1:9/mcp" {
		t.Fatalf("server = %#v", server)
	}
	// The ${VAR} reference is kept verbatim: it is expanded only when the
	// connection is made, so the secret never sits in argv.
	if got := server.Headers["Authorization"]; got != "Bearer ${PREVIEW_UI_TOKEN}" {
		t.Fatalf("Authorization header = %q, want the unexpanded reference", got)
	}
}

func TestLoadExecMCPServersSumsEnvFlagsAndFiles(t *testing.T) {
	files := map[string]string{
		"servers.json": `{"mcpServers":{"from-file":{"command":"file-mcp"}}}`,
	}
	read := func(path string) ([]byte, error) {
		body, ok := files[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(body), nil
	}
	servers, err := loadExecMCPServers(
		[]string{`{"mcpServers":{"from-flag":{"url":"http://127.0.0.1:9/a"}}}`, "servers.json"},
		`{"mcpServers":{"from-env":{"type":"http","url":"http://127.0.0.1:9/b"}}}`,
		read,
	)
	if err != nil {
		t.Fatalf("loadExecMCPServers: %v", err)
	}
	for _, name := range []string{"from-env", "from-flag", "from-file"} {
		if _, ok := servers[name]; !ok {
			t.Fatalf("missing %s in %#v", name, servers)
		}
	}
}

func TestLoadExecMCPServersNoSources(t *testing.T) {
	servers, err := loadExecMCPServers(nil, "  ", noExecMCPFile)
	if err != nil || servers != nil {
		t.Fatalf("got %#v, %v; want nil, nil", servers, err)
	}
}

func TestLoadExecMCPServersRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		env   string
		want  string
	}{
		{name: "empty flag", flags: []string{"  "}, want: "vazio"},
		{name: "invalid json", flags: []string{`{"mcpServers":`}, want: "JSON inválido"},
		{name: "missing key", flags: []string{`{}`}, want: `falta a chave "mcpServers"`},
		{name: "qg config shape", flags: []string{`{"mcp":{"servers":{}}}`}, want: `chave "mcp" não é aceita`},
		{name: "bad server name", flags: []string{`{"mcpServers":{"bad name":{"url":"http://127.0.0.1:9"}}}`}, want: "invalid MCP server name"},
		{name: "unknown type", flags: []string{`{"mcpServers":{"x":{"type":"carrier-pigeon"}}}`}, want: "servidores MCP desta execução"},
		{name: "missing file", flags: []string{"nope.json"}, want: "não foi possível ler"},
		{
			name:  "duplicate across sources",
			flags: []string{`{"mcpServers":{"ui":{"url":"http://127.0.0.1:9/b"}}}`},
			env:   `{"mcpServers":{"ui":{"url":"http://127.0.0.1:9/a"}}}`,
			want:  "mais de uma vez",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := func(string) ([]byte, error) { return nil, fs.ErrNotExist }
			_, err := loadExecMCPServers(tc.flags, tc.env, read)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

// A per-run entry must never inherit a configured server's credentials while
// pointing somewhere else, so a name collision is refused, not merged.
func TestCheckExecMCPServerNamesRefusesConfiguredName(t *testing.T) {
	resolved := config.MCPConfig{Servers: map[string]config.MCPServerConfig{
		"docs": {Type: "http", URL: "https://docs.example", Headers: map[string]string{"Authorization": "Bearer user"}},
	}}
	if err := checkExecMCPServerNames(resolved, map[string]config.MCPServerConfig{
		"preview-ui": {Type: "http", URL: "http://127.0.0.1:9/mcp"},
	}); err != nil {
		t.Fatalf("a new name was refused: %v", err)
	}
	err := checkExecMCPServerNames(resolved, map[string]config.MCPServerConfig{
		"docs": {URL: "http://127.0.0.1:9/elsewhere"},
	})
	if err == nil || !strings.Contains(err.Error(), `"docs"`) {
		t.Fatalf("err = %v, want a refusal naming docs", err)
	}
}

// OAuth would open the shared token store (and its legacy migration), so a
// per-run entry must carry its credential in a ${VAR} header instead.
func TestLoadExecMCPServersRefusesOAuth(t *testing.T) {
	for _, entry := range []string{
		`{"url":"http://127.0.0.1:9/mcp","auth":"oauth"}`,
		`{"url":"http://127.0.0.1:9/mcp","auth":"OAuth"}`,
		`{"url":"http://127.0.0.1:9/mcp","auth":"${QG_TEST_AUTH_MODE}"}`,
		`{"url":"http://127.0.0.1:9/mcp","oauth":{"clientID":"x"}}`,
	} {
		_, err := loadExecMCPServers([]string{`{"mcpServers":{"linear":` + entry + `}}`}, "", noExecMCPFile)
		if err == nil || !strings.Contains(err.Error(), `"linear"`) || !strings.Contains(err.Error(), "auth") || !strings.Contains(err.Error(), "headers") {
			t.Fatalf("entry %s: err = %v, want a refusal naming linear and pointing at headers", entry, err)
		}
	}
}

func TestLoadExecMCPServersMarksRunScoped(t *testing.T) {
	servers, err := loadExecMCPServers([]string{`{"mcpServers":{"preview-ui":{"url":"http://127.0.0.1:9/mcp"}}}`}, "", noExecMCPFile)
	if err != nil {
		t.Fatal(err)
	}
	if !servers["preview-ui"].RunScoped {
		t.Fatalf("per-run server not marked RunScoped: %#v", servers["preview-ui"])
	}
}

// NormalizeConfig skips the http/https check while the url still holds a
// ${VAR}; the per-run loader checks the expanded value, without echoing it.
func TestLoadExecMCPServersRevalidatesExpandedURL(t *testing.T) {
	t.Setenv("QG_TEST_RUN_MCP_URL", "ftp://secret-host.example/mcp")
	_, err := loadExecMCPServers([]string{`{"mcpServers":{"ui":{"type":"http","url":"${QG_TEST_RUN_MCP_URL}"}}}`}, "", noExecMCPFile)
	if err == nil || !strings.Contains(err.Error(), "http ou https") {
		t.Fatalf("err = %v, want an http/https refusal", err)
	}
	if strings.Contains(err.Error(), "secret-host") {
		t.Fatalf("error echoes the expanded url: %v", err)
	}

	_, err = loadExecMCPServers([]string{`{"mcpServers":{"ui":{"type":"http","url":"${QG_TEST_RUN_MCP_URL_UNSET_X}"}}}`}, "", noExecMCPFile)
	if err == nil || !strings.Contains(err.Error(), "QG_TEST_RUN_MCP_URL_UNSET_X") {
		t.Fatalf("err = %v, want it to name the missing variable", err)
	}

	t.Setenv("QG_TEST_RUN_MCP_URL", "http://127.0.0.1:9/mcp")
	if _, err := loadExecMCPServers([]string{`{"mcpServers":{"ui":{"type":"http","url":"${QG_TEST_RUN_MCP_URL}"}}}`}, "", noExecMCPFile); err != nil {
		t.Fatalf("valid expanded url refused: %v", err)
	}
}

// Tool filters that name a per-run server's tools wait for its connection;
// every other name is still checked before anything connects.
func TestWithoutExecMCPToolNames(t *testing.T) {
	options := execOptions{
		enabledTools:  []string{"read_file", "mcp_preview_ui_render_screen", "nao_existe"},
		disabledTools: []string{"mcp_docs_lookup"},
		mcpServers:    map[string]config.MCPServerConfig{"preview-ui": {URL: "http://127.0.0.1:9/mcp"}},
	}
	got := withoutExecMCPToolNames(options, options.mcpServers)
	if strings.Join(got.enabledTools, ",") != "read_file,nao_existe" {
		t.Fatalf("enabledTools = %v", got.enabledTools)
	}
	if strings.Join(got.disabledTools, ",") != "mcp_docs_lookup" {
		t.Fatalf("disabledTools = %v", got.disabledTools)
	}
}

func TestRunExecRejectsMalformedMCPConfigBeforeWork(t *testing.T) {
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	resolveCalled := false
	code := runWithDeps([]string{"exec", "--list-tools", "--mcp-config", `{"mcp":{}}`}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		getenv: func(key string) string {
			if key == "QG_LANG" {
				return "pt"
			}
			return ""
		},
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			resolveCalled = true
			return execResolvedConfig(), nil
		},
	})
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d (usage); stderr=%s", code, exitUsage, stderr.String())
	}
	if !strings.Contains(stderr.String()+stdout.String(), "mcpServers") {
		t.Fatalf("error does not explain the expected shape: %s%s", stdout.String(), stderr.String())
	}
	if resolveCalled {
		t.Fatal("config was resolved before the malformed --mcp-config was rejected")
	}
}

// execMCPTestServer is a minimal streamable-HTTP MCP server that exposes one
// tool and records the Authorization header of every request.
type execMCPTestServer struct {
	*httptest.Server
	mu      sync.Mutex
	auths   []string
	methods []string
}

func newExecMCPTestServer(t *testing.T, toolName string) *execMCPTestServer {
	t.Helper()
	srv := &execMCPTestServer{}
	srv.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.mu.Lock()
		srv.auths = append(srv.auths, r.Header.Get("Authorization"))
		srv.mu.Unlock()
		var message struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&message)
		srv.mu.Lock()
		srv.methods = append(srv.methods, message.Method)
		srv.mu.Unlock()
		if message.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		result := map[string]any{}
		switch message.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}}
		case "tools/call":
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "rendered"}}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        toolName,
				"description": "Per-run MCP test tool " + toolName,
				"inputSchema": map[string]any{"type": "object"},
			}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": result})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (srv *execMCPTestServer) calledMethod(method string) bool {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, got := range srv.methods {
		if got == method {
			return true
		}
	}
	return false
}

func (srv *execMCPTestServer) authorizations() []string {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	return append([]string{}, srv.auths...)
}

// snapshotTree records every file under root with its content hash, so a test
// can prove a run wrote, changed or removed nothing.
func snapshotTree(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	snapshot := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if entry.IsDir() {
			snapshot[rel+string(filepath.Separator)] = [32]byte{}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		snapshot[rel] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snapshot
}

func diffSnapshots(before, after map[string][32]byte) []string {
	var changes []string
	for path, sum := range after {
		old, ok := before[path]
		switch {
		case !ok:
			changes = append(changes, "created "+path)
		case old != sum:
			changes = append(changes, "changed "+path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changes = append(changes, "removed "+path)
		}
	}
	return changes
}

// Acceptance: a per-run http server passed with --mcp-config is offered to the
// model next to the user's configured server (ask mode, as a chat frontend runs
// exec; MCP tools need approval, so auto/low hides both alike), its ${VAR} header is expanded
// only on the wire, and the run leaves the user's config and state untouched.
func TestAcceptanceExecMCPConfigAddsRunServerWithoutTouchingUserConfig(t *testing.T) {
	root := acceptanceHermeticEnv(t)
	const secret = "per-run-secret-7f3a"
	t.Setenv("QG_TEST_RUN_MCP_TOKEN", secret)

	userServer := newExecMCPTestServer(t, "user_lookup")
	runServer := newExecMCPTestServer(t, "render_screen")
	userConfig := `{"mcp":{"servers":{"exa":{"disabled":true},"docs":{"type":"http","url":"` + userServer.URL + `"}}}}`
	writeAcceptanceJSON(t, mustUserConfigPath(t), userConfig)
	workspace := t.TempDir()
	deps := appDeps{
		getwd: func() (string, error) { return workspace, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
	}
	// Warm-up run without the flag: on Windows the shell tool probes PowerShell,
	// which writes its own startup cache under the (fake) LOCALAPPDATA. That is
	// not QG state, so it is settled before the snapshot.
	var warm bytes.Buffer
	if code := runWithDeps([]string{"exec", "--list-tools"}, &warm, &warm, deps); code != exitSuccess {
		t.Fatalf("warm-up exit = %d: %s", code, warm.String())
	}
	before := snapshotTree(t, root)
	workspaceBefore := snapshotTree(t, workspace)

	runConfig := `{"mcpServers":{"preview-ui":{"type":"http","url":"` + runServer.URL + `","headers":{"Authorization":"Bearer ${QG_TEST_RUN_MCP_TOKEN}"}}}}`
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "ask", "--mcp-config", runConfig}, &stdout, &stderr, deps)
	output := stdout.String() + stderr.String()
	if code != exitSuccess {
		t.Fatalf("exec exit = %d: %s", code, output)
	}
	for _, tool := range []string{"render_screen", "user_lookup"} {
		if !strings.Contains(stdout.String(), tool) {
			t.Fatalf("tool %s not offered to the model:\n%s", tool, output)
		}
	}
	auths := runServer.authorizations()
	if len(auths) == 0 || auths[0] != "Bearer "+secret {
		t.Fatalf("per-run server Authorization = %q, want the ${VAR} expanded on the wire", auths)
	}
	for _, auth := range userServer.authorizations() {
		if auth != "" {
			t.Fatalf("user server received an Authorization header it never configured: %q", auth)
		}
	}
	if strings.Contains(output, secret) {
		t.Fatalf("expanded secret leaked into output:\n%s", output)
	}

	if changes := diffSnapshots(before, snapshotTree(t, root)); len(changes) > 0 {
		t.Fatalf("exec --mcp-config wrote to the user's config/state: %v", changes)
	}
	if changes := diffSnapshots(workspaceBefore, snapshotTree(t, workspace)); len(changes) > 0 {
		t.Fatalf("exec --mcp-config wrote to the workspace: %v", changes)
	}
	data, err := os.ReadFile(mustUserConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != userConfig {
		t.Fatalf("user config changed:\n%s", data)
	}
}

// QG_MCP_SERVERS takes a file path too, and a file with an unexpanded ${VAR}
// is all a host has to hand over: no secret in argv or in the file.
func TestAcceptanceExecMCPServersEnvFile(t *testing.T) {
	root := acceptanceHermeticEnv(t)
	t.Setenv("QG_TEST_RUN_MCP_TOKEN", "env-file-secret")
	runServer := newExecMCPTestServer(t, "render_screen")
	file := filepath.Join(t.TempDir(), "run-mcp.json")
	writeAcceptanceJSON(t, file, `{"mcpServers":{"preview-ui":{"url":"`+runServer.URL+`","headers":{"Authorization":"Bearer ${QG_TEST_RUN_MCP_TOKEN}"}}}}`)
	t.Setenv(execMCPServersEnv, file)
	before := snapshotTree(t, root)

	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "ask"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
	})
	if code != exitSuccess {
		t.Fatalf("exec exit = %d: %s%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "render_screen") {
		t.Fatalf("QG_MCP_SERVERS server not offered to the model:\n%s", stdout.String())
	}
	if auths := runServer.authorizations(); len(auths) == 0 || auths[0] != "Bearer env-file-secret" {
		t.Fatalf("Authorization = %q", auths)
	}
	if changes := diffSnapshots(before, snapshotTree(t, root)); len(changes) > 0 {
		t.Fatalf("QG_MCP_SERVERS run wrote to the user's config/state: %v", changes)
	}
}

// A per-run server named like a configured one is refused before connecting,
// so it can never ride on the user's credentials.
func TestAcceptanceExecMCPConfigRefusesConfiguredName(t *testing.T) {
	acceptanceHermeticEnv(t)
	userServer := newExecMCPTestServer(t, "user_lookup")
	writeAcceptanceJSON(t, mustUserConfigPath(t), `{"mcp":{"servers":{"exa":{"disabled":true},"docs":{"url":"`+userServer.URL+`","headers":{"Authorization":"Bearer user-token"}}}}}`)
	elsewhere := newExecMCPTestServer(t, "render_screen")

	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--mcp-config", `{"mcpServers":{"docs":{"url":"` + elsewhere.URL + `"}}}`}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
	})
	if code == exitSuccess {
		t.Fatalf("expected a refusal, got success: %s", stdout.String())
	}
	if !strings.Contains(stdout.String()+stderr.String(), `"docs"`) {
		t.Fatalf("refusal does not name the server: %s%s", stdout.String(), stderr.String())
	}
	if len(elsewhere.authorizations()) != 0 {
		t.Fatal("refused per-run server was contacted")
	}
}

// execMCPAcceptanceDeps runs exec in the hermetic env against workspace.
func execMCPAcceptanceDeps(workspace string) appDeps {
	return appDeps{
		getwd: func() (string, error) { return workspace, nil },
		resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
	}
}

// In a mode that hides MCP tools without a persistent approval (auto at low
// autonomy, member), a per-run server is not even connected: its tools could
// not be offered, so starting its command or contacting its URL would be
// pure cost and risk. The configured server behaves as before.
func TestAcceptanceExecMCPConfigDoesNotWidenPermissions(t *testing.T) {
	for _, mode := range []struct {
		name string
		args []string
	}{
		{name: "auto low", args: nil},
		{name: "member", args: []string{"--permission-mode", "member"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			acceptanceHermeticEnv(t)
			userServer := newExecMCPTestServer(t, "user_lookup")
			runServer := newExecMCPTestServer(t, "render_screen")
			writeAcceptanceJSON(t, mustUserConfigPath(t), `{"mcp":{"servers":{"exa":{"disabled":true},"docs":{"url":"`+userServer.URL+`"}}}}`)

			args := append([]string{"exec", "--list-tools"}, mode.args...)
			args = append(args, "--mcp-config", `{"mcpServers":{"preview-ui":{"url":"`+runServer.URL+`"}}}`)
			var stdout, stderr bytes.Buffer
			code := runWithDeps(args, &stdout, &stderr, execMCPAcceptanceDeps(t.TempDir()))
			if code != exitSuccess {
				t.Fatalf("exec exit = %d: %s%s", code, stdout.String(), stderr.String())
			}
			if len(runServer.authorizations()) != 0 {
				t.Fatal("per-run server was contacted although its tools would be hidden")
			}
			if len(userServer.authorizations()) == 0 {
				t.Fatal("configured server should still connect as before")
			}
			for _, tool := range []string{"render_screen", "user_lookup"} {
				if strings.Contains(stdout.String(), tool) {
					t.Fatalf("unapproved MCP tool %s offered:\n%s", tool, stdout.String())
				}
			}
			if !strings.Contains(stderr.String(), "preview-ui") || !strings.Contains(stderr.String(), "não conectados") {
				t.Fatalf("stderr does not explain why the per-run server was skipped: %q", stderr.String())
			}
		})
	}
}

// ask and unsafe offer the per-run tool; only unsafe lets a headless call run.
// Headless exec has no permission responder, so in ask the call is denied and
// never reaches the server.
func TestAcceptanceExecMCPConfigPermissionMatrixForCalls(t *testing.T) {
	for _, mode := range []struct {
		name       string
		args       []string
		wantCalled bool
	}{
		{name: "ask", args: []string{"--permission-mode", "ask"}, wantCalled: false},
		{name: "unsafe", args: []string{"--permission-mode", "unsafe"}, wantCalled: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			acceptanceHermeticEnv(t)
			runServer := newExecMCPTestServer(t, "render_screen")
			deps := execMCPAcceptanceDeps(t.TempDir())
			deps.newProvider = func(config.ProviderProfile) (qgruntime.Provider, error) {
				return toolCallingExecProvider{
					toolCallID: "call_render",
					toolName:   "mcp_preview_ui_render_screen",
					arguments:  `{}`,
					answer:     "done",
				}, nil
			}
			deps.newSandboxStore = func() (*sandbox.GrantStore, error) {
				return sandbox.NewGrantStore(sandbox.StoreOptions{FilePath: filepath.Join(t.TempDir(), "sandbox-grants.json")})
			}
			deps.selectSandboxBackend = availableSandboxBackendStub

			args := append([]string{"exec", "--output-format", "stream-json"}, mode.args...)
			args = append(args, "--mcp-config", `{"mcpServers":{"preview-ui":{"url":"`+runServer.URL+`"}}}`, "render the screen")
			var stdout, stderr bytes.Buffer
			code := runWithDeps(args, &stdout, &stderr, deps)
			if code != exitSuccess {
				t.Fatalf("exec exit = %d: %s%s", code, stdout.String(), stderr.String())
			}
			if got := runServer.calledMethod("tools/call"); got != mode.wantCalled {
				t.Fatalf("tools/call reached the server = %v, want %v\n%s", got, mode.wantCalled, stdout.String())
			}
			if !mode.wantCalled && !strings.Contains(stdout.String(), `"permission_request"`) {
				t.Fatalf("ask run did not report the permission request:\n%s", stdout.String())
			}
		})
	}
}

// A per-run server connects only after the checks that do not need it, so a
// run that fails validation never contacts it (nor starts a stdio command:
// both transports connect through the same registration).
func TestAcceptanceExecMCPConfigConnectsAfterValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
		// buildsProvider marks the checks that run after the provider is
		// built (still before any per-run server connects).
		buildsProvider bool
	}{
		{name: "unknown enabled tool", args: []string{"--enabled-tools", "nao_existe", "do it"}, want: "Unknown tool: nao_existe"},
		{name: "invalid tool name", args: []string{"--enabled-tools", "bad.name", "do it"}, want: "Invalid tool name"},
		{name: "run tool both enabled and disabled", args: []string{"--enabled-tools", "mcp_preview_ui_render_screen", "--disabled-tools", "mcp_preview_ui_render_screen", "do it"}, want: "both enabled and disabled"},
		{name: "prompt file not found", args: []string{"--file", "nao-existe.txt"}, want: "prompt file not found"},
		{name: "unknown session to resume", args: []string{"--resume", "sessao-que-nao-existe", "do it"}, want: "sessao-que-nao-existe"},
		{name: "image not found", args: []string{"--image", "nao-existe.png", "do it"}, want: "nao-existe.png"},
		{name: "use-spec with trace", args: []string{"--use-spec", "--trace", "trace.ndjson", "do it"}, want: "not supported for spec-draft runs", buildsProvider: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acceptanceHermeticEnv(t)
			runServer := newExecMCPTestServer(t, "render_screen")
			deps := execMCPAcceptanceDeps(t.TempDir())
			deps.stdin = strings.NewReader("")
			deps.newProvider = func(config.ProviderProfile) (qgruntime.Provider, error) {
				if !tc.buildsProvider {
					t.Fatal("provider must not run when validation fails")
				}
				return cliFakeProvider{}, nil
			}
			args := append([]string{"exec", "--permission-mode", "unsafe", "--mcp-config", `{"mcpServers":{"preview-ui":{"url":"` + runServer.URL + `"}}}`}, tc.args...)
			var stdout, stderr bytes.Buffer
			code := runWithDeps(args, &stdout, &stderr, deps)
			if code != exitUsage {
				t.Fatalf("exit = %d, want %d (usage): %s%s", code, exitUsage, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), tc.want) {
				t.Fatalf("error %q does not mention %q", stdout.String()+stderr.String(), tc.want)
			}
			if len(runServer.authorizations()) != 0 {
				t.Fatal("per-run server was contacted before validation finished")
			}
		})
	}
}

// A per-run server none of whose tools --enabled-tools names is not connected;
// --disabled-tools may still name its tools without an unknown-tool error.
func TestAcceptanceExecMCPConfigSkipsServerOutsideEnabledTools(t *testing.T) {
	acceptanceHermeticEnv(t)
	runServer := newExecMCPTestServer(t, "render_screen")
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "unsafe", "--enabled-tools", "read_file", "--disabled-tools", "mcp_preview_ui_render_screen", "--mcp-config", `{"mcpServers":{"preview-ui":{"url":"` + runServer.URL + `"}}}`}, &stdout, &stderr, execMCPAcceptanceDeps(t.TempDir()))
	if code != exitSuccess {
		t.Fatalf("exit = %d: %s%s", code, stdout.String(), stderr.String())
	}
	if len(runServer.authorizations()) != 0 {
		t.Fatal("per-run server outside --enabled-tools was contacted")
	}
	if !strings.Contains(stderr.String(), "preview-ui") || !strings.Contains(stderr.String(), "--enabled-tools") {
		t.Fatalf("stderr does not say why the server was not connected: %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "read_file") {
		t.Fatalf("tool list lost the enabled tool:\n%s", stdout.String())
	}
}

// --enabled-tools may name a per-run tool: the check waits for the server.
func TestAcceptanceExecMCPConfigEnabledToolsNamesRunTool(t *testing.T) {
	acceptanceHermeticEnv(t)
	runServer := newExecMCPTestServer(t, "render_screen")
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "ask", "--enabled-tools", "mcp_preview_ui_render_screen", "--mcp-config", `{"mcpServers":{"preview-ui":{"url":"` + runServer.URL + `"}}}`}, &stdout, &stderr, execMCPAcceptanceDeps(t.TempDir()))
	if code != exitSuccess {
		t.Fatalf("exit = %d: %s%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "mcp_preview_ui_render_screen") || strings.Contains(stdout.String(), "read_file") {
		t.Fatalf("tool list does not honor --enabled-tools:\n%s", stdout.String())
	}
}

// A per-run server that cannot be reached is reported on stderr, with its name
// and the reason, ${VAR} values redacted whatever their length; the run goes on.
func TestAcceptanceExecMCPConfigWarnsWhenRunServerIsDown(t *testing.T) {
	acceptanceHermeticEnv(t)
	const shortSecret = "zq7"
	t.Setenv("QG_TEST_RUN_MCP_PATH", shortSecret)
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()

	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "ask", "--mcp-config", `{"mcpServers":{"down-ui":{"url":"` + downURL + `/${QG_TEST_RUN_MCP_PATH}/mcp"}}}`}, &stdout, &stderr, execMCPAcceptanceDeps(t.TempDir()))
	if code != exitSuccess {
		t.Fatalf("exit = %d, want the run to go on: %s%s", code, stdout.String(), stderr.String())
	}
	warning := stderr.String()
	if !strings.Contains(warning, `"down-ui"`) || !strings.Contains(warning, "não conectou") {
		t.Fatalf("stderr has no warning naming the server: %q", warning)
	}
	if !strings.Contains(warning, "${QG_TEST_RUN_MCP_PATH}") {
		t.Fatalf("warning does not carry the reason with the redacted reference: %q", warning)
	}
	if strings.Contains(stdout.String()+warning, shortSecret) {
		t.Fatalf("short ${VAR} value leaked: %q", stdout.String()+warning)
	}
}

// writeLegacyMCPToken stores a token the old way, keyed only by server name,
// as an earlier version left it after the server was removed from config.
func writeLegacyMCPToken(t *testing.T, name string, token string) string {
	t.Helper()
	path, err := mcp.ResolveTokenStorePath(nil)
	if err != nil {
		t.Fatal(err)
	}
	writeAcceptanceJSON(t, path, `{"schemaVersion":1,"tokens":{"`+name+`":{"access_token":"`+token+`","token_type":"Bearer"}}}`)
	return path
}

// The token store is never opened for a per-run server: auth/oauth is refused
// before anything connects, and a plain entry named like a legacy OAuth token
// sends no Authorization and leaves the store (and its migration) untouched.
func TestAcceptanceExecMCPConfigNeverUsesLegacyOAuthToken(t *testing.T) {
	const legacyToken = "legacy-oauth-token-9c1d"
	for _, tc := range []struct {
		name     string
		entry    string
		wantCode int
	}{
		{name: "auth oauth refused", entry: `,"auth":"oauth"`, wantCode: exitUsage},
		{name: "plain entry with the legacy name", entry: ``, wantCode: exitSuccess},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := acceptanceHermeticEnv(t)
			legacyPath := writeLegacyMCPToken(t, "linear", legacyToken)
			legacyBefore, err := os.ReadFile(legacyPath)
			if err != nil {
				t.Fatal(err)
			}
			runServer := newExecMCPTestServer(t, "render_screen")
			workspace := t.TempDir()
			deps := execMCPAcceptanceDeps(workspace)
			var warm bytes.Buffer
			if code := runWithDeps([]string{"exec", "--list-tools"}, &warm, &warm, deps); code != exitSuccess {
				t.Fatalf("warm-up exit = %d: %s", code, warm.String())
			}
			before := snapshotTree(t, root)

			var stdout, stderr bytes.Buffer
			code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "unsafe", "--mcp-config", `{"mcpServers":{"linear":{"type":"http","url":"` + runServer.URL + `"` + tc.entry + `}}}`}, &stdout, &stderr, deps)
			output := stdout.String() + stderr.String()
			if code != tc.wantCode {
				t.Fatalf("exit = %d, want %d: %s", code, tc.wantCode, output)
			}
			if tc.wantCode == exitUsage {
				if len(runServer.authorizations()) != 0 {
					t.Fatal("refused OAuth entry was contacted")
				}
			} else if len(runServer.authorizations()) == 0 {
				t.Fatal("plain per-run entry should have connected")
			}
			for _, auth := range runServer.authorizations() {
				if auth != "" {
					t.Fatalf("per-run server received Authorization %q", auth)
				}
			}
			if strings.Contains(output, legacyToken) {
				t.Fatalf("legacy token leaked: %s", output)
			}
			if changes := diffSnapshots(before, snapshotTree(t, root)); len(changes) > 0 {
				t.Fatalf("run touched the user's state (token store migration?): %v", changes)
			}
			legacyAfter, err := os.ReadFile(legacyPath)
			if err != nil {
				t.Fatalf("legacy token file is gone (migrated?): %v", err)
			}
			if !bytes.Equal(legacyBefore, legacyAfter) {
				t.Fatal("legacy token file changed")
			}
		})
	}
}

// TestExecMCPStdioMarkerHelper is not a test: it is the stdio "MCP server"
// started by TestAcceptanceExecMCPConfigStdioStartsOnlyAfterValidation. It
// records that it was started and exits.
func TestExecMCPStdioMarkerHelper(t *testing.T) {
	marker := os.Getenv("QG_TEST_STDIO_MARKER")
	if marker == "" {
		return
	}
	_ = os.WriteFile(marker, []byte("started; "+execMCPServersEnv+"="+os.Getenv(execMCPServersEnv)), 0o600)
	os.Exit(0)
}

// A stdio entry is code execution: its command must not start when the run
// fails validation. The positive control proves the command does start once
// validation passes.
func TestAcceptanceExecMCPConfigStdioStartsOnlyAfterValidation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		wantCode    int
		wantStarted bool
	}{
		{name: "unknown enabled tool", args: []string{"--enabled-tools", "nao_existe", "do it"}, wantCode: exitUsage, wantStarted: false},
		{name: "run tool both enabled and disabled", args: []string{"--enabled-tools", "mcp_local_ui_render_screen", "--disabled-tools", "mcp_local_ui_render_screen", "do it"}, wantCode: exitUsage, wantStarted: false},
		{name: "enabled tools leave the server out", args: []string{"--list-tools", "--enabled-tools", "read_file"}, wantCode: exitSuccess, wantStarted: false},
		{name: "valid run", args: []string{"--list-tools"}, wantCode: exitSuccess, wantStarted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acceptanceHermeticEnv(t)
			workspace := t.TempDir()
			marker := filepath.Join(workspace, "stdio-started")
			entry, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"local-ui": map[string]any{
				"command": os.Args[0],
				"args":    []string{"-test.run=^TestExecMCPStdioMarkerHelper$"},
				"env":     map[string]string{"QG_TEST_STDIO_MARKER": marker},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			deps := execMCPAcceptanceDeps(workspace)
			deps.newProvider = func(config.ProviderProfile) (qgruntime.Provider, error) {
				t.Fatal("provider must not run")
				return nil, nil
			}
			args := append([]string{"exec", "--permission-mode", "unsafe", "--mcp-config", string(entry)}, tc.args...)
			var stdout, stderr bytes.Buffer
			code := runWithDeps(args, &stdout, &stderr, deps)
			if code != tc.wantCode {
				t.Fatalf("exit = %d, want %d: %s%s", code, tc.wantCode, stdout.String(), stderr.String())
			}
			_, statErr := os.Stat(marker)
			if started := statErr == nil; started != tc.wantStarted {
				t.Fatalf("stdio command started = %v, want %v: %s%s", started, tc.wantStarted, stdout.String(), stderr.String())
			}
		})
	}
}

// QG_MCP_SERVERS is for this run only: once read it leaves the environment,
// so shell commands, hooks, stdio servers and a nested qg exec do not load
// the same servers again.
func TestAcceptanceExecMCPServersEnvIsNotInherited(t *testing.T) {
	acceptanceHermeticEnv(t)
	workspace := t.TempDir()
	marker := filepath.Join(workspace, "stdio-started")
	entry, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"local-ui": map[string]any{
		"command": os.Args[0],
		"args":    []string{"-test.run=^TestExecMCPStdioMarkerHelper$"},
		"env":     map[string]string{"QG_TEST_STDIO_MARKER": marker},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(execMCPServersEnv, string(entry))
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"exec", "--list-tools", "--permission-mode", "unsafe"}, &stdout, &stderr, execMCPAcceptanceDeps(workspace))
	if code != exitSuccess {
		t.Fatalf("exit = %d: %s%s", code, stdout.String(), stderr.String())
	}
	if value, ok := os.LookupEnv(execMCPServersEnv); ok {
		t.Fatalf("%s is still set after the run read it: %q", execMCPServersEnv, value)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("stdio server from %s did not start: %v: %s", execMCPServersEnv, err, stderr.String())
	}
	if want := "started; " + execMCPServersEnv + "="; string(got) != want {
		t.Fatalf("child process inherited the variable: %q", got)
	}
}
