package tools

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type fileTarget struct {
	absolutePath     string
	rootPath         string
	root             *os.Root
	rootRelativePath string
}

func openResolvedFileRoot(resolved rootedResolvedPath) (*os.Root, error) {
	if resolved.rootPath == "" {
		return nil, nil
	}
	return os.OpenRoot(resolved.rootPath)
}

func fileTargetForResolved(resolved rootedResolvedPath, root *os.Root) fileTarget {
	return fileTarget{
		absolutePath:     resolved.absolutePath,
		rootPath:         resolved.rootPath,
		root:             root,
		rootRelativePath: resolved.rootRelativePath,
	}
}

func rootedPathErrorOperation(op string) string {
	switch op {
	case "openat":
		return "open"
	case "statat":
		return "stat"
	case "mkdirat":
		return "mkdir"
	case "unlinkat":
		return "remove"
	}
	return op
}

func (target fileTarget) convertError(err error) error {
	if err == nil || target.root == nil {
		return err
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		return err
	}
	converted := *pathErr
	converted.Op = rootedPathErrorOperation(converted.Op)
	if converted.Path != "" && !filepath.IsAbs(converted.Path) {
		converted.Path = filepath.Join(target.rootPath, converted.Path)
	}
	return &converted
}

func (target fileTarget) openRead() (*os.File, error) {
	if target.root == nil {
		return os.Open(target.absolutePath)
	}
	file, err := target.root.Open(target.rootRelativePath)
	if err != nil {
		return nil, target.convertError(err)
	}
	return file, nil
}

func (target fileTarget) openFile(flag int, perm os.FileMode) (*os.File, error) {
	if target.root == nil {
		return os.OpenFile(target.absolutePath, flag, perm)
	}
	file, err := target.root.OpenFile(target.rootRelativePath, flag, perm)
	if err != nil {
		return nil, target.convertError(err)
	}
	return file, nil
}

func (target fileTarget) stat() (os.FileInfo, error) {
	if target.root == nil {
		return os.Stat(target.absolutePath)
	}
	info, err := target.root.Stat(target.rootRelativePath)
	if err != nil {
		return nil, target.convertError(err)
	}
	return info, nil
}

func (target fileTarget) mkdirAllParents(perm os.FileMode) error {
	if target.root == nil {
		return os.MkdirAll(filepath.Dir(target.absolutePath), perm)
	}
	if err := target.root.MkdirAll(filepath.Dir(target.rootRelativePath), perm); err != nil {
		return target.convertError(err)
	}
	return nil
}

func (target fileTarget) readFile() ([]byte, os.FileInfo, error) {
	if target.root == nil {
		content, err := os.ReadFile(target.absolutePath)
		if err != nil {
			return nil, nil, err
		}
		info, err := os.Stat(target.absolutePath)
		if err != nil {
			return nil, nil, err
		}
		return content, info, nil
	}
	content, info, err := readRootedFileAny(target.root, target.rootRelativePath)
	if err != nil {
		return nil, nil, target.convertError(err)
	}
	return content, info, nil
}

func readRootedFile(root *os.Root, relativePath string) ([]byte, os.FileInfo, error) {
	return readRootedFileMode(root, relativePath, true)
}

func readRootedFileAny(root *os.Root, relativePath string) ([]byte, os.FileInfo, error) {
	return readRootedFileMode(root, relativePath, false)
}

func readRootedFileMode(root *os.Root, relativePath string, requireRegular bool) ([]byte, os.FileInfo, error) {
	file, err := root.Open(relativePath)
	if err != nil {
		return nil, nil, err
	}
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
	}()
	openedInfo, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if requireRegular && !openedInfo.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is not a regular file", relativePath)
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, nil, err
	}
	pathInfo, err := root.Stat(relativePath)
	if err != nil || !os.SameFile(openedInfo, pathInfo) {
		return nil, nil, fmt.Errorf("%w: path identity changed", errFileChangedDuringWrite)
	}
	if err := file.Close(); err != nil {
		return nil, nil, err
	}
	closed = true
	return content, openedInfo, nil
}
