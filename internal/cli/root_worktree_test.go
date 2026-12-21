package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/plugins"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

func TestSplitLeadingRootWorktreeFlags(t *testing.T) {
	cases := []struct {
		name         string
		args         []string
		wantWorktree bool
		wantName     string
		wantDir      string
		wantModel    string
		wantRest     []string
		wantErr      string
	}{
		{
			name:         "short bare",
			args:         []string{"-w"},
			wantWorktree: true,
		},
		{
			name:         "long bare",
			args:         []string{"--worktree"},
			wantWorktree: true,
		},
		{
			name:         "short with name",
			args:         []string{"-w", "my-branch"},
			wantWorktree: true,
			wantName:     "my-branch",
		},
		{
			name:         "long with name",
			args:         []string{"--worktree", "my-branch"},
			wantWorktree: true,
			wantName:     "my-branch",
		},
		{
			name:         "inline name",
			args:         []string{"--worktree=my-branch"},
			wantWorktree: true,
			wantName:     "my-branch",
		},
		{
			name:         "worktree-dir before short worktree",
			args:         []string{"--worktree-dir", "/tmp/wt", "-w"},
			wantWorktree: true,
			wantDir:      "/tmp/wt",
		},
		{
			name:         "worktree-dir inline before named worktree",
			args:         []string{"--worktree-dir=/tmp/wt", "-w", "feat-x"},
			wantWorktree: true,
			wantName:     "feat-x",
			wantDir:      "/tmp/wt",
		},
		{
			name:         "worktree before model flag does not consume flag",
			args:         []string{"-w", "-m", rootFlagModel},
			wantWorktree: true,
			wantModel:    rootFlagModel,
		},
		{
			name:         "model before worktree with name",
			args:         []string{"-m", rootFlagModel, "-w", "my-branch"},
			wantWorktree: true,
			wantName:     "my-branch",
			wantModel:    rootFlagModel,
		},
		{
			name:         "worktree before subcommand leaves subcommand in rest",
			args:         []string{"-w", "models"},
			wantWorktree: true,
			wantRest:     []string{"models"},
		},
		{
			name:         "worktree before yolo leaves yolo in rest",
			args:         []string{"-w", "--yolo"},
			wantWorktree: true,
			wantRest:     []string{"--yolo"},
		},
		{
			name:    "empty inline worktree",
			args:    []string{"--worktree="},
			wantErr: "--worktree=",
		},
		{
			name:    "option-like inline worktree",
			args:    []string{"--worktree=--yolo"},
			wantErr: "--worktree=",
		},
		{
			name:    "missing worktree-dir value",
			args:    []string{"--worktree-dir"},
			wantErr: "--worktree-dir",
		},
		{
			name:    "empty inline worktree-dir",
			args:    []string{"--worktree-dir="},
			wantErr: "--worktree-dir",
		},
		{
			name:    "option-like worktree-dir value",
			args:    []string{"--worktree-dir", "-w"},
			wantErr: "--worktree-dir",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags, rest, err := splitLeadingRootFlags(tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if flags.worktree != tc.wantWorktree || flags.worktreeName != tc.wantName || flags.worktreeDir != tc.wantDir {
				t.Fatalf("worktree = (%v, %q, %q), want (%v, %q, %q)", flags.worktree, flags.worktreeName, flags.worktreeDir, tc.wantWorktree, tc.wantName, tc.wantDir)
			}
			if flags.model != tc.wantModel {
				t.Fatalf("model = %q, want %q", flags.model, tc.wantModel)
			}
			if len(rest) != len(tc.wantRest) {
				t.Fatalf("rest = %v, want %v", rest, tc.wantRest)
			}
			for i := range rest {
				if rest[i] != tc.wantRest[i] {
					t.Fatalf("rest[%d] = %q, want %q", i, rest[i], tc.wantRest[i])
				}
			}
		})
	}
}

