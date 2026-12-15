//go:build windows

package acpclient

import (
	"os/exec"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
)

func startAgentProcess(cmd *exec.Cmd) (func(), error) {
	// Attach the suspended process before a wrapper can start descendants.
	job, err := execution.StartWindowsProcessJob(cmd, execution.WindowsJobOptions{KillOnJobClose: true})
	if err != nil {
		return nil, err
	}
	return func() {
		_ = job.Terminate()
		job.Close()
	}, nil
}
