package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
)

// media_video_test.go cobre as entradas de vídeo do catálogo partilhado: a
// fiação publica modelos image e video com Kind marcado, e o preço por
// segundo da menor resolução publicada. Servidor falso, sem rede real.

func TestSetupMediaGenerationPublishesVideoModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/models" {
			t.Errorf("endpoint inesperado no setup: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{
				"id": "gpt-image-2.6", "display_name": "GPT Image 2.6", "type": "image",
				"image_pricing_brl": [{"operation": "generate", "resolution": "1K", "currency": "BRL", "price": "0.42"}]
			},{
				"id": "veo-3", "display_name": "Veo 3", "type": "video",
				"video_pricing_brl": [
					{"resolution": "1080p", "currency": "BRL", "price_per_second": "0.55"},
					{"resolution": "768p", "currency": "BRL", "price_per_second": "0.32"}
				]
			},{
				"id": "sora-2", "display_name": "Sora 2", "type": "video"
			},{
				"id": "tie-model", "display_name": "Tie Model", "type": "video",
				"video_pricing_brl": [
					{"resolution": "768p", "currency": "BRL", "price_per_second": "10.0"},
					{"resolution": "768p", "currency": "BRL", "price_per_second": "9.5"},
					{"resolution": "768p", "currency": "BRL", "price_per_second": "n/a"}
				]
			},{
				"id": "chat-model", "display_name": "Chat", "type": "chat"
			}]}`))
	}))
	t.Cleanup(server.Close)
	_, models, err := setupMediaGeneration(context.Background(), mediaTestProfile(server.URL), t.TempDir())
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if len(models) != 4 {
		t.Fatalf("models = %#v, want imagem + 3 vídeos (chat excluído)", models)
	}
	byID := map[string]agent.MediaModel{}
	for _, entry := range models {
		byID[entry.ID] = entry
	}
	image, ok := byID["gpt-image-2.6"]
	if !ok || image.Kind != agent.MediaKindImage || image.Price1KBRL != "0.42" {
		t.Fatalf("image entry = %#v, want Kind image + 1K price", image)
	}
	veo, ok := byID["veo-3"]
	if !ok || veo.Kind != agent.MediaKindVideo {
		t.Fatalf("veo entry = %#v, want Kind video", veo)
	}
	if veo.PricePerSecondBRL != "0.32" {
		t.Fatalf("veo PricePerSecondBRL = %q, want o menor (768p)", veo.PricePerSecondBRL)
	}
	sora, ok := byID["sora-2"]
	if !ok || sora.Kind != agent.MediaKindVideo || sora.PricePerSecondBRL != "" {
		t.Fatalf("sora entry = %#v, want Kind video sem preço", sora)
	}
	tie, ok := byID["tie-model"]
	if !ok || tie.PricePerSecondBRL != "9.5" {
		t.Fatalf("tie entry = %#v, want decimal menor na mesma resolução (9.5, não 10.0 por ordem de string)", tie)
	}
	if _, ok := byID["chat-model"]; ok {
		t.Fatal("chat model must not enter the media catalog")
	}
}

func TestSetupMediaGenerationVideoOnlySkipsImageTool(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/models" {
			t.Errorf("endpoint inesperado no setup: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{
				"id": "veo-3", "display_name": "Veo 3", "type": "video",
				"video_pricing_brl": [{"resolution": "768p", "currency": "BRL", "price_per_second": "0.32"}]
			}]}`))
	}))
	t.Cleanup(server.Close)
	tool, models, err := setupMediaGeneration(context.Background(), mediaTestProfile(server.URL), t.TempDir())
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if tool != nil {
		t.Fatal("video-only catalog must not register the image tool")
	}
	if len(models) != 1 || models[0].Kind != agent.MediaKindVideo {
		t.Fatalf("models = %#v, want só o vídeo publicado", models)
	}
}
