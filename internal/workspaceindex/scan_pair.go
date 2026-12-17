package workspaceindex

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

type ScanPairResult struct {
	Summary Summary
	Err     error
}

type scanPairState struct {
	maxFiles            int
	maxDepth            int
	maxDirs             int
	maxBytesPerFileName int
	files               []File
	dirs                map[string]struct{}
	maxDepthSeen        int
	truncated           bool
	stopped             bool
	err                 error
}

func ScanPair(root string, firstOptions Options, secondOptions Options) (ScanPairResult, ScanPairResult) {
	results := scanVariants(root, firstOptions, secondOptions)
	return results[0], results[1]
}

func scanVariants(root string, optionsList ...Options) []ScanPairResult {
	results := make([]ScanPairResult, len(optionsList))
	cleanRoot, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		for index := range results {
			results[index].Err = err
		}
		return results
	}
	cleanRoot = filepath.Clean(cleanRoot)
	states := make([]*scanPairState, 0, len(optionsList))
	for _, options := range optionsList {
		states = append(states, newScanPairState(options))
	}
	maxDirs := 0
	for _, state := range states {
		if state.maxDirs > 0 && (maxDirs == 0 || state.maxDirs < maxDirs) {
			maxDirs = state.maxDirs
		}
	}
	dirsVisited := 0
	allStopped := func() bool {
		for _, state := range states {
			if !state.stopped {
				return false
			}
		}
		return len(states) > 0
	}

	walkErr := filepath.WalkDir(cleanRoot, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			for _, state := range states {
				if state.stopped {
					continue
				}
				state.truncated = true
				if current == cleanRoot {
					state.err = walkErr
				}
			}
			if current == cleanRoot {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if current == cleanRoot {
			return nil
		}

		rel, relErr := filepath.Rel(cleanRoot, current)
		if relErr != nil {
			for _, state := range states {
				if state.stopped {
					continue
				}
				state.truncated = true
				state.err = relErr
			}
			return relErr
		}
		rel = filepath.ToSlash(rel)

		if entry.IsDir() {
			if ShouldSkipDir(entry.Name()) || isSymlink(entry) {
				return filepath.SkipDir
			}
			depth := pathDepth(rel)
			enter := false
			for _, state := range states {
				if state.stopped {
					continue
				}
				if depth > state.maxDepth {
					state.truncated = true
					continue
				}
				enter = true
			}
			if !enter {
				return filepath.SkipDir
			}
			if maxDirs > 0 && dirsVisited >= maxDirs {
				for _, state := range states {
					if !state.stopped {
						state.truncated = true
					}
				}
				return errStopWalk
			}
			dirsVisited++
			for _, state := range states {
				if state.stopped || depth > state.maxDepth {
					continue
				}
				if depth > state.maxDepthSeen {
					state.maxDepthSeen = depth
				}
				state.dirs[rel] = struct{}{}
			}
		} else {
			if isSymlink(entry) || ShouldSkipFile(rel) {
				return nil
			}
			depth := FileDepth(rel)
			size := int64(0)
			if info, err := entry.Info(); err == nil {
				size = info.Size()
			}
			ext := strings.ToLower(path.Ext(rel))
			for _, state := range states {
				if state.stopped {
					continue
				}
				if depth > state.maxDepth {
					state.truncated = true
					continue
				}
				if depth > state.maxDepthSeen {
					state.maxDepthSeen = depth
				}
				if state.maxBytesPerFileName > 0 && len(rel) > state.maxBytesPerFileName {
					state.truncated = true
					continue
				}
				if len(state.files) >= state.maxFiles {
					state.truncated = true
					state.stopped = true
					continue
				}
				state.files = append(state.files, File{
					Path:      rel,
					Name:      path.Base(rel),
					Ext:       ext,
					Language:  LanguageForPath(rel),
					Size:      size,
					Depth:     depth,
					Important: IsImportantPath(rel),
				})
			}
		}
		if allStopped() {
			return errStopWalk
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStopWalk) {
		for _, state := range states {
			if !state.stopped && state.err == nil {
				state.err = walkErr
			}
		}
	}
	for index, state := range states {
		results[index] = scanPairResult(cleanRoot, state)
	}
	return results
}

func newScanPairState(options Options) *scanPairState {
	maxFiles := options.MaxFiles
	if maxFiles <= 0 {
		maxFiles = DefaultMaxFiles
	}
	maxDepth := options.MaxDepth
	if maxDepth < 0 {
		maxDepth = DefaultMaxDepth
	}
	return &scanPairState{
		maxFiles:            maxFiles,
		maxDepth:            maxDepth,
		maxDirs:             options.MaxDirs,
		maxBytesPerFileName: options.MaxBytesPerFileName,
		files:               []File{},
		dirs:                map[string]struct{}{},
	}
}

func scanPairResult(root string, state *scanPairState) ScanPairResult {
	SortFiles(state.files)
	return ScanPairResult{
		Summary: Summary{
			Root:            root,
			Files:           state.files,
			LanguageCounts:  languageCounts(state.files),
			ExtensionCounts: extensionCounts(state.files),
			TotalFiles:      len(state.files),
			DirectoryCount:  len(state.dirs),
			MaxDepth:        state.maxDepthSeen,
			Truncated:       state.truncated,
		},
		Err: state.err,
	}
}
