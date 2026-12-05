package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func DefaultResolveOptions(workspaceRoot string) (ResolveOptions, error) {
	userConfigPath, err := DefaultUserConfigPath()
	if err != nil {
		return ResolveOptions{}, err
	}

	userConfigPath, err = existingConfigFile(userConfigPath)
	if err != nil {
		return ResolveOptions{}, err
	}

	projectConfigPath, err := existingConfigFile(filepath.Join(workspaceRoot, ".qg", "config.json"))
	if err != nil {
		return ResolveOptions{}, err
	}

	return ResolveOptions{
		UserConfigPath:    userConfigPath,
		ProjectConfigPath: projectConfigPath,
		ProviderCommand:   strings.TrimSpace(os.Getenv("QG_PROVIDER_COMMAND")),
	}, nil
}

func DefaultUserConfigPath() (string, error) {
	userConfigDir, err := UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(userConfigDir, "qg", "config.json"), nil
}

func UserConfigDir() (string, error) {
	if runtime.GOOS == "darwin" {
		if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
			return xdg, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(home, ".config"), nil
	}
	return os.UserConfigDir()
}

func existingConfigFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("inspect config %s: %w", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("config path %s is a directory, want a file", path)
	}
	return path, nil
}
