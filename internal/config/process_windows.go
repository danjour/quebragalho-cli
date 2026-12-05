//go:build windows

package config

import (
	"os/exec"

	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
)

func configureCommandProcess(cmd *exec.Cmd) {
	execution.PrepareWindowsSuspendedProcess(cmd)
}

func startCommandProcess(cmd *exec.Cmd) (*commandProcess, error) {
	proc, err := execution.StartWindowsProcessJob(cmd, execution.WindowsJobOptions{})
	if err != nil {
		return nil, err
	}
	return &commandProcess{job: proc}, nil
}

type commandProcess struct {
	job *execution.WindowsProcessJob
}

func attachCommandProcess(cmd *exec.Cmd) *commandProcess {
	proc := execution.NewWindowsProcessJob(cmd)
	proc.Attach(execution.WindowsJobOptions{})
	return &commandProcess{job: proc}
}

func resumeMainThread(pid int) bool {
	return execution.ResumeProcessThreads(pid)
}

func (p *commandProcess) Terminate() {
	if p == nil || p.job == nil {
		return
	}
	_ = p.job.Terminate()
}

func (p *commandProcess) Close() {
	if p == nil || p.job == nil {
		return
	}
	p.job.Close()
}
