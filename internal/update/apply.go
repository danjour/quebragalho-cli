package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/release"
)

var ErrTargetPossiblyTampered = errors.New("target executable path may hold unverified content after a failed update")

const DefaultDownloadTimeout = 5 * time.Minute

type ApplyResult struct {
	Result
	Applied        bool          `json:"applied"`
	InstallMethod  InstallMethod `json:"installMethod,omitempty"`
	BinaryPath     string        `json:"binaryPath,omitempty"`
	Message        string        `json:"message,omitempty"`
	Warnings       []string      `json:"warnings,omitempty"`
	HandoffPending bool          `json:"handoffPending,omitempty"`
	NpmMove        bool          `json:"npmMove,omitempty"`
}

var (
	windowsOptionalBinaries = []string{"qg-windows-command-runner.exe", "qg-windows-sandbox-setup.exe"}
	linuxOptionalBinaries   = []string{"qg-linux-sandbox", "qg-seccomp"}
	currentExecutable       = os.Executable
)

func Apply(ctx context.Context, options Options) (ApplyResult, error) {
	executablePath, err := currentExecutable()
	if err != nil {
		return ApplyResult{}, fmt.Errorf("resolve current executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(executablePath); err == nil {
		executablePath = resolved
	}
	method := DetectInstallMethod(executablePath)
	legacy := method == InstallMethodNpm && isLegacyNpmInstall(executablePath)
	if justInstalled := strings.TrimSpace(os.Getenv("QG_UPDATE_JUST_INSTALLED")); justInstalled != "" {
		_ = os.Unsetenv("QG_UPDATE_JUST_INSTALLED")
		if legacy {
			return ApplyResult{}, legacyMoveError(executablePath, "a troca para "+npmPackageName+" não aconteceu")
		}
		if method == InstallMethodNpm {
			if cmp, cmpErr := CompareVersions(options.CurrentVersion, justInstalled); cmpErr == nil {
				if cmp != 0 {
					packageRoot, hasRoot := findNpmPackageRoot(executablePath)
					prefix, hasPrefix := "", false
					if hasRoot {
						prefix, hasPrefix = npmPrefixFromPackageRoot(packageRoot)
					}
					spec := npmPackageName + "@" + justInstalled
					manual := npmInstallCommand("", spec)
					if hasPrefix {
						manual = npmInstallCommand(prefix, spec)
					}
					stuck := strings.TrimSpace(options.CurrentVersion)
					if hasRoot {
						if got, readErr := readNpmPackageVersion(packageRoot); readErr == nil {
							stuck = got
						}
					}
					return ApplyResult{}, fmt.Errorf("a atualização via npm para %s não ficou ativa: a instalação continua na versão %s. Para atualizar à mão, rode: %s", justInstalled, stuck, manual)
				}
				justNorm, _ := normalizeVersionTag(justInstalled)
				currentNorm, _ := normalizeVersionTag(options.CurrentVersion)
				return ApplyResult{
					Result: Result{
						CurrentVersion:  currentNorm,
						LatestVersion:   justNorm,
						UpdateAvailable: false,
					},
					Applied:       true,
					InstallMethod: method,
					BinaryPath:    executablePath,
					Message:       fmt.Sprintf("updated via npm to %s", justNorm),
				}, nil
			}
		}
	}

	checkResult, err := Check(ctx, options)
	if legacy {
		if err != nil {
			current, _ := normalizeVersionTag(options.CurrentVersion)
			checkResult = Result{CurrentVersion: current, LatestVersion: current}
		}
		return handOffLegacyMove(checkResult, executablePath)
	}
	if err != nil {
		return ApplyResult{}, err
	}
	if method == InstallMethodStandalone {
		if err := preflightRecoveryState(executablePath); err != nil {
			return ApplyResult{}, err
		}
	}
	if !checkResult.UpdateAvailable {
		return ApplyResult{Result: checkResult, Message: "already up to date"}, nil
	}

	switch method {
	case InstallMethodHomebrew:
		return ApplyResult{}, fmt.Errorf(
			"este qg foi instalado com o Homebrew (%s); rode `brew upgrade qg`, para os registros do Homebrew combinarem com o binário em disco",
			executablePath,
		)
	case InstallMethodNpm:
		if handoffPath := strings.TrimSpace(os.Getenv("QG_NPM_UPDATE_HANDOFF")); handoffPath != "" {
			if err := writeNpmHandoff(handoffPath, checkResult.LatestVersion); err == nil {
				return ApplyResult{
					Result:         checkResult,
					Applied:        false,
					HandoffPending: true,
					InstallMethod:  method,
					BinaryPath:     executablePath,
					Message:        fmt.Sprintf("handed off npm update to wrapper for %s", checkResult.LatestVersion),
				}, nil
			}
		}
		if err := applyNpmUpdate(ctx, executablePath, checkResult.LatestVersion); err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{
			Result:        checkResult,
			Applied:       true,
			InstallMethod: method,
			BinaryPath:    executablePath,
			Message:       fmt.Sprintf("updated via npm to %s", checkResult.LatestVersion),
		}, nil
	default:
		warnings, err := applyStandaloneUpdate(ctx, checkResult, executablePath)
		if err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{
			Result:        checkResult,
			Applied:       true,
			InstallMethod: method,
			BinaryPath:    executablePath,
			Message:       fmt.Sprintf("updated to %s", checkResult.LatestVersion),
			Warnings:      warnings,
		}, nil
	}
}

func FormatApply(result ApplyResult) string {
	if result.HandoffPending && result.NpmMove {
		return fmt.Sprintf("[qg] a troca para %s, na versão %s, termina quando o qg fechar", npmPackageName, result.LatestVersion)
	}
	if result.HandoffPending {
		return fmt.Sprintf("[qg] a atualização para %s termina quando o qg fechar (%s -> %s)", result.LatestVersion, result.CurrentVersion, result.LatestVersion)
	}
	if !result.Applied {
		return Format(result.Result)
	}
	message := result.Message
	switch {
	case result.InstallMethod == InstallMethodNpm:
		message = fmt.Sprintf("atualizado via npm para %s", result.LatestVersion)
	case strings.HasPrefix(message, "updated to "):
		message = fmt.Sprintf("atualizado para %s", result.LatestVersion)
	}
	if result.CurrentVersion == result.LatestVersion {
		lines := []string{
			fmt.Sprintf("[qg] %s", message),
			"Binário: " + result.BinaryPath,
		}
		for _, warning := range result.Warnings {
			lines = append(lines, "Aviso: "+warning)
		}
		return strings.Join(lines, "\n")
	}
	lines := []string{
		fmt.Sprintf("[qg] %s (%s -> %s)", message, result.CurrentVersion, result.LatestVersion),
		"Binário: " + result.BinaryPath,
	}
	for _, warning := range result.Warnings {
		lines = append(lines, "Aviso: "+warning)
	}
	return strings.Join(lines, "\n")
}

var (
	npmLookPath = exec.LookPath
	runNpm      = func(ctx context.Context, npmPath string, args []string) error {
		command := exec.CommandContext(ctx, npmPath, args...)
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		return command.Run()
	}
)

func npmInstallCommand(npmPrefix string, spec string) string {
	return npmGlobalCommand("install", npmPrefix, spec)
}

func npmUninstallCommand(npmPrefix string, spec string) string {
	return npmGlobalCommand("uninstall", npmPrefix, spec)
}

func npmGlobalCommand(verb string, npmPrefix string, spec string) string {
	if npmPrefix == "" {
		return "npm " + verb + " -g " + spec
	}
	return "npm " + verb + " -g --prefix \"" + npmPrefix + "\" " + spec
}

func handOffLegacyMove(checkResult Result, executablePath string) (ApplyResult, error) {
	target := checkResult.LatestVersion
	if newer, err := CompareVersions(target, checkResult.CurrentVersion); err != nil || newer < 0 {
		target = checkResult.CurrentVersion
	}
	if target == "" {
		return ApplyResult{}, legacyMoveError(executablePath, "não foi possível saber para qual versão trocar")
	}
	handoffPath := strings.TrimSpace(os.Getenv("QG_NPM_UPDATE_HANDOFF"))
	if handoffPath == "" {
		return ApplyResult{}, legacyMoveError(executablePath, "a troca de nome só acontece pelo comando qg instalado pelo npm")
	}
	if err := writeNpmHandoff(handoffPath, target); err != nil {
		return ApplyResult{}, legacyMoveError(executablePath, fmt.Sprintf("não foi possível registrar a troca (%v)", err))
	}
	result := checkResult
	result.LatestVersion = target
	return ApplyResult{
		Result:         result,
		HandoffPending: true,
		NpmMove:        true,
		InstallMethod:  InstallMethodNpm,
		BinaryPath:     executablePath,
		Message:        fmt.Sprintf("handed off the move to %s@%s to the npm wrapper", npmPackageName, target),
	}, nil
}

func legacyMoveError(executablePath string, reason string) error {
	prefix, _ := npmInstallPrefix(executablePath)
	return fmt.Errorf("este qg vem do nome antigo do pacote npm, %s, e %s. Para trocar à mão, rode `%s` e depois `%s`",
		npmLegacyPackageName, reason, npmUninstallCommand(prefix, npmLegacyPackageName), npmInstallCommand(prefix, npmPackageName))
}

func writeNpmHandoff(path string, version string) error {
	payload, err := json.Marshal(map[string]string{"version": version})
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(payload, '\n'), 0o600)
}

