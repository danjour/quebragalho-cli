package cli

import (
	"fmt"
	"io"
	"runtime"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

const sandboxUnavailableSessionWarningText = "Ambiente isolado indisponível: os comandos rodam sem isolamento nativo. Rode `qg doctor` para ver como resolver."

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
	return sandboxUnavailableSessionWarningText
}

func emitSandboxUnavailableWarning(stderr io.Writer, sandboxEnabled bool, backend sandbox.Backend) {
	if warning := sandboxUnavailableSessionWarning(sandboxEnabled, backend); warning != "" {
		_, _ = fmt.Fprintln(stderr, warning)
	}
}

const sandboxSetupPendingWarningText = "Sandbox do Windows sem setup: o isolamento completo está desligado. Fora do modo unsafe, comandos de shell só rodam depois de aprovação; sem aprovação, ficam bloqueados. No modo unsafe, eles rodam sem essa aprovação e sem isolamento de rede. Rode `qg sandbox setup` em um terminal de administrador (elevado) para ativar o isolamento total."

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
	return sandboxSetupPendingWarningText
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
