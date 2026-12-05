package dictation

import (
	"fmt"
	"os"
	"path/filepath"
)

// Companion: internal/tools/spill.go (PR #506).

func audioSpillRoot() string {
	name := "qg-dictation"
	if uid := os.Getuid(); uid >= 0 {
		name = fmt.Sprintf("qg-dictation-%d", uid)
	}
	return filepath.Join(os.TempDir(), name)
}

func audioSpillDir() (string, error) {
	dir := audioSpillRoot()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("dictation temp path %s is not a directory", dir)
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("tightening dictation temp dir permissions: %w", err)
		}
	}
	if err := checkAudioDirOwner(info); err != nil {
		return "", err
	}
	return dir, nil
}
