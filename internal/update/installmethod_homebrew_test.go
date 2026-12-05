package update

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHomebrewKegShapePerTarget(t *testing.T) {
	cases := []struct {
		goos string
		path string
		want bool
	}{
		{"darwin", "/opt/homebrew/Cellar/qg/0.7.1/bin/qg", true},
		{"darwin", "/usr/local/Cellar/qg/0.7.1/bin/qg", true},
		{"linux", "/home/linuxbrew/.linuxbrew/Cellar/qg/0.7.1/bin/qg", true},
		{"darwin", "/usr/local/bin/qg", false},
		{"darwin", "/Users/someone/.local/bin/qg", false},
		{"linux", "/opt/cellar/bin/qg", false},
		{"linux", "/opt/CellarX/bin/qg", false},
		{"windows", `C:\Cellar\qg\bin\qg.exe`, false},
		{"linux", "/home/someone/Cellar/qg", false},
		{"darwin", "/Users/someone/Cellar/bin/qg", false},
		// The case the reviewer of #910 raised.
		{"linux", "/work/Cellar/tools/bin/qg", false},
		{"linux", "/work/Cellar/tools/1.0/bin/qg", true},
	}
	for _, testCase := range cases {
		if _, got := homebrewKeg(testCase.goos, testCase.path); got != testCase.want {
			t.Errorf("homebrewKeg(%q, %q) = %v, want %v", testCase.goos, testCase.path, got, testCase.want)
		}
	}
}

