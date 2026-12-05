package cli

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentinit"
)

func runInit(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if wantsHelp(args) {
		_, _ = io.WriteString(stdout, initHelp)
		return exitSuccess
	}

	cwd := initCwdFromArgs(args)
	workspaceRoot, err := resolveWorkspaceRoot(cwd, deps)
	if err != nil {
		workspaceRoot = cwd
	}
	prompt := agentinit.BuildPrompt(context.Background(), workspaceRoot, time.Now())

	execArgs := append(append([]string{}, args...), prompt)
	return runExec(execArgs, stdout, stderr, deps)
}

func initCwdFromArgs(args []string) string {
	for i, a := range args {
		switch {
		case a == "-C" || a == "--cwd":
			if i+1 < len(args) {
				return args[i+1]
			}
		case strings.HasPrefix(a, "--cwd="):
			return strings.TrimPrefix(a, "--cwd=")
		}
	}
	return ""
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			return true
		}
	}
	return false
}

const initHelp = `qg init — investiga o repositório e gera um AGENTS.md.

Roda um turno do agente com uma varredura local do repo (linguagens, ferramentas
de build/teste, CI, layout da pasta de trabalho), investiga as lacunas e escreve
um AGENTS.md conciso na raiz do repo para as próximas execuções começarem
com contexto.

Uso:
  qg init [exec flags]

Aceita as mesmas flags de 'qg exec' (ex.: --model, -w/--worktree, --add-dir).
`
