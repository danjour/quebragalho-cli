package cli

import (
	"fmt"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"io"
	"runtime"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func sandboxUnavailableSessionWarning(sandboxEnabled bool, backend sandbox.Backend) string {
	if !sandboxEnabled {
		return ""
	}
	if backend.Available {
		return ""
	}
	if sandbox.IsAlreadySandboxed() {
		return ""
	}
	return helpText(i18n.CLIErrorSandboxUnavailable)
}

func emitSandboxUnavailableWarning(stderr io.Writer, sandboxEnabled bool, backend sandbox.Backend) {
	if warning := sandboxUnavailableSessionWarning(sandboxEnabled, backend); warning != "" {
		_, _ = fmt.Fprintln(stderr, warning)
	}
}

func sandboxSetupPendingWarning(sandboxEnabled bool, backend sandbox.Backend, goos string) string {
	if !sandboxEnabled {
		return ""
	}
	if goos != "windows" || backend.Name != sandbox.BackendWindowsRestrictedToken {
		return ""
	}
	if !backend.Available {
		return ""
	}
	if sandbox.IsAlreadySandboxed() {
		return ""
	}
	if sandbox.WindowsSandboxInitialized() {
		return ""
	}
	return helpText(i18n.CLIErrorSandboxWindowsNoSetup)
}

func firstSandboxSessionWarning(sandboxEnabled bool, backend sandbox.Backend) string {
	if warning := sandboxUnavailableSessionWarning(sandboxEnabled, backend); warning != "" {
		return warning
	}
	return sandboxSetupPendingWarning(sandboxEnabled, backend, runtime.GOOS)
}

func emitSandboxSetupPendingWarning(stderr io.Writer, sandboxEnabled bool, backend sandbox.Backend, goos string) {
	if warning := sandboxSetupPendingWarning(sandboxEnabled, backend, goos); warning != "" {
		_, _ = fmt.Fprintln(stderr, warning)
	}
}
