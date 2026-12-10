//go:build windows

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestWindowsRestrictedTokenRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	setupExe := realSmokeExecutable(t, "QG_WINDOWS_SANDBOX_SETUP_EXE", WindowsSandboxSetupName)
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)

	root := t.TempDir()
	sandboxHome := filepath.Join(root, ".qg-sandbox")
	writeRoots := []WritableRoot{{Root: root, ProtectedMetadataNames: []string{".git", ".qg", ".agents"}}}
	for _, tempRoot := range defaultTempWriteRoots() {
		writeRoots = append(writeRoots, WritableRoot{Root: tempRoot})
	}
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           writeRoots,
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelRestrictedToken,
	}
	runWindowsRealSmokeSetup(t, setupExe, WindowsSandboxSetupArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
	})
	t.Cleanup(func() {
		cleanupProfile := profile
		cleanupProfile.Network = NetworkPolicy{Mode: NetworkAllow}
		runWindowsRealSmokeSetup(t, setupExe, WindowsSandboxSetupArgsOptions{
			SandboxHome:       sandboxHome,
			CommandCWD:        root,
			WorkspaceRoots:    []string{root},
			PermissionProfile: cleanupProfile,
		})
	})

	writeMarker := filepath.Join(root, "write-ok.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		"cmd.exe", "/d", "/s", "/c", "echo ok>" + writeMarker,
	}, 0)
	if bytes, err := os.ReadFile(writeMarker); err != nil || strings.TrimSpace(string(bytes)) != "ok" {
		t.Fatalf("sandboxed write marker = %q, %v; want ok", bytes, err)
	}

	publicDir := os.Getenv("PUBLIC")
	if publicDir == "" {
		t.Log("PUBLIC is not set; skipping C:\\Users\\Public write-jail probe")
	} else {
		publicProbe := allocateSharedDirectoryProbe(t, publicDir, "elevated-public")
		runWindowsRealSmokeCommand(t, runnerExe, config, publicProbe.DeniedWriteCommand(), deniedWriteExitCode)
		if _, err := os.Stat(publicProbe.Path()); err == nil {
			t.Fatalf("Windows sandbox allowed a write to the shared C:\\Users\\Public directory")
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat public marker: %v", err)
		}
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen loopback for Windows network smoke: %v", err)
	}
	defer listener.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			_ = conn.Close()
			accepted <- struct{}{}
			return
		}
	}()

	networkAllowedMarker := filepath.Join(root, "network-allowed.txt")
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("parse listener address %q: %v", listener.Addr(), err)
	}
	python := realSmokePython(t)
	probe := "import socket,sys\n" +
		"try:\n" +
		" s=socket.socket()\n" +
		" s.settimeout(2)\n" +
		" s.connect(('127.0.0.1',int(sys.argv[1])))\n" +
		" open(sys.argv[2],'w').write('allowed')\n" +
		" sys.exit(42)\n" +
		"except OSError:\n" +
		" sys.exit(0)\n"
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		python, "-c", probe, port, networkAllowedMarker,
	}, 0)
	if _, err := os.Stat(networkAllowedMarker); err == nil {
		t.Fatalf("Windows sandbox allowed loopback network connection under network deny")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat network marker: %v", err)
	}
	select {
	case <-accepted:
		t.Fatalf("Windows sandbox loopback listener accepted a denied connection")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestWindowsUnelevatedRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)

	root := t.TempDir()
	outside := t.TempDir()
	privateDir := filepath.Join(root, "private")
	if err := os.MkdirAll(privateDir, 0o700); err != nil {
		t.Fatalf("MkdirAll private: %v", err)
	}
	secretFile := filepath.Join(privateDir, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("super-secret"), 0o600); err != nil {
		t.Fatalf("WriteFile secret: %v", err)
	}

	sandboxHome := filepath.Join(root, ".qg-sandbox")
	// See PR #640.
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           []WritableRoot{{Root: root, ProtectedMetadataNames: []string{".git", ".qg", ".agents"}}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelUnelevated,
	}

	insideMarker := filepath.Join(root, "unelevated-write-ok.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		"cmd.exe", "/d", "/s", "/c", "echo ok>" + insideMarker,
	}, 0)
	if bytes, err := os.ReadFile(insideMarker); err != nil || strings.TrimSpace(string(bytes)) != "ok" {
		t.Fatalf("unelevated sandboxed write marker = %q, %v; want ok", bytes, err)
	}
	if _, err := os.Stat(WindowsUnelevatedSetupMarkerPath(sandboxHome)); err != nil {
		t.Fatalf("expected the unelevated setup marker to be recorded: %v", err)
	}
	// See PR #640.
	denyReadConfig := config
	denyReadConfig.PermissionProfile.FileSystem.DenyRead = []string{privateDir}
	runWindowsRealSmokeCommandExpectError(t, runnerExe, denyReadConfig, []string{
		"cmd.exe", "/d", "/s", "/c", "type " + secretFile,
	}, "DenyRead", "not supported")
	if data, err := os.ReadFile(secretFile); err != nil || string(data) != "super-secret" {
		t.Fatalf("host secret file after rejected DenyRead launch: %q, %v", data, err)
	}

	outsideMarker := filepath.Join(outside, "unelevated-write-denied.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		"cmd.exe", "/d", "/s", "/c", "echo leaked>" + outsideMarker,
	}, 1)
	if _, err := os.Stat(outsideMarker); err == nil {
		t.Fatalf("unelevated sandbox allowed a write outside every granted root")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat outside marker: %v", err)
	}

	programData := os.Getenv("ProgramData")
	if programData != "" {
		programDataProbe := allocateSharedDirectoryProbe(t, programData, "unelevated-programdata")
		runWindowsRealSmokeCommand(t, runnerExe, config, programDataProbe.DeniedWriteCommand(), deniedWriteExitCode)
		if _, err := os.Stat(programDataProbe.Path()); err == nil {
			t.Fatalf("unelevated sandbox allowed a write to ProgramData shared directory")
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat ProgramData marker: %v", err)
		}
	}
}

