//go:build windows

package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestRenameOpenFileWithRetrySucceedsImmediately(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatalf("WriteFile src: %v", err)
	}
	file, err := openRecoveryCopy(src)
	if err != nil {
		t.Fatalf("openRecoveryCopy: %v", err)
	}
	defer func() { _ = file.Close() }()

	if err := renameOpenFileWithRetry(file, dst); err != nil {
		t.Fatalf("renameOpenFileWithRetry: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("expected dst to exist after rename: %v", err)
	}
}

func TestRenameOpenFileWithRetryFailsAfterExhaustingAttempts(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	for _, path := range []string{src, dst} {
		if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", path, err)
		}
	}
	file, err := openRecoveryCopy(src)
	if err != nil {
		t.Fatalf("openRecoveryCopy: %v", err)
	}
	defer func() { _ = file.Close() }()
	blocker, err := openWithoutSharing(dst)
	if err != nil {
		t.Skipf("cannot hold the destination exclusively on this filesystem: %v", err)
	}
	defer func() { _ = blocker.Close() }()

	if err := renameOpenFileWithRetry(file, dst); err == nil {
		t.Fatal("expected renameOpenFileWithRetry to fail against a permanently blocked destination")
	}
}

// Regression test for a review finding on PR #751: a failed promotion plus a failed restore must report tampering (ErrTargetPossiblyTampered).
func TestRestoreOriginalBinaryFlagsPossibleTamperingWhenRestoreFails(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "qg.exe.old")
	targetPath := filepath.Join(dir, "qg.exe")
	if err := os.WriteFile(oldPath, []byte("original"), 0o755); err != nil {
		t.Fatalf("WriteFile oldPath: %v", err)
	}

	pathPtr, err := windows.UTF16PtrFromString(targetPath)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}
	handle, err := windows.CreateFile(pathPtr, windows.GENERIC_WRITE, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("CreateFile targetPath: %v", err)
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	restoreErr := restoreOriginalBinary(openRecoveryHandle(t, oldPath), oldPath, targetPath)
	if restoreErr == nil {
		t.Fatal("restoreOriginalBinary succeeded despite a conflicting exclusive lock on targetPath, want an error")
	}
	if !errors.Is(restoreErr, ErrTargetPossiblyTampered) {
		t.Fatalf("error = %v, want it to wrap ErrTargetPossiblyTampered", restoreErr)
	}
}

func TestRestoreOriginalBinaryMarksPreservedCopy(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg.exe")
	oldPath := targetPath + ".old"
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile old binary: %v", err)
	}
	if err := os.WriteFile(targetPath, []byte("unverified"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	blocker, err := openWithoutSharing(targetPath)
	if err != nil {
		t.Skipf("cannot hold the target exclusively on this filesystem: %v", err)
	}
	defer func() { _ = blocker.Close() }()

	recovery := openRecoveryHandle(t, oldPath)
	err = restoreOriginalBinary(recovery, oldPath, targetPath)
	_ = recovery.Close()
	if !errors.Is(err, ErrTargetPossiblyTampered) {
		t.Fatalf("restore error = %v, want ErrTargetPossiblyTampered", err)
	}
	if !oldBinaryPreserved(oldPath) {
		t.Fatal("a failed restore must mark the preserved copy so later cleanup keeps it")
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("recovery copy was removed after a failed restore: %v", err)
	}
}

// Covers jatmn's #751 finding: the marker path must not be a predictable link-following truncate write.
func TestMarkOldBinaryPreservedRefusesPreCreatedLink(t *testing.T) {
	for _, kind := range []string{"hardlink", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			oldPath := filepath.Join(dir, "qg.exe.old")
			if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
				t.Fatalf("WriteFile old binary: %v", err)
			}
			victim := filepath.Join(t.TempDir(), "victim.txt")
			const victimContent = "attacker-chosen target that must not be written"
			if err := os.WriteFile(victim, []byte(victimContent), 0o600); err != nil {
				t.Fatalf("WriteFile victim: %v", err)
			}

			markerPath := oldPath + oldBinaryPreservedSuffix
			var linkErr error
			switch kind {
			case "hardlink":
				linkErr = os.Link(victim, markerPath)
			case "symlink":
				linkErr = os.Symlink(victim, markerPath)
			}
			if linkErr != nil {
				t.Skipf("%s unsupported here: %v", kind, linkErr)
			}

			_ = markOldBinaryPreserved(oldPath)

			got, err := os.ReadFile(victim)
			if err != nil {
				t.Fatalf("ReadFile victim: %v", err)
			}
			if string(got) != victimContent {
				t.Fatalf("marker write followed the planted %s and wrote into %q: %q", kind, victim, got)
			}
			if _, err := os.Stat(oldPath); err != nil {
				t.Fatalf("recovery copy was removed while planting the marker: %v", err)
			}
		})
	}
}

