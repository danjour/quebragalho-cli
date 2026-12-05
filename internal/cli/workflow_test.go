package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qggit"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/selfverify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/testrunner"
	"github.com/quebragalho-dev/quebragalho-cli/internal/verify"
	"github.com/quebragalho-dev/quebragalho-cli/internal/worktrees"
)

func featureBranchInspect(files []qggit.FileChange, diff string) func(context.Context, qggit.InspectOptions) (qggit.ChangeSummary, error) {
	return func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
		if strings.TrimSpace(options.BaseRef) == "" {
			return qggit.ChangeSummary{Clean: true}, nil
		}
		return qggit.ChangeSummary{Files: files, Diff: diff}, nil
	}
}

func TestRunWorktreesPrepareTextAndJSON(t *testing.T) {
	cwd := t.TempDir()
	base := t.TempDir()
	prepared := worktrees.Result{
		Name:         "agent-task",
		Path:         filepath.Join(base, "agent-task"),
		RepoRoot:     cwd,
		SourceBranch: "main",
		SourceCommit: "abc1234",
	}

	for _, args := range [][]string{
		{"worktrees", "prepare", "--name", "agent-task", "--dir", base},
		{"worktrees", "prepare", "--name=agent-task", "--dir=" + base, "--json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := runWithDeps(args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
					if options.Cwd != cwd || options.Name != "agent-task" || options.BaseDir != base {
						t.Fatalf("unexpected worktree options: %#v", options)
					}
					return prepared, nil
				},
			})

			if exitCode != exitSuccess {
				t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", stderr.String())
			}
			if strings.Contains(strings.Join(args, " "), "--json") {
				var decoded worktrees.Result
				if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
					t.Fatalf("decode worktree JSON: %v\n%s", err, stdout.String())
				}
				if decoded.Path != prepared.Path || decoded.Name != prepared.Name {
					t.Fatalf("unexpected JSON result: %#v", decoded)
				}
			} else if !strings.Contains(stdout.String(), "Worktree QG pronta") || !strings.Contains(stdout.String(), prepared.Path) {
				t.Fatalf("unexpected worktree text output: %q", stdout.String())
			}
		})
	}
}

func TestRunWorktreesPrepareReportsErrors(t *testing.T) {
	cwd := t.TempDir()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "prepare", "--name", "bad"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{}, errors.New("not a git repository")
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "not a git repository") {
		t.Fatalf("expected worktree error, got %q", stderr.String())
	}
}

func TestRunWorktreesPrepareRedactsPathsInOutput(t *testing.T) {
	secret := "sk-proj-abcdefghijklmnopqrstuvwxyz0"
	cwd := filepath.Join(t.TempDir(), secret, "repo")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	prepared := worktrees.Result{
		Name:         "agent-task",
		Path:         filepath.Join(t.TempDir(), secret, "agent-task"),
		RepoRoot:     cwd,
		SourceBranch: "feature/" + secret,
		SourceCommit: "abc1234",
	}

	for _, args := range [][]string{
		{"worktrees", "prepare", "--name", "agent-task"},
		{"worktrees", "prepare", "--name", "agent-task", "--json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := runWithDeps(args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
					return prepared, nil
				},
			})

			if exitCode != exitSuccess {
				t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
			}
			if strings.Contains(stdout.String(), secret) {
				t.Fatalf("worktree output leaked secret path segment: %q", stdout.String())
			}
			if !strings.Contains(stdout.String(), redaction.RedactedSecret) {
				t.Fatalf("expected redaction marker in worktree output, got %q", stdout.String())
			}
		})
	}
}

func TestRunWorktreesPrepareRejectsDuplicateNames(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "prepare", "--name", "first", "second"}, &stdout, &stderr, appDeps{
		prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
			t.Fatal("prepareWorktree should not be called for invalid flags")
			return worktrees.Result{}, nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "nome da worktree informado mais de uma vez") {
		t.Fatalf("expected duplicate name error, got %q", stderr.String())
	}
}

func TestRunWorktreesRelease(t *testing.T) {
	worktreeDir := t.TempDir()
	var releasedPath string

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", worktreeDir}, &stdout, &stderr, appDeps{
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			releasedPath = path
			return nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if releasedPath != worktreeDir {
		t.Fatalf("released path = %q, want %q", releasedPath, worktreeDir)
	}
	if !strings.Contains(stdout.String(), worktreeDir) {
		t.Fatalf("expected confirmation output to mention path, got %q", stdout.String())
	}
}

func TestRunWorktreesReleaseNormalizesRelativePath(t *testing.T) {
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	worktreeDir := filepath.Join(parent, "task-a")
	if err := os.Mkdir(worktreeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(parent); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(origWd); err != nil {
			t.Fatal(err)
		}
	}()

	expectedPath, err := filepath.Abs("task-a")
	if err != nil {
		t.Fatal(err)
	}

	var releasedPath string
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", "task-a"}, &stdout, &stderr, appDeps{
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			releasedPath = path
			return nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if releasedPath != expectedPath {
		t.Fatalf("released path = %q, want absolute %q", releasedPath, expectedPath)
	}
}

func TestRunWorktreesReleaseRequiresPath(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release"}, &stdout, &stderr, appDeps{
		releaseWorktree: func(context.Context, worktrees.Options, string) error {
			t.Fatal("releaseWorktree should not be called without a path")
			return nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if !strings.Contains(stderr.String(), "precisa do caminho da worktree") {
		t.Fatalf("expected missing-path error, got %q", stderr.String())
	}
}

func TestRunWorktreesReleaseWiresWorkspaceCwd(t *testing.T) {
	root := t.TempDir()
	var gotCwd string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", filepath.Join(root, "already-deleted")}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			gotCwd = options.Cwd
			return nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if gotCwd != root {
		t.Fatalf("release Options.Cwd = %q, want workspace root %q", gotCwd, root)
	}
}

func TestRunWorktreesReleaseHonorsExplicitCwd(t *testing.T) {
	launchDir := t.TempDir()
	repoDir := t.TempDir()
	var gotCwd string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", "-C", repoDir, filepath.Join(repoDir, "already-deleted")}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return launchDir, nil },
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			gotCwd = options.Cwd
			return nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if gotCwd != repoDir {
		t.Fatalf("release Options.Cwd = %q, want explicit -C root %q", gotCwd, repoDir)
	}
}

func TestRunWorktreesReleaseReportsErrors(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", "/no/such/worktree"}, &stdout, &stderr, appDeps{
		releaseWorktree: func(context.Context, worktrees.Options, string) error {
			return errors.New("unlock git worktree: not a valid worktree")
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if !strings.Contains(stderr.String(), "not a valid worktree") {
		t.Fatalf("expected underlying error, got %q", stderr.String())
	}
}

func TestRunWorktreesReleaseRedactsErrorText(t *testing.T) {
	secret := "sk-proj-abcDEF123_ghiJKL456-mnoPQR789stu"
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"worktrees", "release", "/tmp/" + secret + "/task"}, &stdout, &stderr, appDeps{
		releaseWorktree: func(context.Context, worktrees.Options, string) error {
			return fmt.Errorf("refusing to release /tmp/%s/task: not a registered worktree of this repository", secret)
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if strings.Contains(stderr.String(), secret) {
		t.Fatalf("release error leaked unredacted key-shaped path: %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "[REDACTED]") {
		t.Fatalf("expected redaction placeholder in error output, got %q", stderr.String())
	}
}

func TestRunVerifyTextAndJSON(t *testing.T) {
	cwd := t.TempDir()
	plan := verify.Plan{Root: cwd, Checks: []verify.Check{{ID: "go.test", Name: "Go tests", Command: []string{"go", "test", "./..."}}}}
	report := verify.Report{
		Root:      cwd,
		StartedAt: "2026-06-05T11:00:00Z",
		EndedAt:   "2026-06-05T11:00:01Z",
		OK:        true,
		Summary:   verify.Summary{Total: 1, Passed: 1},
		Results: []verify.Result{{
			ID:       "go.test",
			Name:     "Go tests",
			Command:  []string{"go", "test", "./..."},
			Status:   verify.StatusPass,
			ExitCode: 0,
			Stdout:   "ok",
			TestSummary: &testrunner.Summary{
				Framework: testrunner.FrameworkGo,
				Total:     2,
				Passed:    1,
				Failed:    1,
				Failures:  []testrunner.Failure{{Name: "TestBroken"}},
			},
		}},
	}

	for _, args := range [][]string{
		{"verify"},
		{"verify", "--json", "--only", "go.test"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := runWithDeps(args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				detectVerifyPlan: func(root string) (verify.Plan, error) {
					if root != cwd {
						t.Fatalf("verify root = %q, want %q", root, cwd)
					}
					return plan, nil
				},
				runVerify: func(ctx context.Context, gotPlan verify.Plan, options verify.RunOptions) verify.Report {
					if gotPlan.Root != cwd {
						t.Fatalf("plan root = %q, want %q", gotPlan.Root, cwd)
					}
					if strings.Contains(strings.Join(args, " "), "--only") && (len(options.Only) != 1 || options.Only[0] != "go.test") {
						t.Fatalf("Only = %#v, want go.test", options.Only)
					}
					return report
				},
				now: fixedCLITime("2026-06-05T11:00:00Z"),
			})

			if exitCode != exitSuccess {
				t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", stderr.String())
			}
			if strings.Contains(strings.Join(args, " "), "--json") {
				var decoded verify.Report
				if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
					t.Fatalf("decode verify JSON: %v\n%s", err, stdout.String())
				}
				if !decoded.OK || decoded.Summary.Passed != 1 {
					t.Fatalf("unexpected verify JSON: %#v", decoded)
				}
				if decoded.Root != cwd {
					t.Fatalf("decoded verify root = %q, want %q", decoded.Root, cwd)
				}
				var snapshot verify.ReportSnapshot
				if err := json.Unmarshal(stdout.Bytes(), &snapshot); err != nil {
					t.Fatalf("decode verify snapshot JSON: %v\n%s", err, stdout.String())
				}
				if snapshot.Contract != verify.ReportContractVersion || len(snapshot.Events) == 0 {
					t.Fatalf("verify JSON did not expose runtime contract: %#v", snapshot)
				}
			} else if !strings.Contains(stdout.String(), "Verificação QG") || !strings.Contains(stdout.String(), "go.test") || !strings.Contains(stdout.String(), cwd) || !strings.Contains(stdout.String(), "testes: total: 2, aprovados: 1, reprovados: 1") {
				t.Fatalf("unexpected verify text output: %q", stdout.String())
			}
		})
	}
}

func TestRunVerifyRedactsWorkspacePathsInOutput(t *testing.T) {
	secret := "sk-proj-abcdefghijklmnopqrstuvwxyz0"
	cwd := filepath.Join(t.TempDir(), secret, "workspace")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	plan := verify.Plan{Root: cwd}
	report := verify.Report{
		Root:      cwd,
		StartedAt: "2026-06-05T11:05:00Z",
		EndedAt:   "2026-06-05T11:05:01Z",
		OK:        true,
		Summary:   verify.Summary{},
		Results: []verify.Result{{
			ID:            "go.test",
			Name:          "Go tests",
			Command:       []string{"go", "test", "./..."},
			Status:        verify.StatusFail,
			OutputSummary: &verify.OutputSummary{Lines: []string{"failure at " + secret}},
			TestSummary: &testrunner.Summary{
				Framework: testrunner.FrameworkGo,
				Total:     1,
				Failed:    1,
				Failures: []testrunner.Failure{{
					Name:    secret,
					File:    filepath.Join(secret, "secret_test.go:12"),
					Message: "token " + secret,
				}},
			},
		}},
	}

	for _, args := range [][]string{
		{"verify"},
		{"verify", "--json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			exitCode := runWithDeps(args, &stdout, &stderr, appDeps{
				getwd: func() (string, error) { return cwd, nil },
				detectVerifyPlan: func(root string) (verify.Plan, error) {
					if root != cwd {
						t.Fatalf("verify root = %q, want %q", root, cwd)
					}
					return plan, nil
				},
				runVerify: func(context.Context, verify.Plan, verify.RunOptions) verify.Report {
					return report
				},
			})

			if exitCode != exitSuccess {
				t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
			}
			if strings.Contains(stdout.String(), secret) {
				t.Fatalf("verify output leaked secret path segment: %q", stdout.String())
			}
			if !strings.Contains(stdout.String(), redaction.RedactedSecret) {
				t.Fatalf("expected redaction marker in verify output, got %q", stdout.String())
			}
		})
	}
}

