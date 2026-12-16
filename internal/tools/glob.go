package tools

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

type globTool struct {
	baseTool
	workspaceRoot string
	scope         PathScope
}

func (globTool) outputCategory(map[string]any) outputCategory { return outputCategorySearch }

func NewScopedGlobTool(workspaceRoot string, scope PathScope) Tool {
	return globTool{
		baseTool: baseTool{
			name:        "glob",
			description: "Find files by glob pattern inside the workspace or an explicitly granted extra root.",
			parameters: Schema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"pattern":      {Type: "string", Description: `Glob pattern to match, for example "**/*.go".`},
					"cwd":          {Type: "string", Description: "Directory to scan. Relative paths stay in the workspace; use an absolute path to scan a granted extra root. Defaults to workspace root.", Default: "."},
					"limit":        {Type: "integer", Description: "Maximum matches to return.", Default: 100, Minimum: intPtr(1), Maximum: intPtr(1000)},
					"include_dirs": {Type: "boolean", Description: "Whether directory matches should be included.", Default: false},
				},
				Required:             []string{"pattern"},
				AdditionalProperties: false,
			},
			safety:       readOnlySafety("Finds matching paths without reading contents or modifying files."),
			capabilities: ToolCapabilities{Effect: EffectReadOnly, ThreadSafe: true, ResourceKeys: scopedScanResourceKeysForRoot(workspaceRoot, scope)},
		},
		workspaceRoot: normalizeWorkspaceRoot(workspaceRoot),
		scope:         scope,
	}
}

func (tool globTool) Run(ctx context.Context, args map[string]any) Result {
	return tool.runWith(ctx, args, readExcluder{}, true, false)
}

func (tool globTool) RunWithOptions(ctx context.Context, args map[string]any, options RunOptions) Result {
	exclude := readExcluder{}
	if options.Sandbox != nil {
		exclude = sandboxReadExcluder(options.Sandbox)
	}
	return tool.runWith(ctx, args, exclude, false, unsafeMode(options))
}

func (tool globTool) RunWithSandbox(ctx context.Context, args map[string]any, engine *sandbox.Engine) Result {
	return tool.runWith(ctx, args, sandboxReadExcluder(engine), true, false)
}

func (tool globTool) runWith(ctx context.Context, args map[string]any, exclude readExcluder, directBudget bool, unsafe bool) Result {
	pattern, err := aliasedStringArg(args, []string{"pattern", "glob", "match", "query", "expression"}, "", true, false)
	if err != nil {
		return errorResult("Error: Invalid arguments for glob: " + err.Error())
	}
	cwd, err := aliasedStringArg(args, []string{"cwd", "dir", "directory", "path"}, ".", false, true)
	if err != nil {
		return errorResult("Error: Invalid arguments for glob: " + err.Error())
	}
	if cwd == "" {
		cwd = "."
	}
	limit, err := intArg(args, "limit", 100, 1, 1000)
	if err != nil {
		return errorResult("Error: Invalid arguments for glob: " + err.Error())
	}
	includeDirs, err := boolArg(args, "include_dirs", false)
	if err != nil {
		return errorResult("Error: Invalid arguments for glob: " + err.Error())
	}

	root, displayRoot, err := resolveScopedReadPath(tool.workspaceRoot, tool.scope, cwd, unsafe)
	if err != nil {
		return errorResult("Error running glob " + fmt.Sprintf("%q", pattern) + ": " + err.Error())
	}
	matcher, err := compileGlob(pattern)
	if err != nil {
		return errorResult("Error running glob " + fmt.Sprintf("%q", pattern) + ": " + err.Error())
	}

	matches, err := scanGlobWithPattern(ctx, root, displayRoot, pattern, matcher, includeDirs, exclude)
	if err != nil {
		if res, ok := searchCancelledResult("glob", err); ok {
			return res
		}
		return errorResult("Error running glob " + fmt.Sprintf("%q", pattern) + ": " + err.Error())
	}
	if len(matches) == 0 {
		return okResult("No matches found for " + pattern)
	}

	sort.Strings(matches)
	totalMatches := len(matches)
	truncated := totalMatches > limit
	if truncated {
		matches = matches[:limit]
	}
	output := strings.Join(matches, "\n")
	if truncated {
		output += fmt.Sprintf("\n\n[truncated: showing first %d of %d matches; increase limit or narrow cwd/pattern]", len(matches), totalMatches)
	}
	meta := map[string]string{}
	meta["pattern"] = pattern
	if truncated {
		meta["truncated"] = "true"
		meta["truncation_reason"] = "limit"
	}

	result := Result{
		Status:    StatusOK,
		Output:    output,
		Truncated: truncated,
		Meta:      meta,
	}
	if directBudget {
		return applyLegacyByteBudgetToResult(result, searchOutputBudgetBytes, "increase limit or narrow cwd/pattern")
	}
	return result
}

