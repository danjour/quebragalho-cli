//go:build windows

package sandbox

import "os"

func grantFileDevIno(info os.FileInfo) (uint64, uint64) {
	return 0, 0
}
