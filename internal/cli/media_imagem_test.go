package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// media_imagem_test.go cobre o preço 1K em reais que o /imagem lista: o
// catálogo publicado carrega o decimal bruto de image_pricing_brl
// (generate/1K); sem ele, o campo fica vazio e a TUI mostra "preço não
// publicado". Servidor falso, sem rede real.

func TestSetupMediaGenerationPublishesPrice1KBRL(t *testing.T) {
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
	profile := mediaTestProfile(server.URL)
	_, models, err := setupMediaGeneration(context.Background(), profile, t.TempDir())
	if err != nil {
		t.Fatalf("setup: %v", err)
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
