package userdirs_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/background"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/cron"
	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mcp"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

type pathMatrixResult struct {
	Value any    `json:"value"`
	Error string `json:"error,omitempty"`
}

type pathMatrixFixture struct {
	root          string
	cwd           string
	subprocessCwd string
	home          string
	profile       string
	appData       string
	localAppData  string
	xdgConfig     string
	xdgData       string
	xdgState      string
}

func newPathMatrixFixture(t *testing.T) pathMatrixFixture {
	t.Helper()
	root := t.TempDir()
	cwd := filepath.Join(root, "cwd")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := pathMatrixFixture{
		root:         root,
		cwd:          cwd,
		home:         filepath.Join(root, "home"),
		profile:      filepath.Join(root, "profile"),
		appData:      filepath.Join(root, "appdata"),
		localAppData: filepath.Join(root, "localappdata"),
		xdgConfig:    filepath.Join(root, "xdg-config"),
		xdgData:      filepath.Join(root, "xdg-data"),
		xdgState:     filepath.Join(root, "xdg-state"),
	}
	for _, dir := range []string{
		filepath.Join(fixture.home, ".agents", "skills"),
		filepath.Join(fixture.profile, ".agents", "skills"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return fixture
}

func (fixture pathMatrixFixture) cases() map[string]map[string]string {
	return map[string]map[string]string{
		"empty": {},
		"homeEmpty": {
			"HOME": "",
		},
		"xdgAbsolute": {
			"HOME":            fixture.home,
			"XDG_CONFIG_HOME": fixture.xdgConfig,
			"XDG_DATA_HOME":   fixture.xdgData,
			"XDG_STATE_HOME":  fixture.xdgState,
		},
		"xdgAbsoluteNoHome": {
			"XDG_CONFIG_HOME": fixture.xdgConfig,
			"XDG_DATA_HOME":   fixture.xdgData,
			"XDG_STATE_HOME":  fixture.xdgState,
		},
		"xdgRelative": {
			"HOME":            fixture.home,
			"XDG_CONFIG_HOME": "relative-config",
			"XDG_DATA_HOME":   "relative-data",
			"XDG_STATE_HOME":  "relative-state",
		},
		"windowsVars": {
			"HOME":         "",
			"USERPROFILE":  fixture.profile,
			"AppData":      fixture.appData,
			"LOCALAPPDATA": fixture.localAppData,
		},
		"overridesAbsolute": {
			"HOME":                       fixture.home,
			"XDG_CONFIG_HOME":            fixture.xdgConfig,
			"XDG_DATA_HOME":              fixture.xdgData,
			"XDG_STATE_HOME":             fixture.xdgState,
			"QG_SKILLS_DIR":              filepath.Join(fixture.root, "custom-skills"),
			"QG_MCP_PERMISSIONS_PATH":    filepath.Join(fixture.root, "custom-mcp.json"),
			"QG_MCP_OAUTH_TOKENS_PATH":   filepath.Join(fixture.root, "custom-mcp-oauth.json"),
			"QG_OAUTH_TOKENS_PATH":       filepath.Join(fixture.root, "custom-oauth.json"),
			"QG_OAUTH_KEYRING_LOCK_PATH": filepath.Join(fixture.root, "custom-keyring.lock"),
			"QG_SANDBOX_GRANTS_PATH":     filepath.Join(fixture.root, "custom-grants.json"),
		},
		"overridesRelative": {
			"HOME":                       fixture.home,
			"QG_SKILLS_DIR":              "relative-skills",
			"QG_MCP_PERMISSIONS_PATH":    "relative-mcp.json",
			"QG_MCP_OAUTH_TOKENS_PATH":   "relative-mcp-oauth.json",
			"QG_OAUTH_TOKENS_PATH":       "relative-oauth.json",
			"QG_OAUTH_KEYRING_LOCK_PATH": "relative-keyring.lock",
			"QG_SANDBOX_GRANTS_PATH":     "relative-grants.json",
		},
	}
}

func TestUserdirsHelperProcess(t *testing.T) {
	if os.Getenv("QG_USERDIRS_MATRIX_HELPER") != "1" {
		return
	}
	env := environmentMap(os.Environ())
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("fatal: " + err.Error())
		os.Exit(2)
	}
	results := map[string]pathMatrixResult{
		"cwd": {Value: cwd},
	}
	for _, resolver := range []string{
		"sessions",
		"cron",
		"background",
		"skills",
		"skillsAgents",
		"hooks",
		"mcpPermissions",
		"mcpOAuthTokens",
		"mcpApprovals",
		"oauthStore",
		"oauthKeyring",
		"plugins",
		"sandboxGrants",
		"worktrees",
		"config",
	} {
		results[resolver] = resolvePathMatrixValue(resolver, env, cwd)
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func resolvePathMatrixValue(resolver string, env map[string]string, cwd string) pathMatrixResult {
	var value any
	var resolveErr error
	switch resolver {
	case "sessions":
		value = sessions.DefaultRoot(env)
	case "cron":
		value = cron.DefaultRoot(env)
	case "background":
		value = background.DefaultRoot(env)
	case "skills":
		value = skills.DefaultDir(env)
	case "skillsAgents":
		value = skills.AgentsDir(env)
	case "hooks":
		value, resolveErr = hooks.ResolvePaths(hooks.ResolvePathOptions{Cwd: cwd, Env: env})
	case "mcpPermissions":
		value, resolveErr = mcp.ResolvePermissionPath(env)
	case "mcpOAuthTokens":
		value, resolveErr = mcp.ResolveTokenStorePath(env)
	case "mcpApprovals":
		value, resolveErr = openApprovalsPathForMatrix(cwd)
	case "oauthStore":
		value, resolveErr = oauth.ResolveStorePath(env)
	case "oauthKeyring":
		value, resolveErr = oauth.ResolveKeyringLockPath(env)
	case "plugins":
		value, resolveErr = plugins.ResolveRoots(plugins.ResolveRootOptions{Cwd: cwd, Env: env})
	case "sandboxGrants":
		value, resolveErr = sandbox.ResolveGrantPath(env)
	case "worktrees":
		value, resolveErr = worktrees.DefaultBaseDir(env)
	case "config":
		value, resolveErr = config.UserConfigDir()
	default:
		return pathMatrixResult{Error: "unknown resolver " + resolver}
	}
	result := pathMatrixResult{Value: value}
	if resolveErr != nil {
		result.Error = resolveErr.Error()
	}
	return result
}

func openApprovalsPathForMatrix(cwd string) (string, error) {
	root := os.Getenv("QG_USERDIRS_MATRIX_ROOT")
	if root == "" {
		root = filepath.Dir(cwd)
	}
	nonce := os.Getenv("QG_USERDIRS_MATRIX_NONCE")
	if nonce == "" {
		nonce = fmt.Sprintf("pid-%d", os.Getpid())
	}
	store, err := mcp.OpenProjectApprovals()
	if err != nil {
		return "", err
	}
	approval := mcp.ProjectApproval{
		ProjectRoot: filepath.Join(cwd, "matrix-project"),
		ServerName:  "matrix-server",
		Identity:    "matrix-identity-" + nonce,
	}
	if err := store.Approve(approval); err != nil {
		return "", err
	}
	written, err := findMatrixApprovalsFile(root, approval.Identity)
	if err != nil {
		return "", err
	}
	return matrixPathRelativeToCwd(cwd, written), nil
}

func matrixPathRelativeToCwd(cwd string, path string) string {
	canonicalCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		canonicalCwd = cwd
	}
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		canonicalPath = path
	}
	relative, err := filepath.Rel(canonicalCwd, canonicalPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return relative
}

func findMatrixApprovalsFile(root string, marker string) (string, error) {
	var matches []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != "mcp_approvals.json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(marker)) {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("find written mcp approvals file: got %d matches", len(matches))
	}
	return matches[0], nil
}

func cleanMatrixApprovalsFiles(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && entry.Name() == "mcp_approvals.json" {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("clean matrix approvals files: %v", err)
	}
}

func environmentMap(environ []string) map[string]string {
	env := map[string]string{}
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			env[key] = value
		}
	}
	return env
}

