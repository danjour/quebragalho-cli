package permissionjudge

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

type commandContext struct {
	workspaceRoot string
	workdir       string
}

func newCommandContext(workspaceRoot string, cwd string) (commandContext, bool) {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		return commandContext{}, false
	}
	cleanRoot := filepath.Clean(root)
	if evaluated, err := filepath.EvalSymlinks(cleanRoot); err == nil {
		cleanRoot = evaluated
	}
	base := strings.TrimSpace(cwd)
	if base == "" {
		base = "."
	}
	workdir := base
	if !filepath.IsAbs(workdir) {
		workdir = filepath.Join(cleanRoot, workdir)
	}
	workdir = filepath.Clean(workdir)
	canonical := resolveSymlinkChain(workdir, 0)
	if canonical != "" {
		workdir = canonical
	}
	if !pathContainedIn(cleanRoot, workdir) {
		return commandContext{}, false
	}
	return commandContext{workspaceRoot: cleanRoot, workdir: workdir}, true
}

func pathContainedIn(root string, path string) bool {
	if path == root {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func canonicalWorkspacePath(arg string, ctx commandContext) (string, string, bool) {
	if strings.TrimSpace(arg) == "" {
		return "", "", false
	}
	resolved := arg
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(ctx.workdir, filepath.FromSlash(arg))
	}
	resolved = filepath.Clean(resolved)
	canonical := resolveSymlinkChain(resolved, 0)
	if canonical == "" {
		return "", "", false
	}
	if canonical != ctx.workspaceRoot && !pathContainedIn(ctx.workspaceRoot, canonical) {
		return "", "", false
	}
	rel, err := filepath.Rel(ctx.workspaceRoot, canonical)
	if err != nil {
		return "", "", false
	}
	return canonical, filepath.ToSlash(rel), true
}

func TouchesCredentialPath(path string) bool {
	return sandbox.PathTouchesCredential(path)
}

func IsProtectedWorkspacePath(rel string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel))))
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return false
	}
	if sandbox.PathTouchesProtectedMetadata(cleaned) {
		return true
	}
	first := cleaned
	if index := strings.Index(first, "/"); index >= 0 {
		first = first[:index]
	}
	loweredFirst := strings.ToLower(first)
	for _, protected := range []string{".git", ".qg", ".agents"} {
		if loweredFirst == protected {
			return true
		}
	}
	lowered := strings.ToLower(cleaned)
	return lowered == ".github/workflows" || strings.HasPrefix(lowered, ".github/workflows/")
}

