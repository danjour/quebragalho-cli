//go:build !linux

package sandbox

import "errors"

var ErrSeccompUnsupported = errors.New("seccomp Unix-socket blocking is only supported on Linux")

func ApplyUnixSocketBlock() error { return ErrSeccompUnsupported }

func ApplyLinuxNetworkDeny() error { return ErrSeccompUnsupported }

func ApplyLinuxIsolatedNetworkGuard() error { return ErrSeccompUnsupported }
