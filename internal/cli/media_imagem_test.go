package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestStartMediaSetupPublishesPrice1KBRL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/models" {
			t.Errorf("endpoint inesperado no setup: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{
				"id": "gpt-image-2.6", "display_name": "GPT Image 2.6", "type": "image",
				"image_pricing_brl": [
					{"operation": "generate", "resolution": "2K", "currency": "BRL", "price": "1.20"},
					{"operation": "generate", "resolution": "1K", "currency": "BRL", "price": "0.42"}
				]
			},{
				"id": "usd-only", "display_name": "USD Only", "type": "image",
				"image_pricing": [{"operation": "generate", "resolution": "1K", "currency": "USD", "price": "0.20"}]
			},{
				"id": "no-price", "display_name": "No Price", "type": "image"
			},{
				"id": "chat-model", "display_name": "Chat", "type": "chat"
			}]}`))
	}))
	t.Cleanup(server.Close)
	registry := tools.NewRegistry()
	catalog := agent.NewMediaCatalog()
	startMediaSetup(context.Background(), mediaTestProfile(server.URL), t.TempDir(), registry, catalog)
	models := waitMediaCatalogPublished(t, catalog, 10*time.Second)
	if _, ok := registry.Get(tools.GenerateImageToolName); !ok {
		t.Fatal("ferramenta de imagem não registrada com catálogo com imagem")
	}
	if len(models) != 3 {
		t.Fatalf("models = %#v, want os 3 modelos de imagem (chat excluído)", models)
	}
	byID := map[string]string{}
	for _, entry := range models {
		byID[entry.ID] = entry.Price1KBRL
	}
	if byID["gpt-image-2.6"] != "0.42" {
		t.Fatalf("gpt-image-2.6 Price1KBRL = %q, want o decimal bruto do generate/1K em BRL", byID["gpt-image-2.6"])
	}
	if byID["usd-only"] != "" {
		t.Fatalf("usd-only Price1KBRL = %q, want vazio sem BRL publicado", byID["usd-only"])
	}
	if byID["no-price"] != "" {
		t.Fatalf("no-price Price1KBRL = %q, want vazio sem preço algum", byID["no-price"])
	}
}
