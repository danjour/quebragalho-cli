package hooks

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigStoreConcurrentProcessesDoNotLoseHooks(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns processes")
	}
	if os.Getenv("QG_HOOKS_HELPER_PATH") != "" {
		helperPath := os.Getenv("QG_HOOKS_HELPER_PATH")
		hookID := os.Getenv("QG_HOOKS_HELPER_ID")
		store, err := NewConfigStore(StoreOptions{ConfigPath: helperPath})
		if err != nil {
			os.Exit(3)
		}
		_, err = store.Upsert(Definition{ID: hookID, Event: EventBeforeTool, Command: "echo", Enabled: true})
		if err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	}

	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	if appData := os.Getenv("AppData"); appData != "" {
		t.Setenv("AppData", filepath.Join(dir, "appdata"))
	}
	if localAppData := os.Getenv("LocalAppData"); localAppData != "" {
		t.Setenv("LocalAppData", filepath.Join(dir, "localappdata"))
	}
	path := filepath.Join(dir, "hooks.json")
	if err := WriteConfig(path, Config{Enabled: true, Hooks: []Definition{}}); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	releaseParent, err := acquireHooksLock(path+".lock", "config")
	if err != nil {
		t.Fatalf("acquire lock: %v", err)
	}

	child := exec.Command(os.Args[0], "-test.run=^TestConfigStoreConcurrentProcessesDoNotLoseHooks$")
	child.Env = append(os.Environ(),
		"QG_HOOKS_HELPER_PATH="+path,
		"QG_HOOKS_HELPER_ID=child-hook",
	)
	childDone := make(chan error, 1)
	if err := child.Start(); err != nil {
		releaseParent()
		t.Fatalf("start helper: %v", err)
	}
	go func() { childDone <- child.Wait() }()

	select {
	case err := <-childDone:
		releaseParent()
		t.Fatalf("child Upsert finished while the config lock was held elsewhere (err=%v); edits are not serialized", err)
	case <-time.After(300 * time.Millisecond):
	}

	store, err := NewConfigStore(StoreOptions{ConfigPath: path})
	if err != nil {
		releaseParent()
		t.Fatalf("open store: %v", err)
	}
	cfg, err := store.List()
	if err != nil {
		releaseParent()
		t.Fatalf("list: %v", err)
	}
	cfg.Hooks = append(cfg.Hooks, Definition{ID: "parent-hook", Event: EventBeforeTool, Command: "echo", Enabled: true})
	if err := WriteConfig(path, cfg); err != nil {
		releaseParent()
		t.Fatalf("parent write: %v", err)
	}
	releaseParent()

	select {
	case err := <-childDone:
		if err != nil {
			t.Fatalf("helper failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = child.Process.Kill()
		_ = child.Wait()
		t.Fatal("child Upsert did not finish after the lock was released")
	}

	final, err := store.List()
	if err != nil {
		t.Fatalf("final list: %v", err)
	}
	found := map[string]bool{}
	for _, hook := range final.Hooks {
		found[hook.ID] = true
	}
	if !found["parent-hook"] {
		t.Errorf("parent-hook was lost; final hooks = %v", final.Hooks)
	}
	if !found["child-hook"] {
		t.Errorf("child-hook was lost; final hooks = %v", final.Hooks)
	}
}