func TestMarkOldBinaryPreservedRemovesPartialMarkerBeforeRelocation(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg.exe")
	oldPath := targetPath + ".old"
	if err := os.WriteFile(targetPath, []byte("unverified"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile old binary: %v", err)
	}
	blocker, err := openWithoutSharing(targetPath)
	if err != nil {
		t.Skipf("cannot hold the target exclusively on this filesystem: %v", err)
	}
	defer func() { _ = blocker.Close() }()

	originalWrite := writeRecoveryMarker
	writeRecoveryMarker = func(marker *os.File) error {
		_, _ = marker.WriteString("partial")
		return errors.New("injected marker write failure")
	}
	t.Cleanup(func() { writeRecoveryMarker = originalWrite })
	stubRandomStagingSuffix(t, "deadbeef")

	recovery := openRecoveryHandle(t, oldPath)
	err = restoreOriginalBinary(recovery, oldPath, targetPath)
	_ = recovery.Close()
	if !errors.Is(err, ErrTargetPossiblyTampered) {
		t.Fatalf("restore error = %v, want ErrTargetPossiblyTampered", err)
	}
	kept := oldPath + ".deadbeef.recovery"
	if !strings.Contains(err.Error(), kept) {
		t.Fatalf("error = %v, want relocated recovery path %s", err, kept)
	}
	if _, err := os.Lstat(oldPath + oldBinaryPreservedSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial marker survived relocation: %v", err)
	}
	if got, err := os.ReadFile(kept); err != nil || string(got) != "known-good" {
		t.Fatalf("relocated recovery = %q err=%v, want known-good", got, err)
	}
}

func TestRestoreOriginalBinaryKeepsRecoveryCopyWhenMarkingFails(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg.exe")
	oldPath := targetPath + ".old"
	if err := os.WriteFile(targetPath, []byte("unverified"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile old binary: %v", err)
	}
	blocker, err := openWithoutSharing(targetPath)
	if err != nil {
		t.Skipf("cannot hold the target exclusively on this filesystem: %v", err)
	}
	defer func() { _ = blocker.Close() }()
	originalMark := markOldBinaryPreserved
	markOldBinaryPreserved = func(string) error { return errors.New("injected marker failure") }
	t.Cleanup(func() { markOldBinaryPreserved = originalMark })
	stubRandomStagingSuffix(t, "deadbeef")

	recovery := openRecoveryHandle(t, oldPath)
	err = restoreOriginalBinary(recovery, oldPath, targetPath)
	_ = recovery.Close()
	if !errors.Is(err, ErrTargetPossiblyTampered) {
		t.Fatalf("restore error = %v, want ErrTargetPossiblyTampered", err)
	}
	kept := oldPath + ".deadbeef.recovery"
	if !strings.Contains(err.Error(), kept) {
		t.Fatalf("error = %v, want it to name the path the copy was moved to", err)
	}
	got, readErr := os.ReadFile(kept)
	if readErr != nil {
		t.Fatalf("recovery copy was not kept: %v", readErr)
	}
	if string(got) != "known-good" {
		t.Fatalf("kept copy = %q, want the last verified binary", got)
	}
	if _, err := os.Lstat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old recovery path still exists after move: %v", err)
	}
}

func TestOldBinaryPreservedTreatsAnUnreadableMarkerAsPresent(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "qg.exe.old")
	if oldBinaryPreserved(oldPath) {
		t.Fatal("a genuinely absent marker must report not-preserved")
	}
	if err := os.Mkdir(oldPath+oldBinaryPreservedSuffix, 0o700); err != nil {
		t.Fatalf("Mkdir marker: %v", err)
	}
	if !oldBinaryPreserved(oldPath) {
		t.Fatal("an entry at the marker name must count as preserved")
	}
}

