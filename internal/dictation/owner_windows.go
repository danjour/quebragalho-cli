//go:build windows

package dictation

import "os"

func checkAudioDirOwner(os.FileInfo) error {
	return nil
}