func TestRootWorktreeFlagCombinationsAndOrderings(t *testing.T) {
	baseDir := t.TempDir()
	cases := []struct {
		name     string
		args     []string
		wantMode agent.PermissionMode
		wantName string
		wantDir  string
		wantMod  string
	}{
		{
			name:     "bare -w",
			args:     []string{"-w"},
			wantMode: agent.PermissionModeAsk,
		},
		{
			name:     "-w with name",
			args:     []string{"-w", "my-branch"},
			wantMode: agent.PermissionModeAsk,
			wantName: "my-branch",
		},
		{
			name:     "--worktree=name",
			args:     []string{"--worktree=my-branch"},
			wantMode: agent.PermissionModeAsk,
			wantName: "my-branch",
		},
		{
			name:     "--worktree-dir before -w",
			args:     []string{"--worktree-dir", baseDir, "-w"},
			wantMode: agent.PermissionModeAsk,
			wantDir:  baseDir,
		},
		{
			name:     "-m and -w and --yolo",
			args:     []string{"-m", rootFlagModel, "-w", "my-branch", "--yolo"},
			wantMode: agent.PermissionModeUnsafe,
			wantName: "my-branch",
			wantMod:  rootFlagModel,
		},
		{
			name:     "--yolo then -w then -m",
			args:     []string{"--yolo", "-w", "my-branch", "-m", rootFlagModel},
			wantMode: agent.PermissionModeUnsafe,
			wantName: "my-branch",
			wantMod:  rootFlagModel,
		},
		{
			name:     "--worktree-dir before --yolo before -w",
			args:     []string{"--worktree-dir", baseDir, "--yolo", "-w", "my-branch", "-m", rootFlagModel},
			wantMode: agent.PermissionModeUnsafe,
			wantName: "my-branch",
			wantDir:  baseDir,
			wantMod:  rootFlagModel,
		},
		{
			name:     "-w before --yolo before --worktree-dir",
			args:     []string{"-w", "my-branch", "--yolo", "--worktree-dir=" + baseDir, "--theme", "auto", "--allow-escalation", "--no-browser"},
			wantMode: agent.PermissionModeUnsafe,
			wantName: "my-branch",
			wantDir:  baseDir,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateCLIUserState(t)
			origRoot := t.TempDir()
			wtPath := t.TempDir()
			var gotPrepare worktrees.Options
			var gotTUI tui.Options
			var stdout, stderr bytes.Buffer

			exitCode := runWithDeps(tc.args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return origRoot, nil },
				resolveConfig: func(_ string, overrides config.Overrides) (config.ResolvedConfig, error) {
					return configHonoringModelOverride(overrides), nil
				},
				newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
					return cliFakeProvider{}, nil
				},
				prepareWorktree: func(_ context.Context, opts worktrees.Options) (worktrees.Result, error) {
					gotPrepare = opts
					return worktrees.Result{
						Name:         opts.Name,
						Path:         wtPath,
						RepoRoot:     origRoot,
						LockAcquired: true,
					}, nil
				},
				releaseWorktree: func(context.Context, worktrees.Options, string) error {
					return nil
				},
				runTUI: func(_ context.Context, opts tui.Options) int {
					gotTUI = opts
					return exitSuccess
				},
			})

			if exitCode != exitSuccess {
				t.Fatalf("exit = %d, want 0: stderr=%q", exitCode, stderr.String())
			}
			if gotPrepare.Cwd != origRoot {
				t.Fatalf("prepareWorktree Cwd = %q, want %q", gotPrepare.Cwd, origRoot)
			}
			if gotPrepare.Name != tc.wantName {
				t.Fatalf("prepareWorktree Name = %q, want %q", gotPrepare.Name, tc.wantName)
			}
			if gotPrepare.BaseDir != tc.wantDir {
				t.Fatalf("prepareWorktree BaseDir = %q, want %q", gotPrepare.BaseDir, tc.wantDir)
			}
			if gotTUI.Cwd != wtPath {
				t.Fatalf("tui.Options.Cwd = %q, want %q", gotTUI.Cwd, wtPath)
			}
			if gotTUI.PermissionMode != tc.wantMode {
				t.Fatalf("PermissionMode = %q, want %q", gotTUI.PermissionMode, tc.wantMode)
			}
			if tc.wantMod != "" && gotTUI.ModelName != tc.wantMod {
				t.Fatalf("ModelName = %q, want %q", gotTUI.ModelName, tc.wantMod)
			}
		})
	}
}

func TestRootWorktreeErrorCases(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantExit int
		wantErr  string
	}{
		{
			name:     "worktree-dir without worktree",
			args:     []string{"--worktree-dir", "/tmp/wt"},
			wantExit: exitUsage,
			wantErr:  "--worktree-dir",
		},
		{
			name:     "worktree-dir without worktree and yolo",
			args:     []string{"--worktree-dir", "/tmp/wt", "--yolo"},
			wantExit: exitUsage,
			wantErr:  "--worktree-dir",
		},
		{
			name:     "empty inline worktree",
			args:     []string{"--worktree="},
			wantExit: 1,
			wantErr:  "--worktree=",
		},
		{
			name:     "worktree before models subcommand",
			args:     []string{"-w", "models"},
			wantExit: 1,
			wantErr:  "--worktree",
		},
		{
			name:     "worktree before exec subcommand",
			args:     []string{"--worktree", "exec", "hi"},
			wantExit: 1,
			wantErr:  "--worktree",
		},
		{
			name:     "worktree-dir before models subcommand",
			args:     []string{"--worktree-dir", "/tmp/wt", "models"},
			wantExit: 1,
			wantErr:  "--worktree",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateCLIUserState(t)
			var stdout, stderr bytes.Buffer
			launched := false
			prepared := false
			exitCode := runWithDeps(tc.args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return t.TempDir(), nil },
				prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
					prepared = true
					return worktrees.Result{}, nil
				},
				runTUI: func(context.Context, tui.Options) int {
					launched = true
					return exitSuccess
				},
			})
			if exitCode != tc.wantExit {
				t.Fatalf("exit = %d, want %d; stderr=%q", exitCode, tc.wantExit, stderr.String())
			}
			if launched || prepared {
				t.Fatalf("launched=%v prepared=%v, want both false", launched, prepared)
			}
			if !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.wantErr)
			}
		})
	}
}

