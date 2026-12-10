package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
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
	dir, err := userdirs.ConfigHome(userdirs.MapEnvironment(nil), userdirs.ConfigModeQG)
	if err != nil && userdirs.IsHomeError(err) {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return dir, err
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