func runPathMatrixResolvers(t *testing.T, fixture pathMatrixFixture, caseName string, env map[string]string) map[string]pathMatrixResult {
	t.Helper()
	cleanMatrixApprovalsFiles(t, fixture.root)
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	cmd := exec.Command(executable, "-test.run=^TestUserdirsHelperProcess$")
	cmd.Dir = fixture.cwd
	cmd.Env = []string{
		"QG_USERDIRS_MATRIX_HELPER=1",
		"QG_USERDIRS_MATRIX_ROOT=" + fixture.root,
		"QG_USERDIRS_MATRIX_NONCE=" + caseName,
	}
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("matrix helper failed: %v\n%s", err, output)
	}
	var results map[string]pathMatrixResult
	if err := json.Unmarshal(bytes.TrimSpace(output), &results); err != nil {
		t.Fatalf("decode matrix helper output %q: %v", output, err)
	}
	return results
}

func runPathMatrix(t *testing.T, fixture pathMatrixFixture) map[string]map[string]pathMatrixResult {
	t.Helper()
	results := map[string]map[string]pathMatrixResult{}
	for caseName, env := range fixture.cases() {
		results[caseName] = runPathMatrixResolvers(t, fixture, caseName, env)
	}
	return results
}

func normalizedJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal expected: %v", err)
	}
	var normalized any
	if err := json.Unmarshal(raw, &normalized); err != nil {
		t.Fatalf("normalize expected: %v", err)
	}
	return normalized
}