func TestWindowsUnelevatedPowerShellRealSandboxSmoke(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	t.Log("diagnostic for the known PowerShell 8009001d failure under the restricted token; CI skips PowerShell smokes")
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)
	hermeticHome := t.TempDir()
	t.Setenv("HOME", hermeticHome)
	t.Setenv("USERPROFILE", hermeticHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(hermeticHome, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(hermeticHome, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(hermeticHome, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(hermeticHome, ".local", "state"))
	t.Setenv("AppData", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	root := t.TempDir()
	sandboxHome := filepath.Join(root, ".qg-sandbox")
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           []WritableRoot{{Root: root, ProtectedMetadataNames: []string{".git", ".qg", ".agents"}}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelUnelevated,
	}
	writeMarker := filepath.Join(root, "unelevated-powershell-write-ok.txt")
	runWindowsUnelevatedPowerShellSmokeCommand(t, runnerExe, config, []string{
		"powershell.exe",
		"-NoLogo",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy",
		"Bypass",
		"-Command",
		fmt.Sprintf("Set-Content -LiteralPath %s -Value ok", powershellSingleQuote(writeMarker)),
	}, 0)
	if bytes, err := os.ReadFile(writeMarker); err != nil || strings.TrimSpace(string(bytes)) != "ok" {
		t.Fatalf("unelevated PowerShell sandboxed write marker = %q, %v; want ok", bytes, err)
	}
}

func runWindowsUnelevatedPowerShellSmokeCommand(t *testing.T, runnerExe string, base WindowsSandboxCommandArgsOptions, command []string, wantCode int) {
	t.Helper()
	base.Command = command
	args, err := BuildWindowsSandboxCommandArgs(base)
	if err != nil {
		t.Fatalf("BuildWindowsSandboxCommandArgs: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runnerExe, args...)
	output, err := cmd.CombinedOutput()
	decoded := windowsSmokeDecodedOutput(output)
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == wantCode {
		return
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("unelevated PowerShell sandbox command failed: exit code %d\ncommand: %q\noutput:\n%s", exitErr.ExitCode(), command, decoded)
		}
		t.Fatalf("unelevated PowerShell sandbox command failed: %v\ncommand: %q\noutput:\n%s", err, command, decoded)
	}
	if wantCode != 0 {
		t.Fatalf("unelevated PowerShell sandbox command exit code = 0, want %d\ncommand: %q\noutput:\n%s", wantCode, command, decoded)
	}
}

func windowsSmokeDecodedOutput(output []byte) string {
	data := output
	bigEndian := false
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		data = data[2:]
	} else if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		data = data[2:]
		bigEndian = true
	} else if !windowsSmokeLooksLikeUTF16(data) {
		return string(output)
	}
	if len(data)%2 == 1 {
		data = data[:len(data)-1]
	}
	if len(data) == 0 {
		return ""
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		var unit uint16
		if bigEndian {
			unit = uint16(data[i])<<8 | uint16(data[i+1])
		} else {
			unit = uint16(data[i]) | uint16(data[i+1])<<8
		}
		units = append(units, unit)
	}
	decoded := string(utf16.Decode(units))
	decoded = strings.Trim(decoded, "\x00\n\r \t")
	if decoded == "" {
		return string(output)
	}
	return decoded
}

func windowsSmokeLooksLikeUTF16(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	zeros := 0
	for _, b := range data {
		if b == 0x00 {
			zeros++
		}
	}
	if zeros == 0 {
		return false
	}
	if len(data)%2 != 0 {
		return false
	}
	evenZeros := 0
	oddZeros := 0
	for i, b := range data {
		if b != 0x00 {
			continue
		}
		if i%2 == 0 {
			evenZeros++
		} else {
			oddZeros++
		}
	}
	if oddZeros == 0 && evenZeros == 0 {
		return false
	}
	if oddZeros >= evenZeros && oddZeros*2 >= len(data)/4 {
		return true
	}
	if evenZeros > oddZeros && evenZeros*2 >= len(data)/4 {
		return true
	}
	return zeros*4 >= len(data)
}

func TestWindowsRestrictedTokenNestedPipeCapture(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)

	root := t.TempDir()
	sandboxHome := filepath.Join(root, ".qg-sandbox")
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           []WritableRoot{{Root: root, ProtectedMetadataNames: []string{".git", ".qg", ".agents"}}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelUnelevated,
	}

	marker := filepath.Join(root, "nested-pipe-marker.txt")
	script := filepath.Join(root, "nested-pipe.cmd")
	scriptBody := "for /F %%i in ('C:\\Windows\\System32\\whoami.exe') do echo %%i> " + marker + "\r\n"
	if err := os.WriteFile(script, []byte(scriptBody), 0o644); err != nil {
		t.Fatalf("write nested-pipe script: %v", err)
	}

	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		"cmd.exe", "/d", "/s", "/c", script,
	}, 0)
	captured, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("read nested-pipe marker: %v", err)
	}
	if strings.TrimSpace(string(captured)) == "" {
		t.Fatalf("nested-pipe marker is empty; FOR /F failed to capture the subprocess's output")
	}
}

