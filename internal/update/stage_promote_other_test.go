//go:build !windows

package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Regression test for the live handoff half of #742 (substitution after the verified bytes are written).
// POSIX cannot rename by descriptor, so staging uses a private 0700 directory.
func TestPromoteRefusesASubstitutedStagingEntry(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	if err := os.WriteFile(targetPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	sourcePath := filepath.Join(t.TempDir(), "new-binary")
	if err := os.WriteFile(sourcePath, []byte("verified-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile source: %v", err)
	}

	staged, err := stageBinary(sourcePath, targetPath)
	if err != nil {
		t.Fatalf("stageBinary: %v", err)
	}
	defer staged.discard()

	info, err := os.Stat(staged.dir)
	if err != nil {
		t.Fatalf("Stat staging directory: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("staging directory mode = %#o, want 0700", perm)
	}

	substitute := filepath.Join(staged.dir, "substitute")
	if err := os.WriteFile(substitute, []byte("attacker-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile substitute: %v", err)
	}
	if err := os.Rename(substitute, staged.path); err != nil {
		t.Fatalf("Rename substitute over the staging entry: %v", err)
	}

	if err := staged.promote(targetPath); err == nil {
		t.Fatal("promote installed a substituted staging entry, want a refusal")
	}
	installed, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("ReadFile target: %v", err)
	}
	if string(installed) != "old-binary" {
		t.Fatalf("target = %q, want the original binary left in place", installed)
	}
}

// Regression test for a review finding on PR #751: the staging directory's 0700 mode does not protect its own directory entry.
func TestPromoteSurvivesAncestorDirectoryReplacement(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	if err := os.WriteFile(targetPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	sourcePath := filepath.Join(t.TempDir(), "new-binary")
	if err := os.WriteFile(sourcePath, []byte("verified-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile source: %v", err)
	}

	staged, err := stageBinary(sourcePath, targetPath)
	if err != nil {
		t.Fatalf("stageBinary: %v", err)
	}
	discarded := false
	defer func() {
		if !discarded {
			staged.discard()
		}
	}()

	base := filepath.Base(staged.path)
	movedDir := staged.dir + "-moved"
	if err := os.Rename(staged.dir, movedDir); err != nil {
		t.Fatalf("Rename staging directory aside: %v", err)
	}
	if err := os.Mkdir(staged.dir, 0o700); err != nil {
		t.Fatalf("Mkdir impostor staging directory: %v", err)
	}
	impostorFile := filepath.Join(staged.dir, base)
	if err := os.WriteFile(impostorFile, []byte("attacker-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile impostor file: %v", err)
	}

	if err := staged.promote(targetPath); err != nil {
		t.Fatalf("promote: %v", err)
	}
	installed, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("ReadFile target: %v", err)
	}
	if string(installed) != "verified-binary" {
		t.Fatalf("target = %q, want the verified bytes from the original staging directory", installed)
	}
	staged.discard()
	discarded = true
	if impostor, err := os.ReadFile(impostorFile); err != nil {
		t.Fatalf("ReadFile impostor file: %v", err)
	} else if string(impostor) != "attacker-binary" {
		t.Fatalf("impostor file = %q, want it left untouched", impostor)
	}
}

func TestCreateStagedBinaryRejectsDirectoryReplacementBeforeOpen(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	var impostorMarker string
	original := openStagingDirectory
	openStagingDirectory = func(parentFD int, name string) (int, error) {
		path := filepath.Join(dir, name)
		if err := os.Rename(path, path+"-original"); err != nil {
			t.Fatalf("Rename original staging directory: %v", err)
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatalf("Mkdir impostor: %v", err)
		}
		impostorMarker = filepath.Join(path, "keep")
		if err := os.WriteFile(impostorMarker, []byte("attacker"), 0o600); err != nil {
			t.Fatalf("WriteFile impostor marker: %v", err)
		}
		return original(parentFD, name)
	}
	defer func() { openStagingDirectory = original }()

	if staged, err := createStagedBinary(targetPath); err == nil {
		staged.discard()
		t.Fatal("createStagedBinary accepted a directory replaced before open")
	}
	if marker, err := os.ReadFile(impostorMarker); err != nil {
		t.Fatalf("substituted directory was removed during failed creation: %v", err)
	} else if string(marker) != "attacker" {
		t.Fatalf("substituted directory marker = %q, want it preserved", marker)
	}
}

func TestCreateStagedBinaryCleansUpAfterDirectoryOpenFailure(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	original := openStagingDirectory
	openStagingDirectory = func(parentFD int, name string) (int, error) {
		return -1, errors.New("forced open failure")
	}
	defer func() { openStagingDirectory = original }()

	if staged, err := createStagedBinary(targetPath); err == nil {
		staged.discard()
		t.Fatal("createStagedBinary succeeded despite a forced directory-open failure")
	}
	assertNoStagingLeftovers(t, dir)
}

func TestInstallBinaryInstallsVerifiedBytes(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	if err := os.WriteFile(targetPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	sourcePath := filepath.Join(t.TempDir(), "new-binary")
	if err := os.WriteFile(sourcePath, []byte("verified-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile source: %v", err)
	}

	if err := installBinary(sourcePath, targetPath); err != nil {
		t.Fatalf("installBinary: %v", err)
	}
	installed, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("ReadFile installed: %v", err)
	}
	if string(installed) != "verified-binary" {
		t.Fatalf("installed binary = %q, want the verified bytes", installed)
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		t.Fatalf("Stat installed: %v", err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("installed binary mode = %#o, want the executable bit set", info.Mode().Perm())
	}
	assertNoStagingLeftovers(t, dir)
}

func TestInstallBinaryCleansUpWhenStagingFails(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg")
	if err := os.WriteFile(targetPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}

	if err := installBinary(filepath.Join(t.TempDir(), "missing-source"), targetPath); err == nil {
		t.Fatal("installBinary with an unreadable source succeeded, want error")
	}
	assertNoStagingLeftovers(t, dir)
}