func assertPathMatrix(t *testing.T, results map[string]map[string]pathMatrixResult, resolver string, expectations map[string]pathMatrixResult) {
	t.Helper()
	for caseName := range results {
		t.Run(caseName, func(t *testing.T) {
			want, ok := expectations[caseName]
			if !ok {
				t.Fatalf("missing expectation for %s", caseName)
			}
			got, ok := results[caseName][resolver]
			if !ok {
				t.Fatalf("missing resolver result for %s %s", resolver, caseName)
			}
			if !reflect.DeepEqual(normalizedJSON(t, got), normalizedJSON(t, want)) {
				t.Fatalf("%s %s:\n got %#v\nwant %#v", resolver, caseName, got, want)
			}
		})
	}
}

func pathResult(value string) pathMatrixResult {
	return pathMatrixResult{Value: value}
}

func errorResult(message string) pathMatrixResult {
	return pathMatrixResult{Value: "", Error: message}
}

func nullErrorResult(message string) pathMatrixResult {
	return pathMatrixResult{Value: nil, Error: message}
}

func homeUndefinedError() string {
	if runtime.GOOS == "windows" {
		return "%userprofile% is not defined"
	}
	return "$HOME is not defined"
}

func resolveHomeError(prefix string) string {
	return prefix + homeUndefinedError()
}

func configHomeUndefinedError() string {
	if runtime.GOOS == "windows" {
		return "%AppData% is not defined"
	}
	return "neither $XDG_CONFIG_HOME nor $HOME are defined"
}

func canonicalHomeForMatrix(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

func matrixSubprocessCwd(t *testing.T, results map[string]map[string]pathMatrixResult) string {
	t.Helper()
	result, ok := results["empty"]["cwd"]
	if !ok {
		t.Fatalf("missing subprocess cwd result")
	}
	cwd, ok := result.Value.(string)
	if !ok || cwd == "" {
		t.Fatalf("invalid subprocess cwd result: %#v", result.Value)
	}
	return cwd
}

func TestPathMatrix(t *testing.T) {
	fixture := newPathMatrixFixture(t)
	results := runPathMatrix(t, fixture)
	fixture.subprocessCwd = matrixSubprocessCwd(t, results)
	t.Run("dataStores", func(t *testing.T) { assertDataStorePathMatrix(t, fixture, results) })
	t.Run("skills", func(t *testing.T) { assertSkillsPathMatrix(t, fixture, results) })
	t.Run("skillsAgents", func(t *testing.T) { assertSkillsAgentsPathMatrix(t, fixture, results) })
	t.Run("mcpPermissions", func(t *testing.T) { assertMCPPermissionsPathMatrix(t, fixture, results) })
	t.Run("mcpOAuthTokens", func(t *testing.T) { assertMCPOAuthTokensPathMatrix(t, fixture, results) })
	t.Run("oauthStore", func(t *testing.T) { assertOAuthStorePathMatrix(t, fixture, results) })
	t.Run("sandboxGrants", func(t *testing.T) { assertSandboxGrantsPathMatrix(t, fixture, results) })
	t.Run("plugins", func(t *testing.T) { assertPluginsPathMatrix(t, fixture, results) })
	t.Run("hooks", func(t *testing.T) { assertHooksPathMatrix(t, fixture, results) })
	t.Run("worktrees", func(t *testing.T) { assertWorktreesPathMatrix(t, fixture, results) })
	t.Run("mcpApprovals", func(t *testing.T) { assertMCPApprovalsPathMatrix(t, fixture, results) })
	t.Run("oauthKeyring", func(t *testing.T) { assertOAuthKeyringPathMatrix(t, fixture, results) })
	t.Run("config", func(t *testing.T) { assertConfigPathMatrix(t, fixture, results) })
}

func dataHomeMatrixExpectations(fixture pathMatrixFixture, suffix string, emptyWhenNoHome bool) map[string]pathMatrixResult {
	xdgAbs := pathResult(filepath.Join(fixture.xdgData, "qg", suffix))
	xdgRel := pathResult(filepath.Join("relative-data", "qg", suffix))
	unresolved := pathResult(filepath.Join(".local", "share", "qg", suffix))
	if emptyWhenNoHome {
		unresolved = pathResult("")
	}
	windowsVars := unresolved
	if runtime.GOOS == "windows" {
		windowsVars = pathResult(filepath.Join(fixture.profile, ".local", "share", "qg", suffix))
	}
	return map[string]pathMatrixResult{
		"empty":             unresolved,
		"homeEmpty":         unresolved,
		"xdgAbsolute":       xdgAbs,
		"xdgAbsoluteNoHome": xdgAbs,
		"xdgRelative":       xdgRel,
		"windowsVars":       windowsVars,
		"overridesAbsolute": xdgAbs,
		"overridesRelative": pathResult(filepath.Join(fixture.home, ".local", "share", "qg", suffix)),
	}
}

func assertDataStorePathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	for _, item := range []struct {
		resolver string
		suffix   string
	}{
		{"sessions", "sessions"},
		{"cron", "cron"},
		{"background", "background"},
	} {
		t.Run(item.resolver, func(t *testing.T) {
			assertPathMatrix(t, results, item.resolver, dataHomeMatrixExpectations(fixture, item.suffix, false))
		})
	}
}

func assertSkillsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := dataHomeMatrixExpectations(fixture, "skills", true)
	expectations["overridesAbsolute"] = pathResult(filepath.Join(fixture.root, "custom-skills"))
	expectations["overridesRelative"] = pathResult("relative-skills")
	assertPathMatrix(t, results, "skills", expectations)
}

func assertSkillsAgentsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	homeAgents := pathResult(filepath.Join(fixture.home, ".agents", "skills"))
	profileAgents := pathResult(filepath.Join(fixture.profile, ".agents", "skills"))
	expectations := map[string]pathMatrixResult{
		"empty":             pathResult(""),
		"homeEmpty":         pathResult(""),
		"xdgAbsolute":       homeAgents,
		"xdgAbsoluteNoHome": pathResult(""),
		"xdgRelative":       homeAgents,
		"windowsVars":       profileAgents,
		"overridesAbsolute": homeAgents,
		"overridesRelative": homeAgents,
	}
	assertPathMatrix(t, results, "skillsAgents", expectations)
}

func manualConfigMatrixExpectations(fixture pathMatrixFixture, fileParts []string, errorPrefix string) map[string]pathMatrixResult {
	configPath := func(base string) string {
		parts := append([]string{base, "qg"}, fileParts...)
		return filepath.Join(parts...)
	}
	homeConfig := configPath(filepath.Join(fixture.home, ".config"))
	profileConfig := configPath(filepath.Join(fixture.profile, ".config"))
	return map[string]pathMatrixResult{
		"empty":             errorResult(resolveHomeError(errorPrefix)),
		"homeEmpty":         errorResult(resolveHomeError(errorPrefix)),
		"xdgAbsolute":       pathResult(configPath(fixture.xdgConfig)),
		"xdgAbsoluteNoHome": pathResult(configPath(fixture.xdgConfig)),
		"xdgRelative":       pathResult(configPath(filepath.Join(fixture.subprocessCwd, "relative-config"))),
		"windowsVars":       pathResult(profileConfig),
		"overridesAbsolute": pathResult(configPath(fixture.xdgConfig)),
		"overridesRelative": pathResult(homeConfig),
	}
}

func assertMCPPermissionsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := manualConfigMatrixExpectations(fixture, []string{"mcp-permissions.json"}, "resolve user home: ")
	expectations["overridesAbsolute"] = pathResult(filepath.Join(fixture.root, "custom-mcp.json"))
	expectations["overridesRelative"] = pathResult(filepath.Join(fixture.subprocessCwd, "relative-mcp.json"))
	assertPathMatrix(t, results, "mcpPermissions", expectations)
}

func assertMCPOAuthTokensPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := manualConfigMatrixExpectations(fixture, []string{"mcp-oauth-tokens.json"}, "resolve user home: ")
	expectations["overridesAbsolute"] = pathResult(filepath.Join(fixture.root, "custom-mcp-oauth.json"))
	expectations["overridesRelative"] = pathResult(filepath.Join(fixture.subprocessCwd, "relative-mcp-oauth.json"))
	assertPathMatrix(t, results, "mcpOAuthTokens", expectations)
}

func assertOAuthStorePathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := manualConfigMatrixExpectations(fixture, []string{"oauth-tokens.json"}, "oauth: resolve user home: ")
	expectations["overridesAbsolute"] = pathResult(filepath.Join(fixture.root, "custom-oauth.json"))
	expectations["overridesRelative"] = pathResult(filepath.Join(fixture.subprocessCwd, "relative-oauth.json"))
	assertPathMatrix(t, results, "oauthStore", expectations)
}

func assertSandboxGrantsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := manualConfigMatrixExpectations(fixture, []string{"sandbox-grants.json"}, "resolve user home: ")
	expectations["overridesAbsolute"] = pathResult(filepath.Join(fixture.root, "custom-grants.json"))
	expectations["overridesRelative"] = pathResult(filepath.Join(fixture.subprocessCwd, "relative-grants.json"))
	assertPathMatrix(t, results, "sandboxGrants", expectations)
}

func assertPluginsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	roots := func(configBase string) []plugins.Root {
		return []plugins.Root{
			{Source: plugins.SourceUser, Path: filepath.Join(configBase, "qg", "plugins")},
			{Source: plugins.SourceProject, Path: filepath.Join(fixture.subprocessCwd, ".qg", "plugins")},
		}
	}
	errorValue := nullErrorResult(resolveHomeError("resolve user home: "))
	expectations := map[string]pathMatrixResult{
		"empty":             errorValue,
		"homeEmpty":         errorValue,
		"xdgAbsolute":       {Value: roots(fixture.xdgConfig)},
		"xdgAbsoluteNoHome": {Value: roots(fixture.xdgConfig)},
		"xdgRelative":       {Value: roots(filepath.Join(fixture.subprocessCwd, "relative-config"))},
		"windowsVars":       {Value: roots(filepath.Join(fixture.profile, ".config"))},
		"overridesAbsolute": {Value: roots(fixture.xdgConfig)},
		"overridesRelative": {Value: roots(filepath.Join(fixture.home, ".config"))},
	}
	assertPathMatrix(t, results, "plugins", expectations)
}

func assertHooksPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	paths := func(configBase, dataBase string) hooks.Paths {
		return hooks.Paths{
			UserConfigPath:    filepath.Join(configBase, "qg", "hooks.json"),
			ProjectConfigPath: filepath.Join(fixture.subprocessCwd, ".qg", "hooks.json"),
			AuditPath:         filepath.Join(dataBase, "qg", "hooks", "audit.jsonl"),
		}
	}
	errorValue := pathMatrixResult{Value: hooks.Paths{}, Error: resolveHomeError("resolve user home: ")}
	expectations := map[string]pathMatrixResult{
		"empty":             errorValue,
		"homeEmpty":         errorValue,
		"xdgAbsolute":       {Value: paths(fixture.xdgConfig, fixture.xdgData)},
		"xdgAbsoluteNoHome": errorValue,
		"xdgRelative":       {Value: paths(filepath.Join(fixture.subprocessCwd, "relative-config"), filepath.Join(fixture.subprocessCwd, "relative-data"))},
		"windowsVars":       {Value: paths(filepath.Join(fixture.profile, ".config"), filepath.Join(fixture.profile, ".local", "share"))},
		"overridesAbsolute": {Value: paths(fixture.xdgConfig, fixture.xdgData)},
		"overridesRelative": {Value: paths(filepath.Join(fixture.home, ".config"), filepath.Join(fixture.home, ".local", "share"))},
	}
	assertPathMatrix(t, results, "hooks", expectations)
}

func assertWorktreesPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	base := func(root string) string { return filepath.Join(root, "qg", "worktrees") }
	errorValue := errorResult(resolveHomeError("resolve user home: "))
	windowsVars := pathResult(base(filepath.Join(fixture.profile, ".local", "state")))
	if runtime.GOOS == "windows" {
		windowsVars = pathResult(base(fixture.localAppData))
	}
	expectations := map[string]pathMatrixResult{
		"empty":             errorValue,
		"homeEmpty":         errorValue,
		"xdgAbsolute":       pathResult(base(fixture.xdgState)),
		"xdgAbsoluteNoHome": pathResult(base(fixture.xdgState)),
		"xdgRelative":       pathResult(base("relative-state")),
		"windowsVars":       windowsVars,
		"overridesAbsolute": pathResult(base(fixture.xdgState)),
		"overridesRelative": pathResult(base(filepath.Join(fixture.home, ".local", "state"))),
	}
	assertPathMatrix(t, results, "worktrees", expectations)
}

func assertMCPApprovalsPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	base := func(root string) string { return filepath.Join(root, "qg", "mcp_approvals.json") }
	errorValue := errorResult("resolve user state directory: set XDG_STATE_HOME or HOME")
	windowsVars := errorValue
	xdgState := pathResult(base(fixture.xdgState))
	xdgRelative := pathResult(base("relative-state"))
	homeState := pathResult(base(filepath.Join(fixture.home, ".local", "state")))
	if runtime.GOOS == "windows" {
		errorValue = errorResult("resolve user state directory: set LOCALAPPDATA or USERPROFILE")
		windowsVars = pathResult(base(fixture.localAppData))
		xdgState = errorValue
		xdgRelative = errorValue
		homeState = errorValue
	}
	expectations := map[string]pathMatrixResult{
		"empty":             errorValue,
		"homeEmpty":         errorValue,
		"xdgAbsolute":       xdgState,
		"xdgAbsoluteNoHome": xdgState,
		"xdgRelative":       xdgRelative,
		"windowsVars":       windowsVars,
		"overridesAbsolute": xdgState,
		"overridesRelative": homeState,
	}
	assertPathMatrix(t, results, "mcpApprovals", expectations)
}

func assertOAuthKeyringPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	homeLock := pathResult(filepath.Join(canonicalHomeForMatrix(fixture.home), ".qg", "oauth-keyring.lockfile"))
	errorValue := errorResult("oauth: resolve user home for keyring lock: " + homeUndefinedError())
	xdgLock := homeLock
	windowsVars := errorValue
	if runtime.GOOS == "windows" {
		xdgLock = errorValue
		windowsVars = pathResult(filepath.Join(canonicalHomeForMatrix(fixture.profile), ".qg", "oauth-keyring.lockfile"))
	}
	expectations := map[string]pathMatrixResult{
		"empty":             errorValue,
		"homeEmpty":         errorValue,
		"xdgAbsolute":       xdgLock,
		"xdgAbsoluteNoHome": errorValue,
		"xdgRelative":       xdgLock,
		"windowsVars":       windowsVars,
		"overridesAbsolute": pathResult(filepath.Join(fixture.root, "custom-keyring.lock")),
		"overridesRelative": pathResult(filepath.Join(fixture.subprocessCwd, "relative-keyring.lock")),
	}
	assertPathMatrix(t, results, "oauthKeyring", expectations)
}

func assertConfigPathMatrix(t *testing.T, fixture pathMatrixFixture, results map[string]map[string]pathMatrixResult) {
	expectations := map[string]pathMatrixResult{}
	undefinedError := configHomeUndefinedError()
	if runtime.GOOS == "darwin" {
		undefinedError = "resolve home directory: $HOME is not defined"
	}
	errorValue := errorResult(undefinedError)
	xdgAbs := pathResult(fixture.xdgConfig)
	xdgRel := errorResult("path in $XDG_CONFIG_HOME is relative")
	windowsVars := errorValue
	var homeBased pathMatrixResult
	switch runtime.GOOS {
	case "windows":
		xdgAbs = errorValue
		xdgRel = errorValue
		windowsVars = pathResult(fixture.appData)
		homeBased = errorValue
	case "darwin":
		xdgRel = pathResult("relative-config")
		homeBased = pathResult(filepath.Join(fixture.home, ".config"))
	default:
		homeBased = pathResult(filepath.Join(fixture.home, ".config"))
	}
	expectations["empty"] = errorValue
	expectations["homeEmpty"] = errorValue
	expectations["xdgAbsolute"] = xdgAbs
	expectations["xdgAbsoluteNoHome"] = xdgAbs
	expectations["xdgRelative"] = xdgRel
	expectations["windowsVars"] = windowsVars
	expectations["overridesAbsolute"] = xdgAbs
	expectations["overridesRelative"] = homeBased
	assertPathMatrix(t, results, "config", expectations)
}