func TestRunVerifyReturnsProviderExitWhenChecksFail(t *testing.T) {
	cwd := t.TempDir()
	report := verify.Report{
		Root:    cwd,
		OK:      false,
		Summary: verify.Summary{Total: 1, Failed: 1},
		Results: []verify.Result{{
			ID:       "bun.test",
			Name:     "Bun tests",
			Command:  []string{"bun", "test"},
			Status:   verify.StatusFail,
			ExitCode: 1,
		}},
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"verify"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		detectVerifyPlan: func(string) (verify.Plan, error) {
			return verify.Plan{Root: cwd, Checks: []verify.Check{{ID: "bun.test", Name: "Bun tests", Command: []string{"bun", "test"}}}}, nil
		},
		runVerify: func(context.Context, verify.Plan, verify.RunOptions) verify.Report { return report },
	})

	if exitCode != exitProvider {
		t.Fatalf("expected provider-style failure exit %d, got %d", exitProvider, exitCode)
	}
	if !strings.Contains(stdout.String(), "reprovados") {
		t.Fatalf("expected failure summary in stdout, got %q", stdout.String())
	}
}

func TestRunVerifyAttemptsUsesSelfVerifyLoop(t *testing.T) {
	cwd := t.TempDir()
	plan := verify.Plan{Root: cwd, Checks: []verify.Check{{ID: "go.test", Name: "Go tests", Command: []string{"go", "test", "./..."}}}}
	loopReport := selfverify.Report{
		Root:       cwd,
		OK:         true,
		StopReason: selfverify.StopReasonPassed,
		Attempts: []selfverify.Attempt{
			{Number: 1, Report: verify.Report{Root: cwd, OK: false, Summary: verify.Summary{Total: 1, Failed: 1}}},
			{Number: 2, Report: verify.Report{Root: cwd, OK: true, Summary: verify.Summary{Total: 1, Passed: 1}}},
		},
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"verify", "--attempts", "2", "--json"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		detectVerifyPlan: func(root string) (verify.Plan, error) {
			if root != cwd {
				t.Fatalf("verify root = %q, want %q", root, cwd)
			}
			return plan, nil
		},
		runSelfVerify: func(ctx context.Context, gotPlan verify.Plan, options selfverify.Options) selfverify.Report {
			if options.MaxAttempts != 2 {
				t.Fatalf("MaxAttempts = %d, want 2", options.MaxAttempts)
			}
			return loopReport
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	var decoded selfverify.Report
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("decode verify loop JSON: %v\n%s", err, stdout.String())
	}
	if len(decoded.Attempts) != 2 || !decoded.OK || decoded.StopReason != selfverify.StopReasonPassed {
		t.Fatalf("unexpected loop JSON: %#v", decoded)
	}
	var snapshot selfverify.LoopSnapshot
	if err := json.Unmarshal(stdout.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode verify loop snapshot JSON: %v\n%s", err, stdout.String())
	}
	if snapshot.Contract != selfverify.LoopContractVersion || len(snapshot.Events) == 0 {
		t.Fatalf("verify loop JSON did not expose runtime contract: %#v", snapshot)
	}
}

func TestRunVerifyAttemptsFormatsSelfVerifyText(t *testing.T) {
	cwd := t.TempDir()
	plan := verify.Plan{Root: cwd, Checks: []verify.Check{{ID: "go.test", Name: "Go tests", Command: []string{"go", "test", "./..."}}}}
	loopReport := selfverify.Report{
		Root:       cwd,
		OK:         true,
		StopReason: selfverify.StopReasonPassed,
		Summary:    verify.Summary{Total: 1, Passed: 1},
		Attempts: []selfverify.Attempt{
			{
				Number:      1,
				Report:      verify.Report{Root: cwd, OK: false, Summary: verify.Summary{Total: 1, Failed: 1}},
				Remediation: &selfverify.Remediation{Applied: true, Message: "prepared retry"},
			},
			{Number: 2, Report: verify.Report{Root: cwd, OK: true, Summary: verify.Summary{Total: 1, Passed: 1}}},
		},
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"verify", "--attempts=2"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		detectVerifyPlan: func(string) (verify.Plan, error) {
			return plan, nil
		},
		runSelfVerify: func(context.Context, verify.Plan, selfverify.Options) selfverify.Report {
			return loopReport
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	output := stdout.String()
	for _, want := range []string{"Autoverificação QG", "raiz: " + cwd, "parada: passed", "resumo: total: 1, aprovados: 1, reprovados: 0, com erro: 0", "tentativa 1: falhou", "correção: aplicada - prepared retry", "tentativa 2: passou"} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in output: %q", want, output)
		}
	}
}

func TestRunChangesInspectAndCommit(t *testing.T) {
	cwd := t.TempDir()
	summary := qggit.ChangeSummary{
		Root:   cwd,
		Branch: "main",
		Commit: "abc1234",
		Files:  []qggit.FileChange{{Path: "README.md", Status: "modified", Unstaged: true}},
	}
	commit := qggit.CommitResult{
		Root:       cwd,
		Message:    "Update README",
		DryRun:     true,
		Committed:  false,
		Before:     summary,
		CommitHash: "",
	}

	t.Run("inspect json", func(t *testing.T) {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := runWithDeps([]string{"changes", "inspect", "--json"}, &stdout, &stderr, appDeps{
			getwd: func() (string, error) { return cwd, nil },
			inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
				if options.Cwd != cwd {
					t.Fatalf("inspect cwd = %q, want %q", options.Cwd, cwd)
				}
				return summary, nil
			},
		})

		if exitCode != exitSuccess {
			t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
		}
		var decoded qggit.ChangeSummary
		if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
			t.Fatalf("decode changes JSON: %v\n%s", err, stdout.String())
		}
		if len(decoded.Files) != 1 || decoded.Files[0].Path != "README.md" {
			t.Fatalf("unexpected changes JSON: %#v", decoded)
		}
		var snapshot qggit.ChangeSnapshot
		if err := json.Unmarshal(stdout.Bytes(), &snapshot); err != nil {
			t.Fatalf("decode changes snapshot JSON: %v\n%s", err, stdout.String())
		}
		if snapshot.Contract != qggit.ChangeContractVersion || len(snapshot.Events) == 0 {
			t.Fatalf("changes JSON did not expose runtime contract: %#v", snapshot)
		}
	})

	t.Run("commit dry-run", func(t *testing.T) {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		exitCode := runWithDeps([]string{"changes", "commit", "--message", "Update README", "--dry-run"}, &stdout, &stderr, appDeps{
			getwd: func() (string, error) { return cwd, nil },
			commitChanges: func(ctx context.Context, options qggit.CommitOptions) (qggit.CommitResult, error) {
				if options.Cwd != cwd || options.Message != "Update README" || !options.DryRun {
					t.Fatalf("unexpected commit options: %#v", options)
				}
				return commit, nil
			},
		})

		if exitCode != exitSuccess {
			t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Commit de alterações QG") || !strings.Contains(stdout.String(), "dry-run: true") {
			t.Fatalf("unexpected changes commit output: %q", stdout.String())
		}
	})
}

func TestRunChangesInspectThreadsBaseRef(t *testing.T) {
	cwd := t.TempDir()
	summary := qggit.ChangeSummary{
		Root:   cwd,
		Branch: "feature",
		Base:   "main",
		Files:  []qggit.FileChange{{Path: "feature.md", Status: "added"}},
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "inspect", "--base", "main"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if options.BaseRef != "main" {
				t.Fatalf("InspectOptions.BaseRef = %q, want main", options.BaseRef)
			}
			return summary, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "base: main") {
		t.Fatalf("expected base line in output, got %q", stdout.String())
	}
}

