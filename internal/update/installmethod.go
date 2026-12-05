package update

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const npmPackageName = "@quebragalho/cli"

const npmLegacyPackageName = "@quebragalho-dev/cli"

var npmPackageNames = [...]string{npmPackageName, npmLegacyPackageName}

func isNpmPackageName(name string) bool {
	for _, known := range npmPackageNames {
		if name == known {
			return true
		}
	}
	return false
}

type InstallMethod string

const (
	InstallMethodNpm        InstallMethod = "npm"
	InstallMethodHomebrew   InstallMethod = "homebrew"
	InstallMethodStandalone InstallMethod = "standalone"
)

const homebrewCellar = "Cellar"

func DetectInstallMethod(executablePath string) InstallMethod {
	if resolved, err := filepath.EvalSymlinks(executablePath); err == nil {
		executablePath = resolved
	}
	if isHomebrewPath(runtime.GOOS, executablePath) {
		return InstallMethodHomebrew
	}
	dir := filepath.Dir(executablePath)
	if isNpmPackageDir(dir) {
		return InstallMethodNpm
	}
	return InstallMethodStandalone
}

func isHomebrewPath(goos string, executablePath string) bool {
	keg, ok := homebrewKeg(goos, executablePath)
	if !ok {
		return false
	}
	return hasHomebrewReceipt(keg)
}

func homebrewKeg(goos string, executablePath string) (string, bool) {
	if goos == "windows" {
		return "", false
	}
	segments := strings.Split(filepath.ToSlash(executablePath), "/")
	for index, segment := range segments {
		if segment != homebrewCellar {
			continue
		}
		if len(segments)-index < 5 {
			continue
		}
		return strings.Join(segments[:index+3], "/"), true
	}
	return "", false
}

const homebrewReceipt = "INSTALL_RECEIPT.json"

func hasHomebrewReceipt(kegDir string) bool {
	info, err := os.Stat(filepath.Join(kegDir, homebrewReceipt))
	return err == nil && !info.IsDir()
}
