package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestRunMCPDisableSeededExaDefault(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "qg", "config.json")
	writeMCPCommandRawConfig(t, configPath, `{"activeProvider":"fast"}`)

	var out, errBuf bytes.Buffer
	code := runWithDeps([]string{"mcp", "disable", "exa", "--json"}, &out, &errBuf, appDeps{
		userConfigPath: func() (string, error) { return configPath, nil },
	})
	if code != exitSuccess {
		t.Fatalf("disable exit=%d stderr=%s", code, errBuf.String())
	}
	var payload struct {
		ServerName string `json:"serverName"`
		Disabled   bool   `json:"disabled"`
		Changed    bool   `json:"changed"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode disable JSON: %v\n%s", err, out.String())
	}
	if payload.ServerName != "exa" || !payload.Disabled || !payload.Changed {
		t.Fatalf("disable payload = %#v, want exa disabled+changed", payload)
	}

	cfg, err := config.ResolveMCP(config.ResolveOptions{UserConfigPath: configPath})
	if err != nil {
		t.Fatalf("ResolveMCP: %v", err)
	}
	if !cfg.Servers["exa"].Disabled {
		t.Fatal("expected `mcp disable exa` to turn the seeded default off in the resolved config")
	}
}
