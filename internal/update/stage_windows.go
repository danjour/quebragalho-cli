//go:build windows

package update

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func createStagedBinary(targetPath string) (*stagedBinary, error) {
	path, err := stagingFilePath(targetPath)
	if err != nil {
		return nil, err
	}
	file, err := createStagingFile(path)
	if err != nil {
		return nil, err
	}
	return &stagedBinary{file: file, path: path}, nil
}

func createStagingFile(path string) (*os.File, error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_WRITE|windows.DELETE,
		0,
		nil,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	file := os.NewFile(uintptr(handle), path)
	if err := verifyFreshRegularFile(handle, path); err != nil {
		_ = deleteFileByHandle(file)
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func verifyFreshRegularFile(handle windows.Handle, path string) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return fmt.Errorf("stat new staging file %s: %w", path, err)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("staging file %s is unexpectedly a reparse point", path)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fmt.Errorf("staging file %s is unexpectedly a directory", path)
	}
	if info.NumberOfLinks > 1 {
		return fmt.Errorf("staging file %s unexpectedly has %d hard links", path, info.NumberOfLinks)
	}
	return nil
}

func (staged *stagedBinary) promote(targetPath string) error {
	releasePromotionLock, err := acquirePromotionLock(targetPath)
	if err != nil {
		return fmt.Errorf("lock binary promotion: %w", err)
	}
	defer releasePromotionLock()

	if err := preflightRecoveryStateLocked(targetPath); err != nil {
		return err
	}
	suffix, suffixErr := randomStagingSuffix()
	if suffixErr != nil {
		return fmt.Errorf("choose recovery path: %w", suffixErr)
	}
	asidePath := targetPath + ".qg-update-" + suffix + ".old"
	cleanupCandidates := prepareRecoveryCleanup(targetPath)
	cleanedCandidates := false
	defer func() {
		if !cleanedCandidates {
			closeRecoveryCleanupCandidates(cleanupCandidates)
		}
	}()
	original, openErr := openRecoveryCopy(targetPath)
	if openErr != nil {
		return fmt.Errorf("open running binary for recovery: %w", openErr)
	}
	defer func() { _ = original.Close() }()
	originalIdentity, identityErr := recoveryFileIdentity(original)
	if identityErr != nil {
		return fmt.Errorf("capture running binary identity: %w", identityErr)
	}
	if err := renameRecoveryFileByHandle(original, asidePath); err != nil {
		return fmt.Errorf("rename running binary aside: %w", err)
	}
	if err := verifyPromotedTarget(original, asidePath); err != nil {
		return fmt.Errorf("verify running binary aside: %w", err)
	}
	renameErr := renameFileByHandle(staged.file, targetPath)
	if renameErr == nil {
		if verifyErr := verifyPromotedTarget(staged.file, targetPath); verifyErr != nil {
			renameErr = fmt.Errorf("promoted object unreachable at %s: %w", targetPath, verifyErr)
		}
	}
	if renameErr != nil {
		if restoreErr := restoreOriginalBinary(original, asidePath, targetPath); restoreErr != nil {
			// The sibling .keep marker must not silence the next preflight (#868).
			restoreErr = persistFailedRestoreSignal(original, targetPath, asidePath, originalIdentity, restoreErr)
			return fmt.Errorf("install new binary: %v; additionally failed to restore the original binary: %w", renameErr, restoreErr)
		}
		return fmt.Errorf("install new binary: %w", renameErr)
	}
	if err := appendRecoveryCleanupRecord(targetPath, asidePath, originalIdentity); err == nil {
		cleanupSupersededRecoveryCopies(targetPath, cleanupCandidates)
		cleanedCandidates = true
	}
	staged.path = targetPath
	staged.promoted = true
	return nil
}

func preflightRecoveryState(targetPath string) error {
	release, err := acquirePromotionLock(targetPath)
	if err != nil {
		return fmt.Errorf("lock binary recovery preflight: %w", err)
	}
	defer release()
	return preflightRecoveryStateLocked(targetPath)
}

