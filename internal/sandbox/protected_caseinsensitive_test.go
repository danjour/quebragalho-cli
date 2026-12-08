package sandbox

import "testing"

func TestPathTouchesProtectedMetadataCaseInsensitive(t *testing.T) {
	for _, path := range []string{".Git/hooks/x", ".QG/config.json", ".AGENTS/x", ".git/config"} {
		if !PathTouchesProtectedMetadata(path) {
			t.Fatalf("%s not detected", path)
		}
	}
	if PathTouchesProtectedMetadata("internal/gitx/config") {
		t.Fatal("false positive")
	}
}
