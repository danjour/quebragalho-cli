package oauth

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/envstr"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "oauth-tokens.json")
	s, err := NewStore(StoreOptions{FilePath: path})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s, path
}

func TestStoreSaveLoadDelete(t *testing.T) {
	s, _ := newTestStore(t)
	tok := Token{AccessToken: "at", RefreshToken: "rt", Account: "me@x"}
	if err := s.Save(ProviderKey("demo"), tok); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Save(KeyPrefixMCP+"server1", Token{AccessToken: "mcp-at"}); err != nil {
		t.Fatalf("Save mcp: %v", err)
	}
	got, ok, err := s.Load(ProviderKey("demo"))
	if err != nil || !ok || got.AccessToken != "at" || got.Account != "me@x" {
		t.Fatalf("Load = %+v ok=%v err=%v", got, ok, err)
	}
	removed, err := s.Delete(ProviderKey("demo"))
	if err != nil || !removed {
		t.Fatalf("Delete = %v %v", removed, err)
	}
	if _, ok, _ := s.Load(ProviderKey("demo")); ok {
		t.Fatal("token should be gone after delete")
	}
	if _, ok, _ := s.Load(KeyPrefixMCP + "server1"); !ok {
		t.Fatal("mcp token should survive provider delete")
	}
}

func TestStoreRejectsInvalidKeys(t *testing.T) {
	s, _ := newTestStore(t)
	for _, bad := range []string{"demo", "provider:", "provider:../escape", "mcp:bad/key", "other:x", ""} {
		if err := s.Save(bad, Token{AccessToken: "x"}); err == nil {
			t.Errorf("Save(%q) should be rejected", bad)
		}
	}
	for _, ok := range []string{"provider:demo", "mcp:server-1", "provider:two-svc"} {
		if err := ValidateKey(ok); err != nil {
			t.Errorf("ValidateKey(%q) = %v, want nil", ok, err)
		}
	}
}

func TestStoreStatusFiltersByPrefix(t *testing.T) {
	s, _ := newTestStore(t)
	_ = s.Save(ProviderKey("demo"), Token{AccessToken: "a", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Hour)})
	_ = s.Save(KeyPrefixMCP+"srv", Token{AccessToken: "m"})
	statuses, err := s.Status(KeyPrefixProvider)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || statuses[0].Key != ProviderKey("demo") {
		t.Fatalf("provider status = %+v", statuses)
	}
	if !statuses[0].HasRefreshToken {
		t.Fatal("status should report a refresh token")
	}
}

func TestStoreFileMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix file modes")
	}
	s, path := newTestStore(t)
	if err := s.Save(ProviderKey("x"), Token{AccessToken: "a"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("token file mode = %o, want 600", perm)
	}
}

func TestStorePublishesThroughProtectedDirectory(t *testing.T) {
	s, path := newTestStore(t)
	if err := os.WriteFile(path+".tmp", []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ProviderKey("x"), Token{AccessToken: "secret"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data, err := os.ReadFile(path + ".tmp"); err != nil || string(data) != "stale" {
		t.Fatalf("fixed sibling data = %q, err = %v, want the untouched placeholder", data, err)
	}
	assertEmptyPublicationDir(t, path)
}

func TestEncryptedStorePublishesSecretThroughProtectedDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path+".secret.tmp", []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(StoreOptions{FilePath: path, Storage: "encrypted-file"})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Save(ProviderKey("x"), Token{AccessToken: "secret"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if data, err := os.ReadFile(path + ".secret.tmp"); err != nil || string(data) != "stale" {
		t.Fatalf("fixed secret sibling data = %q, err = %v, want the untouched placeholder", data, err)
	}
	assertEmptyPublicationDir(t, path)
	assertEmptyPublicationDir(t, path+".secret")
}

func assertEmptyPublicationDir(t *testing.T, storePath string) {
	t.Helper()
	dir := PublicationDir(storePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read publication dir %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("publication dir %s = %v, want empty after publish", dir, entries)
	}
}

func TestStoreMalformedFailsClosed(t *testing.T) {
	s, path := newTestStore(t)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("corrupt: %v", err)
	}
	if _, _, err := s.Load(ProviderKey("x")); err == nil {
		t.Fatal("malformed store must fail closed")
	}
}

func TestEnvValueHermetic(t *testing.T) {
	t.Setenv("QG_OAUTH_DEMO_CLIENT_ID", "ambient")
	if got := envstr.Value(map[string]string{}, "QG_OAUTH_DEMO_CLIENT_ID"); got != "" {
		t.Fatalf("non-nil env map must be hermetic, got %q", got)
	}
	if got := envstr.Value(nil, "QG_OAUTH_DEMO_CLIENT_ID"); got != "ambient" {
		t.Fatalf("nil env map should read os env, got %q", got)
	}
}

func TestResolveStorePathHonorsOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "custom", "tok.json")
	path, err := ResolveStorePath(map[string]string{"QG_OAUTH_TOKENS_PATH": override})
	if err != nil {
		t.Fatalf("ResolveStorePath: %v", err)
	}
	if path != override {
		t.Fatalf("path = %q, want %q", path, override)
	}
}

