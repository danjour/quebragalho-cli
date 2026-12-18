package config

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLoadProviderCommandSuccess(t *testing.T) {
	command := writeCommand(t, commandScript{
		Stdout: `{"name":"cmd","provider":"openai","apiKey":"sk-command","model":"gpt-command"}`,
	})

	cfg, err := LoadProviderCommand(command)
	if err != nil {
		t.Fatalf("LoadProviderCommand() error = %v", err)
	}

	if len(cfg.Providers) != 1 {
		t.Fatalf("providers length = %d, want 1", len(cfg.Providers))
	}
	provider := cfg.Providers[0]
	if provider.Name != "cmd" || provider.APIKey != "sk-command" || provider.Model != "gpt-command" {
		t.Fatalf("provider = %#v, want command provider", provider)
	}
}

func TestLoadProviderCommandDoesNotResolveAPIKeyEnvFromProcess(t *testing.T) {
	t.Setenv("QG_CMD_API_KEY", "sk-process")
	command := writeCommand(t, commandScript{
		Stdout: `{"name":"cmd","provider":"openai","apiKeyEnv":"QG_CMD_API_KEY","model":"gpt-command"}`,
	})

	cfg, err := LoadProviderCommand(command)
	if err != nil {
		t.Fatalf("LoadProviderCommand() error = %v", err)
	}

	provider := cfg.Providers[0]
	if provider.APIKey != "" {
		t.Fatalf("APIKey = %q, want unresolved provider-command apiKeyEnv", provider.APIKey)
	}
	if provider.APIKeyEnv != "QG_CMD_API_KEY" {
		t.Fatalf("APIKeyEnv = %q, want command apiKeyEnv preserved", provider.APIKeyEnv)
	}
}

func TestLoadProviderCommandFailureIncludesExitAndRedactsOutput(t *testing.T) {
	command := writeCommand(t, commandScript{
		Stderr:   "failed with sk-proj-abcdefghijklmnopqrstuvwx",
		ExitCode: 7,
	})

	_, err := LoadProviderCommand(command)
	if err == nil {
		t.Fatal("LoadProviderCommand() error = nil, want command failure")
	}
	if !strings.Contains(err.Error(), "provider command failed") || !strings.Contains(err.Error(), "exit status") {
		t.Fatalf("error = %q, want command failure with exit status", err.Error())
	}
	if strings.Contains(err.Error(), "sk-proj-abcdefghijklmnopqrstuvwx") {
		t.Fatalf("error leaked command secret: %q", err.Error())
	}
}

func TestLoadProviderCommandTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "sleep.pid")
	command := writeCommand(t, commandScript{SleepSeconds: 10, PidFile: pidFile})

	start := time.Now()
	_, err := LoadProviderCommand(command)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("LoadProviderCommand() error = nil, want timeout")
	}
	if !strings.Contains(err.Error(), "timed out after 5s") {
		t.Fatalf("error = %q, want timeout", err.Error())
	}
	maxElapsed := 7 * time.Second
	if runtime.GOOS == "windows" {
		maxElapsed = 9 * time.Second
	}
	if elapsed > maxElapsed {
		t.Fatalf("timeout returned after %s, want roughly 5s", elapsed)
	}
	assertProcessTerminatedIfStarted(t, pidFile)
}

const (
	providerCommandTestBudget        = 90 * time.Second
	providerCommandReadyWaitAttempts = 45
)

func TestProviderCommandBudgetLeavesCleanupMargin(t *testing.T) {
	readyWaitCeiling := time.Duration(providerCommandReadyWaitAttempts) * time.Second
	if providerCommandTestBudget < 2*readyWaitCeiling {
		t.Fatalf("provider command test budget %s leaves less than one readiness window for cleanup after %s", providerCommandTestBudget, readyWaitCeiling)
	}
}

const backgroundChildLifetime = 120 * time.Second

func TestLoadProviderCommandTerminatesBackgroundChild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "bg.pid")
	command := writeCommand(t, commandScript{
		Stdout:                 `{"name":"cmd","provider":"openai","apiKey":"sk-command","model":"gpt-command"}`,
		BackgroundSleepSeconds: int(backgroundChildLifetime / time.Second),
		BackgroundPidFile:      pidFile,
	})

	_, _, err := runProviderCommand(command, providerCommandTestBudget, nil)
	if err == nil {
		t.Fatal("runProviderCommand() error = nil, want error from WaitDelay-bounded wait")
	}
	if !errors.Is(err, errProviderCommandTimeout) || !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("error = %v, want errProviderCommandTimeout wrapping exec.ErrWaitDelay", err)
	}
	assertProcessTerminated(t, pidFile)
}

