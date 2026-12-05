//go:build !windows && !plan9

package mcp

import (
	"errors"
	"syscall"
)

func isRefusedDialErrno(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED)
}

func isResetErrno(err error) bool {
	return errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED)
}

func isClosedPipeErrno(err error) bool {
	return errors.Is(err, syscall.EPIPE)
}