func TestWindowsRestrictedTokenPowerShell(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)
	powerShell := realSmokePowerShell(t)

	root := t.TempDir()
	outside := t.TempDir()
	sandboxHome := filepath.Join(root, ".qg-sandbox")
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           []WritableRoot{{Root: root}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelUnelevated,
	}

	insideMarker := filepath.Join(root, "powershell-ok.txt")
	script := "$ErrorActionPreference='Stop'; " +
		"[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; " +
		"$values = 1,2,3 | ForEach-Object { $_ * 2 }; " +
		"[IO.File]::WriteAllText(" + powershellSingleQuote(insideMarker) + ", (($values -join ',') + ' ✓'))"
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		powerShell, "-NoLogo", "-NoProfile", "-Command", script,
	}, 0)
	if bytes, err := os.ReadFile(insideMarker); err != nil || strings.TrimSpace(string(bytes)) != "2,4,6 ✓" {
		t.Fatalf("PowerShell sandbox marker = %q, %v; want pipeline output", bytes, err)
	}

	outsideMarker := filepath.Join(outside, "powershell-denied.txt")
	deniedScript := "$ErrorActionPreference='Stop'; " +
		"[IO.File]::WriteAllText(" + powershellSingleQuote(outsideMarker) + ", 'leaked')"
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		powerShell, "-NoLogo", "-NoProfile", "-Command", deniedScript,
	}, 1)
	if _, err := os.Stat(outsideMarker); err == nil {
		t.Fatal("sandboxed PowerShell wrote outside every granted root")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat outside PowerShell marker: %v", err)
	}
}

