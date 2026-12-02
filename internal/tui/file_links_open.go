package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// file_links_open.go handles the click half of transcript file links: mapping
// a modifier+click to the link under the cursor and opening it with the OS
// default viewer. Rendering (scanning + OSC 8) lives in file_links.go.

// fileLinkAtClick resolves the link under a click: spans are recomputed from
// the plain row text (the same scanner the renderer uses), and col is the
// zero-based cell column within the row text.
func fileLinkAtClick(lineText string, col int, cwd string) (string, bool) {
	if col < 0 {
		return "", false
	}
	for _, span := range findFileLinks(lineText, cwd) {
		startCol := lipgloss.Width(lineText[:span.start])
		endCol := lipgloss.Width(lineText[:span.end])
		if col >= startCol && col < endCol {
			return span.abs, true
		}
	}
	return "", false
}

// fileLinkClickModifier reports whether a mouse modifier means "open the link
// under the cursor" rather than select text. Ctrl works everywhere the xterm
// protocol reaches the app; Alt covers terminals that remap Command onto the
// Alt bit. Shift is deliberately excluded: it is the universal bypass that
// hands selection back to the terminal.
func fileLinkClickModifier(mod tea.KeyMod) bool {
	return mod.Contains(tea.ModCtrl) || mod.Contains(tea.ModAlt) || mod.Contains(tea.ModMeta)
}

// fileLinkClickTarget returns the absolute path of the file link under a
// modified click, or false when the click opens nothing. rows holds the plain
// text of consecutive selectable rows and index positions the clicked one; a
// single-row hit wins first, so unbroken links resolve exactly as before. Then
// up to two rows on each side are considered, and only chains of rows with
// consecutive bodyYs join (paragraph breaks never glue). Plain and
// shift-modified clicks return false so the normal selection flow proceeds.
func fileLinkClickTarget(rows []transcriptSelectableLine, index int, col int, cwd string, mod tea.KeyMod) (string, bool) {
	if !fileLinkClickModifier(mod) || index < 0 || index >= len(rows) {
		return "", false
	}
	if abs, ok := fileLinkAtClick(rows[index].text, col, cwd); ok {
		return abs, true
	}
	// Gather the largest consecutive window around the click (at most two
	// rows each side): wrapped pieces only ever sit on adjacent body rows.
	lo, hi := index, index
	for lo-1 >= 0 && lo-1 >= index-2 && rows[lo-1].bodyY+1 == rows[lo].bodyY {
		lo--
	}
	for hi+1 < len(rows) && hi+1 <= index+2 && rows[hi].bodyY+1 == rows[hi+1].bodyY {
		hi++
	}
	if hi == lo {
		return "", false
	}
	windowTexts := make([]string, 0, hi-lo+1)
	for _, line := range rows[lo : hi+1] {
		windowTexts = append(windowTexts, line.text)
	}
	_, multis := planFileLinks(windowTexts, cwd)
	for _, multi := range multis {
		for _, part := range multi.parts {
			if part.line != index-lo {
				continue
			}
			startCol := lipgloss.Width(rows[index].text[:part.start])
			endCol := lipgloss.Width(rows[index].text[:part.end])
			if col >= startCol && col < endCol {
				return multi.abs, true
			}
		}
	}
	return "", false
}

// fileLinkOpenCmd opens a file link in a tea.Cmd, so Update never blocks on the
// OS viewer (rundll32 can take a long time when the target app is busy). A
// failure comes back as fileLinkOpenFailedMsg.
//
// Executables and launchers are refused before the viewer ever runs (see
// fileLinkBlockedReason): the refusal comes back through the same
// fileLinkOpenFailedMsg path, so the user gets the short Portuguese notice
// instead of an execution.
func fileLinkOpenCmd(path string) tea.Cmd {
	if err := fileLinkBlockedReason(path); err != nil {
		return func() tea.Msg {
			return fileLinkOpenFailedMsg{err: err}
		}
	}
	return openWithViewerCmd(path, func(err error) tea.Msg {
		return fileLinkOpenFailedMsg{err: err}
	})
}

// errFileLinkUnsafeType is the short Portuguese refusal shown when a link
// names an executable or launcher instead of opening it.
var errFileLinkUnsafeType = errors.New("tipo de arquivo não é aberto por segurança")

// fileLinkCommonDangerousExts denylists the executable and launcher
// extensions the OS viewers would run instead of showing on every platform:
// `open` executes .command in a terminal on macOS, xdg-open dispatches
// .desktop on Linux, and rundll32 runs the Windows set. A denylist (not an
// allowlist) is the smallest correct fix here because links may name any
// legitimate kind of file (.go, .md, .png, .mov, directories); an allowlist
// would break opening real work files.
var fileLinkCommonDangerousExts = map[string]bool{
	".exe": true, ".com": true, ".scr": true, ".pif": true,
	".lnk": true, ".cpl": true, ".msc": true, ".msi": true,
	".msp": true, ".mst": true, ".hta": true, ".jar": true,
	".gadget": true, ".command": true, ".desktop": true, ".app": true,
	".application": true, ".appref-ms": true, ".settingcontent-ms": true,
	".scf": true, ".url": true, ".website": true, ".library-ms": true,
	".searchconnector-ms": true, ".webloc": true, ".inetloc": true,
	".fileloc": true, ".terminal": true, ".tool": true,
	".workflow": true, ".xbap": true, ".shb": true, ".msix": true,
	".appx": true, ".msixbundle": true, ".appxbundle": true,
}

