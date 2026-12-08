package permissionjudge

import "testing"

func TestIsProtectedWorkspacePathCaseInsensitive(t *testing.T) {
	for _, path := range []string{".Git/hooks/x", ".GITHUB/Workflows/ci.yml", ".QG/config.json"} {
		if !IsProtectedWorkspacePath(path) {
			t.Fatalf("%s not detected", path)
		}
	}
}
