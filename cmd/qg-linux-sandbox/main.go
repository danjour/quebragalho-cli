//go:build linux

package main

import (
	"os"
	"runtime"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func main() {
	runtime.LockOSThread()
	os.Exit(sandbox.RunLinuxSandboxHelper(os.Args[1:], os.Stderr))
}
