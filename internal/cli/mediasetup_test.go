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

func TestSetupMediaGenerationWithoutQGAccount(t *testing.T) {
	t.Setenv("QG_API_KEY", "")
	// Provedor que não é o QG: sem ferramenta, sem catálogo, sem rede.
	tool, models, err := setupMediaGeneration(context.Background(), config.ProviderProfile{
		Name: "openai", CatalogID: "openai", APIKey: "key",
	}, t.TempDir())
	if err != nil || tool != nil || models != nil {
		t.Fatalf("setup = (%v, %v, %v), want tudo nil sem conta QG", tool, models, err)
	}
	// QG sem chave: idem.
	tool, models, err = setupMediaGeneration(context.Background(), config.ProviderProfile{
		Name: "qg", CatalogID: providercatalog.QGID,
	}, t.TempDir())
	if err != nil || tool != nil || models != nil {
		t.Fatalf("setup = (%v, %v, %v), want tudo nil sem chave", tool, models, err)
	}
}

// hangingModelsServer blocks every /models call until released: the stand-in
// for a slow or unreachable gateway.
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

// O caminho antigo bloqueia a abertura: com o gateway pendurado, a chamada
// síncrona só volta no prazo do contexto. É o comportamento que o startup
// assíncrono elimina.
func TestSetupMediaGenerationBlocksWhileGatewayHangs(t *testing.T) {
	release := make(chan struct{})
	server := hangingModelsServer(release)
	t.Cleanup(func() { close(release); server.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	_, _, err := setupMediaGeneration(ctx, mediaTestProfile(server.URL), t.TempDir())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("esperava erro de prazo com o gateway pendurado")
	}
	if elapsed < 1500*time.Millisecond {
		t.Fatalf("voltou em %v, want bloquear até o prazo (prova que a chamada é síncrona)", elapsed)
	}
}

// O startup não espera o gateway: startMediaSetup volta de imediato mesmo
// com o servidor pendurado, e a ferramenta + o catálogo aparecem quando (e
// se) a resposta chegar.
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

func TestSetupMediaGenerationRegistersToolAndCatalog(t *testing.T) {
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
	profile := config.ProviderProfile{Name: "qg", CatalogID: providercatalog.QGID, APIKey: "k"}
	profile.BaseURL = server.URL
	tool, models, err := setupMediaGeneration(context.Background(), profile, t.TempDir())
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if tool == nil {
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
	// Um *mediajobs.Tracker nil (ACP, exec, TUI sem conta) cruza como
	// interface nil, nunca como typed-nil: a ferramenta recusa antes de
	// qualquer rede, em português e sem gerar nada.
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
	// qg exec nunca aprova gasto: a ferramenta de vídeo não entra no
	// registro do exec, então a chamada falha fechada como desconhecida.
	if _, ok := newCoreRegistry(t.TempDir()).Get(tools.GenerateVideoToolName); ok {
		t.Fatal("generate_video não pode estar no registro do exec")
	}
}