func preflightRecoveryStateLocked(targetPath string) error {
	relocatedRecoveries, recoveryErr := relocatedRecoveryPaths(targetPath)
	if recoveryErr != nil {
		return fmt.Errorf("%w: inspect relocated recovery state for %s: %v", ErrTargetPossiblyTampered, targetPath, recoveryErr)
	}
	if len(relocatedRecoveries) != 0 {
		return fmt.Errorf(
			"%w: a previous update moved the last binary this updater verified to %s after recovery-marker creation failed; restore the correct recovery binary or remove it after verifying %s before updating again",
			ErrTargetPossiblyTampered, strings.Join(relocatedRecoveries, ", "), targetPath,
		)
	}
	markedRecoveries, recoveryErr := markedRecoveryPaths(targetPath)
	if recoveryErr != nil {
		return fmt.Errorf("%w: inspect previous recovery state for %s: %v", ErrTargetPossiblyTampered, targetPath, recoveryErr)
	}
	if len(markedRecoveries) != 0 {
		recoveryPaths := make([]string, 0, len(markedRecoveries))
		markerPaths := make([]string, 0, len(markedRecoveries))
		for _, recoveryPath := range markedRecoveries {
			recoveryPaths = append(recoveryPaths, recoveryPath)
			markerPaths = append(markerPaths, recoveryPath+oldBinaryPreservedSuffix)
		}
		return fmt.Errorf(
			"%w: a previous update could not restore the original binary. Recovery path(s) %s may hold the last binary this updater verified and %s may hold unverified content. "+
				"Move the correct recovery binary back over %s to restore it, or delete the recovery copy itself (not only its marker, %s) to accept the installed binary, then update again",
			ErrTargetPossiblyTampered, strings.Join(recoveryPaths, ", "), targetPath,
			targetPath, strings.Join(markerPaths, ", "),
		)
	}
	if _, targetErr := os.Lstat(targetPath); errors.Is(targetErr, os.ErrNotExist) {
		recoveryPaths, err := existingRecoveryPaths(targetPath)
		if err != nil {
			return fmt.Errorf("%w: inspect recovery copies for missing %s: %v", ErrTargetPossiblyTampered, targetPath, err)
		}
		switch len(recoveryPaths) {
		case 1:
			return fmt.Errorf(
				"%w: %s is missing and %s may be the only recoverable binary; move it back before updating again",
				ErrTargetPossiblyTampered, targetPath, recoveryPaths[0],
			)
		case 0:
		default:
			return fmt.Errorf(
				"%w: %s is missing and multiple recovery binaries exist (%s); resolve the ambiguous recovery state before updating again",
				ErrTargetPossiblyTampered, targetPath, strings.Join(recoveryPaths, ", "),
			)
		}
	}
	return nil
}

func acquirePromotionLock(targetPath string) (func(), error) {
	absolutePath, err := filepath.Abs(targetPath)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(absolutePath))))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\qg-update-%x", digest))
	if err != nil {
		return nil, err
	}

	runtime.LockOSThread()
	handle, createErr := windows.CreateMutex(nil, false, name)
	if createErr != nil && !errors.Is(createErr, windows.ERROR_ALREADY_EXISTS) {
		runtime.UnlockOSThread()
		return nil, createErr
	}
	if handle == 0 {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("create target mutex returned an invalid handle")
	}
	event, waitErr := windows.WaitForSingleObject(handle, windows.INFINITE)
	if waitErr != nil || event != windows.WAIT_OBJECT_0 && event != windows.WAIT_ABANDONED {
		_ = windows.CloseHandle(handle)
		runtime.UnlockOSThread()
		if waitErr != nil {
			return nil, waitErr
		}
		return nil, fmt.Errorf("wait for target mutex returned %#x", event)
	}
	return func() {
		_ = windows.ReleaseMutex(handle)
		_ = windows.CloseHandle(handle)
		runtime.UnlockOSThread()
	}, nil
}