func applyNpmUpdate(ctx context.Context, executablePath string, wantVersion string) error {
	packageRoot, hasRoot := findNpmPackageRoot(executablePath)
	prefix, hasPrefix := "", false
	if hasRoot {
		prefix, hasPrefix = npmPrefixFromPackageRoot(packageRoot)
	}
	spec := npmPackageName + "@" + wantVersion
	args := []string{"install", "-g", spec}
	manual := npmInstallCommand("", spec)
	if hasPrefix {
		args = []string{"install", "-g", "--prefix", prefix, spec}
		manual = npmInstallCommand(prefix, spec)
	}
	if !hasPrefix {
		return fmt.Errorf("não foi possível determinar o prefixo npm da instalação atual (%s); nada foi instalado. Para atualizar à mão, rode: %s", executablePath, manual)
	}
	npmPath, err := npmLookPath("npm")
	if err != nil {
		return fmt.Errorf("npm não encontrado no PATH: reinstale com `%s`", manual)
	}
	if err := runNpm(ctx, npmPath, args); err != nil {
		command := "npm " + strings.Join(args, " ")
		if isWritePermissionError(err) {
			return fmt.Errorf("falha ao atualizar pelo npm (%s): %w. Sem permissão de escrita em %s. Para atualizar à mão, rode: %s", command, err, prefix, manual)
		}
		return fmt.Errorf("falha ao atualizar pelo npm (%s): %w. Para atualizar à mão, rode: %s", command, err, manual)
	}
	gotVersion, err := readNpmPackageVersion(packageRoot)
	if err != nil {
		return fmt.Errorf("a atualização via npm para %s não ficou ativa: não foi possível ler a versão da instalação em %s: %v. Para atualizar à mão, rode: %s", wantVersion, packageRoot, err, manual)
	}
	if updated, cmpErr := CompareVersions(gotVersion, wantVersion); cmpErr != nil || updated != 0 {
		return fmt.Errorf("a atualização via npm para %s não ficou ativa: a instalação em %s continua na versão %s. Para atualizar à mão, rode: %s", wantVersion, packageRoot, gotVersion, manual)
	}
	return nil
}

