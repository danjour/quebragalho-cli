package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspaceindex"
)

var ignoredDirectories = map[string]bool{
	".git":         true,
	"node_modules": true,
	"dist":         true,
	"build":        true,
	".next":        true,
	".turbo":       true,
	"coverage":     true,
	".cache":       true,
	"tmp":          true,
	"temp":         true,
}

func normalizeWorkspaceRoot(workspaceRoot string) string {
	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return workspaceRoot
	}
	return root
}

func unsafeMode(options RunOptions) bool {
	return options.PermissionMode == string(sandbox.PermissionUnsafe)
}

type rootedResolvedPath struct {
	absolutePath     string
	relativePath     string
	rootPath         string
	rootRelativePath string
}

func containedPathRelative(root string, target string) (string, bool) {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return "", false
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", false
	}
	return relative, true
}

func rootedResolutionFor(root string, absolutePath string, relativePath string) (rootedResolvedPath, error) {
	resolved := rootedResolvedPath{absolutePath: absolutePath, relativePath: relativePath}
	canonicalRoot, err := filepath.Abs(root)
	if err != nil {
		return resolved, err
	}
	canonicalRoot, err = filepath.EvalSymlinks(canonicalRoot)
	if err != nil {
		return resolved, err
	}
	rootRelative, ok := containedPathRelative(canonicalRoot, absolutePath)
	if ok {
		resolved.rootPath = canonicalRoot
		resolved.rootRelativePath = rootRelative
	}
	return resolved, nil
}

func resolveScopedRootedPathWithResolver(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool, useReadRoots bool, resolver func(string, string, bool) (string, string, error)) (rootedResolvedPath, error) {
	if requestedPath == "" || !filepath.IsAbs(requestedPath) || scope == nil {
		absolutePath, relativePath, err := resolver(workspaceRoot, requestedPath, unsafe)
		if err != nil {
			return rootedResolvedPath{}, err
		}
		return rootedResolutionFor(workspaceRoot, absolutePath, relativePath)
	}
	var roots []string
	var err error
	if useReadRoots {
		roots, err = scopedReadRoots(workspaceRoot, scope)
	} else {
		roots, err = scopedRoots(workspaceRoot, scope)
	}
	if err != nil {
		return rootedResolvedPath{}, err
	}
	var firstErr error
	var firstUnrooted rootedResolvedPath
	hasUnrooted := false
	for index, root := range roots {
		candidate := sandbox.NormalizePrefixForRoot(requestedPath, root)
		absolutePath, relativePath, err := resolver(root, candidate, unsafe)
		if err == nil {
			if index > 0 {
				relativePath = absolutePath
			}
			resolved, rootedErr := rootedResolutionFor(root, absolutePath, relativePath)
			if rootedErr != nil {
				if firstErr == nil {
					firstErr = rootedErr
				}
				continue
			}
			if resolved.rootPath != "" {
				return resolved, nil
			}
			if !unsafe {
				if firstErr == nil {
					firstErr = outsideWorkspaceError(requestedPath)
				}
				continue
			}
			if !hasUnrooted {
				firstUnrooted = resolved
				hasUnrooted = true
			}
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if hasUnrooted {
		return firstUnrooted, nil
	}
	return rootedResolvedPath{}, firstErr
}

func resolveScopedReadRootedPath(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) (rootedResolvedPath, error) {
	if spillPath, ok := resolveSpillReadPath(requestedPath); ok {
		resolved := rootedResolvedPath{absolutePath: spillPath, relativePath: spillPath}
		root, err := filepath.EvalSymlinks(spillRootPath())
		if err != nil {
			return rootedResolvedPath{}, err
		}
		rootRelative, contained := containedPathRelative(root, spillPath)
		if !contained {
			return rootedResolvedPath{}, fmt.Errorf("%s must stay inside the spill directory", requestedPath)
		}
		resolved.rootPath = root
		resolved.rootRelativePath = rootRelative
		return resolved, nil
	}
	return resolveScopedRootedPathWithResolver(workspaceRoot, scope, requestedPath, unsafe, true, resolveWorkspacePath)
}

func resolveScopedRootedPath(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) (rootedResolvedPath, error) {
	return resolveScopedRootedPathWithResolver(workspaceRoot, scope, requestedPath, unsafe, false, resolveWorkspacePath)
}

func resolveScopedTargetRootedPath(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) (rootedResolvedPath, error) {
	return resolveScopedRootedPathWithResolver(workspaceRoot, scope, requestedPath, unsafe, false, resolveWorkspaceTargetPath)
}

func resolveWorkspacePath(workspaceRoot string, requestedPath string, unsafe bool) (string, string, error) {
	if requestedPath == "" {
		requestedPath = "."
	}

	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}

	target := requestedPath
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}

	target, err = filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", "", err
	}

	relative, err := filepath.Rel(root, target)
	if err != nil {
		return crossVolumeTarget(target, requestedPath, unsafe)
	}
	if !unsafe && (relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative)) {
		return "", "", outsideWorkspaceError(requestedPath)
	}
	if relative == "." {
		return target, ".", nil
	}
	return target, filepath.ToSlash(relative), nil
}

