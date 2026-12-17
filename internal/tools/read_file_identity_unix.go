//go:build !windows

package tools

import (
	"os"
	"syscall"
)

func readFileIdentity(info os.FileInfo) (uint64, uint64, int64, int64) {
	dev := uint64(0)
	ino := uint64(0)
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		dev = uint64(stat.Dev)
		ino = uint64(stat.Ino)
	}
	return dev, ino, info.Size(), info.ModTime().UnixNano()
}
