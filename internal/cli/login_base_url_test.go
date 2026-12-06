package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestLoginBaseURLValidatesAtEndpointAndSavesNamedProfile(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	deps, configPath := loginTestDeps(t, strings.NewReader(""))
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"login", "--base-url", srv.URL + "/v1", "--name", "meu-gw", "--model", "llama3", "--api-key", "sk-custom"}, &stdout, &stderr, deps)
	if code != exitSuccess {
		t.Fatalf("exit = %d, want %d: %s", code, exitSuccess, stderr.String())
	}
	if gotPath != "/v1/models" || gotAuth != "Bearer sk-custom" {
		t.Fatalf("endpoint saw %q / %q, want /v1/models with the Bearer key", gotPath, gotAuth)
	}

	cfg := readLoginConfig(t, configPath)
	if cfg.ActiveProvider != "meu-gw" || len(cfg.Providers) != 1 {
		t.Fatalf("active=%q providers=%#v, want one active meu-gw profile", cfg.ActiveProvider, cfg.Providers)
	}
	p := cfg.Providers[0]
	if p.Name != "meu-gw" || p.BaseURL != srv.URL+"/v1" || p.Model != "llama3" || !p.APIKeyStored || p.APIKey != "" {
		t.Fatalf("profile = %#v, want named custom endpoint with stored key and no inline key", p)
	}
	store, err := config.ProviderKeyStoreAt(filepath.Dir(configPath))
	if err != nil {
		t.Fatalf("ProviderKeyStoreAt: %v", err)
	}
	if key, ok, _ := store.Get("meu-gw"); !ok || key != "sk-custom" {
		t.Fatalf("stored key for meu-gw = (%q, %v), want sk-custom", key, ok)
	}
	if _, ok, _ := store.Get("qg"); ok {
		t.Fatal("login --base-url wrote a key under the qg profile")
	}
	if strings.Contains(stdout.String()+stderr.String(), "sk-custom") {
		t.Fatal("output echoed the key")
	}
}

func TestLoginBaseURLRejectedKeyIsNotSaved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	deps, configPath := loginTestDeps(t, strings.NewReader(""))
	var stdout, stderr bytes.Buffer
	code := runWithDeps([]string{"login", "--base-url", srv.URL, "--name", "meu-gw", "--api-key", "sk-bad"}, &stdout, &stderr, deps)
	if code != exitProvider {
		t.Fatalf("exit = %d, want %d: %s", code, exitProvider, stderr.String())
	}
	if strings.Contains(stderr.String(), "sk-bad") {
		t.Fatalf("stderr leaked the key: %q", stderr.String())
	}
	store, err := config.ProviderKeyStoreAt(filepath.Dir(configPath))
	if err != nil {
		t.Fatalf("ProviderKeyStoreAt: %v", err)
	}
	if _, ok, _ := store.Get("meu-gw"); ok {
		t.Fatal("rejected key was stored")
	}
}

func TestLoginBaseURLArgValidation(t *testing.T) {
	const gw = "https://gw.example.com/v1"
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"base-url needs a name", []string{"--base-url", gw}, "--name"},
		{"name needs a base-url", []string{"--name", "meu-gw"}, "--name requires --base-url"},
		{"model needs a base-url", []string{"--model", "m"}, "--model requires --base-url"},
		{"cannot reuse the qg name", []string{"--base-url", gw, "--name", "QG"}, "reserved"},
		{"invalid name", []string{"--base-url", gw, "--name", "a b"}, "invalid"},
		{"remote cleartext http", []string{"--base-url", "http://gw.example.com/v1", "--name", "meu-gw"}, "https"},
		{"credentials in the url", []string{"--base-url", "https://user:pw@gw.example.com/v1", "--name", "meu-gw"}, "credentials"},
		{"unsupported scheme", []string{"--base-url", "ftp://gw.example.com/v1", "--name", "meu-gw"}, "https"},
		{"missing host", []string{"--base-url", "https:///v1", "--name", "meu-gw"}, "host"},
		{"query string", []string{"--base-url", gw + "?x=1", "--name", "meu-gw"}, "query"},
		{"device and base-url clash", []string{"--device", "--base-url", gw, "--name", "meu-gw"}, "mutually exclusive"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseLoginArgs(append(tc.args, "--api-key", "sk-never"))
			if err == nil {
				t.Fatal("expected a usage error, got nil")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to mention %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "sk-never") {
				t.Fatalf("error leaked the key: %q", err)
			}
		})
	}
}

func TestLoginBaseURLAllowsLoopbackHTTP(t *testing.T) {
	if _, err := parseLoginArgs([]string{"--base-url", "http://localhost:11434/v1", "--name", "ollama"}); err != nil {
		t.Fatalf("loopback http rejected: %v", err)
	}
}

func TestEndpointValidationDoesNotFollowRedirects(t *testing.T) {
	var hits atomic.Int32
	var auth atomic.Value
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		auth.Store(r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	err := defaultValidateEndpointKey(context.Background(), origin.URL+"/v1", "sk-redirect")
	if got := hits.Load(); got != 0 {
		t.Fatalf("redirect target received %d request(s) with Authorization %q, want none", got, auth.Load())
	}
	if err == nil || !strings.Contains(err.Error(), "307") {
		t.Fatalf("err = %v, want a validation failure naming HTTP 307", err)
	}
	if strings.Contains(err.Error(), "sk-redirect") {
		t.Fatalf("error leaked the key: %q", err)
	}
}

func TestLoginBaseURLNeverEchoesUserinfo(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		secrets []string
	}{
		{"unparseable escape", "https://user:p%zz@host/v1", []string{"p%zz", "%zz"}},
		{"unparseable port", "https://user:hunter2@host:badport/v1", []string{"hunter2"}},
		{"parseable credentials", "https://user:s3cret@host/v1", []string{"s3cret"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps, _ := loginTestDeps(t, strings.NewReader(""))
			var stdout, stderr bytes.Buffer
			code := runWithDeps([]string{"login", "--base-url", tc.url, "--name", "meu-gw", "--api-key", "sk-x"}, &stdout, &stderr, deps)
			if code != exitUsage {
				t.Fatalf("exit = %d, want %d: %s", code, exitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), "--base-url") {
				t.Fatalf("stderr = %q, want a message about --base-url", stderr.String())
			}
			for _, secret := range tc.secrets {
				if strings.Contains(stdout.String()+stderr.String(), secret) {
					t.Fatalf("output echoed %q: stdout=%q stderr=%q", secret, stdout.String(), stderr.String())
				}
			}
		})
	}
}

func TestLoginKeyPromptNamesTheTarget(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"default flow", []string{"login"}, "Chave de API do Quebra Galho: "},
		{"named endpoint", []string{"login", "--base-url", "https://gw.example.com/v1", "--name", "meu-gw"}, "Chave de API de meu-gw: "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps, _ := loginTestDeps(t, strings.NewReader("sk-prompted\n"))
			deps.validateLoginKey = func(context.Context, string) error { return nil }
			deps.validateEndpointKey = func(context.Context, string, string) error { return nil }
			var stdout, stderr bytes.Buffer
			if code := runWithDeps(tc.args, &stdout, &stderr, deps); code != exitSuccess {
				t.Fatalf("exit = %d: %s", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("stdout = %q, want the prompt %q", stdout.String(), tc.want)
			}
		})
	}
}