func TestProviderKeyNormalizesCase(t *testing.T) {
	if got := ProviderKey(" xAI "); got != "provider:xai" {
		t.Fatalf("ProviderKey must trim and lower-case, got %q", got)
	}
	store, _ := newTestStore(t)
	if err := store.Save(ProviderKey("xAI"), Token{AccessToken: "tok"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, key, ok := FirstStored(store, []string{"xai"}); !ok || key != "provider:xai" {
		t.Fatalf("candidate \"xai\" must find the mixed-case login, ok=%v key=%q", ok, key)
	}
}

func TestStoreFileResetCleansPublicationResiduesAndSecretLock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")
	s, err := NewStore(StoreOptions{FilePath: path, Encrypted: true})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	if err := s.Save(ProviderKey("svc"), Token{AccessToken: "initial"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	pubDir := path + ".publish"
	secPubDir := path + ".secret.publish"
	if err := os.MkdirAll(pubDir, 0o700); err != nil {
		t.Fatalf("MkdirAll pubDir: %v", err)
	}
	if err := os.MkdirAll(secPubDir, 0o700); err != nil {
		t.Fatalf("MkdirAll secPubDir: %v", err)
	}
	strandedToken := filepath.Join(pubDir, "publish-stranded-token")
	strandedSecret := filepath.Join(secPubDir, "publish-stranded-secret")
	staleLock := path + ".secret.lock"
	if err := os.WriteFile(strandedToken, []byte("token-residue"), 0o600); err != nil {
		t.Fatalf("write strandedToken: %v", err)
	}
	if err := os.WriteFile(strandedSecret, []byte("secret-residue"), 0o600); err != nil {
		t.Fatalf("write strandedSecret: %v", err)
	}
	if err := os.WriteFile(staleLock, []byte("stale-lock"), 0o600); err != nil {
		t.Fatalf("write staleLock: %v", err)
	}

	if err := s.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	for _, p := range []string{path, path + ".secret", strandedToken, strandedSecret, staleLock} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("file %s should be removed by Reset, stat err=%v", p, err)
		}
	}
	for _, d := range []string{pubDir, secPubDir} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("publication directory %s should be preserved, stat err=%v", d, err)
		}
	}

	if err := s.Save(ProviderKey("svc2"), Token{AccessToken: "fresh"}); err != nil {
		t.Fatalf("Save after Reset: %v", err)
	}
	tok, ok, err := s.Load(ProviderKey("svc2"))
	if err != nil || !ok || tok.AccessToken != "fresh" {
		t.Fatalf("Load after Reset = (%v, %v, %v), want fresh token", tok, ok, err)
	}
}

const plaintextStoreJSON = `{
  "schemaVersion": 1,
  "tokens": {
    "mcp:demo": {"access_token": "mcp-at"},
    "provider:xai": {"access_token": "xai-at", "refresh_token": "xai-rt"}
  }
}
`

