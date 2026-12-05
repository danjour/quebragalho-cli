//go:build unix

package cli

import (
	"syscall"
)

func relaunchBinary(newBinary string, args []string, env []string) (int, error) {
	if err := syscall.Exec(newBinary, args, env); err != nil {
		return 1, err
	}
	return 0, nil
}