func TestRunChangesCommitRejectsBaseRef(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "commit", "--base", "main"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return t.TempDir(), nil },
		commitChanges: func(context.Context, qggit.CommitOptions) (qggit.CommitResult, error) {
			t.Fatal("commitChanges should not be called when --base is rejected")
			return qggit.CommitResult{}, nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if !strings.Contains(stderr.String(), "--base") {
		t.Fatalf("expected --base rejection error, got %q", stderr.String())
	}
}

func TestWriteChangesHelpMentionsBase(t *testing.T) {
	var out bytes.Buffer
	if err := writeChangesHelp(&out); err != nil {
		t.Fatalf("writeChangesHelp error: %v", err)
	}
	if !strings.Contains(out.String(), "--base") {
		t.Fatalf("expected --base in changes help, got %q", out.String())
	}
}

func TestParseChangesArgsBaseRef(t *testing.T) {
	for _, args := range [][]string{
		{"--base", "main"},
		{"--base=main"},
	} {
		options, help, err := parseChangesArgs(args, "inspect")
		if err != nil {
			t.Fatalf("parseChangesArgs(%v) error: %v", args, err)
		}
		if help {
			t.Fatalf("parseChangesArgs(%v) returned help", args)
		}
		if options.baseRef != "main" {
			t.Fatalf("baseRef = %q, want main (args %v)", options.baseRef, args)
		}
	}
}

func TestParseChangesArgsRejectsBaseOnCommit(t *testing.T) {
	_, _, err := parseChangesArgs([]string{"--base", "main"}, "commit")
	if err == nil || !strings.Contains(err.Error(), "--base") {
		t.Fatalf("expected --base rejection on commit, got %v", err)
	}
}

func TestParseChangesArgsRequiresBaseValue(t *testing.T) {
	if _, _, err := parseChangesArgs([]string{"--base"}, "inspect"); err == nil {
		t.Fatalf("expected error when --base has no value")
	}
}

func TestRunExecWorktreeUsesPreparedWorkspace(t *testing.T) {
	root := t.TempDir()
	worktreeDir := t.TempDir()
	var resolvedWorkspace string

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "task-a", "hello"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
			if options.Cwd != root || options.Name != "task-a" {
				t.Fatalf("unexpected worktree options: %#v", options)
			}
			return worktrees.Result{Name: "task-a", Path: worktreeDir, RepoRoot: root, SourceBranch: "main", SourceCommit: "abc1234"}, nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			resolvedWorkspace = workspaceRoot
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return echoExecProvider{}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if resolvedWorkspace != worktreeDir {
		t.Fatalf("resolved workspace = %q, want worktree %q", resolvedWorkspace, worktreeDir)
	}
	if !strings.Contains(stdout.String(), "hello") {
		t.Fatalf("expected provider output, got %q", stdout.String())
	}
}

func TestRunExecWorktreeReleasesLockAfterRun(t *testing.T) {
	root := t.TempDir()
	worktreeDir := t.TempDir()
	var releasedPath string
	releaseCalls := 0

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "task-a", "hello"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{Name: "task-a", Path: worktreeDir, RepoRoot: root, SourceBranch: "main", SourceCommit: "abc1234", LockAcquired: true}, nil
		},
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			releaseCalls++
			releasedPath = path
			return nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return echoExecProvider{}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if releaseCalls != 1 {
		t.Fatalf("releaseWorktree call count = %d, want 1", releaseCalls)
	}
	if releasedPath != worktreeDir {
		t.Fatalf("released path = %q, want %q", releasedPath, worktreeDir)
	}
}

func TestRunExecWorktreeKeepsLockItDidNotAcquire(t *testing.T) {
	root := t.TempDir()
	worktreeDir := t.TempDir()
	releaseCalls := 0

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "task-a", "hello"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{Name: "task-a", Path: worktreeDir, RepoRoot: root, SourceBranch: "main", SourceCommit: "abc1234", Reused: true, LockAcquired: false}, nil
		},
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			releaseCalls++
			return nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return echoExecProvider{}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if releaseCalls != 0 {
		t.Fatalf("releaseWorktree call count = %d, want 0 for a lock this run did not acquire", releaseCalls)
	}
}

func TestRunExecWorktreeSurfacesReleaseFailure(t *testing.T) {
	root := t.TempDir()
	worktreeDir := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "task-a", "hello"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{Name: "task-a", Path: worktreeDir, RepoRoot: root, SourceBranch: "main", SourceCommit: "abc1234", LockAcquired: true}, nil
		},
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			return errors.New("unlock git worktree: boom")
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return echoExecProvider{}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), worktreeDir) || !strings.Contains(stderr.String(), "boom") {
		t.Fatalf("expected release failure with path on stderr, got %q", stderr.String())
	}
}