func hasHiddenSegment(rel string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(rel), "/") {
		if len(segment) > 1 && strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func checkCanonicalTarget(arg string, ctx commandContext, mustBeFile bool) *ShellRejectionError {
	canonical, rel, ok := canonicalWorkspacePath(arg, ctx)
	if !ok {
		return &ShellRejectionError{Kind: ShellRejectPath, Detail: "caminho fora do workspace"}
	}
	if IsProtectedWorkspacePath(rel) {
		return &ShellRejectionError{Kind: ShellRejectProtected, Detail: rel}
	}
	if TouchesCredentialPath(rel) {
		return &ShellRejectionError{Kind: ShellRejectCredential, Detail: rel}
	}
	if hasHiddenSegment(rel) {
		return &ShellRejectionError{Kind: ShellRejectPath, Detail: "segmento oculto em " + rel}
	}
	if mustBeFile {
		info, err := os.Stat(canonical)
		if err != nil || !info.Mode().IsRegular() {
			return &ShellRejectionError{Kind: ShellRejectPath, Detail: "não é arquivo"}
		}
	}
	return nil
}

func programIsUsable(program string, ctx commandContext) bool {
	if strings.ContainsAny(program, "/\\") {
		return false
	}
	resolved, err := exec.LookPath(program)
	if err != nil {
		return false
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		return false
	}
	canonical := resolveSymlinkChain(filepath.Clean(absolute), 0)
	if canonical == "" {
		return false
	}
	return !pathContainedIn(ctx.workspaceRoot, canonical)
}

type flagSpec struct {
	bools  map[string]bool
	values map[string]bool
}

type scanResult struct {
	positionals []string
	violation   string
}

func scanFlags(args []string, spec flagSpec, allowEqualsForm bool) scanResult {
	positionals := []string{}
	index := 0
	for index < len(args) {
		arg := args[index]
		if arg == "--" {
			positionals = append(positionals, args[index+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			index++
			continue
		}
		if spec.bools[arg] {
			index++
			continue
		}
		if spec.values[arg] {
			if index+1 >= len(args) {
				return scanResult{violation: arg}
			}
			index += 2
			continue
		}
		if allowEqualsForm {
			matched := false
			for name := range spec.values {
				if strings.HasPrefix(arg, name+"=") {
					matched = true
					break
				}
			}
			if matched {
				index++
				continue
			}
		}
		return scanResult{violation: arg}
	}
	return scanResult{positionals: positionals}
}

var numericPattern = regexp.MustCompile(`^\d+$`)

func validateGrammar(fields []string, ctx commandContext) *ShellRejectionError {
	if len(fields) == 0 {
		return nil
	}
	program := fields[0]
	args := fields[1:]
	if !programIsUsable(program, ctx) {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program}
	}
	switch program {
	case "ls":
		return validateSimpleReader(args, flagSpec{bools: setOf("-l", "-a", "-la", "-al", "-h", "-1", "-R")}, ctx, false, program)
	case "cat":
		return validateSimpleReader(args, flagSpec{bools: setOf("-n")}, ctx, true, program)
	case "head", "tail":
		return validateHeadTail(args, ctx, program)
	case "wc":
		return validateSimpleReader(args, flagSpec{bools: setOf("-l", "-w", "-c")}, ctx, true, program)
	case "grep":
		return validateGrep(args, ctx)
	case "rg":
		return validateRipgrep(args, ctx)
	case "find":
		return validateFind(args, ctx)
	case "git":
		return validateGit(args, ctx)
	case "go":
		return validateGo(args, ctx)
	case "npm", "pnpm", "yarn":
		if len(args) == 1 && args[0] == "test" {
			return nil
		}
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program + " " + firstOf(args)}
	case "make":
		if len(args) == 1 && (args[0] == "test" || args[0] == "lint") {
			return nil
		}
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "make " + firstOf(args)}
	case "cargo":
		if len(args) == 1 && (args[0] == "test" || args[0] == "check") {
			return nil
		}
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "cargo " + firstOf(args)}
	case "pytest":
		return validatePytest(args, ctx)
	}
	return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program}
}

func setOf(values ...string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

func firstOf(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func validateSimpleReader(args []string, spec flagSpec, ctx commandContext, mustBeFile bool, program string) *ShellRejectionError {
	scan := scanFlags(args, spec, false)
	if scan.violation != "" {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program + " " + scan.violation}
	}
	for _, path := range scan.positionals {
		if err := checkCanonicalTarget(path, ctx, mustBeFile); err != nil {
			return err
		}
	}
	return nil
}

func validateHeadTail(args []string, ctx commandContext, program string) *ShellRejectionError {
	positionals := []string{}
	index := 0
	for index < len(args) {
		arg := args[index]
		if arg == "-n" {
			if index+1 >= len(args) || !numericPattern.MatchString(args[index+1]) {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program + " -n"}
			}
			index += 2
			continue
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: program + " " + arg}
		}
		positionals = append(positionals, arg)
		index++
	}
	for _, path := range positionals {
		if err := checkCanonicalTarget(path, ctx, true); err != nil {
			return err
		}
	}
	return nil
}