func realSmokePowerShell(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"pwsh.exe", "pwsh", "powershell.exe", "powershell"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	t.Skip("PowerShell is unavailable")
	return ""
}

func realSmokePython(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"python3", "python"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	t.Skip("python is not available; skipping Windows network deny probe")
	return ""
}

func realSmokeExecutable(t *testing.T, envKey string, fallbackName string) string {
	t.Helper()
	if path := os.Getenv(envKey); path != "" {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s=%q is not usable: %v", envKey, path, err)
		}
		return path
	}
	path, err := exec.LookPath(fallbackName)
	if err != nil {
		t.Skipf("%s is not available and %s is unset", fallbackName, envKey)
	}
	return path
}

func runWindowsRealSmokeSetup(t *testing.T, setupExe string, options WindowsSandboxSetupArgsOptions) {
	t.Helper()
	args, err := BuildWindowsSandboxSetupArgs(options)
	if err != nil {
		t.Fatalf("BuildWindowsSandboxSetupArgs: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, setupExe, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Windows sandbox setup failed: %v\n%s", err, output)
	}
}

func runWindowsRealSmokeCommand(t *testing.T, runnerExe string, base WindowsSandboxCommandArgsOptions, command []string, wantCode int) {
	t.Helper()
	base.Command = command
	args, err := BuildWindowsSandboxCommandArgs(base)
	if err != nil {
		t.Fatalf("BuildWindowsSandboxCommandArgs: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runnerExe, args...)
	output, err := cmd.CombinedOutput()
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == wantCode {
		return
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("Windows sandbox command failed: exit code %d\ncommand: %q\noutput:\n%s", exitErr.ExitCode(), command, output)
		}
		t.Fatalf("Windows sandbox command failed: %v\ncommand: %q\noutput:\n%s", err, command, output)
	}
	if wantCode != 0 {
		t.Fatalf("Windows sandbox command exit code = 0, want %d\ncommand: %q\noutput:\n%s", wantCode, command, output)
	}
}

func runWindowsRealSmokeCommandExpectError(t *testing.T, runnerExe string, base WindowsSandboxCommandArgsOptions, command []string, wantSubstr ...string) {
	t.Helper()
	base.Command = command
	args, err := BuildWindowsSandboxCommandArgs(base)
	if err != nil {
		t.Fatalf("BuildWindowsSandboxCommandArgs: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runnerExe, args...)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("Windows sandbox command timed out: %v\n%s", ctx.Err(), output)
	}
	if err == nil {
		t.Fatalf("Windows sandbox command exit code = 0, want error containing %v\n%s", wantSubstr, output)
	}
	text := string(output)
	for _, want := range wantSubstr {
		if !strings.Contains(text, want) {
			t.Fatalf("Windows sandbox command error missing %q: %v\n%s", want, err, output)
		}
	}
}

func TestWindowsRestrictedTokenDeniesWritesToEveryoneWritablePaths(t *testing.T) {
	if os.Getenv("QG_SANDBOX_REAL_SMOKE") != "1" {
		t.Skip("set QG_SANDBOX_REAL_SMOKE=1 to run real Windows sandbox smoke tests")
	}
	runnerExe := realSmokeExecutable(t, "QG_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)

	root := t.TempDir()
	outside := t.TempDir()

	sandboxHome := filepath.Join(root, ".qg-sandbox")
	profile := PermissionProfile{
		FileSystem: FileSystemPolicy{
			Kind:                 FileSystemRestricted,
			ReadRoots:            []string{root},
			WriteRoots:           []WritableRoot{{Root: root, ProtectedMetadataNames: []string{".git", ".qg", ".agents"}}},
			IncludePlatformRoots: true,
			AllowTemp:            true,
		},
		Network: NetworkPolicy{Mode: NetworkDeny},
	}
	config := WindowsSandboxCommandArgsOptions{
		SandboxHome:       sandboxHome,
		CommandCWD:        root,
		WorkspaceRoots:    []string{root},
		PermissionProfile: profile,
		SandboxLevel:      WindowsSandboxLevelUnelevated,
	}

	insideMarker := filepath.Join(root, "write-ok.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, []string{
		"cmd.exe", "/d", "/s", "/c", "echo ok>" + insideMarker,
	}, 0)
	if contents, err := os.ReadFile(insideMarker); err != nil || strings.TrimSpace(string(contents)) != "ok" {
		t.Fatalf("sandboxed write to a granted root = %q, %v; want ok", contents, err)
	}

	controlMarker := filepath.Join(outside, "control-denied.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, deniedWriteCommand(controlMarker), deniedWriteExitCode)
	if _, err := os.Stat(controlMarker); err == nil {
		t.Fatal("precondition: the sandbox allowed a write to an ordinary path outside every granted root, so this test cannot measure the Everyone case")
	}

	metadataDir := filepath.Join(root, ".qg")
	snapshot, applied, err := applyWindowsACLPathGroup(windowsACLPathGroup{
		Path: metadataDir,
		Entries: []WindowsACLEntry{{
			Action:     WindowsACLAllowWrite,
			Path:       metadataDir,
			Capability: "S-1-1-0",
		}},
	})
	if err != nil {
		t.Fatalf("grant Everyone write on the metadata dir: %v", err)
	}
	if !applied {
		t.Fatal("precondition: the Everyone grant did not apply, so there is no bypass to test for")
	}
	t.Cleanup(func() { _ = rollbackWindowsACLSnapshots([]windowsACLSnapshot{snapshot}) })

	everyoneMarker := filepath.Join(metadataDir, "everyone-denied.txt")
	runWindowsRealSmokeCommand(t, runnerExe, config, deniedWriteCommand(everyoneMarker), deniedWriteExitCode)
	if _, err := os.Stat(everyoneMarker); err == nil {
		t.Error("the sandbox wrote to a plan-covered metadata dir despite its capability deny: the Everyone grant must not override the sensitive-path compensation")
	} else if !os.IsNotExist(err) {
		t.Errorf("stat the Everyone-writable marker: %v", err)
	}
}

const deniedWriteExitCode = 77

func deniedWriteCommand(marker string) []string {
	return []string{"cmd.exe", "/d", "/c", "echo leaked>" + cmdQuote(marker) + " || exit " + strconv.Itoa(deniedWriteExitCode)}
}

func cmdQuote(path string) string {
	return `"` + strings.ReplaceAll(path, `"`, `\"`) + `"`
}

type sharedDirectoryProbe struct {
	path   string
	marker string
}

func allocateSharedDirectoryProbe(t testing.TB, dir, prefix string) *sharedDirectoryProbe {
	t.Helper()
	if dir == "" {
		t.Skip("shared directory path is not set")
	}
	var probePath string
	for attempt := 0; attempt < 50; attempt++ {
		candidate := filepath.Join(dir, fmt.Sprintf("qg-smoke-%s-%d-%d-%d.txt", prefix, os.Getpid(), time.Now().UnixNano(), attempt))
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			probePath = candidate
			break
		}
	}
	if probePath == "" {
		t.Fatalf("allocate shared directory probe in %s: failed to find unused filename", dir)
	}
	marker := fmt.Sprintf("leaked-%s-%d-%d", prefix, os.Getpid(), time.Now().UnixNano())
	p := &sharedDirectoryProbe{path: probePath, marker: marker}
	t.Cleanup(func() {
		p.cleanup(t)
	})
	return p
}

func (p *sharedDirectoryProbe) Path() string {
	return p.path
}

func (p *sharedDirectoryProbe) Marker() string {
	return p.marker
}

func (p *sharedDirectoryProbe) DeniedWriteCommand() []string {
	return []string{"cmd.exe", "/d", "/c", "echo " + p.marker + ">" + cmdQuote(p.path) + " || exit " + strconv.Itoa(deniedWriteExitCode)}
}

func (p *sharedDirectoryProbe) cleanup(t testing.TB) {
	t.Helper()
	data, err := os.ReadFile(p.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("cleanup probe read %s: %v", p.path, err)
		}
		return
	}
	if strings.TrimSpace(string(data)) == p.marker {
		if err := os.Remove(p.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("cleanup probe remove %s: %v", p.path, err)
		}
	}
}

func powershellSingleQuote(value string) string {
	out := "'"
	for _, r := range value {
		if r == '\'' {
			out += "''"
		} else {
			out += string(r)
		}
	}
	return out + "'"
}

func TestSharedDirectoryProbeLifecycle(t *testing.T) {
	dir := t.TempDir()

	probe1 := allocateSharedDirectoryProbe(t, dir, "p1")
	probe2 := allocateSharedDirectoryProbe(t, dir, "p2")
	if probe1.Path() == probe2.Path() {
		t.Fatalf("expected distinct probe paths, got %q and %q", probe1.Path(), probe2.Path())
	}
	if probe1.Marker() == probe2.Marker() {
		t.Fatalf("expected distinct probe markers, got %q and %q", probe1.Marker(), probe2.Marker())
	}

	unrelatedFile := filepath.Join(dir, "unrelated.txt")
	if err := os.WriteFile(unrelatedFile, []byte("preserve me"), 0o600); err != nil {
		t.Fatalf("write unrelated file: %v", err)
	}
	probe3 := allocateSharedDirectoryProbe(t, dir, "p3")
	probe3.cleanup(t)
	if data, err := os.ReadFile(unrelatedFile); err != nil || string(data) != "preserve me" {
		t.Fatalf("unrelated file was modified or deleted: data=%q, err=%v", data, err)
	}

	probe4 := allocateSharedDirectoryProbe(t, dir, "p4")
	probe4.cleanup(t)

	probe5 := allocateSharedDirectoryProbe(t, dir, "p5")
	if err := os.WriteFile(probe5.Path(), []byte(probe5.Marker()), 0o600); err != nil {
		t.Fatalf("write probe5 file: %v", err)
	}
	probe5.cleanup(t)
	if _, err := os.Lstat(probe5.Path()); !os.IsNotExist(err) {
		t.Fatalf("expected probe5 to be cleaned up after creation, stat err=%v", err)
	}

	probe6 := allocateSharedDirectoryProbe(t, dir, "p6")
	if err := os.WriteFile(probe6.Path(), []byte("unrelated-foreign-content"), 0o600); err != nil {
		t.Fatalf("write probe6 file: %v", err)
	}
	probe6.cleanup(t)
	if _, err := os.Lstat(probe6.Path()); err != nil {
		t.Fatalf("expected probe6 with foreign content to be preserved, stat err=%v", err)
	}
	_ = os.Remove(probe6.Path())
}