func TestRunExecWorktreeRedactsReleaseFailureText(t *testing.T) {
	root := t.TempDir()
	worktreeDir := t.TempDir()
	secret := "sk-proj-abcDEF123_ghiJKL456-mnoPQR789stu"

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "task-a", "hello"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return root, nil },
		prepareWorktree: func(ctx context.Context, options worktrees.Options) (worktrees.Result, error) {
			return worktrees.Result{Name: "task-a", Path: worktreeDir, RepoRoot: root, SourceBranch: "main", SourceCommit: "abc1234", LockAcquired: true}, nil
		},
		releaseWorktree: func(ctx context.Context, options worktrees.Options, path string) error {
			return fmt.Errorf("refusing to release /tmp/%s/task: not a registered worktree of this repository", secret)
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(config.ProviderProfile) (qgruntime.Provider, error) {
			return echoExecProvider{}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if strings.Contains(stderr.String(), secret) {
		t.Fatalf("deferred release diagnostic leaked unredacted key-shaped path: %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "[REDACTED]") {
		t.Fatalf("expected redaction placeholder in deferred release diagnostic, got %q", stderr.String())
	}
}

func TestRunExecRejectsForkWithWorktree(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree", "--fork", "qg_parent", "hello"}, &stdout, &stderr, appDeps{
		prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
			t.Fatal("prepareWorktree should not be called for invalid flags")
			return worktrees.Result{}, nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if !strings.Contains(stderr.String(), "--fork cannot be used with --worktree") {
		t.Fatalf("expected flag conflict error, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout.String())
	}
}

func TestRunExecRejectsWorktreeDirWithoutWorktree(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"exec", "--worktree-dir", "/tmp/qg", "hello"}, &stdout, &stderr, appDeps{
		prepareWorktree: func(context.Context, worktrees.Options) (worktrees.Result, error) {
			t.Fatal("prepareWorktree should not be called for invalid flags")
			return worktrees.Result{}, nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected usage exit %d, got %d", exitUsage, exitCode)
	}
	if !strings.Contains(stderr.String(), "--worktree-dir requires --worktree") {
		t.Fatalf("expected worktree-dir dependency error, got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", stdout.String())
	}
}

func TestParseChangesArgsAuto(t *testing.T) {
	for _, cmd := range []string{"commit", "push", "pr"} {
		for _, args := range [][]string{
			{"--auto"},
			{"-a"},
		} {
			options, help, err := parseChangesArgs(args, cmd)
			if err != nil {
				t.Fatalf("parseChangesArgs(%v, %q) error: %v", args, cmd, err)
			}
			if help {
				t.Fatalf("parseChangesArgs(%v, %q) returned help", args, cmd)
			}
			if !options.auto {
				t.Fatalf("auto = false, want true (args %v, cmd %q)", args, cmd)
			}
		}
	}

	_, _, err := parseChangesArgs([]string{"--auto"}, "inspect")
	if err == nil || !strings.Contains(err.Error(), "--auto só vale para commit, push ou pr") {
		t.Fatalf("expected --auto rejection on inspect, got %v", err)
	}

	_, _, err = parseChangesArgs([]string{"--message", "foo", "--auto"}, "commit")
	if err == nil || !strings.Contains(err.Error(), "não dá para usar --message e --auto juntos") {
		t.Fatalf("expected --message and --auto conflict error, got %v", err)
	}

	_, _, err = parseChangesArgs([]string{"--message=", "--auto"}, "commit")
	if err == nil || !strings.Contains(err.Error(), "não dá para usar --message e --auto juntos") {
		t.Fatalf("expected empty --message and --auto conflict error, got %v", err)
	}

	for _, cmd := range []string{"commit", "push"} {
		opts, _, err := parseChangesArgs([]string{"--dry-run"}, cmd)
		if err != nil || !opts.dryRun {
			t.Fatalf("expected --dry-run accepted on %q, got opts=%+v err=%v", cmd, opts, err)
		}
	}
	for _, cmd := range []string{"pr", "inspect"} {
		_, _, err := parseChangesArgs([]string{"--dry-run"}, cmd)
		if err == nil || !strings.Contains(err.Error(), "--dry-run só vale para commit ou push") {
			t.Fatalf("expected --dry-run rejected on %q, got %v", cmd, err)
		}
	}
}

type mockCommitMsgProvider struct {
	response string
	req      qgruntime.CompletionRequest
	err      error
}

func (p *mockCommitMsgProvider) StreamCompletion(ctx context.Context, request qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	p.req = request
	if p.err != nil {
		return nil, p.err
	}
	events := make(chan qgruntime.StreamEvent, 2)
	events <- qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: p.response}
	events <- qgruntime.StreamEvent{Type: qgruntime.StreamEventDone}
	close(events)
	return events, nil
}

func TestRunChangesCommitAuto(t *testing.T) {
	cwd := t.TempDir()
	summary := qggit.ChangeSummary{
		Root:   cwd,
		Branch: "main",
		Files:  []qggit.FileChange{{Path: "README.md", Status: "modified"}},
		Diff:   "some diff content with ghp_1234567890abcdefghijklmnopqrstuvwxyz",
	}

	mockProv := &mockCommitMsgProvider{
		response: "```\nfeat: auto commit message\n```",
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	commitCalled := false

	exitCode := runWithDeps([]string{"changes", "commit", "--auto"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			return summary, nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			cfg := execResolvedConfig()
			cfg.Provider.Name = "openai"
			cfg.Provider.Model = "gpt-4o"
			return cfg, nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return mockProv, nil
		},
		commitChanges: func(ctx context.Context, options qggit.CommitOptions) (qggit.CommitResult, error) {
			commitCalled = true
			if options.Message != "feat: auto commit message" {
				t.Fatalf("expected commit message 'feat: auto commit message', got %q", options.Message)
			}
			return qggit.CommitResult{
				Root:       cwd,
				Message:    options.Message,
				Committed:  true,
				CommitHash: "abc1234",
				Before:     summary,
			}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if !commitCalled {
		t.Fatal("expected commitChanges to be called")
	}
	promptContent := mockProv.req.Messages[0].Content
	if strings.Contains(promptContent, "ghp_1234567890abcdefghijklmnopqrstuvwxyz") {
		t.Fatal("expected secret in diff to be redacted, but it was found in the prompt")
	}
	if !strings.Contains(promptContent, "[REDACTED]") && !strings.Contains(promptContent, "REDACTED") {
		t.Fatalf("expected redacted diff content in prompt, got: %q", promptContent)
	}
	if !strings.Contains(stdout.String(), "Gerando mensagem de commit...") {
		t.Fatalf("expected status message in stdout, got %q", stdout.String())
	}

	t.Run("EmptyLLMResponse", func(t *testing.T) {
		mockProvEmpty := &mockCommitMsgProvider{
			response: "   \n\n   ",
		}
		var stdout, stderr bytes.Buffer
		code := runWithDeps([]string{"changes", "commit", "--auto"}, &stdout, &stderr, appDeps{
			getwd: func() (string, error) { return cwd, nil },
			inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
				return summary, nil
			},
			resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
				return execResolvedConfig(), nil
			},
			newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
				return mockProvEmpty, nil
			},
		})
		if code == exitSuccess {
			t.Fatal("expected command to fail when LLM returns empty response, got success")
		}
		if !strings.Contains(stderr.String(), "mensagem de commit vazia") {
			t.Fatalf("expected empty commit message error in stderr, got %q", stderr.String())
		}
	})
}

func TestEnsureFeatureBranchCreatesBranchOffDefaultWithoutProvider(t *testing.T) {
	cwd := t.TempDir()
	var createdName string

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != "someone/readme-md" || createdName != "someone/readme-md" {
		t.Fatalf("unexpected branch: got %q (created %q)", branch, createdName)
	}
}

func TestEnsureFeatureBranchUsesLLMSlugWhenProviderConfigured(t *testing.T) {
	cwd := t.TempDir()
	mockProv := &mockCommitMsgProvider{response: "add login page"}
	var createdName string

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{AutoNaming: true}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return mockProv, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != "someone/add-login-page" || createdName != "someone/add-login-page" {
		t.Fatalf("unexpected branch: got %q (created %q)", branch, createdName)
	}
}

func TestEnsureFeatureBranchNormalizesMessyLLMSlugResponse(t *testing.T) {
	cwd := t.TempDir()
	mockProv := &mockCommitMsgProvider{response: "\n\"add login page\"\n"}
	var createdName string

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{AutoNaming: true}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return mockProv, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != "someone/add-login-page" || createdName != "someone/add-login-page" {
		t.Fatalf("unexpected branch: got %q (created %q)", branch, createdName)
	}
}

func TestExtractBranchSlug(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"RawSlug", "add-login-page", "add-login-page"},
		{"Preamble", "Here is a suggested branch name:\nadd-login-page", "add-login-page"},
		{"PreambleWithMultiWord", "Here is a suggested branch name:\nadd login page", "add login page"},
		{"PreambleInlineWithColon", "Here is a suggested branch name: add login page", "add login page"},
		{"InlineLabeledSlug", "Branch name: add-login-page", "add-login-page"},
		{"OneWordAckThenSpaced", "Sure\nadd login page", "add login page"},
		{"OneWordAckThenKebab", "Certainly\nadd-login-page", "add-login-page"},
		{"CodeFence", "```\nadd-login-page\n```", "add-login-page"},
		{"FencedWithLanguage", "```text\nadd-login-page\n```", "add-login-page"},
		{"QuotedPhrase", "\n\"add login page\"\n", "add login page"},
		{"TrailingPeriodSpaced", "add login page.", "add login page"},
		{"TrailingPeriodKebab", "add-login-page.", "add-login-page"},
		{"EmptyResponse", "   \n\n  ", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractBranchSlug(tc.in); got != tc.want {
				t.Fatalf("extractBranchSlug(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFallbackBranchSlug(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []qggit.FileChange
		want  string
	}{
		{"NoFiles", nil, "changes"},
		{"RootFile", []qggit.FileChange{{Path: "README.md", Status: "modified"}}, "readme-md"},
		{"SlashSeparatedPath", []qggit.FileChange{{Path: "docs/guide.md", Status: "modified"}}, "guide-md"},
		{"DeepGitStylePath", []qggit.FileChange{{Path: "internal/cli/workflows.go", Status: "modified"}}, "workflows-go"},
		{"MultipleFiles", []qggit.FileChange{{Path: "a.md", Status: "added"}, {Path: "b.md", Status: "added"}}, "update-2-files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fallbackBranchSlug(qggit.ChangeSummary{Files: tc.files}); got != tc.want {
				t.Fatalf("fallbackBranchSlug(%#v) = %q, want %q", tc.files, got, tc.want)
			}
		})
	}
}

func TestEnsureFeatureBranchExtractsSlugFromMessyLLMReplies(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
	}{
		{"Preamble", "Here is a suggested branch name:\nadd-login-page"},
		{"PreambleWithMultiWord", "Here is a suggested branch name:\nadd login page"},
		{"CodeFence", "```\nadd-login-page\n```"},
		{"FencedWithLanguage", "```text\nadd-login-page\n```"},
		{"TrailingPeriod", "add login page."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			mockProv := &mockCommitMsgProvider{response: tc.response}
			var createdName string

			branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{AutoNaming: true}, appDeps{
				isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
					return true, "main", "origin", nil
				},
				commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
				inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
				resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
					return execResolvedConfig(), nil
				},
				newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
					return mockProv, nil
				},
				currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
				createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
					createdName = options.Name
					return qggit.BranchResult{Branch: options.Name}, nil
				},
			})
			if err != nil {
				t.Fatalf("ensureFeatureBranch returned error: %v", err)
			}
			if branch != "someone/add-login-page" || createdName != "someone/add-login-page" {
				t.Fatalf("unexpected branch: got %q (created %q)", branch, createdName)
			}
		})
	}
}

func TestEnsureFeatureBranchFallsBackWhenLLMNamingFails(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider qgruntime.Provider
		provErr  error
	}{
		{"ProviderError", &mockCommitMsgProvider{err: errors.New("provider down")}, nil},
		{"EmptySlug", &mockCommitMsgProvider{response: "   \n\n  "}, nil},
		{"NewProviderFails", nil, errors.New("cannot construct provider")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			var createdName string
			var stdout bytes.Buffer

			branch, _, _, err := ensureFeatureBranch(context.Background(), &stdout, cwd, "", featureBranchOptions{AutoNaming: true}, appDeps{
				isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
					return true, "main", "origin", nil
				},
				commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
				inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
				resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
					return execResolvedConfig(), nil
				},
				newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
					if tc.provErr != nil {
						return nil, tc.provErr
					}
					return tc.provider, nil
				},
				currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
				createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
					createdName = options.Name
					return qggit.BranchResult{Branch: options.Name}, nil
				},
			})
			if err != nil {
				t.Fatalf("ensureFeatureBranch returned error: %v", err)
			}
			if branch != "someone/login-go" || createdName != "someone/login-go" {
				t.Fatalf("expected deterministic fallback someone/login-go, got %q (created %q)", branch, createdName)
			}
			if !strings.Contains(stdout.String(), "Nome automático indisponível; usando nome padrão.") {
				t.Fatalf("expected fallback notice in stdout, got %q", stdout.String())
			}
		})
	}

	t.Run("JSONModeSuppressesNotice", func(t *testing.T) {
		cwd := t.TempDir()
		var stdout bytes.Buffer
		branch, _, _, err := ensureFeatureBranch(context.Background(), &stdout, cwd, "", featureBranchOptions{JSONMode: true, AutoNaming: true}, appDeps{
			isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
				return true, "main", "origin", nil
			},
			commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
			inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
			resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
				return execResolvedConfig(), nil
			},
			newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
				return &mockCommitMsgProvider{err: errors.New("provider down")}, nil
			},
			currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
			createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
				return qggit.BranchResult{Branch: options.Name}, nil
			},
		})
		if err != nil {
			t.Fatalf("ensureFeatureBranch returned error: %v", err)
		}
		if branch != "someone/login-go" {
			t.Fatalf("expected deterministic fallback, got %q", branch)
		}
		if strings.Contains(stdout.String(), "Nome automático indisponível") || strings.Contains(stdout.String(), "Gerando nome de branch") {
			t.Fatalf("json mode must suppress naming notices, got %q", stdout.String())
		}
	})
}

func TestEnsureFeatureBranchSkipsWhenNotOnDefault(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	branch, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return false, "feat/existing", "origin", nil
		},
		remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
			return true, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != "feat/existing" {
		t.Fatalf("expected existing branch to be returned unchanged, got %q", branch)
	}
	if created {
		t.Fatal("expected an already-published branch not to require the nonexistence lease")
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when already off the default branch")
	}
}

func TestEnsureFeatureBranchSkipsWhenAllowDefaultOrDryRun(t *testing.T) {
	for _, tc := range []struct {
		name               string
		allowDefaultBranch bool
		dryRun             bool
	}{
		{"AllowDefaultBranch", true, false},
		{"DryRun", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{AllowDefaultBranch: tc.allowDefaultBranch, DryRun: tc.dryRun}, appDeps{
				isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
					t.Fatal("isDefaultBranch should not be called")
					return false, "", "", nil
				},
			})
			if err != nil {
				t.Fatalf("ensureFeatureBranch returned error: %v", err)
			}
			if branch != "" {
				t.Fatalf("expected empty branch (defer to current HEAD), got %q", branch)
			}
		})
	}
}