func isWritePermissionError(err error) bool {
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "eacces") ||
		strings.Contains(text, "eperm") ||
		strings.Contains(text, "permission denied") ||
		strings.Contains(text, "operation not permitted") ||
		strings.Contains(text, "access is denied") {
		return true
	}
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == 243
}

func applyStandaloneUpdate(ctx context.Context, result Result, executablePath string) ([]string, error) {
	asset := result.ReleaseAsset
	if !asset.Verified {
		return nil, fmt.Errorf("release asset for %s-%s could not be verified", asset.Platform, asset.Arch)
	}

	tempDir, err := os.MkdirTemp("", "qg-update-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	downloadCtx, cancel := context.WithTimeout(ctx, DefaultDownloadTimeout)
	defer cancel()

	archivePath := filepath.Join(tempDir, asset.ArchiveName)
	if err := downloadFile(downloadCtx, asset.ArchiveURL, archivePath); err != nil {
		return nil, fmt.Errorf("download release archive: %w", err)
	}
	checksumPath := filepath.Join(tempDir, asset.ChecksumName)
	if err := downloadFile(downloadCtx, asset.ChecksumURL, checksumPath); err != nil {
		return nil, fmt.Errorf("download release checksum: %w", err)
	}
	if err := verifyArchiveChecksum(checksumPath, asset.ArchiveName); err != nil {
		return nil, err
	}

	extractDir := filepath.Join(tempDir, "extracted")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return nil, err
	}
	if err := extractArchive(archivePath, extractDir); err != nil {
		return nil, fmt.Errorf("extract release archive: %w", err)
	}

	binaryName := "qg"
	optionalBinaries := linuxOptionalBinaries
	switch runtime.GOOS {
	case "windows":
		binaryName = "qg.exe"
		optionalBinaries = windowsOptionalBinaries
	case "darwin":
		optionalBinaries = nil
	}

	newBinaryPath, err := findByBasename(extractDir, binaryName)
	if err != nil {
		return nil, err
	}
	if newBinaryPath == "" {
		return nil, fmt.Errorf("release archive did not contain %s", binaryName)
	}

	targetDir := filepath.Dir(executablePath)
	var warnings []string
	for _, name := range optionalBinaries {
		source, err := findByBasename(extractDir, name)
		if err != nil || source == "" {
			continue
		}
		destPath := filepath.Join(targetDir, name)
		if _, err := os.Stat(destPath); err != nil {
			continue
		}
		if err := installBinary(source, destPath); err != nil {
			if errors.Is(err, ErrTargetPossiblyTampered) {
				return nil, fmt.Errorf("update helper %s: %w", name, err)
			}
			warnings = append(warnings, fmt.Sprintf("não foi possível atualizar o auxiliar %s: %v", name, err))
		}
	}
	if err := installBinary(newBinaryPath, executablePath); err != nil {
		return nil, err
	}

	return warnings, nil
}

