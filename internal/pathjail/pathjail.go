// Package pathjail confines file operations to a directory tree.
//
// It exists because the obvious guard does not work. Checking a path with
// Lstat and then handing the same string to MkdirAll, CreateTemp, Rename or
// Remove is two independent resolutions with a gap between them, and every
// operation after the check re-resolves the ANCESTORS as well. A store that
// verified only its own directory and file was therefore writable outside its
// tree whenever any component above them was a link: the check passed, and the
// syscall that followed went somewhere else.
//
// On Windows the same guard failed for a second, independent reason. A junction
// is a reparse point but NOT a symlink, so os.Lstat reports it as ModeIrregular
// with ModeSymlink clear, and a guard testing only ModeSymlink returns "not a
// link" when pointed straight at one. Junctions also need no privilege to
// create, unlike Windows symlinks, so this is reachable by exactly the
// unprivileged user a workspace guard is meant to contain.
//
// The fix for both is to stop naming things by path. Open a handle on the root
// once and address everything below it relative to that handle, so the kernel
// resolves each component against an object that cannot be swapped underneath.
// os.Root is that handle: it refuses any component that would escape, including
// a Windows reparse point, and it is the same idea the sandbox uses for ACL
// materialization.
package pathjail

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrEscapes reports a target that is not inside the root it was confined to.
// Returned before anything is opened, so a caller cannot act on the path first.
var ErrEscapes = errors.New("path escapes its root")

// ErrReparse reports a link or reparse point where a real file or directory was
// required.
var ErrReparse = errors.New("refusing to write through a link")

// randomBytes fills b with cryptographic randomness. A variable rather than a
// direct crypto/rand call so a test can force the name collision that exercises
// the O_EXCL retry below — the branch that matters, and one a real random source
// will not reach on demand.
var randomBytes = rand.Read

// CreateFileExclusive creates name relative to the workspace root (for example
// "qg-media/20261203-153000-model.png"), creating any missing parent
// directories, and returns it open for streaming writes with the cleaned
// relative path.
//
// An existing name is never truncated or replaced: the caller gets an error
// wrapping fs.ErrExist and picks another name (usually by adding a suffix).
// Absolute names, ".." escapes, and links anywhere along the path —
// including a link planted at an intermediate directory — are refused with
// ErrEscapes or ErrReparse before anything is created. The final MkdirAll
// and OpenFile still go through the handle, so a link swapped in between
// the checks and the creates is refused by the kernel instead of followed;
// such a race only changes a precise ErrReparse into a plain refusal.
func CreateFileExclusive(handle *os.Root, name string) (*os.File, string, error) {
	if name == "" {
		return nil, "", fmt.Errorf("%w: no file to create", ErrEscapes)
	}
	cleaned := filepath.Clean(name)
	// Lexical boundary first, before the handle is involved. filepath.IsAbs
	// misses a bare root without a volume ("\\x" on Windows), so test the
	// separator explicitly; filepath.VolumeName catches drive letters, UNC
	// shares, and drive-relative spellings. "." names the root itself,
	// which is a directory, not a file to create.
	if cleaned == "." || filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" ||
		(len(cleaned) > 0 && os.IsPathSeparator(cleaned[0])) {
		return nil, "", fmt.Errorf("%w: %q is not inside the workspace", ErrEscapes, name)
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return nil, "", fmt.Errorf("%w: %q escapes the workspace", ErrEscapes, name)
	}
	// Walk the parent chain against the handle: an absent component ends the
	// walk (MkdirAll creates the rest below), a link refuses the whole
	// create, anything else must already be a directory to descend into.
	// This is a precise error up front; the handle remains the race-safe
	// backstop if the tree changes underneath us.
	dir := filepath.Dir(cleaned)
	if dir != "." {
		prefix := ""
		for _, component := range strings.Split(dir, string(filepath.Separator)) {
			if prefix == "" {
				prefix = component
			} else {
				prefix = prefix + string(filepath.Separator) + component
			}
			info, err := handle.Lstat(prefix)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					break
				}
				return nil, "", fmt.Errorf("inspect %s: %w", prefix, err)
			}
			if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				return nil, "", fmt.Errorf("%w: %s", ErrReparse, prefix)
			}
			if !info.IsDir() {
				return nil, "", fmt.Errorf("%w: %s is a file, not a directory", fs.ErrExist, prefix)
			}
		}
		// Deliverable permissions, like the other files qg creates in the
		// workspace (see file_commit.go): the output may go to a landing
		// page or git, so 0644/0755 instead of the temp-file 0600/0700.
		if err := handle.MkdirAll(dir, 0o755); err != nil {
			return nil, "", fmt.Errorf("create parent directories for %s: %w", cleaned, err)
		}
	}
	// The terminal component gets the same treatment: a link is refused as
	// a link (not merely as "exists"), and anything else already there is
	// reported so the caller can pick another name. O_EXCL below still
	// arbitrates a create raced between this check and the open.
	if info, err := handle.Lstat(cleaned); err == nil {
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, "", fmt.Errorf("%w: %s", ErrReparse, cleaned)
		}
		return nil, "", fmt.Errorf("%w: %s already exists", fs.ErrExist, cleaned)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, "", fmt.Errorf("inspect %s: %w", cleaned, err)
	}
	file, err := handle.OpenFile(cleaned, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, "", fmt.Errorf("%w: %s already exists", fs.ErrExist, cleaned)
		}
		return nil, "", err
	}
	return file, cleaned, nil
}

// CreateTemp makes an O_EXCL temp file named prefix.<random>suffix inside dir,
// relative to handle, and returns it with its relative path.
//
// O_EXCL rather than a fixed name: a link planted at a predictable temp path
// between the check and the create is the same race this package exists to
// close, and O_EXCL makes the kernel refuse it rather than us.
func CreateTemp(handle *os.Root, dir, prefix, suffix string) (*os.File, string, error) {
	// prefix and suffix are NAME fragments, not path fragments. A separator or a
	// "."/".." in either would relocate the file out of dir — a prefix of
	// "../escaped", or a suffix of ".tmp/../evil" that also erases the random
	// component and with it the O_EXCL unpredictability the file relies on.
	// Reject them up front so the file lands where dir promises.
	for _, fragment := range []string{prefix, suffix} {
		if strings.ContainsAny(fragment, `/\`) || fragment == "." || fragment == ".." {
			return nil, "", fmt.Errorf("%w: temporary name fragment %q must be a single path component", ErrEscapes, fragment)
		}
	}
	for attempt := 0; attempt < 10; attempt++ {
		noise := make([]byte, 8)
		if _, err := randomBytes(noise); err != nil {
			return nil, "", fmt.Errorf("generate a temporary name: %w", err)
		}
		relative := filepath.Join(dir, prefix+"."+hex.EncodeToString(noise)+suffix)
		file, err := handle.OpenFile(relative, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return file, relative, nil
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return nil, "", err
	}
	return nil, "", errors.New("could not create a temporary file with an unused name")
}