func TestEnsureFeatureBranchNamesFromHeadCommitAfterCommit(t *testing.T) {
	cwd := t.TempDir()
	var createdName string

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect(nil, ""),
		headCommitSubject: func(ctx context.Context, cwd string) string {
			return "fix(parser): handle empty input"
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != createdName || !strings.HasPrefix(branch, "someone/fix-parser") {
		t.Fatalf("expected a name derived from the HEAD commit subject, got %q", branch)
	}
}

func TestEnsureFeatureBranchDoesNotCallProviderWithoutAuto(t *testing.T) {
	cwd := t.TempDir()

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "login.go", Status: "added"}}, "+func Login() {}"),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			t.Fatal("provider must not be constructed without --auto")
			return nil, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if branch != "someone/login-go" {
		t.Fatalf("expected the deterministic local name, got %q", branch)
	}
}

func TestEnsureFeatureBranchThreadsDiffBytesToInspect(t *testing.T) {
	cwd := t.TempDir()
	var gotMaxDiffBytes int
	mockProv := &mockCommitMsgProvider{
		response: "feat/capped-diff-branch",
	}

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{AutoNaming: true, MaxDiffBytes: 4096}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) == "" {
				return qggit.ChangeSummary{Clean: true}, nil
			}
			gotMaxDiffBytes = options.MaxDiffBytes
			return qggit.ChangeSummary{
				Files: []qggit.FileChange{{Path: "README.md", Status: "modified"}},
				Diff:  "diff --git a/README.md b/README.md\n+capped diff content",
			}, nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return execResolvedConfig(), nil
		},
		newProvider: func(profile config.ProviderProfile) (qgruntime.Provider, error) {
			return mockProv, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if gotMaxDiffBytes != 4096 {
		t.Fatalf("expected MaxDiffBytes 4096 threaded into Inspect, got %d", gotMaxDiffBytes)
	}
	if len(mockProv.req.Messages) == 0 || !strings.Contains(mockProv.req.Messages[len(mockProv.req.Messages)-1].Content, "capped diff content") {
		t.Fatalf("expected provider request to contain capped diff content, got %#v", mockProv.req)
	}
}

func TestEnsureFeatureBranchRefusesWhenNothingToPublish(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			return 0, nil
		},
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) != "" {
				t.Fatal("base-ref inspect should not run when there is nothing to publish")
			}
			return qggit.ChangeSummary{Clean: true}, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "nada para publicar") {
		t.Fatalf("expected a no-changes-to-publish error, got %v", err)
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when nothing is publishable")
	}
}

func TestEnsureFeatureBranchRefusesDirtyWorkingTree(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			t.Fatal("commitsAhead should not run when the working tree is dirty")
			return 0, nil
		},
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) != "" {
				t.Fatal("base-ref inspect should not run when the working tree is dirty")
			}
			return qggit.ChangeSummary{
				Clean: false,
				Files: []qggit.FileChange{{Path: "wip.go", Status: "modified"}},
			}, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "mudanças sem commit") {
		t.Fatalf("expected an uncommitted-changes error, got %v", err)
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when the working tree is dirty")
	}
}

func TestEnsureFeatureBranchFailsWhenAheadCountUnknown(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			return 0, errors.New("unknown revision origin/main")
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			return false, nil
		},
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) != "" {
				t.Fatal("base-ref inspect should not run when the ahead count is unknown")
			}
			return qggit.ChangeSummary{Clean: true}, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "se HEAD está à frente") {
		t.Fatalf("expected an ahead-count-unknown error, got %v", err)
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when the publishable range is unknown")
	}
}

func TestEnsureFeatureBranchFailsWhenUnbornCheckErrors(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			return 0, errors.New("unknown revision origin/main")
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			return false, errors.New("remote unreachable")
		},
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) != "" {
				t.Fatal("base-ref inspect should not run when the ahead count is unknown")
			}
			return qggit.ChangeSummary{Clean: true}, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "se HEAD está à frente") {
		t.Fatalf("expected an ahead-count-unknown error, got %v", err)
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when the unborn state is unconfirmed")
	}
}

func TestEnsureFeatureBranchRefusesUnbornRemote(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false
	var isUnbornRemoteCalled bool

	_, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		inspectChanges: featureBranchInspect(nil, ""),
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			return 0, errors.New("unknown revision origin/main..HEAD")
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			isUnbornRemoteCalled = true
			if remote != "origin" {
				t.Fatalf("expected the resolved remote %q, got %q", "origin", remote)
			}
			return true, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "ainda não tem branches") || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected unborn-remote refuse error mentioning --yes, got %v", err)
	}
	if !isUnbornRemoteCalled {
		t.Fatal("expected isUnbornRemote to be consulted after commitsAhead failed")
	}
	if created || createBranchCalled {
		t.Fatal("expected no feature branch on an unborn remote")
	}
}

func TestEnsureFeatureBranchInspectsAgainstResolvedRemoteBranch(t *testing.T) {
	cwd := t.TempDir()
	var gotBaseRef string

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			if strings.TrimSpace(options.BaseRef) == "" {
				return qggit.ChangeSummary{Clean: true}, nil
			}
			gotBaseRef = options.BaseRef
			return qggit.ChangeSummary{Files: []qggit.FileChange{{Path: "README.md", Status: "modified"}}}, nil
		},
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if gotBaseRef != "origin/main" {
		t.Fatalf("expected Inspect to diff against %q, got %q", "origin/main", gotBaseRef)
	}
}

func TestRunChangesPushUsesResolvedRemoteForNewBranch(t *testing.T) {
	cwd := t.TempDir()
	var pushedRemote string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "upstream", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			pushedRemote = options.Remote
			return qggit.PushResult{Remote: options.Remote, Branch: options.Branch}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if pushedRemote != "upstream" {
		t.Fatalf("expected push to target the resolved remote %q, got %q", "upstream", pushedRemote)
	}
}

func TestRunChangesPushCreatesFeatureBranchWhenOnDefault(t *testing.T) {
	cwd := t.TempDir()
	var pushedBranch string
	var requiredNewRemoteBranch bool

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			pushedBranch = options.Branch
			requiredNewRemoteBranch = options.RequireNewRemoteBranch
			return qggit.PushResult{Remote: "origin", Branch: options.Branch}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if pushedBranch != "someone/readme-md" {
		t.Fatalf("expected push to target the newly created branch, got %q", pushedBranch)
	}
	if !strings.Contains(stdout.String(), "Branch someone/readme-md criada") {
		t.Fatalf("expected branch-creation message in stdout, got %q", stdout.String())
	}
	if !requiredNewRemoteBranch {
		t.Fatal("expected Push to require the destination not already exist on the remote")
	}
}

func TestRunChangesPRCreatesFeatureBranchWhenOnDefault(t *testing.T) {
	cwd := t.TempDir()
	var pushedBranch string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "pr", "--fill"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			pushedBranch = options.Branch
			return qggit.PushResult{Remote: "origin", Branch: options.Branch}, nil
		},
		createPR: func(ctx context.Context, options qggit.PROptions) (qggit.PRResult, error) {
			return qggit.PRResult{Output: "https://example.invalid/pr/1"}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if pushedBranch != "someone/readme-md" {
		t.Fatalf("expected pushChanges to target the newly created branch, got %q", pushedBranch)
	}
	if !strings.Contains(stdout.String(), "Branch someone/readme-md criada") {
		t.Fatalf("expected branch-creation message in stdout, got %q", stdout.String())
	}
}

func TestRunChangesPushSkipsBranchCreationWithYes(t *testing.T) {
	cwd := t.TempDir()
	isDefaultBranchCalled := false

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push", "--yes"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			isDefaultBranchCalled = true
			return true, "main", "origin", nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			if options.Branch != "" {
				t.Fatalf("expected empty Branch (defer to current HEAD) with --yes, got %q", options.Branch)
			}
			if options.RequireNewRemoteBranch {
				t.Fatal("expected RequireNewRemoteBranch to be false: no branch was created")
			}
			return qggit.PushResult{Remote: "origin", Branch: "main"}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if isDefaultBranchCalled {
		t.Fatal("expected isDefaultBranch not to be consulted when --yes is passed")
	}
}

func TestRunChangesPRRejectsUnbornRemoteEvenWithYes(t *testing.T) {
	cwd := t.TempDir()
	isUnbornRemoteCalled := false

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "pr", "--yes", "--fill"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			isUnbornRemoteCalled = true
			if remote != "origin" {
				t.Fatalf("expected remote %q, got %q", "origin", remote)
			}
			return true, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			t.Fatal("pushChanges should not be called on unborn remote")
			return qggit.PushResult{}, nil
		},
		createPR: func(ctx context.Context, options qggit.PROptions) (qggit.PRResult, error) {
			t.Fatal("createPR should not be called on unborn remote")
			return qggit.PRResult{}, nil
		},
	})

	if exitCode != exitUsage {
		t.Fatalf("expected exit code %d, got %d", exitUsage, exitCode)
	}
	if !isUnbornRemoteCalled {
		t.Fatal("expected isUnbornRemote to be consulted even when --yes is passed")
	}
	if !strings.Contains(stderr.String(), "não é possível abrir pull request no remoto origin, que ainda está vazio; envie primeiro a branch padrão") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunChangesPushRequiresLeaseWhenBranchMissingOnRemote(t *testing.T) {
	cwd := t.TempDir()
	var requireNewRemoteBranch bool
	var pushedBranch string
	var remoteProbed bool
	createBranchCalled := false

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return false, "someone/readme-md", "origin", nil
		},
		remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
			remoteProbed = true
			if remote != "origin" || branch != "someone/readme-md" {
				t.Fatalf("unexpected remote probe: %s/%s", remote, branch)
			}
			return false, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{}, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			pushedBranch = options.Branch
			requireNewRemoteBranch = options.RequireNewRemoteBranch
			return qggit.PushResult{Remote: options.Remote, Branch: options.Branch}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called on a retry already off the default branch")
	}
	if !remoteProbed {
		t.Fatal("expected a live remote check before deciding the lease")
	}
	if pushedBranch != "someone/readme-md" {
		t.Fatalf("expected the retry to target the same branch, got %q", pushedBranch)
	}
	if !requireNewRemoteBranch {
		t.Fatal("expected the nonexistence lease when the remote check finds no branch")
	}
}

