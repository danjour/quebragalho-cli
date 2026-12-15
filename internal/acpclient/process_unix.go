//go:build !windows

package acpclient

import (
	"os/exec"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
)

func startAgentProcess(cmd *exec.Cmd) (func(), error) {
	execution.ConfigureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() { _ = execution.KillProcessGroup(cmd.Process.Pid) }, nil
}