// Homebrew writes INSTALL_RECEIPT.json into every keg it installs and nothing
// else does, so its presence is what separates the two.
func TestOnlyAKegWithAReceiptIsHomebrew(t *testing.T) {
	const target = "darwin"
	root := t.TempDir()

	real := filepath.Join(root, "prefix", "Cellar", "qg", "0.7.1")
	fake := filepath.Join(root, "work", "Cellar", "tools", "0.7.1")
	for _, keg := range []string{real, fake} {
		if err := os.MkdirAll(filepath.Join(keg, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(keg, "bin", "qg"), []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(real, "INSTALL_RECEIPT.json"), []byte(`{"source":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if !isHomebrewPath(target, filepath.Join(real, "bin", "qg")) {
		t.Error("a keg with a receipt was not recognised as Homebrew")
	}
	if isHomebrewPath(target, filepath.Join(fake, "bin", "qg")) {
		t.Error("a user's own Cellar-shaped directory was classified as Homebrew; `qg upgrade` would refuse for nothing")
	}
}

func TestADirectoryNamedLikeTheReceiptIsNotOne(t *testing.T) {
	const target = "darwin"
	keg := filepath.Join(t.TempDir(), "prefix", "Cellar", "qg", "0.7.1")
	if err := os.MkdirAll(filepath.Join(keg, "INSTALL_RECEIPT.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(keg, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if isHomebrewPath(target, filepath.Join(keg, "bin", "qg")) {
		t.Error("a directory named INSTALL_RECEIPT.json was accepted as a receipt")
	}
}

func TestDetectInstallMethodRecognisesAHomebrewKeg(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("DetectInstallMethod is GOOS-gated; the rule itself is covered by TestIsHomebrewPathPerTarget")
	}
	prefix := t.TempDir()
	keg := filepath.Join(prefix, "Cellar", "qg", "0.7.1", "bin")
	if err := os.MkdirAll(keg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(keg), homebrewReceipt), []byte(`{"source":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(keg, "qg")
	if err := os.WriteFile(binary, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := DetectInstallMethod(binary); got != InstallMethodHomebrew {
		t.Errorf("keg path: got %q, want %q", got, InstallMethodHomebrew)
	}

	linkDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linkDir, "qg")
	if err := os.Symlink(binary, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if got := DetectInstallMethod(link); got != InstallMethodHomebrew {
		t.Errorf("linked path: got %q, want %q", got, InstallMethodHomebrew)
	}
}

func TestDetectInstallMethodLeavesOrdinaryInstallsAlone(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, "usr", "local", "bin"),
		filepath.Join(root, "home", "user", ".local", "bin"),
		filepath.Join(root, "opt", "homebrewish", "bin"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(dir, "qg")
		if err := os.WriteFile(binary, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := DetectInstallMethod(binary); got != InstallMethodStandalone {
			t.Errorf("%s: got %q, want %q", dir, got, InstallMethodStandalone)
		}
	}
}

func TestDetectInstallMethodStillRecognisesNpm(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "qg")
	if err := os.WriteFile(binary, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".qg-binary-version"), []byte("0.7.1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DetectInstallMethod(binary); got != InstallMethodNpm {
		t.Errorf("got %q, want %q", got, InstallMethodNpm)
	}
}

func TestUpgradeGuidanceSendsHomebrewUsersToBrew(t *testing.T) {
	guidance := upgradeGuidance(AssetCheck{}, "", InstallMethodHomebrew, "", "")
	if !strings.Contains(guidance, "brew upgrade qg") {
		t.Errorf("guidance does not name the command that works: %q", guidance)
	}
	if !strings.Contains(guidance, "gerenciada pelo Homebrew") {
		t.Errorf("guidance is not in pt-BR: %q", guidance)
	}
	if strings.Contains(guidance, "Homebrew-managed") {
		t.Errorf("guidance kept the English sentence: %q", guidance)
	}
	if strings.Contains(guidance, "Rode `qg upgrade`") {
		t.Errorf("guidance still offers the command that refuses: %q", guidance)
	}
}

func TestUpgradeGuidanceIgnoresSourceFlagForHomebrew(t *testing.T) {
	guidance := upgradeGuidance(AssetCheck{}, "--source", InstallMethodHomebrew, "", "")
	if !strings.Contains(guidance, "brew upgrade qg") {
		t.Errorf("source flag changed the Homebrew answer: %q", guidance)
	}
}

func TestUpgradeGuidanceKeepsCrossTargetAnswerForHomebrew(t *testing.T) {
	local := localReleaseTarget()
	other := "linux-arm64"
	if local == other {
		other = "macos-x64"
	}
	target, err := ResolveTarget(other)
	if err != nil {
		t.Fatalf("resolve target: %v", err)
	}
	asset := AssetCheck{Platform: target.Platform, Arch: target.Arch}

	guidance := upgradeGuidance(asset, "", InstallMethodHomebrew, "", "")
	if strings.Contains(guidance, "brew upgrade qg") {
		t.Errorf("a question about %s was answered with a command that changes this machine: %q", other, guidance)
	}
	if !strings.Contains(guidance, other) {
		t.Errorf("cross-target guidance does not name the target asked about: %q", guidance)
	}
}

func localReleaseEndpoint(t *testing.T, version string) string {
	t.Helper()
	target := localReleaseTarget()
	if target == "" {
		t.Skip("no published release target for this platform")
	}
	extension := ".tar.gz"
	if strings.HasPrefix(target, "windows") {
		extension = ".zip"
	}
	archive := "qg-v" + version + "-" + target + extension
	payload := url.QueryEscape(`{"tag_name":"v` + version + `","html_url":"https://example.test/release","assets":[` +
		`{"name":"` + archive + `","browser_download_url":"https://example.test/` + archive + `"},` +
		`{"name":"` + archive + `.sha256","browser_download_url":"https://example.test/` + archive + `.sha256"}]}`)
	return "data:application/json," + payload
}

func TestLocalReleaseEndpointIsAcceptedByCheck(t *testing.T) {
	result, err := Check(context.Background(), Options{
		CurrentVersion: "0.1.0",
		Endpoint:       localReleaseEndpoint(t, "0.7.0"),
	})
	if err != nil {
		t.Fatalf("Check rejected the fixture release for this platform: %v", err)
	}
	if !result.UpdateAvailable {
		t.Errorf("fixture release 0.7.0 should be newer than 0.1.0")
	}
}

func TestApplyRefusesToUpdateAHomebrewKeg(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("DetectInstallMethod is GOOS-gated; see TestIsHomebrewPathPerTarget")
	}
	prefix := t.TempDir()
	keg := filepath.Join(prefix, "Cellar", "qg", "0.7.0", "bin")
	if err := os.MkdirAll(keg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(keg), homebrewReceipt), []byte(`{"source":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(keg, "qg")
	original := []byte("original binary")
	if err := os.WriteFile(binary, original, 0o755); err != nil {
		t.Fatal(err)
	}

	restore := currentExecutable
	currentExecutable = func() (string, error) { return binary, nil }
	t.Cleanup(func() { currentExecutable = restore })

	_, err := Apply(context.Background(), Options{
		CurrentVersion: "0.1.0",
		Endpoint:       localReleaseEndpoint(t, "0.7.0"),
	})
	if err == nil {
		t.Fatal("Apply updated a Homebrew keg instead of refusing")
	}
	if !strings.Contains(err.Error(), "brew upgrade qg") {
		t.Errorf("refusal does not name the command that works: %v", err)
	}
	after, readErr := os.ReadFile(binary)
	if readErr != nil {
		t.Fatalf("read binary: %v", readErr)
	}
	if string(after) != string(original) {
		t.Error("Apply rewrote the keg binary it claimed to refuse")
	}
}