func TestRunChangesPushDropsLeaseWhenBranchExistsOnRemote(t *testing.T) {
	cwd := t.TempDir()
	var requireNewRemoteBranch bool
	var remoteProbed bool

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return false, "someone/readme-md", "origin", nil
		},
		remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
			remoteProbed = true
			if remote != "origin" || branch != "someone/readme-md" {
				t.Fatalf("unexpected remote probe: %s/%s", remote, branch)
			}
			return true, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			requireNewRemoteBranch = options.RequireNewRemoteBranch
			return qggit.PushResult{Remote: options.Remote, Branch: options.Branch}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if !remoteProbed {
		t.Fatal("expected a live remote check before deciding the lease")
	}
	if requireNewRemoteBranch {
		t.Fatal("expected no nonexistence lease when the remote check finds the branch")
	}
}

func TestRunChangesPushChecksSelectedRemoteNotConfiguredUpstream(t *testing.T) {
	cwd := t.TempDir()
	var probedRemote string
	var requireNewRemoteBranch bool

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push", "--remote", "upstream"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			if options.Remote != "upstream" {
				t.Fatalf("expected requested remote upstream, got %q", options.Remote)
			}
			return false, "user/feature", "origin", nil
		},
		remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
			probedRemote = remote
			return false, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			requireNewRemoteBranch = options.RequireNewRemoteBranch
			return qggit.PushResult{Remote: options.Remote, Branch: options.Branch}, nil
		},
	})

	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if probedRemote != "upstream" {
		t.Fatalf("expected the live check against the requested remote upstream, got %q", probedRemote)
	}
	if !requireNewRemoteBranch {
		t.Fatal("expected the nonexistence lease for the not-yet-published upstream remote")
	}
}

func TestEnsureFeatureBranchRefreshesTrackingRefBeforeCheckingAhead(t *testing.T) {
	cwd := t.TempDir()
	refreshed := false
	var createdName string

	branch, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
			if remote != "origin" || branch != "main" {
				t.Fatalf("unexpected refresh target: %s/%s", remote, branch)
			}
			refreshed = true
			return nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			if !refreshed {
				return 0, nil
			}
			return 2, nil
		},
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		resolveConfig: func(workspaceRoot string, overrides config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{}, nil
		},
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if !refreshed {
		t.Fatal("expected the tracking ref to be refreshed before the ahead check")
	}
	if branch != "someone/readme-md" || createdName != "someone/readme-md" {
		t.Fatalf("unexpected branch: got %q (created %q)", branch, createdName)
	}
}

func TestEnsureFeatureBranchFailsClosedWhenTrackingRefCannotBeRefreshed(t *testing.T) {
	cwd := t.TempDir()
	createBranchCalled := false

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
			return errors.New("remote unreachable")
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			return 0, nil
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			return false, nil
		},
		inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
			return qggit.ChangeSummary{Clean: true}, nil
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createBranchCalled = true
			return qggit.BranchResult{Branch: options.Name}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "se HEAD está à frente") {
		t.Fatalf("expected a fail-closed error when the tracking ref could not be refreshed, got %v", err)
	}
	if createBranchCalled {
		t.Fatal("expected createBranch not to be called when the tracking ref could not be refreshed")
	}
}

func TestEnsureFeatureBranchErrorsWhenRemoteCheckFails(t *testing.T) {
	cwd := t.TempDir()
	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return false, "user/slug", "origin", nil
		},
		remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
			return false, errors.New("remote unreachable")
		},
	})
	if err == nil || !strings.Contains(err.Error(), "não foi possível verificar se") {
		t.Fatalf("expected a clear remote-check error, got %v", err)
	}
}

func TestRunChangesPRYesBypassesDefaultBranchCheck(t *testing.T) {
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "pr", "--yes", "--fill"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return false, "", "", errors.New("remote unreachable")
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			return qggit.PushResult{Remote: "origin", Branch: "main"}, nil
		},
		createPR: func(ctx context.Context, options qggit.PROptions) (qggit.PRResult, error) {
			return qggit.PRResult{Output: "https://example.invalid/pr/1"}, nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d with --yes even when isDefaultBranch errors, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
}

func TestEnsureFeatureBranchRestoresDefaultBranchAfterCreate(t *testing.T) {
	cwd := t.TempDir()
	var resetBranch, resetTip, resetExpectedOld string
	var createdName string

	branch, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser:     func(ctx context.Context, cwd string) string { return "Someone" },
		currentBranchTip:   func(ctx context.Context, cwd string) string { return "abc123" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			createdName = options.Name
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			resetBranch = branch
			resetTip = newTip
			resetExpectedOld = expectedOld
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if !created || branch != createdName {
		t.Fatalf("expected a created branch, got branch=%q created=%v", branch, created)
	}
	if resetBranch != "main" || resetTip != "origin/main" {
		t.Fatalf("expected reset of main to origin/main, got branch=%q tip=%q", resetBranch, resetTip)
	}
	if resetExpectedOld != "abc123" {
		t.Fatalf("expected compare-and-swap old value abc123, got %q", resetExpectedOld)
	}
}

func TestEnsureFeatureBranchRollsBackWhenDefaultRestoreFails(t *testing.T) {
	cwd := t.TempDir()
	deletedBranch := ""

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser: func(ctx context.Context, cwd string) string { return "user" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			return errors.New("update-ref failed")
		},
		deleteBranch: func(ctx context.Context, cwd, fallbackBranch, branchToDelete string) error {
			if fallbackBranch != "main" {
				t.Fatalf("expected fallback main, got %q", fallbackBranch)
			}
			deletedBranch = branchToDelete
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "restaurar a branch padrão") {
		t.Fatalf("expected restore error, got %v", err)
	}
	if deletedBranch != "user/readme-md" {
		t.Fatalf("expected rollback deletion of user/readme-md, got %q", deletedBranch)
	}
}

func TestEnsureFeatureBranchReportsRollbackFailureWhenDeleteAlsoFails(t *testing.T) {
	cwd := t.TempDir()

	_, _, _, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser: func(ctx context.Context, cwd string) string { return "user" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			return errors.New("update-ref failed")
		},
		deleteBranch: func(ctx context.Context, cwd, fallbackBranch, branchToDelete string) error {
			return errors.New("cannot delete branch: checked out")
		},
	})
	if err == nil {
		t.Fatal("expected dual-failure error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "restaurar a branch padrão") || !strings.Contains(msg, "rollback de user/readme-md também falhou") {
		t.Fatalf("expected restore+rollback error, got %v", err)
	}
	if !strings.Contains(msg, "cannot delete branch") {
		t.Fatalf("expected delete cause in error, got %v", err)
	}
}

func TestEnsureFeatureBranchPreservesBranchOnCompareAndSwapConflict(t *testing.T) {
	cwd := t.TempDir()
	deleteCalled := false

	branch, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:   func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser: func(ctx context.Context, cwd string) string { return "user" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			return fmt.Errorf("%w: update-ref refs/heads/main: stale", qggit.ErrCompareAndSwapConflict)
		},
		deleteBranch: func(ctx context.Context, cwd, fallbackBranch, branchToDelete string) error {
			deleteCalled = true
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected a restore error on a compare-and-swap conflict")
	}
	if deleteCalled {
		t.Fatal("compare-and-swap conflict must not delete the generated branch: it owns the user's commits")
	}
	if !strings.Contains(err.Error(), "preservada") {
		t.Fatalf("expected the error to report the branch was preserved, got %v", err)
	}
	if !strings.Contains(err.Error(), "user/readme-md") {
		t.Fatalf("expected the error to name the preserved branch, got %v", err)
	}
	if created || branch != "" {
		t.Fatalf("expected no usable branch result, got branch=%q created=%v", branch, created)
	}
}

func TestEnsureFeatureBranchRestoresSourceUpstreamOnForkRemote(t *testing.T) {
	cwd := t.TempDir()
	var resetBranch, resetTip string
	var refreshedRemote, refreshedBranch string

	_, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "upstream", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			if options.Remote != "upstream" {
				t.Fatalf("expected requested remote upstream, got %q", options.Remote)
			}
			return true, "main", "upstream", nil
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			if remote != "origin" || branch != "main" {
				t.Fatalf("expected commitsAhead check against origin/main, got %s/%s", remote, branch)
			}
			return 1, nil
		},
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
			refreshedRemote = remote
			refreshedBranch = branch
			return nil
		},
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		branchUpstreamRemoteAndMerge: func(ctx context.Context, cwd, branch string) (string, string) {
			if branch != "main" {
				t.Fatalf("expected upstream query for main, got %q", branch)
			}
			return "origin", "main"
		},
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			if options.Remote != "upstream" {
				t.Fatalf("expected create against upstream, got %q", options.Remote)
			}
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			resetBranch = branch
			resetTip = newTip
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if !created {
		t.Fatal("expected a feature branch to be created")
	}
	if refreshedRemote != "origin" || refreshedBranch != "main" {
		t.Fatalf("expected refreshTrackingRef for origin/main, got %s/%s", refreshedRemote, refreshedBranch)
	}
	if resetBranch != "main" || resetTip != "origin/main" {
		t.Fatalf("expected restore main -> origin/main (source upstream), got %q -> %q", resetBranch, resetTip)
	}
}

func TestEnsureFeatureBranchHandlesSlashContainingRemoteName(t *testing.T) {
	cwd := t.TempDir()
	var resetBranch, resetTip string
	var refreshedRemote, refreshedBranch string

	_, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "team/upstream", nil
		},
		branchUpstreamRemoteAndMerge: func(ctx context.Context, cwd, branch string) (string, string) {
			return "team/upstream", "main"
		},
		commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
			if remote != "team/upstream" || branch != "main" {
				t.Fatalf("expected commitsAhead check against team/upstream/main, got %s/%s", remote, branch)
			}
			return 1, nil
		},
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
			refreshedRemote = remote
			refreshedBranch = branch
			return nil
		},
		inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			resetBranch = branch
			resetTip = newTip
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ensureFeatureBranch returned error: %v", err)
	}
	if !created {
		t.Fatal("expected a feature branch to be created")
	}
	if refreshedRemote != "team/upstream" || refreshedBranch != "main" {
		t.Fatalf("expected refreshTrackingRef for team/upstream/main, got %s/%s", refreshedRemote, refreshedBranch)
	}
	if resetBranch != "main" || resetTip != "team/upstream/main" {
		t.Fatalf("expected restore main -> team/upstream/main, got %q -> %q", resetBranch, resetTip)
	}
}