func validateGrep(args []string, ctx commandContext) *ShellRejectionError {
	spec := flagSpec{
		bools:  setOf("-n", "-i", "-l", "-c", "-w", "-E", "-F", "-v"),
		values: setOf("-e"),
	}
	scan := scanFlags(args, spec, false)
	if scan.violation != "" {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "grep " + scan.violation}
	}
	positionals := scan.positionals
	hasE := false
	for index, arg := range args {
		if arg == "-e" && index+1 < len(args) {
			hasE = true
			break
		}
	}
	if !hasE {
		if len(positionals) == 0 {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "grep"}
		}
		positionals = positionals[1:]
	}
	for _, path := range positionals {
		if err := checkCanonicalTarget(path, ctx, true); err != nil {
			return err
		}
	}
	return nil
}

func validateRipgrep(args []string, ctx commandContext) *ShellRejectionError {
	if _, ok := os.LookupEnv("RIPGREP_CONFIG_PATH"); ok {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "rg RIPGREP_CONFIG_PATH"}
	}
	spec := flagSpec{
		bools:  setOf("-n", "-i", "-l", "-c", "-w", "-F"),
		values: setOf("-e", "-t"),
	}
	scan := scanFlags(args, spec, false)
	if scan.violation != "" {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "rg " + scan.violation}
	}
	positionals := scan.positionals
	hasE := false
	for index, arg := range args {
		if arg == "-e" && index+1 < len(args) {
			hasE = true
			break
		}
	}
	if !hasE {
		if len(positionals) == 0 {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "rg recursivo"}
		}
		positionals = positionals[1:]
	}
	if len(positionals) == 0 {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "rg recursivo"}
	}
	for _, path := range positionals {
		if err := checkCanonicalTarget(path, ctx, false); err != nil {
			return err
		}
		resolved, _, ok := canonicalWorkspacePath(path, ctx)
		if ok {
			if info, statErr := os.Stat(resolved); statErr == nil && info.IsDir() {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "rg recursivo"}
			}
		}
		if err := checkCanonicalTarget(path, ctx, true); err != nil {
			return err
		}
	}
	return nil
}

func validateFind(args []string, ctx commandContext) *ShellRejectionError {
	spec := flagSpec{
		values: setOf("-name", "-iname", "-type", "-maxdepth", "-path"),
	}
	scan := scanFlags(args, spec, false)
	if scan.violation != "" {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "find " + scan.violation}
	}
	for _, path := range scan.positionals {
		if err := checkCanonicalTarget(path, ctx, false); err != nil {
			return err
		}
	}
	return nil
}