// fileLinkWindowsOnlyDangerousExts denylists script and code extensions the
// Windows viewer executes (via rundll32/WSH association) that are legitimate
// code elsewhere: on macOS and Linux a .js or .py opens in the editor as
// plain text. Kept apart from the common set so the Unix branches keep
// opening real work files.
var fileLinkWindowsOnlyDangerousExts = map[string]bool{
	".js": true, ".jse": true, ".vbs": true, ".vbe": true,
	".wsf": true, ".wsh": true, ".ps1": true, ".psm1": true,
	".reg": true, ".py": true, ".pyw": true, ".bat": true, ".cmd": true,
}

// fileLinkNormExtForGOOS is the GOOS-injectable extension normalization, so
// both branches are testable on any host. On Windows the basename is cut at
// the first ':' (an NTFS alternate data stream: "x.exe::$DATA" and
// "x.exe:stream" must match ".exe"). A drive-relative spelling without a
// separator after the drive (C:foo.exe::$DATA) keeps the drive colon inside
// the basename, so the drive prefix is stripped before looking for the ADS
// colon; otherwise the cut would stop at the drive and the name would pass
// with an empty extension. The cut runs before the denylist comparison,
// never after: a shape-based match on the uncut spelling would let the
// stream suffix smuggle the extension past the list.
func fileLinkNormExtForGOOS(goos, path string) string {
	base := path
	if goos == "windows" {
		// Split on both separators: the test host may spell a Windows path
		// while running on another OS, where filepath.Base would not split
		// the backslash. On real Windows this matches filepath.Base.
		if i := strings.LastIndexAny(base, `/\`); i >= 0 {
			base = base[i+1:]
		} else if len(base) >= 2 && base[1] == ':' && isASCIIDriveLetter(base[0]) {
			base = base[2:]
		}
		if i := strings.Index(base, ":"); i >= 0 {
			base = base[:i]
		}
	} else {
		base = filepath.Base(base)
	}
	base = strings.TrimRight(base, " .")
	return strings.ToLower(filepath.Ext(base))
}

// isASCIIDriveLetter reports whether c is an ASCII letter usable as a Windows
// drive designator. Only the single-byte form is a drive: multibyte runes
// never are, so a byte test (not a rune range) is exact here.
func isASCIIDriveLetter(c byte) bool {
	c |= 0x20
	return c >= 'a' && c <= 'z'
}

// fileLinkBlockedReason reports whether path must not be handed to the OS
// viewer: a denylisted extension, anything inside a macOS .app bundle
// (directories included — bundles execute), or, on Unix, a regular file with
// any execute bit set. Directories keep their execute bit (it means
// traversable, and they open in the file viewer), so only regular files are
// refused for it. A nil error means the path may open.
func fileLinkBlockedReason(path string) error {
	return fileLinkBlockedReasonForGOOS(runtime.GOOS, path)
}

// fileLinkBlockedReasonForGOOS is the single GOOS-split gate behind
// fileLinkBlockedReason, with the platform injectable so the Windows and the
// Unix branches are both testable on any host. The link name AND the resolved
// symlink target are both checked: a link named foto.png pointing at
// evil.command must not open, and on Windows — where the execute bit does
// not exist — any dangerous target behind an innocent link name is refused
// by its resolved extension. The execute bit stays a property of the target
// (os.Stat follows the link), never of the link itself.
func fileLinkBlockedReasonForGOOS(goos, path string) error {
	candidates := []string{path}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil && resolved != path {
		candidates = append(candidates, resolved)
	}
	for _, candidate := range candidates {
		if fileLinkExtBlockedForGOOS(goos, candidate) {
			return errFileLinkUnsafeType
		}
		if fileLinkInAppBundleForGOOS(goos, candidate) {
			return errFileLinkUnsafeType
		}
	}
	if goos != "windows" {
		target := path
		if err == nil {
			target = resolved
		}
		if info, statErr := os.Stat(target); statErr == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return errFileLinkUnsafeType
		}
	}
	return nil
}

// fileLinkExtBlockedForGOOS reports whether the normalized extension of path
// is denylisted on goos: the common set everywhere, plus the script/code set
// on Windows only.
func fileLinkExtBlockedForGOOS(goos, path string) bool {
	ext := fileLinkNormExtForGOOS(goos, path)
	if fileLinkCommonDangerousExts[ext] {
		return true
	}
	return goos == "windows" && fileLinkWindowsOnlyDangerousExts[ext]
}

// fileLinkInAppBundleForGOOS reports whether any path component of path is a
// macOS .app bundle (bundles execute, directories included).
func fileLinkInAppBundleForGOOS(goos, path string) bool {
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if fileLinkNormExtForGOOS(goos, part) == ".app" {
			return true
		}
	}
	return false
}

// fileLinkOpenFailedMsg reports a file link whose viewer could not be started.
type fileLinkOpenFailedMsg struct {
	err error
}

// openWithViewerCmd runs fileLinkOpener off the Update loop. It returns nil on
// success and failed(err) otherwise.
func openWithViewerCmd(path string, failed func(error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		if err := fileLinkOpener(path); err != nil {
			return failed(err)
		}
		return nil
	}
}

// fileLinkOpener opens a verified-existing path with the OS default viewer.
// Replaced by a fake in tests; never receives a shell string.
var fileLinkOpener = func(path string) error {
	name, args := fileLinkOpenCommand(runtime.GOOS, path)
	return runFileLinkOpener(name, args...)
}

// runFileLinkOpener executes the viewer without a shell: the path always
// travels as argv, never interpolated into a command line.
var runFileLinkOpener = func(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

// fileLinkOpenCommand maps the platform to its default file viewer. Windows
// gets the percent-encoded file:// URL (rundll32 splits raw spaces itself),
// macOS and Linux get the raw path as a single argv — never through a shell.
func fileLinkOpenCommand(goos string, absPath string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{absPath}
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", fileLinkURL(absPath)}
	default:
		return "xdg-open", []string{absPath}
	}
}