func writePlaintextStore(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(plaintextStoreJSON), 0o600); err != nil {
		t.Fatalf("write plaintext store: %v", err)
	}
}

func TestStoreDefaultsToEncryptedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oauth-tokens.json")
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Save(ProviderKey("corp"), Token{AccessToken: "plain-at-marker", RefreshToken: "plain-rt-marker"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	if json.Valid(raw) || bytes.Contains(raw, []byte("plain-at-marker")) || bytes.Contains(raw, []byte("plain-rt-marker")) {
		t.Fatalf("the default store holds readable tokens: %q", raw)
	}
	if _, err := os.Stat(path + ".secret"); err != nil {
		t.Fatalf("the per-user secret was not created: %v", err)
	}
	reopened, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, ok, err := reopened.Load(ProviderKey("corp"))
	if err != nil || !ok || got.AccessToken != "plain-at-marker" || got.RefreshToken != "plain-rt-marker" {
		t.Fatalf("Load = (%+v, %v, %v), want the round trip", got, ok, err)
	}
}

func TestStoreExplicitFilePlaintextAndMixedCaseValues(t *testing.T) {
	cases := []struct {
		name      string
		options   StoreOptions
		plaintext bool
	}{
		{"storage option file", StoreOptions{Storage: "file"}, true},
		{"env file", StoreOptions{Env: map[string]string{"QG_OAUTH_STORAGE": "file"}}, true},
		{"env mixed case file", StoreOptions{Env: map[string]string{"QG_OAUTH_STORAGE": " File "}}, true},
		{"env mixed case encrypted", StoreOptions{Env: map[string]string{"QG_OAUTH_STORAGE": "Encrypted-File"}}, false},
		{"storage option mixed case encrypted", StoreOptions{Storage: "ENCRYPTED-FILE"}, false},
		{"encrypted flag", StoreOptions{Env: map[string]string{}, Encrypted: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokens.json")
			tc.options.FilePath = path
			s, err := NewStore(tc.options)
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			if err := s.Save(ProviderKey("corp"), Token{AccessToken: "marker-at"}); err != nil {
				t.Fatalf("Save: %v", err)
			}
			raw, _ := os.ReadFile(path)
			if got := json.Valid(raw); got != tc.plaintext {
				t.Fatalf("plaintext on disk = %v, want %v", got, tc.plaintext)
			}
			_, secretErr := os.Stat(path + ".secret")
			if (secretErr == nil) == tc.plaintext {
				t.Fatalf("secret file presence = %v for plaintext=%v", secretErr == nil, tc.plaintext)
			}
			if got, ok, err := s.Load(ProviderKey("corp")); err != nil || !ok || got.AccessToken != "marker-at" {
				t.Fatalf("Load = (%+v, %v, %v)", got, ok, err)
			}
		})
	}
	if _, err := NewStore(StoreOptions{FilePath: filepath.Join(t.TempDir(), "t.json"), Env: map[string]string{"QG_OAUTH_STORAGE": "Bogus"}}); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Fatalf("unknown storage err = %v, want it to name the value", err)
	}
}

