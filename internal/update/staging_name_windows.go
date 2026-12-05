//go:build windows

package update

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
)

var randomStagingSuffix = func() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func stagingFilePath(targetPath string) (string, error) {
	suffix, err := randomStagingSuffix()
	if err != nil {
		return "", fmt.Errorf("generate staging file name: %w", err)
	}
	name := filepath.Base(targetPath) + "." + suffix + ".new"
	return filepath.Join(filepath.Dir(targetPath), name), nil
}
