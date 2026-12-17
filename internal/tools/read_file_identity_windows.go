//go:build windows

package tools

import "os"

func readFileIdentity(info os.FileInfo) (uint64, uint64, int64, int64) {
	return 0, 0, info.Size(), info.ModTime().UnixNano()
}