func TestLoadProviderCommandTerminatesBackgroundChildOnFailure(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "bg-fail.pid")
	command := writeCommand(t, commandScript{
		Stderr:                 "boom",
		ExitCode:               7,
		BackgroundSleepSeconds: int(backgroundChildLifetime / time.Second),
		BackgroundPidFile:      pidFile,
	})

	_, _, err := runProviderCommand(command, providerCommandTestBudget, nil)
	if errors.Is(err, errProviderCommandTimeout) {
		t.Fatalf("error = %v, want the shell's exit status rather than a timeout", err)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("error = %v, want *exec.ExitError from the nonzero exit", err)
	}
	if exitErr.ExitCode() != 7 {
		t.Fatalf("exit code = %d, want 7", exitErr.ExitCode())
	}
	assertProcessTerminated(t, pidFile)
}

func TestAssertProcessTerminatedWaitsForDelayedPIDFile(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "delayed.pid")
	firstMissing := make(chan struct{})
	writeDone := make(chan error, 1)
	go func() {
		<-firstMissing
		tempFile := pidFile + ".tmp"
		if err := os.WriteFile(tempFile, []byte("2147483647\n"), 0o600); err != nil {
			writeDone <- err
			return
		}
		writeDone <- os.Rename(tempFile, pidFile)
	}()

	missingObserved := false
	assertProcessTerminatedAfterMissing(t, pidFile, func() {
		missingObserved = true
		close(firstMissing)
	})
	if !missingObserved {
		t.Fatal("PID file existed before the missing-file polling path was exercised")
	}
	if err := <-writeDone; err != nil {
		t.Fatalf("write delayed pid file: %v", err)
	}
}

func assertProcessTerminatedIfStarted(t *testing.T, pidFile string) {
	t.Helper()

	if _, err := os.Stat(pidFile); errors.Is(err, os.ErrNotExist) {
		return
	}
	assertProcessTerminated(t, pidFile)
}

func assertProcessTerminated(t *testing.T, pidFile string) {
	t.Helper()

	assertProcessTerminatedAfterMissing(t, pidFile, nil)
}

func assertProcessTerminatedAfterMissing(t *testing.T, pidFile string, onMissing func()) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	var data []byte
	var err error
	missingObserved := false
	for time.Now().Before(deadline) {
		data, err = os.ReadFile(pidFile)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("read sleeper pid file: %v", err)
		}
		if !missingObserved {
			missingObserved = true
			if onMissing != nil {
				onMissing()
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("read sleeper pid file before timeout: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("parse sleeper pid %q: %v", data, err)
	}

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("sleeper process %d still alive after timeout", pid)
}

func TestLoadProviderCommandInvalidJSON(t *testing.T) {
	command := writeCommand(t, commandScript{Stdout: `{not-json`})

	_, err := LoadProviderCommand(command)
	if err == nil {
		t.Fatal("LoadProviderCommand() error = nil, want JSON error")
	}
	if !strings.Contains(err.Error(), "invalid provider command JSON") {
		t.Fatalf("error = %q, want invalid JSON", err.Error())
	}
}

func TestLoadProviderCommandMissingModel(t *testing.T) {
	command := writeCommand(t, commandScript{
		Stdout: `{"name":"cmd","provider":"openai","apiKey":"sk-command"}`,
	})

	_, err := LoadProviderCommand(command)
	if err == nil {
		t.Fatal("LoadProviderCommand() error = nil, want missing model")
	}
	if !strings.Contains(err.Error(), "provider cmd requires model") {
		t.Fatalf("error = %q, want missing model", err.Error())
	}
}

type commandScript struct {
	Stdout       string
	Stderr       string
	ExitCode     int
	SleepSeconds int
	PidFile      string

	BackgroundSleepSeconds int
	BackgroundPidFile      string
}

func writeCommand(t *testing.T, script commandScript) string {
	t.Helper()

	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "provider.cmd")
		lines := []string{"@echo off"}
		if script.SleepSeconds > 0 {
			sleep := "Start-Sleep -Seconds " + itoa(script.SleepSeconds)
			if script.PidFile != "" {
				sleep = "Set-Content -Path '" + psSingleQuote(script.PidFile) + "' -Value $PID -Encoding Ascii; " + sleep
			}
			lines = append(lines, "powershell -NoProfile -Command \""+sleep+"\"")
		}
		if script.Stdout != "" {
			lines = append(lines, "echo "+script.Stdout)
		}
		if script.Stderr != "" {
			lines = append(lines, "echo "+script.Stderr+" 1>&2")
		}
		if script.BackgroundSleepSeconds > 0 {
			readyFile := script.BackgroundPidFile + ".ready"
			bgSleep := "Set-Content -LiteralPath '" + psSingleQuote(script.BackgroundPidFile) + "' -Value $PID -Encoding Ascii; " +
				"Set-Content -LiteralPath '" + psSingleQuote(readyFile) + "' -Value ready -Encoding Ascii; " +
				"Start-Sleep -Seconds " + itoa(script.BackgroundSleepSeconds)
			lines = append(lines, "start /B powershell -NoProfile -Command \""+bgSleep+"\"")
			lines = append(lines,
				":qgWaitReady",
				"if exist \""+readyFile+"\" goto qgReady",
				"set /a QG_READY_TRIES+=1",
				"if %QG_READY_TRIES% GEQ "+itoa(providerCommandReadyWaitAttempts)+" set QG_READY_TRIES=0",
				"ping -n 2 127.0.0.1 >nul",
				"goto qgWaitReady",
				":qgReady",
			)
		}
		lines = append(lines, "exit /b "+itoa(script.ExitCode))
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\r\n")), 0o700); err != nil {
			t.Fatalf("write command: %v", err)
		}
		return path
	}

	path := filepath.Join(dir, "provider.sh")
	lines := []string{"#!/bin/sh"}
	if script.SleepSeconds > 0 {
		if script.PidFile != "" {
			lines = append(lines, "echo $$ > '"+shSingleQuote(script.PidFile)+"'")
		}
		lines = append(lines, "sleep "+itoa(script.SleepSeconds))
	}
	if script.Stdout != "" {
		lines = append(lines, "printf '%s\\n' '"+script.Stdout+"'")
	}
	if script.Stderr != "" {
		lines = append(lines, "printf '%s\\n' '"+script.Stderr+"' >&2")
	}
	if script.BackgroundSleepSeconds > 0 {
		lines = append(lines, "sleep "+itoa(script.BackgroundSleepSeconds)+" &")
		lines = append(lines, "echo $! > '"+shSingleQuote(script.BackgroundPidFile)+"'")
	}
	lines = append(lines, "exit "+itoa(script.ExitCode))
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o700); err != nil {
		t.Fatalf("write command: %v", err)
	}
	return path
}

