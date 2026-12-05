package cli

import (
	"os"
	"os/exec"
)

func relaunchBinary(newBinary string, args []string, env []string) (int, error) {
	command := exec.Command(newBinary, args[1:]...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = env
	if err := command.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
