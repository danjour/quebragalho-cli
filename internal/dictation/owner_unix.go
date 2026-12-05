//go:build !windows

package dictation

import (
	"fmt"
	"os"
	"syscall"
)

func checkAudioDirOwner(info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if int(stat.Uid) != os.Geteuid() {
		return fmt.Errorf("dictation temp directory is owned by uid %d, not the current user", stat.Uid)
	}
	return nil
}
