package userdirs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Lookup func(string) string

type Environment struct {
	Getenv       Lookup
	SystemGetenv Lookup
	GOOS         string
	Getwd        func() (string, error)
}

type HomeError struct {
	Err error
}

func (err HomeError) Error() string { return err.Err.Error() }

func (err HomeError) Unwrap() error { return err.Err }

func IsHomeError(err error) bool {
	var homeErr HomeError
	return errors.As(err, &homeErr)
}

func MapEnvironment(env map[string]string) Environment {
	lookup := os.Getenv
	if env != nil {
		lookup = func(key string) string { return env[key] }
	}
	return Environment{
		Getenv:       lookup,
		SystemGetenv: os.Getenv,
		GOOS:         runtime.GOOS,
		Getwd:        os.Getwd,
	}
}

func (env Environment) lookup(key string) string {
	if env.Getenv == nil {
		return ""
	}
	return env.Getenv(key)
}

func (env Environment) systemLookup(key string) string {
	if env.SystemGetenv == nil {
		return env.lookup(key)
	}
	return env.SystemGetenv(key)
}

func (env Environment) goos() string {
	if env.GOOS != "" {
		return env.GOOS
	}
	return runtime.GOOS
}

func (env Environment) workingDirectory() (string, error) {
	if env.Getwd == nil {
		return os.Getwd()
	}
	return env.Getwd()
}

func joinRelative(env Environment, path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	cwd, err := env.workingDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, path), nil
}

func absolutePath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Abs(path)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func Home(env Environment) (string, error) {
	key, description := "HOME", "$HOME"
	switch env.goos() {
	case "windows":
		key, description = "USERPROFILE", "%userprofile%"
	case "plan9":
		key, description = "home", "$home"
	}
	if value := env.systemLookup(key); value != "" {
		return value, nil
	}
	switch env.goos() {
	case "android":
		return "/sdcard", nil
	case "ios":
		return "/", nil
	}
	return "", HomeError{Err: errors.New(description + " is not defined")}
}

func HomePreferringEnv(env Environment) (string, error) {
	if home := firstNonEmpty(env.lookup("HOME"), env.lookup("USERPROFILE")); home != "" {
		return home, nil
	}
	return Home(env)
}

func homePreferringHomeEnv(env Environment) (string, error) {
	if home := strings.TrimSpace(env.lookup("HOME")); home != "" {
		return home, nil
	}
	return Home(env)
}

type ConfigMode int

const (
	ConfigModeQG ConfigMode = iota
	ConfigModeManual
	ConfigModeManualCwd
)

func ConfigHome(env Environment, mode ConfigMode) (string, error) {
	if mode == ConfigModeQG {
		if env.goos() == "darwin" {
			if xdg := strings.TrimSpace(env.lookup("XDG_CONFIG_HOME")); xdg != "" {
				return xdg, nil
			}
			home, err := Home(env)
			if err != nil {
				return "", err
			}
			return filepath.Join(home, ".config"), nil
		}
		return osConfigHome(env)
	}
	configHome := strings.TrimSpace(env.lookup("XDG_CONFIG_HOME"))
	if configHome == "" {
		home, err := HomePreferringEnv(env)
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config"), nil
	}
	if filepath.IsAbs(configHome) {
		return configHome, nil
	}
	if mode == ConfigModeManualCwd {
		return joinRelative(env, configHome)
	}
	return filepath.Abs(configHome)
}

func osConfigHome(env Environment) (string, error) {
	switch env.goos() {
	case "windows":
		if dir := env.lookup("AppData"); dir != "" {
			return dir, nil
		}
		return "", errors.New("%AppData% is not defined")
	case "darwin", "ios":
		dir := env.lookup("HOME")
		if dir == "" {
			return "", errors.New("$HOME is not defined")
		}
		return dir + "/Library/Application Support", nil
	case "plan9":
		dir := env.lookup("home")
		if dir == "" {
			return "", errors.New("$home is not defined")
		}
		return dir + "/lib", nil
	default:
		dir := env.lookup("XDG_CONFIG_HOME")
		if dir == "" {
			dir = env.lookup("HOME")
			if dir == "" {
				return "", errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined")
			}
			dir += "/.config"
		} else if !filepath.IsAbs(dir) {
			return "", errors.New("path in $XDG_CONFIG_HOME is relative")
		}
		return dir, nil
	}
}

type DataMode int

const (
	DataModeXDGUnvalidated DataMode = iota
	DataModeXDGUnvalidatedEmpty
)

func DataHome(env Environment, mode DataMode) (string, error) {
	dataHome := strings.TrimSpace(env.lookup("XDG_DATA_HOME"))
	if dataHome != "" {
		return dataHome, nil
	}
	home, err := homePreferringHomeEnv(env)
	if err != nil {
		home = ""
	}
	if home == "" && mode == DataModeXDGUnvalidatedEmpty {
		return "", nil
	}
	return filepath.Join(home, ".local", "share"), nil
}

type StateMode int

const (
	StateModeMCPApprovals StateMode = iota
	StateModeWorktrees
)

func StateHome(env Environment, mode StateMode) (string, error) {
	if env.goos() == "windows" {
		if localAppData := strings.TrimSpace(env.lookup("LOCALAPPDATA")); localAppData != "" {
			return localAppData, nil
		}
		if profile := strings.TrimSpace(env.lookup("USERPROFILE")); profile != "" {
			return filepath.Join(profile, "AppData", "Local"), nil
		}
		if mode == StateModeMCPApprovals {
			return "", errors.New("resolve user state directory: set LOCALAPPDATA or USERPROFILE")
		}
	}
	if stateHome := strings.TrimSpace(env.lookup("XDG_STATE_HOME")); stateHome != "" {
		return stateHome, nil
	}
	if mode == StateModeMCPApprovals {
		home, err := Home(env)
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("resolve user state directory: set XDG_STATE_HOME or HOME")
		}
		return filepath.Join(home, ".local", "state"), nil
	}
	home, err := HomePreferringEnv(env)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state"), nil
}

func EnvDir(env Environment, key string, fallback string) (string, error) {
	value := strings.TrimSpace(env.lookup(key))
	if value == "" {
		return fallback, nil
	}
	return joinRelative(env, value)
}

func OverridePath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	return absolutePath(value)
}
