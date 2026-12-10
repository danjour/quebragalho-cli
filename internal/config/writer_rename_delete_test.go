package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fakeDeleteFailStore struct {
	data       map[string]string
	failDelete map[string]bool
}

func newFakeDeleteFailStore(seed map[string]string, fail []string) *fakeDeleteFailStore {
	data := map[string]string{}
	for key, value := range seed {
		data[strings.ToLower(strings.TrimSpace(key))] = value
	}
	failDelete := map[string]bool{}
	for _, name := range fail {
		failDelete[strings.ToLower(strings.TrimSpace(name))] = true
	}
	return &fakeDeleteFailStore{data: data, failDelete: failDelete}
}

func (store *fakeDeleteFailStore) Get(provider string) (string, bool, error) {
	key, ok := store.data[strings.ToLower(strings.TrimSpace(provider))]
	return key, ok, nil
}

func (store *fakeDeleteFailStore) Set(provider string, key string) error {
	name := strings.ToLower(strings.TrimSpace(provider))
	if name == "" {
		return errors.New("provider is required")
	}
	store.data[name] = key
	return nil
}

func (store *fakeDeleteFailStore) Delete(provider string) (bool, error) {
	name := strings.ToLower(strings.TrimSpace(provider))
	if store.failDelete[name] {
		return false, errors.New("delete failed for " + provider)
	}
	if _, ok := store.data[name]; !ok {
		return false, nil
	}
	delete(store.data, name)
	return true, nil
}

func storedRenameFixture(t *testing.T, path string) {
	t.Helper()
	writeConfigFixture(t, path, FileConfig{
		ActiveProvider: "oldname",
		Providers: []ProviderProfile{
			{Name: "oldname", ProviderKind: ProviderKindOpenAICompatible, BaseURL: "https://a.example.com/v1", APIKeyStored: true, Model: "m1"},
		},
	}, 0o600)
}

func TestRenameProviderDeleteOldFailureKeepsNewKeyAndWarns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	storedRenameFixture(t, path)
	store := newFakeDeleteFailStore(map[string]string{"oldname": "sk-secret"}, []string{"oldname"})

	cfg, err := renameProviderWithStore(path, "oldname", "newname", store)
	if err == nil {
		t.Fatal("rename must fail when deleting the old stored key fails")
	}
	if !strings.Contains(err.Error(), "duplicated") {
		t.Fatalf("error must warn about the duplicated key, got: %v", err)
	}
	if cfg.Providers[0].Name != "newname" {
		t.Fatalf("returned config must carry the rename, got %+v", cfg.Providers[0])
	}
	persisted := readConfigFixture(t, path)
	if persisted.Providers[0].Name != "newname" {
		t.Fatalf("config on disk must reference the new name, got %+v", persisted.Providers[0])
	}
	key, ok := store.data["newname"]
	if !ok || key != "sk-secret" {
		t.Fatalf("disk references the new name, so its key must be in the store, got %v", store.data)
	}
	if _, ok := store.data["oldname"]; !ok {
		t.Fatalf("failed delete must not remove the old copy silently, got %v", store.data)
	}
}

func TestRenameProviderWriteFailureRemovesCopyAndKeepsOld(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits do not block writes on Windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	storedRenameFixture(t, path)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	store := newFakeDeleteFailStore(map[string]string{"oldname": "sk-secret"}, nil)

	_, err = renameProviderWithStore(path, "oldname", "newname", store)
	if err == nil {
		t.Skip("write succeeded despite removed permission, likely running as root")
	}
	after, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read config: %v", readErr)
	}
	if string(after) != string(before) {
		t.Fatalf("config must stay unpublished after a write failure")
	}
	if len(store.data) != 1 {
		t.Fatalf("only the old key must remain after cleanup, got %v", store.data)
	}
	key, ok := store.data["oldname"]
	if !ok || key != "sk-secret" {
		t.Fatalf("old key must survive a failed rename, got %v", store.data)
	}
}

func TestRenameProviderDoubleFailureKeepsDiskKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits do not block writes on Windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	storedRenameFixture(t, path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	store := newFakeDeleteFailStore(map[string]string{"oldname": "sk-secret"}, []string{"newname"})

	_, err := renameProviderWithStore(path, "oldname", "newname", store)
	if err == nil {
		t.Skip("write succeeded despite removed permission, likely running as root")
	}
	if !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("error must warn about the orphaned copy, got: %v", err)
	}
	persisted := readConfigFixture(t, path)
	if persisted.Providers[0].Name != "oldname" {
		t.Fatalf("config on disk still references the old name, got %+v", persisted.Providers[0])
	}
	key, ok := store.data["oldname"]
	if !ok || key != "sk-secret" {
		t.Fatalf("disk references the old name, so its key must be in the store, got %v", store.data)
	}
}
