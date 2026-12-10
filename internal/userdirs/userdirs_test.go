package userdirs_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/background"
	"github.com/quebragalho-dev/quebragalho-cli/internal/cron"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

func hostAbsolutePath(parts ...string) string {
	separator := string(filepath.Separator)
	prefix := separator
	if runtime.GOOS == "windows" {
		prefix = `C:\`
	}
	return prefix + strings.Join(parts, separator)
}

func testEnvironment(values map[string]string, systemValues map[string]string, goos string, cwd string) userdirs.Environment {
	return userdirs.Environment{
		Getenv: func(key string) string { return values[key] },
		SystemGetenv: func(key string) string {
			return systemValues[key]
		},
		GOOS: goos,
		Getwd: func() (string, error) {
			return cwd, nil
		},
	}
}

func TestDataHomeUsesInjectedHomeBeforeSystemHome(t *testing.T) {
	env := testEnvironment(
		map[string]string{"HOME": "/injected-home"},
		map[string]string{"HOME": "/system-home"},
		"linux",
		"/cwd",
	)
	got, err := userdirs.DataHome(env, userdirs.DataModeXDGUnvalidated)
	if err != nil {
		t.Fatalf("DataHome: %v", err)
	}
	want := filepath.Join("/injected-home", ".local", "share")
	if got != want {
		t.Fatalf("DataHome = %q, want %q", got, want)
	}
}

func TestDataStoresPreferInjectedHomeOverProcessHome(t *testing.T) {
	root := t.TempDir()
	processHome := filepath.Join(root, "process-home")
	injectedHome := filepath.Join(root, "injected-home")
	t.Setenv("HOME", processHome)
	t.Setenv("USERPROFILE", filepath.Join(root, "process-profile"))
	env := map[string]string{"HOME": injectedHome}
	tests := []struct {
		name string
		got  string
	}{
		{name: "sessions", got: sessions.DefaultRoot(env)},
		{name: "cron", got: cron.DefaultRoot(env)},
		{name: "background", got: background.DefaultRoot(env)},
		{name: "skills", got: skills.DefaultDir(env)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := filepath.Join(injectedHome, ".local", "share", "qg", tt.name)
			if tt.got != want {
				t.Fatalf("path = %q, want %q", tt.got, want)
			}
		})
	}
}

func TestDataHomeModes(t *testing.T) {
	cwd := string(filepath.Separator) + "cwd"
	tests := []struct {
		name   string
		values map[string]string
		system map[string]string
		mode   userdirs.DataMode
		want   string
	}{
		{name: "xdg verbatim", values: map[string]string{"XDG_DATA_HOME": "relative-data", "HOME": "/home"}, system: map[string]string{}, mode: userdirs.DataModeXDGUnvalidated, want: "relative-data"},
		{name: "xdg trimmed", values: map[string]string{"XDG_DATA_HOME": "  /data  ", "HOME": "/home"}, system: map[string]string{}, mode: userdirs.DataModeXDGUnvalidated, want: "/data"},
		{name: "home fallback", values: map[string]string{"HOME": "/home"}, system: map[string]string{}, mode: userdirs.DataModeXDGUnvalidated, want: filepath.Join("/home", ".local", "share")},
		{name: "system home fallback", values: map[string]string{}, system: map[string]string{"HOME": "/system-home"}, mode: userdirs.DataModeXDGUnvalidated, want: filepath.Join("/system-home", ".local", "share")},
		{name: "missing home unvalidated", values: map[string]string{}, system: map[string]string{}, mode: userdirs.DataModeXDGUnvalidated, want: filepath.Join("", ".local", "share")},
		{name: "missing home empty", values: map[string]string{}, system: map[string]string{}, mode: userdirs.DataModeXDGUnvalidatedEmpty, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := userdirs.DataHome(testEnvironment(tt.values, tt.system, "linux", cwd), tt.mode)
			if err != nil {
				t.Fatalf("DataHome: %v", err)
			}
			if got != tt.want {
				t.Fatalf("DataHome = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConfigHomeModes(t *testing.T) {
	cwd := string(filepath.Separator) + "cwd"
	manualRelative, err := filepath.Abs("relative-config")
	if err != nil {
		t.Fatalf("resolve manual relative path: %v", err)
	}
	tests := []struct {
		name    string
		values  map[string]string
		system  map[string]string
		goos    string
		mode    userdirs.ConfigMode
		want    string
		wantErr string
	}{
		{name: "manual injected home", values: map[string]string{"HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeManual, want: filepath.Join("/home", ".config")},
		{name: "manual system home", values: map[string]string{}, system: map[string]string{"HOME": "/system-home"}, goos: "linux", mode: userdirs.ConfigModeManual, want: filepath.Join("/system-home", ".config")},
		{name: "manual userprofile", values: map[string]string{"USERPROFILE": "/profile"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeManual, want: filepath.Join("/profile", ".config")},
		{name: "manual relative xdg", values: map[string]string{"XDG_CONFIG_HOME": "relative-config", "HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeManual, want: manualRelative},
		{name: "manual cwd relative xdg", values: map[string]string{"XDG_CONFIG_HOME": "relative-config", "HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeManualCwd, want: filepath.Join(cwd, "relative-config")},
		{name: "manual absolute xdg verbatim", values: map[string]string{"XDG_CONFIG_HOME": hostAbsolutePath("config", "..", "config"), "HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeManual, want: hostAbsolutePath("config", "..", "config")},
		{name: "qg linux relative xdg error", values: map[string]string{"XDG_CONFIG_HOME": "relative-config", "HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeQG, wantErr: "path in $XDG_CONFIG_HOME is relative"},
		{name: "qg linux xdg", values: map[string]string{"XDG_CONFIG_HOME": hostAbsolutePath("config"), "HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeQG, want: hostAbsolutePath("config")},
		{name: "qg linux home", values: map[string]string{"HOME": "/home"}, system: map[string]string{}, goos: "linux", mode: userdirs.ConfigModeQG, want: "/home/.config"},
		{name: "qg windows appdata", values: map[string]string{"AppData": "/appdata"}, system: map[string]string{}, goos: "windows", mode: userdirs.ConfigModeQG, want: "/appdata"},
		{name: "qg darwin relative xdg verbatim", values: map[string]string{"XDG_CONFIG_HOME": "relative-config", "HOME": "/home"}, system: map[string]string{"HOME": "/system-home"}, goos: "darwin", mode: userdirs.ConfigModeQG, want: "relative-config"},
		{name: "qg darwin home", values: map[string]string{}, system: map[string]string{"HOME": "/system-home"}, goos: "darwin", mode: userdirs.ConfigModeQG, want: filepath.Join("/system-home", ".config")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := userdirs.ConfigHome(testEnvironment(tt.values, tt.system, tt.goos, cwd), tt.mode)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("ConfigHome error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ConfigHome: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ConfigHome = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStateHomeModes(t *testing.T) {
	tests := []struct {
		name    string
		values  map[string]string
		system  map[string]string
		goos    string
		mode    userdirs.StateMode
		want    string
		wantErr string
	}{
		{name: "windows local", values: map[string]string{"LOCALAPPDATA": "/local", "USERPROFILE": "/profile"}, system: map[string]string{}, goos: "windows", mode: userdirs.StateModeWorktrees, want: "/local"},
		{name: "windows profile", values: map[string]string{"USERPROFILE": "/profile"}, system: map[string]string{}, goos: "windows", mode: userdirs.StateModeWorktrees, want: filepath.Join("/profile", "AppData", "Local")},
		{name: "windows worktrees xdg fallthrough", values: map[string]string{"XDG_STATE_HOME": "/state"}, system: map[string]string{}, goos: "windows", mode: userdirs.StateModeWorktrees, want: "/state"},
		{name: "windows approvals missing", values: map[string]string{"XDG_STATE_HOME": "/state"}, system: map[string]string{}, goos: "windows", mode: userdirs.StateModeMCPApprovals, wantErr: "resolve user state directory: set LOCALAPPDATA or USERPROFILE"},
		{name: "xdg verbatim", values: map[string]string{"XDG_STATE_HOME": "relative-state"}, system: map[string]string{}, goos: "linux", mode: userdirs.StateModeWorktrees, want: "relative-state"},
		{name: "worktrees userprofile", values: map[string]string{"USERPROFILE": "/profile"}, system: map[string]string{}, goos: "linux", mode: userdirs.StateModeWorktrees, want: filepath.Join("/profile", ".local", "state")},
		{name: "approvals system home", values: map[string]string{}, system: map[string]string{"HOME": "/system-home"}, goos: "linux", mode: userdirs.StateModeMCPApprovals, want: filepath.Join("/system-home", ".local", "state")},
		{name: "approvals missing", values: map[string]string{}, system: map[string]string{}, goos: "linux", mode: userdirs.StateModeMCPApprovals, wantErr: "resolve user state directory: set XDG_STATE_HOME or HOME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := userdirs.StateHome(testEnvironment(tt.values, tt.system, tt.goos, "/cwd"), tt.mode)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("StateHome error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("StateHome: %v", err)
			}
			if got != tt.want {
				t.Fatalf("StateHome = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnvDirAndOverridePath(t *testing.T) {
	cwd := string(filepath.Separator) + "cwd"
	env := testEnvironment(map[string]string{"XDG_TEST_DIR": " relative/../dir "}, map[string]string{}, "linux", cwd)
	got, err := userdirs.EnvDir(env, "XDG_TEST_DIR", "/fallback")
	if err != nil {
		t.Fatalf("EnvDir: %v", err)
	}
	if want := filepath.Join(cwd, "dir"); got != want {
		t.Fatalf("EnvDir = %q, want %q", got, want)
	}

	env = testEnvironment(map[string]string{}, map[string]string{}, "linux", cwd)
	got, err = userdirs.EnvDir(env, "XDG_TEST_DIR", "/fallback")
	if err != nil || got != "/fallback" {
		t.Fatalf("EnvDir fallback = %q, %v; want /fallback", got, err)
	}

	override, err := userdirs.OverridePath(" relative//path ")
	if err != nil {
		t.Fatalf("OverridePath: %v", err)
	}
	want, err := filepath.Abs("relative//path")
	if err != nil {
		t.Fatalf("resolve override path: %v", err)
	}
	if override != want {
		t.Fatalf("OverridePath = %q, want %q", override, want)
	}
}

func TestHomeError(t *testing.T) {
	env := testEnvironment(map[string]string{}, map[string]string{}, "linux", "/cwd")
	_, err := userdirs.Home(env)
	if err == nil || err.Error() != "$HOME is not defined" {
		t.Fatalf("Home error = %v", err)
	}
	if !userdirs.IsHomeError(err) {
		t.Fatalf("IsHomeError(%v) = false", err)
	}
}