func verifyArchiveChecksum(checksumPath string, expectedArchiveName string) error {
	verified, err := release.VerifySHA256Checksum(checksumPath)
	if err != nil {
		return fmt.Errorf("verify release checksum: %w", err)
	}
	if verified.ArchiveName != expectedArchiveName {
		return fmt.Errorf("checksum file references %s, expected %s", verified.ArchiveName, expectedArchiveName)
	}
	return nil
}

func installBinary(sourcePath string, targetPath string) error {
	staged, err := stageBinary(sourcePath, targetPath)
	if err != nil {
		return fmt.Errorf("stage %s: %w", filepath.Base(targetPath), err)
	}
	defer staged.discard()
	if err := staged.promote(targetPath); err != nil {
		return fmt.Errorf("install %s: %w", filepath.Base(targetPath), err)
	}
	return nil
}

// Threat model (#742): a lower-privileged principal can write in the installation directory, so promotion stays bound to the staged object, never re-resolved by pathname.
type stagedBinary struct {
	file         *os.File
	path         string
	dir          string
	dirHandle    *os.File
	parentHandle *os.File
	promoted     bool
}

var stageBinary = func(sourcePath string, targetPath string) (*stagedBinary, error) {
	staged, err := createStagedBinary(targetPath)
	if err != nil {
		return nil, err
	}
	if err := staged.copyFrom(sourcePath); err != nil {
		staged.discard()
		return nil, err
	}
	return staged, nil
}

func (staged *stagedBinary) copyFrom(sourcePath string) error {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() {
		_ = source.Close()
	}()
	if _, err := io.Copy(staged.file, source); err != nil {
		return err
	}
	return staged.file.Sync()
}

func (staged *stagedBinary) discard() {
	if staged == nil {
		return
	}
	staged.discardOpenObject()
	if staged.file != nil {
		_ = staged.file.Close()
	}
	staged.discardPaths()
}

func downloadFile(ctx context.Context, url string, destPath string) error {
	if url == "" {
		return fmt.Errorf("missing download URL")
	}
	if err := requireSecureURL(url); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "qg/update")
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return err
	}
	defer func() {
		_ = response.Body.Close()
	}()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("download failed (%s): %s", response.Status, url)
	}
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, response.Body)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
