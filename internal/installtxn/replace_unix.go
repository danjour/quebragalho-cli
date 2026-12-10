//go:build !windows

package installtxn

import "os"

func replaceFile(source string, target string) error {
	return os.Rename(source, target)
}