// Covers the #751 P3: if the marker cannot be written, the operator must be told to act now.
func TestRestoreOriginalBinarySurfacesMarkerWriteFailure(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg.exe")
	if err := os.WriteFile(targetPath, []byte("unverified"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	oldPath := targetPath + ".old"
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile old binary: %v", err)
	}
	file := openRecoveryHandle(t, oldPath)
	originalMark := markOldBinaryPreserved
	markOldBinaryPreserved = func(string) error { return errors.New("injected marker failure") }
	t.Cleanup(func() { markOldBinaryPreserved = originalMark })
	originalRename := renameRecoveryFileByHandle
	renameRecoveryFileByHandle = func(*os.File, string) error { return errors.New("injected rename failure") }
	t.Cleanup(func() { renameRecoveryFileByHandle = originalRename })

	err := restoreOriginalBinary(file, oldPath, targetPath)
	_ = file.Close()
	if !errors.Is(err, ErrTargetPossiblyTampered) {
		t.Fatalf("restore error = %v, want ErrTargetPossiblyTampered", err)
	}
	if !strings.Contains(err.Error(), "recovery marker could not be written") {
		t.Fatalf("error = %v, want it to disclose the failed marker", err)
	}
	if !strings.Contains(err.Error(), oldPath) {
		t.Fatalf("error = %v, want the path the operator must copy", err)
	}
	if strings.Contains(err.Error(), "later update") {
		t.Fatalf("error = %v, must not promise cleanup that no longer exists", err)
	}
	if got, readErr := os.ReadFile(oldPath); readErr != nil || string(got) != "known-good" {
		t.Fatalf("recovery copy at %s = %q err=%v, want the last verified binary", oldPath, got, readErr)
	}
}

func TestKeepUnmarkedRecoveryCopyMovesTheOpenedObject(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "qg.exe.old")
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile recovery copy: %v", err)
	}
	stubRandomStagingSuffix(t, "deadbeef")

	originalRename := renameRecoveryFileByHandle
	renameRecoveryFileByHandle = func(file *os.File, kept string) error {
		displaced := oldPath + ".attacker-moved"
		if err := os.Rename(oldPath, displaced); err == nil {
			if err := os.WriteFile(oldPath, []byte("attacker"), 0o755); err != nil {
				return fmt.Errorf("plant substituted recovery: %w", err)
			}
		}
		return renameOpenFile(file, kept)
	}
	t.Cleanup(func() { renameRecoveryFileByHandle = originalRename })

	recovery := openRecoveryHandle(t, oldPath)
	kept, err := keepUnmarkedRecoveryCopy(recovery, oldPath)
	_ = recovery.Close()
	if err != nil {
		t.Fatalf("keepUnmarkedRecoveryCopy: %v", err)
	}
	if got, err := os.ReadFile(kept); err != nil || string(got) != "known-good" {
		t.Fatalf("kept recovery = %q err=%v, want the verified object", got, err)
	}
}

func TestRestoreOriginalBinaryNamesTheRelocationItCouldNotVerify(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "qg.exe")
	oldPath := targetPath + ".old"
	if err := os.WriteFile(targetPath, []byte("unverified"), 0o755); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("known-good"), 0o755); err != nil {
		t.Fatalf("WriteFile old binary: %v", err)
	}
	file := openRecoveryHandle(t, oldPath)
	stubRandomStagingSuffix(t, "deadbeef")
	originalMark := markOldBinaryPreserved
	markOldBinaryPreserved = func(string) error { return errors.New("injected marker failure") }
	t.Cleanup(func() { markOldBinaryPreserved = originalMark })

	kept := oldPath + ".deadbeef.recovery"
	elsewhere := oldPath + ".deadbeef.elsewhere"
	originalRename := renameRecoveryFileByHandle
	renameRecoveryFileByHandle = func(handle *os.File, destination string) error {
		if destination != kept {
			return errors.New("injected restore failure")
		}
		return renameOpenFile(handle, elsewhere)
	}
	t.Cleanup(func() { renameRecoveryFileByHandle = originalRename })

	err := restoreOriginalBinary(file, oldPath, targetPath)
	if !errors.Is(err, ErrTargetPossiblyTampered) {
		t.Fatalf("restore error = %v, want ErrTargetPossiblyTampered", err)
	}
	if !strings.Contains(err.Error(), kept) {
		t.Fatalf("error = %v, want it to name the relocation path %s", err, kept)
	}
	if _, statErr := os.Lstat(oldPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("oldPath still exists after the relocation rename: %v", statErr)
	}
}

func openRecoveryHandle(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := openRecoveryCopy(path)
	if err != nil {
		t.Fatalf("openRecoveryCopy %s: %v", path, err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func openWithoutSharing(path string) (*os.File, error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_READ,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
