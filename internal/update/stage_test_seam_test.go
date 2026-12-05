package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubStageBinaryFailure(t *testing.T, targetPath string, failure error) {
	t.Helper()
	original := stageBinary
	want := filepath.Base(targetPath)
	stageBinary = func(sourcePath string, target string) (*stagedBinary, error) {
		if filepath.Base(target) == want {
			return nil, failure
		}
		return original(sourcePath, target)
	}
	t.Cleanup(func() { stageBinary = original })
}

func assertNoStagingLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".qg-stage-") || strings.HasSuffix(entry.Name(), ".new") {
			t.Fatalf("staging leftover survived in the install directory: %s", entry.Name())
		}
	}
}