func TestEnsureFeatureBranchResolvesRestoreTipToCommit(t *testing.T) {
	tests := []struct {
		name           string
		upstreamRemote string
		upstreamBranch string
		tipSHA         string
		tipErr         error
		wantRestoreTip string
		wantErr        bool
		errContains    string
	}{
		{
			name:           "NamedRemoteOrigin",
			upstreamRemote: "origin",
			upstreamBranch: "main",
			tipSHA:         "1111111111111111111111111111111111111111",
			wantRestoreTip: "1111111111111111111111111111111111111111",
		},
		{
			name:           "DirectHTTPSURL",
			upstreamRemote: "https://github.com/example/repo.git",
			upstreamBranch: "main",
			tipSHA:         "2222222222222222222222222222222222222222",
			wantRestoreTip: "2222222222222222222222222222222222222222",
		},
		{
			name:           "DirectFilesystemPath",
			upstreamRemote: "/path/to/bare.git",
			upstreamBranch: "main",
			tipSHA:         "3333333333333333333333333333333333333333",
			wantRestoreTip: "3333333333333333333333333333333333333333",
		},
		{
			name:           "ResolutionErrorFailsClosedBeforeBranchCreation",
			upstreamRemote: "https://github.com/example/missing.git",
			upstreamBranch: "main",
			tipErr:         errors.New("remote has no branch main to restore to"),
			wantErr:        true,
			errContains:    "referência de restauração",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			var resetBranch, resetTip string
			branchCreated := false

			_, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
				isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
					return true, "main", "origin", nil
				},
				branchUpstreamRemoteAndMerge: func(ctx context.Context, cwd, branch string) (string, string) {
					return tc.upstreamRemote, tc.upstreamBranch
				},
				resolveRemoteBranchTip: func(ctx context.Context, cwd, remote, branch string) (string, error) {
					if remote != tc.upstreamRemote || branch != tc.upstreamBranch {
						t.Fatalf("expected restore-tip resolution for %s/%s, got %s/%s", tc.upstreamRemote, tc.upstreamBranch, remote, branch)
					}
					return tc.tipSHA, tc.tipErr
				},
				commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
					return 1, nil
				},
				refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
					return nil
				},
				inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
				currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
				createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
					branchCreated = true
					return qggit.BranchResult{Branch: options.Name}, nil
				},
				resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
					resetBranch = branch
					resetTip = newTip
					return nil
				},
			})

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got %v", tc.errContains, err)
				}
				if branchCreated || created {
					t.Fatal("expected no branch creation when restore tip resolution fails")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !created {
				t.Fatal("expected a feature branch to be created")
			}
			if resetBranch != "main" || resetTip != tc.wantRestoreTip {
				t.Fatalf("expected restore main -> %s, got %q -> %q", tc.wantRestoreTip, resetBranch, resetTip)
			}
		})
	}
}

func TestEnsureFeatureBranchUnbornDestinationMatrix(t *testing.T) {
	matrix := []struct {
		name               string
		requestedRemote    string
		defaultRemote      string
		unbornRemotes      map[string]bool
		allowDefaultBranch bool
		wantBranch         bool
		wantErr            bool
		errContains        string
	}{
		{
			name:            "PushDestinationUnbornViaFlagRefuses",
			requestedRemote: "backup",
			defaultRemote:   "origin",
			unbornRemotes:   map[string]bool{"backup": true, "origin": false},
			wantErr:         true,
			errContains:     "remoto backup ainda não tem branches",
		},
		{
			name:            "SourceUpstreamUnbornRefuses",
			requestedRemote: "",
			defaultRemote:   "origin",
			unbornRemotes:   map[string]bool{"origin": true},
			wantErr:         true,
			errContains:     "remoto origin ainda não tem branches",
		},
		{
			name:            "PopulatedDestinationAndSourceAllows",
			requestedRemote: "upstream",
			defaultRemote:   "origin",
			unbornRemotes:   map[string]bool{"upstream": false, "origin": false},
			wantBranch:      true,
		},
		{
			name:               "AllowDefaultBranchBypassesAutoBranching",
			requestedRemote:    "backup",
			defaultRemote:      "origin",
			unbornRemotes:      map[string]bool{"backup": true},
			allowDefaultBranch: true,
			wantBranch:         false,
		},
	}

	for _, tc := range matrix {
		t.Run(tc.name, func(t *testing.T) {
			cwd := t.TempDir()
			branchCreated := false

			var createdRemote string

			_, _, created, err := ensureFeatureBranch(context.Background(), &bytes.Buffer{}, cwd, tc.requestedRemote, featureBranchOptions{
				AllowDefaultBranch: tc.allowDefaultBranch,
			}, appDeps{
				isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
					return true, "main", tc.defaultRemote, nil
				},
				branchUpstreamRemoteAndMerge: func(ctx context.Context, cwd, branch string) (string, string) {
					return tc.defaultRemote, "main"
				},
				resolveRemoteBranchTip: func(ctx context.Context, cwd, remote, branch string) (string, error) {
					return "abc123sha", nil
				},
				commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
					if tc.unbornRemotes[remote] {
						return 0, errors.New("cannot determine ahead")
					}
					return 1, nil
				},
				refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
					return nil
				},
				isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
					return tc.unbornRemotes[remote], nil
				},
				inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
				currentGitUser: func(ctx context.Context, cwd string) string { return "Someone" },
				createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
					branchCreated = true
					createdRemote = options.Remote
					return qggit.BranchResult{Branch: options.Name}, nil
				},
			})

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got %v", tc.errContains, err)
				}
				if branchCreated || created {
					t.Fatal("expected no branch creation on error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if created != tc.wantBranch {
				t.Fatalf("created = %v, want %v", created, tc.wantBranch)
			}
			if tc.wantBranch {
				wantRemote := tc.defaultRemote
				if tc.requestedRemote != "" {
					wantRemote = tc.requestedRemote
				}
				if createdRemote != wantRemote {
					t.Fatalf("createdRemote = %q, want %q", createdRemote, wantRemote)
				}
			}
		})
	}
}

func TestResolveBranchPushPlan(t *testing.T) {
	cwd := t.TempDir()

	t.Run("NonDefaultBranchPlan", func(t *testing.T) {
		plan, err := resolveBranchPushPlan(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
			isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
				return false, "feat/my-feature", "origin", nil
			},
			remoteHasBranch: func(ctx context.Context, cwd, remote, branch string) (bool, error) {
				return false, nil
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plan.ShouldBranch {
			t.Fatal("expected ShouldBranch to be false for non-default branch")
		}
		if plan.CurrentBranch != "feat/my-feature" || plan.PushRemote != "origin" || !plan.RequireNewRemoteBranch {
			t.Fatalf("unexpected plan values: %+v", plan)
		}
	})

	t.Run("DefaultBranchPlanWithResolvedCommit", func(t *testing.T) {
		plan, err := resolveBranchPushPlan(context.Background(), &bytes.Buffer{}, cwd, "upstream", featureBranchOptions{}, appDeps{
			isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
				return true, "main", "upstream", nil
			},
			branchUpstreamRemoteAndMerge: func(ctx context.Context, cwd, branch string) (string, string) {
				return "origin", "main"
			},
			resolveRemoteBranchTip: func(ctx context.Context, cwd, remote, branch string) (string, error) {
				return "fedcba9876", nil
			},
			commitsAhead: func(ctx context.Context, cwd, remote, branch string) (int, error) {
				return 2, nil
			},
			refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error {
				return nil
			},
			isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
				return false, nil
			},
			inspectChanges: featureBranchInspect([]qggit.FileChange{{Path: "main.go", Status: "modified"}}, ""),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !plan.ShouldBranch {
			t.Fatal("expected ShouldBranch to be true for ahead default branch")
		}
		if plan.CurrentBranch != "main" || plan.PushRemote != "upstream" {
			t.Fatalf("unexpected branch/remote: %s/%s", plan.CurrentBranch, plan.PushRemote)
		}
		if plan.TrackingRemote != "origin" || plan.TrackingBranch != "main" {
			t.Fatalf("unexpected tracking: %s/%s", plan.TrackingRemote, plan.TrackingBranch)
		}
		if plan.RestoreTip != "fedcba9876" || plan.PublishabilityBase != "fedcba9876" {
			t.Fatalf("unexpected restore tip / base: %s / %s", plan.RestoreTip, plan.PublishabilityBase)
		}
		if plan.Slug != "main-go" {
			t.Fatalf("unexpected slug: %s", plan.Slug)
		}
	})

	t.Run("RefusesDirtyWorkingTree", func(t *testing.T) {
		_, err := resolveBranchPushPlan(context.Background(), &bytes.Buffer{}, cwd, "", featureBranchOptions{}, appDeps{
			isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
				return true, "main", "origin", nil
			},
			inspectChanges: func(ctx context.Context, options qggit.InspectOptions) (qggit.ChangeSummary, error) {
				return qggit.ChangeSummary{Clean: false}, nil
			},
		})
		if err == nil || !strings.Contains(err.Error(), "mudanças sem commit") {
			t.Fatalf("expected dirty working tree error, got %v", err)
		}
	})
}

func TestRunChangesPushRestoresDefaultBranchOnAutoBranchPath(t *testing.T) {
	cwd := t.TempDir()
	var resetBranch, resetTip string
	var pushedBranch string

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			return true, "main", "origin", nil
		},
		commitsAhead:       func(ctx context.Context, cwd, remote, branch string) (int, error) { return 1, nil },
		refreshTrackingRef: func(ctx context.Context, cwd, remote, branch string) error { return nil },
		inspectChanges:     featureBranchInspect([]qggit.FileChange{{Path: "README.md", Status: "modified"}}, ""),
		currentGitUser:     func(ctx context.Context, cwd string) string { return "Someone" },
		createBranch: func(ctx context.Context, options qggit.BranchOptions) (qggit.BranchResult, error) {
			return qggit.BranchResult{Branch: options.Name}, nil
		},
		resetBranchRef: func(ctx context.Context, cwd, branch, newTip, expectedOld string) error {
			resetBranch = branch
			resetTip = newTip
			return nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			pushedBranch = options.Branch
			return qggit.PushResult{Remote: "origin", Branch: options.Branch}, nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if resetBranch != "main" || resetTip != "origin/main" {
		t.Fatalf("expected default branch restore main -> origin/main, got %q -> %q", resetBranch, resetTip)
	}
	if pushedBranch != "someone/readme-md" {
		t.Fatalf("expected push of auto-created branch, got %q", pushedBranch)
	}
}

