//go:build unix

package skills

import "syscall"

const manifestOpenFlags = syscall.O_NONBLOCK
