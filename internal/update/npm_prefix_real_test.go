package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func realManifest(t *testing.T, name string, version string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if version == "" {
		return raw
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["version"] = version
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func realNpmLayout(t *testing.T, version string, platformVersion string) (string, string, string) {
	t.Helper()
	prefix := t.TempDir()
	root := filepath.Join(prefix, "lib", "node_modules", "@quebragalho", "cli")
	platformDir := filepath.Join(root, "node_modules", "@quebragalho", "cli-darwin-arm64")
	if err := os.MkdirAll(platformDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), realManifest(t, "wrapper-package.json", version), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(platformDir, "package.json"), realManifest(t, "platform-darwin-arm64-package.json", platformVersion), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(platformDir, "qg")
	if err := os.WriteFile(binary, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return prefix, root, binary
}

func TestFindNpmPackageRootSkipsPlatformPayload(t *testing.T) {
	prefix, root, binary := realNpmLayout(t, "0.0.11", "0.0.11-darwin-arm64")
	got, ok := findNpmPackageRoot(binary)
	if !ok {
		t.Fatal("findNpmPackageRoot found no package root above the platform binary")
	}
	if got != root {
		t.Fatalf("findNpmPackageRoot = %q, want the wrapper root %q", got, root)
	}
	gotPrefix, ok := npmInstallPrefix(binary)
	if !ok || gotPrefix != prefix {
		t.Fatalf("npmInstallPrefix = %q, %v; want %q, true", gotPrefix, ok, prefix)
	}
}

func TestFindNpmPackageRootUsesMarkerAtWrapperRoot(t *testing.T) {
	prefix, root, _ := realNpmLayout(t, "0.0.11", "0.0.11-darwin-arm64")
	binary := filepath.Join(root, "qg")
	if err := os.WriteFile(binary, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".qg-binary-version"), []byte("0.0.11\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := findNpmPackageRoot(binary)
	if !ok || got != root {
		t.Fatalf("findNpmPackageRoot = %q, %v; want %q, true", got, ok, root)
	}
	if gotPrefix, ok := npmInstallPrefix(binary); !ok || gotPrefix != prefix {
		t.Fatalf("npmInstallPrefix = %q, %v; want %q, true", gotPrefix, ok, prefix)
	}
}

func TestDetectInstallMethodWithRealManifests(t *testing.T) {
	_, root, binary := realNpmLayout(t, "0.0.11", "0.0.11-darwin-arm64")
	if got := DetectInstallMethod(binary); got != InstallMethodNpm {
		t.Fatalf("platform binary DetectInstallMethod = %q, want npm", got)
	}
	broad := filepath.Join(root, "qg")
	if err := os.WriteFile(broad, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := DetectInstallMethod(broad); got != InstallMethodStandalone {
		t.Fatalf("broad wrapper manifest DetectInstallMethod = %q, want standalone", got)
	}
}
