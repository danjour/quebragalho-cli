//go:build windows

package tui

import "github.com/quebragalho-dev/quebragalho-cli/internal/execution"

func accountLoginKillSobras(pid int) {
	_ = execution.KillProcessTree(pid)
}
