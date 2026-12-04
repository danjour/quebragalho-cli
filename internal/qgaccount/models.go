package qgaccount

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// ModelPricing is a per-1M-token price table in one currency. Amounts stay
// decimal strings exactly as the gateway emits them.
type ModelPricing struct {
	Currency    string `json:"currency"`
	Input       string `json:"input"`
	Output      string `json:"output"`
	CachedInput string `json:"cached_input"`
}

func (p *ModelPricing) UnmarshalJSON(data []byte) error {
	type pricing ModelPricing
	var wire struct {
		pricing
		InputCached *string `json:"input_cached"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*p = ModelPricing(wire.pricing)
	if wire.InputCached != nil {
		p.CachedInput = *wire.InputCached
	}
	return nil
}

// ModelCapabilities is the live feature matrix for a model.
type ModelCapabilities struct {
	Tools     bool `json:"tools"`
	Vision    bool `json:"vision"`
	Reasoning bool `json:"reasoning"`
}

// ModelOffer describes a temporary promotion (e.g. relâmpago). Nil offer =
// no active promotion; a present offer with a zero discount means the
// gateway did not publish the number, not that the discount is zero.
type ModelOffer struct {
	Type            string `json:"type"`
	DiscountPercent int    `json:"discount_percent"`
}

// Media model types published by GET /v1/models. Chat models carry no type;
// anything else never holds a conversation.
const (
	ModelTypeChat     = "chat"
	ModelTypeImage    = "image"
	ModelTypeVideo    = "video"
	ModelTypeDecision = "decision"
)

// ImagePriceEntry is one row of image_pricing: the fixed price of generating
// (or editing) one image at a resolution. Amounts stay decimal strings.
type ImagePriceEntry struct {
	Operation  string `json:"operation"`
	Resolution string `json:"resolution"`
	Currency   string `json:"currency"`
	Price      string `json:"price"`
}

// VideoPriceEntry is one row of video_pricing: the price per second of video
// at a resolution. Amounts stay decimal strings.
type VideoPriceEntry struct {
	Resolution     string `json:"resolution"`
	Currency       string `json:"currency"`
	PricePerSecond string `json:"price_per_second"`
}

// ModelInfo is one entry of GET /v1/models. Unknown gateway fields are
// ignored; nullable scalars stay pointers so "not announced" never becomes
// a misleading zero.
type ModelInfo struct {
	ID                 string            `json:"id"`
	OwnedBy            string            `json:"owned_by"`
	DisplayName        *string           `json:"display_name"`
	ContextLength      *int64            `json:"context_length"`
	MaxOutputTokens    *int64            `json:"max_output_tokens"`
	Capabilities       ModelCapabilities `json:"capabilities"`
	Description        *string           `json:"description"`
	AcceptsBonus       bool              `json:"accepts_bonus"`
	Pricing            ModelPricing      `json:"pricing"`
	PricingBRL         ModelPricing      `json:"pricing_brl"`
	Offer              *ModelOffer       `json:"offer"`
	Type               *string           `json:"type"`
	SupportedEndpoints []string          `json:"supported_endpoints"`
	InputModalities    []string          `json:"input_modalities"`
	OutputModalities   []string          `json:"output_modalities"`
	ImagePricing       []ImagePriceEntry `json:"image_pricing"`
	ImagePricingBRL    []ImagePriceEntry `json:"image_pricing_brl"`
	VideoPricing       []VideoPriceEntry `json:"video_pricing"`
	VideoPricingBRL    []VideoPriceEntry `json:"video_pricing_brl"`
}

// ConversationUsable reports whether the model can hold a chat conversation:
// a missing or chat type. Image, video and decision models never do — the
// gateway answers 400 model_not_supported_on_endpoint on chat endpoints.
func (m ModelInfo) ConversationUsable() bool {
	if m.Type == nil {
		return true
	}
	switch *m.Type {
	case "", ModelTypeChat:
		return true
	default:
		return false
	}
}

// IsImageModel reports whether the catalog types this entry as an image
// generation model.
func (m ModelInfo) IsImageModel() bool {
	return m.Type != nil && *m.Type == ModelTypeImage
}

// ImageModels returns the image generation models of a catalog, preserving
// order. It feeds the media selector and the generation slices to come.
func ImageModels(models []ModelInfo) []ModelInfo {
	images := make([]ModelInfo, 0, len(models))
	for _, model := range models {
		if model.IsImageModel() {
			images = append(images, model)
		}
	}
	return images
}

// IsVideoModel reports whether the catalog types this entry as a video
// generation model.
func (m ModelInfo) IsVideoModel() bool {
	return m.Type != nil && *m.Type == ModelTypeVideo
}

// VideoModels returns the video generation models of a catalog, preserving
// order. It feeds the video selector and the video tool to come.
func VideoModels(models []ModelInfo) []ModelInfo {
	videos := make([]ModelInfo, 0, len(models))
	for _, model := range models {
		if model.IsVideoModel() {
			videos = append(videos, model)
		}
	}
	return videos
}

// Models fetches the live model catalog from GET /v1/models.
func (c *Client) Models(ctx context.Context) ([]ModelInfo, error) {
	var payload struct {
		Data []ModelInfo `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/models", nil, &payload); err != nil {
		return nil, err
	}
	return payload.Data, nil
}