func resolveWorkspaceTargetPath(workspaceRoot string, requestedPath string, unsafe bool) (string, string, error) {
	if requestedPath == "" {
		requestedPath = "."
	}

	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}

	target := requestedPath
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	if err := recheckWorkspaceWriteTarget(root, target, unsafe); err != nil {
		return "", "", err
	}

	existing := target
	missingSegments := []string{}
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		} else if os.IsNotExist(err) {
			parent := filepath.Dir(existing)
			if parent == existing {
				return "", "", err
			}
			missingSegments = append([]string{filepath.Base(existing)}, missingSegments...)
			existing = parent
			continue
		} else {
			return "", "", err
		}
	}

	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", "", err
	}
	for _, segment := range missingSegments {
		resolved = filepath.Join(resolved, segment)
	}

	relative, err := filepath.Rel(root, resolved)
	if err != nil {
		return crossVolumeTarget(resolved, requestedPath, unsafe)
	}
	if !unsafe && (relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative)) {
		return "", "", outsideWorkspaceError(requestedPath)
	}
	if relative == "." {
		return resolved, ".", nil
	}
	return resolved, filepath.ToSlash(relative), nil
}

func recheckWorkspaceWriteTarget(workspaceRoot string, requestedPath string, unsafe bool) error {
	if requestedPath == "" {
		requestedPath = "."
	}

	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}

	target := requestedPath
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}

	walkRoot := root
	relative, err := filepath.Rel(root, target)
	if err != nil {
		if _, _, refusal := crossVolumeTarget(target, requestedPath, unsafe); refusal != nil {
			return refusal
		}
		walkRoot = filepath.VolumeName(target) + string(filepath.Separator)
		if relative, err = filepath.Rel(walkRoot, target); err != nil {
			return outsideWorkspaceError(requestedPath)
		}
	}
	if !unsafe && (relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative)) {
		return outsideWorkspaceError(requestedPath)
	}
	if relative == "." {
		return nil
	}

	current := walkRoot
	for _, segment := range strings.Split(filepath.Clean(relative), string(filepath.Separator)) {
		if segment == "." || segment == "" {
			continue
		}

		current = filepath.Join(current, segment)
		info, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			symlinkRelative, err := filepath.Rel(root, current)
			if err != nil {
				symlinkRelative = current
			}
			return fmt.Errorf("%s must not traverse symlink %s", requestedPath, filepath.ToSlash(symlinkRelative))
		}
	}

	return nil
}

func outsideWorkspaceError(requestedPath string) error {
	return fmt.Errorf("%s must stay inside the workspace", requestedPath)
}

func crossVolumeTarget(target string, requestedPath string, unsafe bool) (string, string, error) {
	if !unsafe {
		return "", "", outsideWorkspaceError(requestedPath)
	}
	return target, filepath.ToSlash(target), nil
}

func shouldSkipDirectory(name string) bool {
	return ignoredDirectories[name] || workspaceindex.ShouldSkipDir(name)
}

func shouldSkipWorkspaceFile(path string) bool {
	return workspaceindex.ShouldSkipFile(path)
}

type PathScope interface {
	Roots() []string
}

type readPathScope interface {
	ReadRoots() []string
}

func scopedRoots(workspaceRoot string, scope PathScope) ([]string, error) {
	if scope == nil {
		return []string{workspaceRoot}, nil
	}
	roots := scope.Roots()
	if len(roots) == 0 {
		return nil, fmt.Errorf("invalid path scope: no write roots configured")
	}
	return roots, nil
}

func scopedReadRoots(workspaceRoot string, scope PathScope) ([]string, error) {
	if scope == nil {
		return []string{workspaceRoot}, nil
	}
	if reader, ok := scope.(readPathScope); ok {
		roots := reader.ReadRoots()
		if len(roots) == 0 {
			return nil, fmt.Errorf("invalid path scope: no read roots configured")
		}
		return roots, nil
	}
	return scopedRoots(workspaceRoot, scope)
}

func resolveScopedReadPath(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) (string, string, error) {
	if spillPath, ok := resolveSpillReadPath(requestedPath); ok {
		return spillPath, spillPath, nil
	}
	if requestedPath == "" || !filepath.IsAbs(requestedPath) || scope == nil {
		return resolveWorkspacePath(workspaceRoot, requestedPath, unsafe)
	}
	roots, err := scopedReadRoots(workspaceRoot, scope)
	if err != nil {
		return "", "", err
	}
	var firstErr error
	for index, root := range roots {
		candidate := sandbox.NormalizePrefixForRoot(requestedPath, root)
		absolute, relative, err := resolveWorkspacePath(root, candidate, unsafe)
		if err == nil {
			if index > 0 {
				return absolute, absolute, nil
			}
			return absolute, relative, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", "", firstErr
}

func resolveScopedPath(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) (string, string, error) {
	if requestedPath == "" || !filepath.IsAbs(requestedPath) || scope == nil {
		return resolveWorkspacePath(workspaceRoot, requestedPath, unsafe)
	}
	roots, err := scopedRoots(workspaceRoot, scope)
	if err != nil {
		return "", "", err
	}
	var firstErr error
	for index, root := range roots {
		candidate := sandbox.NormalizePrefixForRoot(requestedPath, root)
		absolute, relative, err := resolveWorkspacePath(root, candidate, unsafe)
		if err == nil {
			if index > 0 {
				return absolute, absolute, nil
			}
			return absolute, relative, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", "", firstErr
}

func recheckScopedWriteTarget(workspaceRoot string, scope PathScope, requestedPath string, unsafe bool) error {
	if requestedPath == "" || !filepath.IsAbs(requestedPath) || scope == nil {
		return recheckWorkspaceWriteTarget(workspaceRoot, requestedPath, unsafe)
	}
	roots, err := scopedRoots(workspaceRoot, scope)
	if err != nil {
		return err
	}
	var firstErr error
	for _, root := range roots {
		candidate := sandbox.NormalizePrefixForRoot(requestedPath, root)
		err := recheckWorkspaceWriteTarget(root, candidate, unsafe)
		if err == nil {
			return nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
