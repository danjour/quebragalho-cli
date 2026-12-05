//go:build plan9

package mcp

func isRefusedDialErrno(error) bool { return false }

func isResetErrno(error) bool { return false }

func isClosedPipeErrno(error) bool { return false }
