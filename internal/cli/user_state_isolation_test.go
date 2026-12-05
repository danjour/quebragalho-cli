package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

var userStateEnvNames = []string{
	"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA",
	"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME",
}

func isolateCLIUserState(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, name := range userStateEnvNames {
		t.Setenv(name, root)
	}
	t.Setenv("QG_CRED_STORAGE", "encrypted-file")
	for _, name := range providerEnvNames {
		t.Setenv(name, "")
	}
}

var providerEnvNames = []string{
	"OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENAI_MODEL",
	"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "ANTHROPIC_MODEL",
	"GEMINI_API_KEY", "GEMINI_BASE_URL", "GEMINI_MODEL",
	"GOOGLE_API_KEY", "GOOGLE_BASE_URL", "GOOGLE_MODEL",
	"QUEBRAGALHO_API_KEY", "QG_PROVIDER",
}

func TestCLILaunchHelpersLeaveUserStateAlone(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		exercise func(*testing.T)
	}{
		{"captureTUIOptions", func(t *testing.T) { _ = captureTUIOptions(t, "--allow-escalation") }},
		{"execAdvertisesEscalateModel", func(t *testing.T) {
			_ = execAdvertisesEscalateModel(t, []string{"--allow-escalation", "exec", "say hi"})
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			seedRoot, configPath, seeded, before := seedEmulatedUserConfig(t)

			testCase.exercise(t)

			after, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(seeded) {
				t.Errorf("the seeded user config was rewritten:\n before: %s\n  after: %s", seeded, after)
			}
			entries, err := os.ReadDir(filepath.Dir(configPath))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(before) {
				names := []string{}
				for _, entry := range entries {
					names = append(names, entry.Name())
				}
				t.Errorf("the user config directory gained entries: %v", names)
			}

			resolved, err := config.DefaultUserConfigPath()
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(resolved, seedRoot) {
				t.Errorf("user config still resolves inside the seeded root (%s): the helper installed no isolation", resolved)
			}
			if os.Getenv("QG_CRED_STORAGE") != "encrypted-file" {
				t.Error("the helper did not pin encrypted-file credential storage, so a migrated key can reach the host keychain")
			}
		})
	}
}

func seedEmulatedUserConfig(t *testing.T) (string, string, []byte, []os.DirEntry) {
	t.Helper()
	seedRoot := t.TempDir()
	for _, name := range userStateEnvNames {
		t.Setenv(name, seedRoot)
	}
	configPath, err := config.DefaultUserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(configPath, seedRoot) {
		t.Fatalf("SETUP INVALID: user config resolved to %q, outside the seeded root %q", configPath, seedRoot)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	seeded := []byte(`{"providers":[{"name":"anthropic","providerKind":"anthropic","model":"claude-haiku-4.5","apiKey":"sk-seeded-plaintext-key"}]}`)
	if err := os.WriteFile(configPath, seeded, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadDir(filepath.Dir(configPath))
	if err != nil {
		t.Fatal(err)
	}
	return seedRoot, configPath, seeded, before
}