func validGoPackagePattern(arg string) bool {
	if arg == "." {
		return true
	}
	if !strings.HasPrefix(arg, "./") {
		return false
	}
	trimmed := strings.TrimSuffix(arg, "/...")
	if trimmed == "" {
		return false
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

func checkGoPackagePattern(arg string, ctx commandContext) *ShellRejectionError {
	if !validGoPackagePattern(arg) {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go pacote " + arg}
	}
	dir := filepath.Clean(strings.TrimSuffix(arg, "/..."))
	if dir == "" {
		dir = "."
	}
	if err := checkCanonicalTarget(dir, ctx, false); err != nil {
		return err
	}
	return nil
}

func validateGit(args []string, ctx commandContext) *ShellRejectionError {
	if len(args) == 0 {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git"}
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "status":
		scan := scanFlags(rest, flagSpec{bools: setOf("-s", "--short", "-b", "--branch", "--porcelain")}, false)
		if scan.violation != "" {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git status " + scan.violation}
		}
		if len(scan.positionals) > 0 {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git status " + scan.positionals[0]}
		}
		return nil
	case "diff":
		return validateGitDiffShow("diff", rest, ctx)
	case "log":
		return validateGitLog(rest)
	case "show":
		return validateGitDiffShow("show", rest, ctx)
	}
	return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git " + sub}
}

func validateGitLog(args []string) *ShellRejectionError {
	index := 0
	for index < len(args) {
		arg := args[index]
		switch {
		case arg == "--oneline" || arg == "--stat":
			index++
		case arg == "-n":
			if index+1 >= len(args) || !numericPattern.MatchString(args[index+1]) {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git log -n"}
			}
			index += 2
		case strings.HasPrefix(arg, "--max-count="):
			if !numericPattern.MatchString(strings.TrimPrefix(arg, "--max-count=")) {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git log --max-count"}
			}
			index++
		default:
			if strings.HasPrefix(arg, "-") || strings.Contains(arg, ":") {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git log " + arg}
			}
			index++
		}
	}
	return nil
}

func validateGitDiffShow(sub string, args []string, ctx commandContext) *ShellRejectionError {
	contentFree := false
	afterDashDash := false
	revCount := 0
	for _, arg := range args {
		if afterDashDash {
			if err := checkCanonicalTarget(arg, ctx, false); err != nil {
				return err
			}
			continue
		}
		if arg == "--" {
			afterDashDash = true
			continue
		}
		if arg == "--stat" || arg == "--name-only" || arg == "--name-status" {
			contentFree = true
			continue
		}
		if sub == "diff" && (arg == "--cached" || arg == "--staged") {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git " + sub + " " + arg}
		}
		if strings.Contains(arg, ":") {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git " + sub + " " + arg}
		}
		revCount++
		if revCount > 2 {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git " + sub + " " + arg}
		}
	}
	if !contentFree {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "git " + sub + " sem --stat/--name-only/--name-status"}
	}
	return nil
}
func validateGo(args []string, ctx commandContext) *ShellRejectionError {
	if len(args) == 0 {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go"}
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "vet", "build":
		for _, arg := range rest {
			if strings.HasPrefix(arg, "-") {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go " + sub + " " + arg}
			}
			if err := checkGoPackagePattern(arg, ctx); err != nil {
				return err
			}
		}
		return nil
	case "test":
		return validateGoTest(rest, ctx)
	}
	return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go " + sub}
}

func validateGoTest(args []string, ctx commandContext) *ShellRejectionError {
	bools := setOf("-race", "-v", "-short")
	values := setOf("-run", "-count", "-timeout")
	index := 0
	for index < len(args) {
		arg := args[index]
		if bools[arg] {
			index++
			continue
		}
		if values[arg] {
			if index+1 >= len(args) {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go test " + arg}
			}
			if violation := validateGoTestFlagValue(arg, args[index+1]); violation != "" {
				return &ShellRejectionError{Kind: ShellRejectProgram, Detail: violation}
			}
			index += 2
			continue
		}
		matched := false
		for name := range values {
			if strings.HasPrefix(arg, name+"=") {
				if violation := validateGoTestFlagValue(name, strings.TrimPrefix(arg, name+"=")); violation != "" {
					return &ShellRejectionError{Kind: ShellRejectProgram, Detail: violation}
				}
				matched = true
				break
			}
		}
		if matched {
			index++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "go test " + arg}
		}
		if err := checkGoPackagePattern(arg, ctx); err != nil {
			return err
		}
		index++
	}
	return nil
}

func validateGoTestFlagValue(name string, value string) string {
	switch name {
	case "-count":
		if !numericPattern.MatchString(value) {
			return "go test -count"
		}
	case "-timeout":
		if !regexp.MustCompile(`^\d+(\.\d+)?(s|m|h|ms)$`).MatchString(value) {
			return "go test -timeout"
		}
	}
	return ""
}

func validatePytest(args []string, ctx commandContext) *ShellRejectionError {
	spec := flagSpec{
		bools:  setOf("-q", "-x", "-v"),
		values: setOf("-k"),
	}
	scan := scanFlags(args, spec, false)
	if scan.violation != "" {
		return &ShellRejectionError{Kind: ShellRejectProgram, Detail: "pytest " + scan.violation}
	}
	for _, path := range scan.positionals {
		if err := checkCanonicalTarget(path, ctx, false); err != nil {
			return err
		}
	}
	return nil
}
