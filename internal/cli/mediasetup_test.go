package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func waitMediaCatalogPublished(t *testing.T, catalog *agent.MediaCatalog, timeout time.Duration) []agent.MediaModel {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if models := catalog.Models(); models != nil {
			return models
		}
		if time.Now().After(deadline) {
			t.Fatal("media catalog was not published")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStartMediaSetupWithoutQGAccountSkipsEverything(t *testing.T) {
	t.Setenv("QG_API_KEY", "")
	registry := tools.NewRegistry()
	catalog := agent.NewMediaCatalog()
	startMediaSetup(context.Background(), config.ProviderProfile{
		Name: "openai", CatalogID: "openai", APIKey: "key",
	}, t.TempDir(), registry, catalog)
	startMediaSetup(context.Background(), config.ProviderProfile{
		Name: "qg", CatalogID: providercatalog.QGID,
	}, t.TempDir(), registry, catalog)
	if _, ok := registry.Get(tools.GenerateImageToolName); ok {
		t.Fatal("image tool registered without a QG account")
	}
	if catalog.Models() != nil {
		t.Fatalf("catalog published without a QG account: %#v", catalog.Models())
	}
}

func hangingModelsServer(release <-chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			<-release
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id": "gpt-image-2.6", "type": "image"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
}

func mediaTestProfile(baseURL string) config.ProviderProfile {
	return config.ProviderProfile{Name: "qg", CatalogID: providercatalog.QGID, APIKey: "k", BaseURL: baseURL}
}

func TestStartMediaSetupDoesNotBlockStartup(t *testing.T) {
	release := make(chan struct{})
	server := hangingModelsServer(release)
	released := false
	t.Cleanup(func() {
		if !released {
			close(release)
		}
		server.Close()
	})
	registry := tools.NewRegistry()
	catalog := agent.NewMediaCatalog()
	profile := mediaTestProfile(server.URL)
	root := t.TempDir()
	start := time.Now()
	startMediaSetup(context.Background(), profile, root, registry, catalog)
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("startMediaSetup levou %v, want retorno imediato", elapsed)
	}
	if _, ok := registry.Get(tools.GenerateImageToolName); ok {
		t.Fatal("ferramenta registrada antes da resposta do gateway")
	}
	if catalog.Models() != nil {
		t.Fatal("catálogo publicado antes da resposta do gateway")
	}
	close(release)
	released = true
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := registry.Get(tools.GenerateImageToolName); ok && catalog.Models() != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("ferramenta e catálogo não apareceram após liberar o gateway")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStartMediaSetupRegistersToolAndCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"data":[{
				"id": "gpt-image-2.6", "display_name": "GPT Image 2.6", "type": "image",
				"image_pricing": [{"operation": "generate", "resolution": "1K", "price": "0.20"}],
				"image_pricing_brl": [{"operation": "generate", "resolution": "1K", "price": "0.42"}]
			},{
				"id": "chat-model", "display_name": "Chat", "type": "chat"
			}]}`))
		default:
			t.Errorf("endpoint inesperado no setup: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	registry := tools.NewRegistry()
	catalog := agent.NewMediaCatalog()
	profile := config.ProviderProfile{Name: "qg", CatalogID: providercatalog.QGID, APIKey: "k"}
	profile.BaseURL = server.URL
	startMediaSetup(context.Background(), profile, t.TempDir(), registry, catalog)
	models := waitMediaCatalogPublished(t, catalog, 10*time.Second)
	if _, ok := registry.Get(tools.GenerateImageToolName); !ok {
		t.Fatal("ferramenta não registrada com conta QG e catálogo com imagem")
	}
	if len(models) != 1 || models[0].ID != "gpt-image-2.6" {
		t.Fatalf("models = %#v, want só o modelo de imagem", models)
	}
	if len(models[0].DisplayNames) != 1 || models[0].DisplayNames[0] != "GPT Image 2.6" {
		t.Fatalf("nomes = %#v, want o nome de exibição", models[0].DisplayNames)
	}
}

func TestSetupVideoTool(t *testing.T) {
	profile := config.ProviderProfile{Name: "qg", CatalogID: providercatalog.QGID, APIKey: "k"}
	if tool := setupVideoTool(profile, t.TempDir(), nil); tool == nil {
		t.Fatal("video tool não construída com conta QG")
	}
	if tool := setupVideoTool(config.ProviderProfile{Name: "other"}, t.TempDir(), nil); tool != nil {
		t.Fatalf("video tool = %#v, want nil sem conta QG", tool)
	}
}

func TestSetupVideoToolNilTrackerRefuses(t *testing.T) {
	profile := config.ProviderProfile{Name: "qg", CatalogID: providercatalog.QGID, APIKey: "k"}
	tool := setupVideoTool(profile, t.TempDir(), nil)
	if tool == nil {
		t.Fatal("video tool não construída com conta QG")
	}
	spender, ok := tool.(tools.BalanceSpendingTool)
	if !ok {
		t.Fatalf("tool %T não é BalanceSpendingTool", tool)
	}
	_, err := spender.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if err == nil || !strings.Contains(err.Error(), "acompanhar o progresso") {
		t.Fatalf("err = %v, want recusa sem tracker", err)
	}
}

func TestExecRegistryHasNoVideoTool(t *testing.T) {
	if _, ok := newCoreRegistry(t.TempDir()).Get(tools.GenerateVideoToolName); ok {
		t.Fatal("generate_video não pode estar no registro do exec")
	}
}