func existingRecoveryPaths(targetPath string) ([]string, error) {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	lowerBase := strings.ToLower(base)
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		lowerName := strings.ToLower(name)
		if lowerName == lowerBase+".old" ||
			(strings.HasPrefix(lowerName, lowerBase+".") &&
				strings.HasSuffix(lowerName, ".old") &&
				len(lowerName) > len(lowerBase)+len("..old")) {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	return paths, nil
}

func relocatedRecoveryPaths(targetPath string) ([]string, error) {
	dir := filepath.Dir(targetPath)
	base := strings.ToLower(filepath.Base(targetPath))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	prefix := base + "."
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		lowerName := strings.ToLower(name)
		if !strings.HasPrefix(lowerName, prefix) || !strings.HasSuffix(lowerName, ".recovery") {
			continue
		}
		middle := strings.TrimSuffix(strings.TrimPrefix(lowerName, prefix), ".recovery")
		if strings.HasPrefix(middle, "old.") && len(middle) > len("old.") ||
			strings.Contains(middle, ".old.") {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	return paths, nil
}

func markedRecoveryPaths(targetPath string) ([]string, error) {
	recoveryPaths, err := existingRecoveryPaths(targetPath)
	if err != nil {
		return nil, err
	}
	var marked []string
	seen := make(map[string]bool)
	for _, recoveryPath := range recoveryPaths {
		if oldBinaryPreserved(recoveryPath) {
			marked = append(marked, recoveryPath)
			seen[strings.ToLower(recoveryPath)] = true
		}
	}
	recordedPaths, err := unresolvedRecordedRecoveryPaths(targetPath)
	if err != nil {
		return nil, err
	}
	for _, recorded := range recordedPaths {
		key := strings.ToLower(recorded)
		if seen[key] {
			continue
		}
		seen[key] = true
		marked = append(marked, recorded)
	}
	return marked, nil
}

func verifyPromotedTarget(file *os.File, targetPath string) error {
	targetPathPtr, err := windows.UTF16PtrFromString(targetPath)
	if err != nil {
		return err
	}
	targetHandle, err := windows.CreateFile(
		targetPathPtr,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return fmt.Errorf("open promoted target metadata: %w", err)
	}
	defer func() { _ = windows.CloseHandle(targetHandle) }()

	var stagedInfo windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &stagedInfo); err != nil {
		return fmt.Errorf("query staged object identity: %w", err)
	}
	var targetInfo windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(targetHandle, &targetInfo); err != nil {
		return fmt.Errorf("query promoted target identity: %w", err)
	}
	if targetInfo.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("promoted target is unexpectedly a reparse point")
	}
	if targetInfo.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fmt.Errorf("promoted target is unexpectedly a directory")
	}
	if stagedInfo.NumberOfLinks != 1 || targetInfo.NumberOfLinks != 1 {
		return fmt.Errorf("promoted object unexpectedly has %d hard links", targetInfo.NumberOfLinks)
	}
	if stagedInfo.VolumeSerialNumber != targetInfo.VolumeSerialNumber ||
		stagedInfo.FileIndexHigh != targetInfo.FileIndexHigh ||
		stagedInfo.FileIndexLow != targetInfo.FileIndexLow {
		return fmt.Errorf("target path does not name the staged object")
	}
	return nil
}

func (staged *stagedBinary) discardOpenObject() {
	if staged.promoted || staged.file == nil {
		return
	}
	_ = deleteFileByHandle(staged.file)
}

func (staged *stagedBinary) discardPaths() {
	_ = staged.dir
	_ = staged.dirHandle
	_ = staged.parentHandle
}

type fileRenameInfo struct {
	ReplaceIfExists bool
	RootDirectory   windows.Handle
	FileNameLength  uint32
}

var fileRenameInfoHeaderSize = func() uintptr {
	var info fileRenameInfo
	return unsafe.Offsetof(info.FileNameLength) + unsafe.Sizeof(info.FileNameLength)
}()

func renameOpenFile(file *os.File, targetPath string) error {
	name, err := windows.UTF16FromString(targetPath)
	if err != nil {
		return err
	}
	buffer := make([]byte, int(fileRenameInfoHeaderSize)+len(name)*2)
	info := (*fileRenameInfo)(unsafe.Pointer(&buffer[0]))
	info.FileNameLength = uint32((len(name) - 1) * 2)
	for index, unit := range name {
		binary.LittleEndian.PutUint16(buffer[int(fileRenameInfoHeaderSize)+index*2:], unit)
	}
	if err := windows.SetFileInformationByHandle(
		windows.Handle(file.Fd()),
		windows.FileRenameInfo,
		&buffer[0],
		uint32(len(buffer)),
	); err != nil {
		return fmt.Errorf("rename staged binary onto %s: %w", targetPath, err)
	}
	return nil
}

var renameFileByHandle = renameOpenFile