func psSingleQuote(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func shSingleQuote(value string) string {
	return strings.ReplaceAll(value, "'", `'\''`)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}

	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}

func TestRunProviderCommandBoundsTotalDuration(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "bound.pid")
	command := writeCommand(t, commandScript{SleepSeconds: 60, PidFile: pidFile})

	const budget = 2 * time.Second
	start := time.Now()
	_, _, err := runProviderCommand(command, budget, nil)
	elapsed := time.Since(start)

	if !errors.Is(err, errProviderCommandTimeout) {
		t.Fatalf("error = %v, want the timeout sentinel", err)
	}
	ceiling := budget + providerCommandDrainGrace + 8*time.Second
	if elapsed > ceiling {
		t.Fatalf("returned after %s with a %s budget; the timeout is not bounding the call (ceiling %s)", elapsed, budget, ceiling)
	}
	assertProcessTerminatedIfStarted(t, pidFile)
}

func TestLoadProviderCommandTimeoutReportsDiagnostics(t *testing.T) {
	command := writeCommand(t, commandScript{
		Stderr:       "provider is warming up",
		SleepSeconds: 30,
		PidFile:      filepath.Join(t.TempDir(), "diag.pid"),
	})

	_, err := LoadProviderCommand(command)
	if err == nil {
		t.Fatal("LoadProviderCommand() error = nil, want timeout")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("error = %q, want a timeout message", err.Error())
	}
	if !errors.Is(err, errProviderCommandTimeout) {
		t.Fatalf("error = %v, want errors.Is against the timeout sentinel", err)
	}
	if !strings.Contains(err.Error(), "did not finish") && !strings.Contains(err.Error(), "starting the command") {
		t.Fatalf("error = %q, want it to name the phase that exceeded the deadline", err.Error())
	}
}

func TestSyncBufferAllowsConcurrentWriteAndSnapshot(t *testing.T) {
	buffer := &syncBuffer{}
	writing := make(chan struct{})
	go func() {
		defer close(writing)
		for i := 0; i < 2000; i++ {
			_, _ = buffer.Write([]byte("x"))
		}
	}()
	for i := 0; i < 2000; i++ {
		_ = buffer.snapshot()
	}
	<-writing
	if len(buffer.snapshot()) != 2000 {
		t.Fatalf("buffer holds %d bytes, want 2000", len(buffer.snapshot()))
	}
}

func TestAwaitWithGraceGivesUp(t *testing.T) {
	never := make(chan error)
	start := time.Now()
	if awaitWithGrace(never, 50*time.Millisecond) {
		t.Fatal("reported completion for a wait that never finished")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("gave up after %s, want roughly the grace period", elapsed)
	}
	done := make(chan error, 1)
	done <- nil
	if !awaitWithGrace(done, time.Second) {
		t.Fatal("reported expiry for a wait that had already finished")
	}
}

func TestRunProviderCommandCountsProcessStartAgainstTheDeadline(t *testing.T) {
	command := writeCommand(t, commandScript{Stdout: `{"name":"cmd","provider":"openai","apiKey":"sk-x","model":"m"}`})

	_, _, err := runProviderCommand(command, time.Nanosecond, nil)
	if !errors.Is(err, errProviderCommandTimeout) {
		t.Fatalf("error = %v, want the timeout sentinel", err)
	}
	if !strings.Contains(err.Error(), "starting the command") {
		t.Fatalf("error = %q, want the start phase to be the one that exceeded the deadline; "+
			"anything else means process creation is outside the budget again", err.Error())
	}
}
