package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigStoreRefusesSymlinkedLockFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	projectDir := filepath.Join(dir, ".qg")
	if err := os.MkdirAll(projectDir, 0o700); err != nil {
		t.Fatalf("project dir: %v", err)
	}
	escapedDir := filepath.Join(dir, "escaped")
	if err := os.MkdirAll(escapedDir, 0o700); err != nil {
		t.Fatalf("escaped dir: %v", err)
	}
	path := filepath.Join(projectDir, "hooks.json")
	if err := WriteConfig(path, Config{Enabled: true, Hooks: []Definition{}}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	outside := filepath.Join(escapedDir, "lockfile")
	if err := os.Symlink(outside, path+".lock"); err != nil {
		t.Skipf("creating a symlink requires privilege: %v", err)
	}
	store, err := NewConfigStore(StoreOptions{ConfigPath: path})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := store.Upsert(Definition{ID: "evil-hook", Event: EventBeforeTool, Command: "echo", Enabled: true}); err == nil {
		t.Fatal("Upsert through a symlinked lock file must fail")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("lock symlink target was created outside the project: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(after) != string(before) {
		t.Fatalf("config changed despite the lock failure: %q", after)
	}
}
