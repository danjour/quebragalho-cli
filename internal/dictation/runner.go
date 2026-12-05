package dictation

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"time"
)

type commandSpec struct {
	name         string
	args         []string
	wantStdout   bool
	stopViaStdin string
}

type processHandle interface {
	StopGracefully() error
	Wait() error
	Kill() error
}

type processStarter func(spec commandSpec) (processHandle, io.ReadCloser, error)

type commandOutputRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

func startProcess(spec commandSpec) (processHandle, io.ReadCloser, error) {
	cmd := exec.Command(spec.name, spec.args...)
	var stdout io.ReadCloser
	if spec.wantStdout {
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		stdout = pipe
	}
	var stdin io.WriteCloser
	if spec.stopViaStdin != "" {
		pipe, err := cmd.StdinPipe()
		if err != nil {
			return nil, nil, err
		}
		stdin = pipe
	}
	if err := cmd.Start(); err != nil {
		if stdout != nil {
			_ = stdout.Close()
		}
		if stdin != nil {
			_ = stdin.Close()
		}
		return nil, nil, err
	}
	return &realProcess{cmd: cmd, stdin: stdin, stopText: spec.stopViaStdin}, stdout, nil
}

type realProcess struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stopText string
}

func (p *realProcess) StopGracefully() error {
	if p.stopText != "" && p.stdin != nil {
		_, err := io.WriteString(p.stdin, p.stopText)
		closeErr := p.stdin.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	return p.cmd.Process.Signal(os.Interrupt)
}

func (p *realProcess) Wait() error { return p.cmd.Wait() }

func (p *realProcess) Kill() error { return p.cmd.Process.Kill() }

func runCommandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.Bytes(), err
}

func waitWithTimeout(proc processHandle, grace time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- proc.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(grace):
		_ = proc.Kill()
		return <-done
	}
}
