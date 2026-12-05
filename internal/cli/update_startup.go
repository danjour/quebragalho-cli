package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/browser"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
	"github.com/quebragalho-dev/quebragalho-cli/internal/update"
	"github.com/quebragalho-dev/quebragalho-cli/internal/updatenotice"
)

var errUpdateStartupNoWrapper = errors.New("instalação npm indisponível fora do wrapper")

const startupCheckTimeout = 1500 * time.Millisecond

type updateStartupDeps struct {
	currentVersion string
	installMethod  update.InstallMethod
	stdinIsTTY     bool
	env            func(string) string
	now            func() time.Time
	stateFile      string
	checkTimeout   time.Duration
	args           []string
	runPrompt      func(ctx context.Context, current, latest, changelogURL string, openURL func(string) error, install func(ctx context.Context) error) (tui.UpdateChoice, error)
	openURL        func(url string) error
	applyUpdate    func(ctx context.Context) (string, error)
	relaunch       func(newBinary string, args []string, env []string) (int, error)
}

func (deps updateStartupDeps) lookupEnv(key string) string {
	if deps.env != nil {
		return deps.env(key)
	}
	return os.Getenv(key)
}

func (deps updateStartupDeps) clock() func() time.Time {
	if deps.now != nil {
		return deps.now
	}
	return time.Now
}

func runUpdateStartup(ctx context.Context, stderr io.Writer, deps updateStartupDeps) (exitCode int, proceed bool) {
	env := deps.lookupEnv
	justInstalled := strings.TrimSpace(env("QG_UPDATE_JUST_INSTALLED"))
	_ = os.Unsetenv("QG_UPDATE_JUST_INSTALLED")
	if !deps.stdinIsTTY {
		return 0, true
	}
	current := strings.TrimSpace(deps.currentVersion)
	if justInstalled != "" && justInstalled != current {
		fmt.Fprintf(stderr, "[qg] a atualização para %s não ficou ativa. Abrindo a versão atual.\n", justInstalled)
		return 0, true
	}
	method := deps.installMethod
	if method == "" {
		method = detectUpdateInstallMethod()
	}
	config := updatenotice.Config{
		CurrentVersion: current,
		InstallMethod:  method,
		Env:            deps.env,
		Now:            deps.clock(),
		GitHubEndpoint: strings.TrimSpace(env("QG_UPDATE_RELEASE_URL")),
		NpmEndpoint:    strings.TrimSpace(env("QG_UPDATE_NPM_ENDPOINT")),
	}
	if !updatenotice.Enabled(config) {
		return 0, true
	}
	stateFile := deps.stateFile
	if stateFile == "" {
		resolved, err := updatenotice.StatePath(deps.env)
		if err != nil {
			return 0, true
		}
		stateFile = resolved
	}
	state := updatenotice.Load(stateFile)
	if updatenotice.Due(config, state) {
		timeout := deps.checkTimeout
		if timeout <= 0 {
			timeout = startupCheckTimeout
		}
		checkCtx, cancel := context.WithTimeout(ctx, timeout)
		refreshed := updatenotice.Refresh(checkCtx, config, updatenotice.State{})
		cancel()
		if refreshed.LatestVersion != "" {
			_ = updatenotice.RecordCheck(stateFile, refreshed)
			state.LastCheck = refreshed.LastCheck
			state.LatestVersion = refreshed.LatestVersion
		}
	}
	version := updatenotice.PromptVersion(config, state)
	if version == "" || deps.runPrompt == nil {
		return 0, true
	}
	openURL := deps.openURL
	if openURL == nil {
		openURL = func(url string) error { return browser.Open(ctx, url) }
	}
	handoffPath := strings.TrimSpace(env("QG_NPM_UPDATE_HANDOFF"))
	var installedBinary string
	install := func(ctx context.Context) error {
		if handoffPath != "" {
			payload, err := json.Marshal(map[string]string{"version": version})
			if err != nil {
				return err
			}
			return os.WriteFile(handoffPath, append(payload, '\n'), 0o600)
		}
		if method == update.InstallMethodNpm {
			return errUpdateStartupNoWrapper
		}
		path, err := deps.applyUpdate(ctx)
		if err != nil {
			return err
		}
		installedBinary = strings.TrimSpace(path)
		return nil
	}
	choice, err := deps.runPrompt(ctx, current, version, updatenotice.ChangelogURL(version), openURL, install)
	if err != nil {
		fmt.Fprintf(stderr, "[qg] Não foi possível exibir o aviso de atualização. Iniciando a versão atual.\n")
		return 0, true
	}
	switch choice {
	case tui.UpdateQuit:
		return 0, false
	case tui.UpdateInstall:
		if handoffPath != "" {
			return 0, false
		}
		if installedBinary == "" {
			return 0, true
		}
		relaunchArgs := []string{installedBinary}
		relaunchArgs = append(relaunchArgs, updateStartupArgs(deps)...)
		envList := append(append([]string{}, os.Environ()...), "QG_UPDATE_JUST_INSTALLED="+version)
		code, err := deps.relaunch(installedBinary, relaunchArgs, envList)
		if err != nil {
			return writeUpdateInstallFailure(stderr, err), true
		}
		return code, false
	case tui.UpdateInstallFailed:
		return 0, true
	default:
		_ = updatenotice.Update(stateFile, func(s *updatenotice.State) {
			s.SkippedVersion = version
		})
		return 0, true
	}
}

func updateStartupArgs(deps updateStartupDeps) []string {
	args := deps.args
	if len(args) == 0 {
		args = os.Args
	}
	if len(args) <= 1 {
		return nil
	}
	return append([]string{}, args[1:]...)
}

func detectUpdateInstallMethod() update.InstallMethod {
	executable, err := os.Executable()
	if err != nil {
		return update.InstallMethodStandalone
	}
	return update.DetectInstallMethod(executable)
}

func buildUpdateNoticeOptions(env func(string) string) (*updatenotice.Config, string) {
	if env == nil {
		env = os.Getenv
	}
	stateFile, err := updatenotice.StatePath(env)
	if err != nil {
		return nil, ""
	}
	return &updatenotice.Config{
		CurrentVersion: version,
		InstallMethod:  detectUpdateInstallMethod(),
		Env:            env,
		GitHubEndpoint: strings.TrimSpace(env("QG_UPDATE_RELEASE_URL")),
		NpmEndpoint:    strings.TrimSpace(env("QG_UPDATE_NPM_ENDPOINT")),
	}, stateFile
}

func writeUpdateInstallFailure(stderr io.Writer, err error) int {
	reason := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(reason); len(runes) > 200 {
		reason = string(runes[:200]) + "…"
	}
	fmt.Fprintf(stderr, "[qg] Não foi possível atualizar: %s. Iniciando a versão atual.\n", reason)
	return 0
}