func TestRunChangesPRYesUsesActualUpstreamForUnbornCheck(t *testing.T) {
	cwd := t.TempDir()
	var unbornRemoteChecked string
	var upstreamBranchArg string
	isDefaultBranchCalled := false

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "pr", "--yes", "--fill"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		isDefaultBranch: func(ctx context.Context, options qggit.DefaultBranchOptions) (bool, string, string, error) {
			isDefaultBranchCalled = true
			return false, "", "", errors.New("remote HEAD unreachable")
		},
		currentGitBranch: func(ctx context.Context, cwd string) string {
			return "feature/fork-work"
		},
		branchUpstreamRemote: func(ctx context.Context, cwd, branch string) string {
			upstreamBranchArg = branch
			if branch == "feature/fork-work" {
				return "upstream"
			}
			return ""
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			unbornRemoteChecked = remote
			return false, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			return qggit.PushResult{Remote: "upstream", Branch: "feature/fork-work"}, nil
		},
		createPR: func(ctx context.Context, options qggit.PROptions) (qggit.PRResult, error) {
			return qggit.PRResult{Output: "https://example.invalid/pr/2"}, nil
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("expected exit code %d, got %d: %s", exitSuccess, exitCode, stderr.String())
	}
	if isDefaultBranchCalled {
		t.Fatal("expected isDefaultBranch not to be consulted under --yes")
	}
	if upstreamBranchArg != "feature/fork-work" {
		t.Fatalf("expected branchUpstreamRemote to receive current branch, got %q", upstreamBranchArg)
	}
	if unbornRemoteChecked != "upstream" {
		t.Fatalf("expected unborn check against upstream, got %q", unbornRemoteChecked)
	}
}

func TestRunChangesPRYesRejectsUnbornNonOriginUpstream(t *testing.T) {
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "pr", "--yes", "--fill"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return cwd, nil },
		currentGitBranch: func(ctx context.Context, cwd string) string {
			return "feature/fork-work"
		},
		branchUpstreamRemote: func(ctx context.Context, cwd, branch string) string {
			return "upstream"
		},
		isUnbornRemote: func(ctx context.Context, cwd, remote string) (bool, error) {
			if remote != "upstream" {
				t.Fatalf("expected remote upstream, got %q", remote)
			}
			return true, nil
		},
		pushChanges: func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
			t.Fatal("pushChanges should not run on unborn upstream")
			return qggit.PushResult{}, nil
		},
	})
	if exitCode != exitUsage {
		t.Fatalf("expected exit code %d, got %d: %s", exitUsage, exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "não é possível abrir pull request no remoto upstream, que ainda está vazio; envie primeiro a branch padrão") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunChangesBareRemotePushThenPRUsable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	requireGitAtLeast(t, 2, 28)

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	tmp := t.TempDir()
	bare := filepath.Join(tmp, "remote.git")
	repo := filepath.Join(tmp, "repo")
	runWorkflowGit(t, tmp, "init", "--bare", "-b", "main", bare)
	runWorkflowGit(t, tmp, "init", repo)
	runWorkflowGit(t, repo, "config", "user.name", "QG")
	runWorkflowGit(t, repo, "config", "user.email", "qg@example.invalid")
	runWorkflowGit(t, repo, "checkout", "-b", "main")
	writeWorkflowFile(t, filepath.Join(repo, "README.md"), "initial\n")
	runWorkflowGit(t, repo, "add", "README.md")
	runWorkflowGit(t, repo, "commit", "-m", "Initial commit")
	runWorkflowGit(t, repo, "remote", "add", "origin", bare)

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"changes", "push"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return repo, nil },
	})
	if exitCode == exitSuccess {
		t.Fatalf("expected unborn remote to refuse auto-branch, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "ainda não tem branches") {
		t.Fatalf("expected unborn refuse message, got stderr=%q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"changes", "push", "--yes"}, &stdout, &stderr, appDeps{
		getwd: func() (string, error) { return repo, nil },
	})
	if exitCode != exitSuccess {
		t.Fatalf("push --yes failed: exit=%d stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	heads := runWorkflowGit(t, bare, "show-ref", "--heads")
	if !strings.Contains(heads, "refs/heads/main") {
		t.Fatalf("expected bare remote to have main after --yes, got %q", heads)
	}

	writeWorkflowFile(t, filepath.Join(repo, "feature.txt"), "work\n")
	runWorkflowGit(t, repo, "add", "feature.txt")
	runWorkflowGit(t, repo, "commit", "-m", "add feature")

	var pushedBranch string
	var prCalled bool
	stdout.Reset()
	stderr.Reset()
	deps := defaultAppDeps()
	deps.getwd = func() (string, error) { return repo, nil }
	deps.currentGitUser = func(ctx context.Context, cwd string) string { return "Someone" }
	basePush := deps.pushChanges
	deps.pushChanges = func(ctx context.Context, options qggit.PushOptions) (qggit.PushResult, error) {
		pushedBranch = options.Branch
		return basePush(ctx, options)
	}
	deps.createPR = func(ctx context.Context, options qggit.PROptions) (qggit.PRResult, error) {
		prCalled = true
		return qggit.PRResult{Output: "https://example.invalid/pr/1"}, nil
	}

	exitCode = runWithDeps([]string{"changes", "push"}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("auto-branch push failed: exit=%d stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if pushedBranch == "" || pushedBranch == "main" {
		t.Fatalf("expected auto-created feature branch push, got %q", pushedBranch)
	}
	heads = runWorkflowGit(t, bare, "show-ref", "--heads")
	if !strings.Contains(heads, "refs/heads/main") {
		t.Fatalf("expected main to remain on bare remote, got %q", heads)
	}
	if !strings.Contains(heads, "refs/heads/"+pushedBranch) {
		t.Fatalf("expected feature branch %q on bare remote, got %q", pushedBranch, heads)
	}
	localMain := strings.TrimSpace(runWorkflowGit(t, repo, "rev-parse", "refs/heads/main"))
	remoteMain := strings.TrimSpace(runWorkflowGit(t, repo, "rev-parse", "refs/remotes/origin/main"))
	if localMain != remoteMain {
		t.Fatalf("expected local main restored to origin/main, got %s vs %s", localMain, remoteMain)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"changes", "pr", "--fill"}, &stdout, &stderr, deps)
	if exitCode != exitSuccess {
		t.Fatalf("changes pr failed after established remote: exit=%d stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}
	if !prCalled {
		t.Fatal("expected createPR to run once the default branch exists")
	}
}

func runWorkflowGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx := context.Background()
	if dl, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, dl)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
	return string(out)
}

func requireGitAtLeast(t *testing.T, wantMajor, wantMinor int) {
	t.Helper()
	out, err := exec.Command("git", "--version").Output()
	if err != nil {
		t.Skipf("cannot determine git version: %v", err)
	}
	version := strings.TrimSpace(string(out))
	rest, ok := strings.CutPrefix(version, "git version ")
	if !ok {
		t.Skipf("cannot parse git version %q", version)
	}
	var major, minor int
	if n, err := fmt.Sscanf(rest, "%d.%d", &major, &minor); err != nil || n != 2 {
		t.Skipf("cannot parse git version %q", version)
	}
	if major < wantMajor || (major == wantMajor && minor < wantMinor) {
		t.Skipf("git %d.%d+ required, have %s", wantMajor, wantMinor, version)
	}
}

func writeWorkflowFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestFormatVerifyReportPTResumo(t *testing.T) {
	report := verify.Report{
		Root:    "/repo",
		Summary: verify.Summary{Total: 3, Passed: 1, Failed: 1, Errors: 1},
		Results: []verify.Result{
			{ID: "go.test", Command: []string{"go", "test"}, Status: verify.StatusPass, TestSummary: &testrunner.Summary{Total: 2, Passed: 1, Failed: 1}},
		},
	}
	out := formatVerifyReport(report)
	if !strings.Contains(out, "resumo: total: 3, aprovados: 1, reprovados: 1, com erro: 1") {
		t.Fatalf("verify resumo PT missing:\n%s", out)
	}
	if !strings.Contains(out, "testes: total: 2, aprovados: 1, reprovados: 1") {
		t.Fatalf("verify testes PT missing:\n%s", out)
	}
	if strings.Contains(out, "no total") {
		t.Fatalf("verify leaked old plural:\n%s", out)
	}
}

func TestFormatVerifyLoopReportCoversAllBranches(t *testing.T) {
	report := selfverify.Report{
		StopReason: selfverify.StopReasonMaxAttempts,
		Summary:    verify.Summary{Total: 4, Passed: 1, Failed: 1, Errors: 2},
		Attempts: []selfverify.Attempt{
			{Number: 1, Report: verify.Report{Root: "/repo", OK: false}, Remediation: &selfverify.Remediation{Message: "retry later", Error: "boom"}},
			{Number: 2, Report: verify.Report{Root: "/repo", OK: true}, Remediation: &selfverify.Remediation{Applied: true, Message: "prepared retry"}},
		},
		Error: "loop failed",
	}
	out := formatVerifyLoopReport(report)
	for _, want := range []string{
		"Autoverificação QG",
		"tentativas: 2",
		"parada: max_attempts",
		"resumo: total: 4, aprovados: 1, reprovados: 1, com erro: 2",
		"tentativa 1: falhou",
		"correção: não aplicada - retry later - erro: boom",
		"tentativa 2: passou",
		"correção: aplicada - prepared retry",
		"erro: loop failed",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("verify loop report missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "raiz: ") {
		t.Fatalf("empty root must omit the raiz line:\n%s", out)
	}
}