func TestRootWorktreeHelpStillWorks(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"-w", "--help"}, &stdout, &stderr, appDeps{}); code != exitSuccess {
		t.Fatalf("exit = %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"-w, --worktree [name]", "--worktree-dir <path>"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("root help missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestRootWorktreeTUILifecycleAndTrustCarryover(t *testing.T) {
	isolateCLIUserState(t)
	origRoot := t.TempDir()
	wtPath := t.TempDir()
	baseDir := filepath.Join(t.TempDir(), "wt-base")
	fixedNow := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	if err := workspacetrust.Trust(origRoot); err != nil {
		t.Fatalf("workspacetrust.Trust: %v", err)
	}

	var events []string
	var gotPrepareOpts worktrees.Options
	var gotConfigWorkspace string
	var gotConfigTrustRoot string
	var gotMCPWorkspace string
	var gotMCPExcludeProject bool
	var gotPluginOpts plugins.LoadOptions
	var gotTUIOpts tui.Options
	var gotReleaseOpts worktrees.Options
	var gotReleasePath string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"--worktree-dir", baseDir, "-w", "feature-tui"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return origRoot, nil },
		now:   fixedNow,
		prepareWorktree: func(_ context.Context, opts worktrees.Options) (worktrees.Result, error) {
			events = append(events, "prepare")
			gotPrepareOpts = opts
			return worktrees.Result{
				Name:         "feature-tui",
				Path:         wtPath,
				RepoRoot:     origRoot,
				LockAcquired: true,
			}, nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			gotConfigWorkspace = workspaceRoot
			gotConfigTrustRoot = overrides.ProjectTrustRoot
			return usableResolvedConfig(3), nil
		},
		resolveMCPConfig: func(workspaceRoot string, excludeProject bool) (config.MCPConfig, error) {
			gotMCPWorkspace = workspaceRoot
			gotMCPExcludeProject = excludeProject
			return config.MCPConfig{}, nil
		},
		loadPlugins: func(opts plugins.LoadOptions) (plugins.LoadResult, error) {
			gotPluginOpts = opts
			return plugins.LoadResult{}, nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return cliFakeProvider{}, nil
		},
		runTUI: func(_ context.Context, opts tui.Options) int {
			events = append(events, "runTUI")
			gotTUIOpts = opts
			return exitSuccess
		},
		releaseWorktree: func(_ context.Context, opts worktrees.Options, path string) error {
			events = append(events, "release")
			gotReleaseOpts = opts
			gotReleasePath = path
			return nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("exit = %d, want 0; stderr=%q", exitCode, stderr.String())
	}
	if strings.Join(events, "->") != "prepare->runTUI->release" {
		t.Fatalf("lifecycle events = %v, want [prepare runTUI release]", events)
	}
	if gotPrepareOpts.Cwd != origRoot || gotPrepareOpts.Name != "feature-tui" || gotPrepareOpts.BaseDir != baseDir {
		t.Fatalf("prepareWorktree opts = %+v", gotPrepareOpts)
	}
	if gotPrepareOpts.LeasePID != os.Getpid() {
		t.Fatalf("LeasePID = %d, want %d", gotPrepareOpts.LeasePID, os.Getpid())
	}
	if gotPrepareOpts.Now == nil || !gotPrepareOpts.Now().Equal(fixedNow()) {
		t.Fatalf("prepareWorktree Now did not propagate deps.now")
	}
	if gotTUIOpts.Cwd != wtPath {
		t.Fatalf("tui.Options.Cwd = %q, want %q", gotTUIOpts.Cwd, wtPath)
	}
	if gotConfigWorkspace != wtPath {
		t.Fatalf("resolveConfig workspaceRoot = %q, want %q", gotConfigWorkspace, wtPath)
	}
	if gotConfigTrustRoot != origRoot {
		t.Fatalf("resolveConfig ProjectTrustRoot = %q, want %q", gotConfigTrustRoot, origRoot)
	}
	if gotMCPWorkspace != wtPath || gotMCPExcludeProject {
		t.Fatalf("resolveMCPConfig = (%q, exclude=%v), want (%q, exclude=false) via trusted origRoot", gotMCPWorkspace, gotMCPExcludeProject, wtPath)
	}
	if gotPluginOpts.Cwd != wtPath || gotPluginOpts.ExcludeProject {
		t.Fatalf("loadPlugins = %+v, want Cwd=%q ExcludeProject=false via trusted origRoot", gotPluginOpts, wtPath)
	}
	if gotReleaseOpts.Cwd != origRoot || gotReleaseOpts.BaseDir != baseDir || gotReleasePath != wtPath {
		t.Fatalf("releaseWorktree = (%+v, %q), want (Cwd:%q BaseDir:%q, %q)", gotReleaseOpts, gotReleasePath, origRoot, baseDir, wtPath)
	}
	if !strings.Contains(stderr.String(), "Worktree: "+wtPath) {
		t.Fatalf("stderr = %q, want exit notice with %q", stderr.String(), wtPath)
	}
}

func TestRootWorktreeWithoutLockDoesNotReleaseAndErrorStopsBeforeTUI(t *testing.T) {
	t.Run("reused worktree without lock acquired", func(t *testing.T) {
		isolateCLIUserState(t)
		origRoot := t.TempDir()
		wtPath := t.TempDir()
		released := false
		var stderr bytes.Buffer

		exitCode := runWithDeps([]string{"-w", "reuse-me"}, &bytes.Buffer{}, &stderr, appDeps{
			getwd: func() (string, error) { return origRoot, nil },
			resolveConfig: func(string, config.Overrides) (config.ResolvedConfig, error) {
				return usableResolvedConfig(3), nil
			},
			newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
				return cliFakeProvider{}, nil
			},
			prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
				return worktrees.Result{
					Name:         "reuse-me",
					Path:         wtPath,
					RepoRoot:     origRoot,
					Reused:       true,
					LockAcquired: false,
				}, nil
			},
			releaseWorktree: func(context.Context, worktrees.Options, string) error {
				released = true
				return nil
			},
			runTUI: func(_ context.Context, opts tui.Options) int {
				if opts.Cwd != wtPath {
					t.Errorf("Cwd = %q, want %q", opts.Cwd, wtPath)
				}
				return exitSuccess
			},
		})
		if exitCode != exitSuccess {
			t.Fatalf("exit = %d stderr=%q", exitCode, stderr.String())
		}
		if released {
			t.Fatal("releaseWorktree must not be called when LockAcquired is false")
		}
		if !strings.Contains(stderr.String(), "Worktree: "+wtPath) {
			t.Fatalf("stderr = %q, want exit notice", stderr.String())
		}
	})

	t.Run("prepareWorktree failure skips TUI and release", func(t *testing.T) {
		isolateCLIUserState(t)
		launched := false
		released := false
		var stderr bytes.Buffer

		exitCode := runWithDeps([]string{"-w", "bad"}, &bytes.Buffer{}, &stderr, appDeps{
			getwd: func() (string, error) { return t.TempDir(), nil },
			prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
				return worktrees.Result{}, errors.New("not a git repository")
			},
			releaseWorktree: func(context.Context, worktrees.Options, string) error {
				released = true
				return nil
			},
			runTUI: func(context.Context, tui.Options) int {
				launched = true
				return exitSuccess
			},
		})
		if exitCode == exitSuccess {
			t.Fatal("expected non-zero exit when prepareWorktree fails")
		}
		if launched || released {
			t.Fatalf("launched=%v released=%v, want both false", launched, released)
		}
		if !strings.Contains(stderr.String(), "not a git repository") {
			t.Fatalf("stderr = %q, want prepareWorktree error", stderr.String())
		}
	})
}

func TestRootWorktreeCompletionsAndAllCatalogHelpWidths(t *testing.T) {
	contexts := completionContexts(completionRoot)
	var rootCandidates []string
	for _, ctx := range contexts {
		if ctx.path == "" {
			rootCandidates = ctx.candidates
			break
		}
	}
	assertCandidates(t, rootCandidates, "-w", "--worktree", "--worktree-dir")

	prevLang := i18n.Language()
	defer i18n.SetLanguage(prevLang)
	for _, lang := range []i18n.Lang{i18n.PTBR, i18n.EN, i18n.JA, i18n.KO, i18n.ZHCN} {
		i18n.SetLanguage(lang)
		help := i18n.T(i18n.CLIHelpRoot)
		if !strings.Contains(help, "-w, --worktree") || !strings.Contains(help, "--worktree-dir") {
			t.Errorf("%s CLIHelpRoot missing worktree flags", lang)
		}
		for _, line := range strings.Split(help, "\n") {
			if strings.Contains(line, "--worktree") || lang == i18n.PTBR || lang == i18n.EN {
				if w := lipgloss.Width(line); w > 80 {
					t.Errorf("%s CLIHelpRoot exceeds 80 cells (%d): %q", lang, w, line)
				}
			}
		}
	}
}