func scanGlobWithPattern(ctx context.Context, root string, displayRoot string, pattern string, matcher *regexp.Regexp, includeDirs bool, exclude readExcluder) ([]string, error) {
	matches := []string{}
	walkRoot := root
	if pattern != "" {
		components, allLiteral, ok := globLiteralPrefix(pattern)
		if ok && len(components) > 0 {
			if allLiteral {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				return globLiteralMatches(root, displayRoot, components, matcher, includeDirs, exclude), nil
			}
			dirPath, ok := literalPrefixDirPath(root, components, exclude)
			if !ok {
				return matches, nil
			}
			walkRoot = dirPath
		}
	}
	err := filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == walkRoot {
			return nil
		}
		if entry.IsDir() && shouldSkipDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.IsDir() && exclude.dirExcluded(path) {
			return filepath.SkipDir
		}
		if entry.IsDir() && !includeDirs {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		normalized := filepath.ToSlash(relative)
		if !entry.IsDir() && shouldSkipWorkspaceFile(normalized) {
			return nil
		}
		if exclude.fileExcluded(path) {
			return nil
		}
		if matcher.MatchString(normalized) {
			match := normalized
			if filepath.IsAbs(displayRoot) {
				match = filepath.ToSlash(filepath.Join(displayRoot, relative))
			}
			matches = append(matches, match)
		}
		return nil
	})
	return matches, err
}

func globLiteralPrefix(pattern string) ([]string, bool, bool) {
	parts := strings.Split(filepath.ToSlash(pattern), "/")
	prefix := []string{}
	for _, part := range parts {
		if strings.ContainsAny(part, "*?") {
			break
		}
		if part == "" || part == "." || part == ".." {
			return nil, false, false
		}
		prefix = append(prefix, part)
	}
	return prefix, len(prefix) == len(parts), true
}

func literalPrefixDirPath(root string, components []string, exclude readExcluder) (string, bool) {
	current := root
	for _, component := range components {
		current = filepath.Join(current, component)
		if shouldSkipDirectory(component) || exclude.dirExcluded(current) {
			return "", false
		}
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() {
			return "", false
		}
	}
	return current, true
}

func globLiteralMatches(root string, displayRoot string, components []string, matcher *regexp.Regexp, includeDirs bool, exclude readExcluder) []string {
	dirPath, ok := literalPrefixDirPath(root, components[:len(components)-1], exclude)
	if !ok {
		return nil
	}
	last := components[len(components)-1]
	candidate := filepath.Join(dirPath, last)
	info, err := os.Lstat(candidate)
	if err != nil {
		return nil
	}
	relative, err := filepath.Rel(root, candidate)
	if err != nil {
		return nil
	}
	normalized := filepath.ToSlash(relative)
	match := normalized
	if filepath.IsAbs(displayRoot) {
		match = filepath.ToSlash(filepath.Join(displayRoot, relative))
	}
	if info.IsDir() {
		if !includeDirs {
			return nil
		}
		if shouldSkipDirectory(last) || exclude.dirExcluded(candidate) || exclude.fileExcluded(candidate) {
			return nil
		}
		if matcher.MatchString(normalized) {
			return []string{match}
		}
		return nil
	}
	if shouldSkipWorkspaceFile(normalized) || exclude.fileExcluded(candidate) {
		return nil
	}
	if matcher.MatchString(normalized) {
		return []string{match}
	}
	return nil
}

func compileGlob(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	return regexp.Compile("^" + globToRegexp(filepath.ToSlash(pattern)) + "$")
}

func globToRegexp(pattern string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		char := pattern[index]
		switch char {
		case '*':
			if index+1 < len(pattern) && pattern[index+1] == '*' {
				index++
				if index+1 < len(pattern) && pattern[index+1] == '/' {
					index++
					builder.WriteString("(?:.*/)?")
				} else {
					builder.WriteString(".*")
				}
			} else {
				builder.WriteString("[^/]*")
			}
		case '?':
			builder.WriteString("[^/]")
		default:
			builder.WriteString(regexp.QuoteMeta(string(char)))
		}
	}
	return builder.String()
}