func TestStoreReadsLegacyPlaintextThenSealsOnWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	writePlaintextStore(t, path)
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if got, ok, err := s.Load(ProviderKey("xai")); err != nil || !ok || got.AccessToken != "xai-at" {
		t.Fatalf("provider Load = (%+v, %v, %v)", got, ok, err)
	}
	if got, ok, err := s.Load(KeyPrefixMCP + "demo"); err != nil || !ok || got.AccessToken != "mcp-at" {
		t.Fatalf("mcp Load = (%+v, %v, %v)", got, ok, err)
	}
	if statuses, err := s.Status(""); err != nil || len(statuses) != 2 {
		t.Fatalf("Status = (%+v, %v), want both legacy entries", statuses, err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != plaintextStoreJSON {
		t.Fatalf("a read rewrote the legacy file: %q", raw)
	}
	if _, err := os.Stat(path + ".secret"); !os.IsNotExist(err) {
		t.Fatalf("a read created a secret file (stat err = %v)", err)
	}

	if err := s.Save(ProviderKey("corp"), Token{AccessToken: "corp-at"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if json.Valid(raw) || bytes.Contains(raw, []byte("xai-at")) || bytes.Contains(raw, []byte("mcp-at")) {
		t.Fatalf("the first write did not seal the file: %q", raw)
	}
	reopened, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	for key, want := range map[string]string{ProviderKey("xai"): "xai-at", KeyPrefixMCP + "demo": "mcp-at", ProviderKey("corp"): "corp-at"} {
		if got, ok, err := reopened.Load(key); err != nil || !ok || got.AccessToken != want {
			t.Fatalf("Load(%s) after sealing = (%+v, %v, %v), want %s", key, got, ok, err, want)
		}
	}
}

func TestStoreDeleteSealsLegacyPlaintext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	writePlaintextStore(t, path)
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if removed, err := s.Delete(ProviderKey("xai")); err != nil || !removed {
		t.Fatalf("Delete = (%v, %v)", removed, err)
	}
	if raw, _ := os.ReadFile(path); json.Valid(raw) {
		t.Fatalf("Delete left the remaining tokens in plaintext: %q", raw)
	}
	if got, ok, err := s.Load(KeyPrefixMCP + "demo"); err != nil || !ok || got.AccessToken != "mcp-at" {
		t.Fatalf("mcp token after Delete = (%+v, %v, %v)", got, ok, err)
	}
}

func TestStoreFailedSealKeepsPlaintext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	writePlaintextStore(t, path)
	if err := os.Mkdir(path+".secret", 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Save(ProviderKey("corp"), Token{AccessToken: "corp-at"}); err == nil {
		t.Fatal("Save succeeded although the secret could not be created")
	}
	if raw, _ := os.ReadFile(path); string(raw) != plaintextStoreJSON {
		t.Fatalf("a failed seal changed the plaintext file: %q", raw)
	}
	if got, ok, err := s.Load(ProviderKey("xai")); err != nil || !ok || got.AccessToken != "xai-at" {
		t.Fatalf("Load after a failed seal = (%+v, %v, %v)", got, ok, err)
	}
}

func TestExplicitEncryptedStoreRejectsPlaintext(t *testing.T) {
	for name, options := range map[string]StoreOptions{
		"storage option": {Storage: "encrypted-file"},
		"env":            {Env: map[string]string{"QG_OAUTH_STORAGE": "encrypted-file"}},
		"encrypted flag": {Env: map[string]string{}, Encrypted: true},
	} {
		path := filepath.Join(t.TempDir(), "tokens.json")
		writePlaintextStore(t, path)
		options.FilePath = path
		s, err := NewStore(options)
		if err != nil {
			t.Fatalf("%s: NewStore: %v", name, err)
		}
		if _, _, err := s.Load(ProviderKey("xai")); err == nil {
			t.Fatalf("%s: an explicit encrypted store accepted a plaintext file", name)
		}
		if _, err := os.Stat(path + ".secret"); !os.IsNotExist(err) {
			t.Fatalf("%s: a rejected read created a secret (stat err = %v)", name, err)
		}
	}
}

func TestDefaultStoreFailsClosedOnTamperedCiphertext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Save(ProviderKey("corp"), Token{AccessToken: "corp-at"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, _ := os.ReadFile(path)
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(ProviderKey("corp")); err == nil {
		t.Fatal("a tampered sealed file was accepted")
	}
	if err := os.Remove(path + ".secret"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(ProviderKey("corp")); err == nil {
		t.Fatal("a sealed file without its secret was accepted")
	}
}

func TestStoreMissingFileCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")
	s, err := NewStore(StoreOptions{FilePath: path, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, ok, err := s.Load(ProviderKey("corp")); err != nil || ok {
		t.Fatalf("Load = (%v, %v), want absent", ok, err)
	}
	if statuses, err := s.Status(KeyPrefixProvider); err != nil || len(statuses) != 0 {
		t.Fatalf("Status = (%+v, %v), want empty", statuses, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("reading a missing store created %v", entries)
	}
}
