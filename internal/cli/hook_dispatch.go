package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/hooks"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

type trustSkip struct {
	excludedProjectConfig bool
	trustCheckErrored     bool
}

func resolveTrust(trustRoot string) (excludeProject bool, trustCheckErrored bool) {
	if trustRoot == "" {
		return true, false
	}
	trusted, err := workspacetrust.IsTrusted(trustRoot)
	if err != nil {
		return true, true
	}
	return !trusted, false
}

func newHookDispatcher(workspaceRoot string, trustRoot string, runners ...*execution.Runner) (*hooks.Dispatcher, trustSkip) {
	return newHookDispatcherWithExtra(workspaceRoot, nil, trustRoot, runners...)
}

func newHookDispatcherWithExtra(workspaceRoot string, extra []hooks.Definition, trustRoot string, runners ...*execution.Runner) (*hooks.Dispatcher, trustSkip) {
	excludeProject, trustCheckErrored := resolveTrust(trustRoot)
	skip := trustSkip{
		excludedProjectConfig: excludeProject && projectHooksFileExists(workspaceRoot),
		trustCheckErrored:     trustCheckErrored,
	}

	loaded, err := hooks.LoadConfig(hooks.LoadOptions{Cwd: workspaceRoot, ExcludeProject: excludeProject})
	if err != nil {
		return nil, skip
	}
	var audit *hooks.AuditStore
	if store, err := hooks.NewAuditStore(hooks.AuditStoreOptions{}); err == nil {
		audit = store
	}
	config := loaded.Config
	if len(extra) > 0 {
		merged := append([]hooks.Definition{}, config.Hooks...)
		existing := make(map[string]bool, len(merged))
		for _, hook := range merged {
			existing[hook.ID] = true
		}
		for _, hook := range extra {
			if existing[hook.ID] {
				continue
			}
			merged = append(merged, hook)
		}
		config.Hooks = merged
	}
	var runner *execution.Runner
	if len(runners) > 0 {
		runner = runners[0]
	}
	return hooks.NewDispatcher(hooks.DispatcherOptions{
		Config:    config,
		Audit:     audit,
		Cwd:       workspaceRoot,
		Execution: runner,
	}), skip
}

func projectHooksFileExists(workspaceRoot string) bool {
	if workspaceRoot == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(workspaceRoot, ".qg", "hooks.json"))
	return err == nil && !info.IsDir()
}

func emitTrustNotice(stderr io.Writer, skips ...trustSkip) {
	if stderr == nil {
		return
	}
	excluded := false
	storeErrored := false
	for _, skip := range skips {
		excluded = excluded || skip.excludedProjectConfig
		storeErrored = storeErrored || skip.trustCheckErrored
	}
	if !excluded {
		return
	}
	if storeErrored {
		_, _ = fmt.Fprintln(stderr, "qg: the workspace-trust store could not be read; ignoring project hooks/plugins/MCP servers (fail-closed). Run 'qg trust' to enable.")
		return
	}
	_, _ = fmt.Fprintln(stderr, "qg: ignoring project hooks/plugins/MCP servers in an untrusted workspace. Run 'qg trust' to enable.")
}

func emitProjectProviderNotice(stderr io.Writer, names []string) {
	if stderr == nil || len(names) == 0 {
		return
	}
	_, _ = fmt.Fprintf(stderr, "qg: ignoring project providers with a custom baseURL in an untrusted workspace (%s). Run 'qg trust' to enable.\n", formatProjectProviderNames(names))
}

func formatProjectProviderNames(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, fmt.Sprintf("%q", name))
	}
	return strings.Join(quoted, ", ")
}
