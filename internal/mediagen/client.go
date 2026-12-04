package mediagen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

const (
	// DefaultResolution is the image size used when the caller does not pick
	// one. It matches the 1K tier every catalog image model publishes.
	DefaultResolution = "1K"
	// defaultCount fixes n=1: Etapa 1 generates a single image per call.
	defaultCount = 1
	// maxDownloadBytes caps the generated file at 50 MB.
	maxDownloadBytes = 50 << 20
	// gatewayTimeout bounds the whole generations round-trip; image models
	// can take a minute or more, so this is far above the metadata timeout.
	gatewayTimeout = 5 * time.Minute
	// downloadTimeout bounds the file fetch: 50 MB needs headroom on slow
	// links.
	downloadTimeout = 5 * time.Minute
	// errorBodyLimit keeps gateway error payloads small and bounded.
	errorBodyLimit = 64 << 10
	// maxSuccessBodyBytes fits the largest acceptable generation: 50 MB of
	// image bytes as base64 plus the JSON wrapper, with slack to detect
	// overflow instead of silently truncating.
	maxSuccessBodyBytes = maxDownloadBytes*4/3 + 1<<20
)

// Client generates images through the QG gateway. It reuses the account
// client's endpoint and key (Authorization: Bearer plus x-api-key) for the
// gateway calls and a separate headerless client for the pre-signed download,
// so the gateway key never travels to object storage.
type Client struct {
	account  *qgaccount.Client
	gateway  *http.Client
	download *http.Client
}

// errUnsafeRedirect stops the gateway client on any redirect: a
// credential-bearing generation POST must never replay its headers and body
// to an unvalidated origin. Same policy as qgaccount's metadata client.
var errUnsafeRedirect = errors.New("mediagen: redirecionamento do gateway recusado")

// NewClient builds a media client over an account client. The account stays
// referenced, so tests pointing it at httptest keep working after this call.
func NewClient(account *qgaccount.Client) *Client {
	gateway := &http.Client{Timeout: gatewayTimeout}
	gateway.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errUnsafeRedirect
	}
	return &Client{
		account:  account,
		gateway:  gateway,
		download: &http.Client{Timeout: downloadTimeout},
	}
}

// downloadRetryPause is the short pause between pre-signed download attempts.
const downloadRetryPause = 500 * time.Millisecond

// downloadError is a pre-signed download failure. Retryable marks network
// failures and HTTP 5xx: the signed URL stays valid for 24h, so trying again
// can succeed. 4xx and invalid content never repeat.
type downloadError struct {
	reason    string
	retryable bool
}

func (e *downloadError) Error() string { return e.reason }

// ImageFile is a downloaded generation: raw bytes plus the extension derived
// from the response Content-Type. It is not written to disk here; PR E saves
// it inside the workspace through the PR B pathjail.
type ImageFile struct {
	Data      []byte
	Extension string
}

// GenerateImage creates one image (n=1) and downloads it. Resolution "" means
// DefaultResolution. Pricing and balance are checked by EstimateGenerate in
// PR E before this ever runs; this call spends real saldo.
func (c *Client) GenerateImage(ctx context.Context, model, prompt, resolution string) (ImageFile, error) {
	if c.account == nil {
		return ImageFile{}, fmt.Errorf("geração de imagem indisponível: sem conta do QG")
	}
	if strings.TrimSpace(model) == "" {
		return ImageFile{}, fmt.Errorf("geração de imagem: informe o modelo (ex.: nano-banana-2)")
	}
	if strings.TrimSpace(prompt) == "" {
		return ImageFile{}, fmt.Errorf("geração de imagem: descreva a imagem")
	}
	if strings.TrimSpace(resolution) == "" {
		resolution = DefaultResolution
	}
	body, err := json.Marshal(map[string]any{
		"model":           strings.TrimSpace(model),
		"prompt":          prompt,
		"resolution":      strings.TrimSpace(resolution),
		"n":               defaultCount,
		"response_format": "url",
	})
	if err != nil {
		return ImageFile{}, fmt.Errorf("geração de imagem: %v", err)
	}
	endpoint := strings.TrimRight(c.account.BaseURL, "/") + "/images/generations"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ImageFile{}, fmt.Errorf("geração de imagem: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.account.APIKey)
	// The gateway accepts either header; send both like qgaccount does.
	request.Header.Set("x-api-key", c.account.APIKey)
	response, err := c.gateway.Do(request)
	if err != nil {
		return ImageFile{}, fmt.Errorf("geração de imagem: sem resposta do gateway (%v)", redactTransportError(err))
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return ImageFile{}, c.gatewayError(response)
	}
	var payload struct {
		Data []struct {
			URL     string `json:"url"`
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxSuccessBodyBytes+1))
	if err != nil {
		return ImageFile{}, chargedError(fmt.Errorf("resposta inválida do gateway (%v)", err))
	}
	if len(raw) > maxSuccessBodyBytes {
		return ImageFile{}, chargedError(fmt.Errorf("a imagem passou de 50 MB, cancelada"))
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ImageFile{}, chargedError(fmt.Errorf("resposta inválida do gateway (%v)", err))
	}
	if len(payload.Data) == 0 {
		return ImageFile{}, chargedError(fmt.Errorf("o gateway não devolveu a imagem"))
	}
	first := payload.Data[0]
	if strings.TrimSpace(first.URL) != "" {
		file, err := c.downloadWithRetry(ctx, strings.TrimSpace(first.URL))
		if err != nil {
			return ImageFile{}, chargedError(err)
		}
		return file, nil
	}
	// Some models ignore response_format and answer inline: accept the bytes
	// with the same 50 MB cap and image-type filter as the download.
	if strings.TrimSpace(first.B64JSON) != "" {
		file, err := decodeInlineImage(strings.TrimSpace(first.B64JSON))
		if err != nil {
			return ImageFile{}, chargedError(err)
		}
		return file, nil
	}
	return ImageFile{}, chargedError(fmt.Errorf("o gateway não devolveu a imagem"))
}

// mediaNouns renders the shared gateway messages for one media kind.
type mediaNouns struct {
	singular string // "imagem", "vídeo"
	plural   string // "imagens", "vídeos"
	generate string // "gerar a imagem", "gerar o vídeo"
}

// imageNouns keeps the generations mapping byte-identical.
var imageNouns = mediaNouns{singular: "imagem", plural: "imagens", generate: "gerar a imagem"}

// gatewayError maps a non-2xx generations answer to Portuguese with the next
// action. The body may echo the prompt, so it is parsed for the error code
// and never pasted raw beyond a short cap.
func (c *Client) gatewayError(response *http.Response) error {
	return gatewayMediaError(response, imageNouns)
}

// gatewayMediaError maps a non-2xx media answer to Portuguese, reusing one
// mapping for image and video nouns.
func gatewayMediaError(response *http.Response, nouns mediaNouns) error {
	payload, err := io.ReadAll(io.LimitReader(response.Body, errorBodyLimit))
	if err != nil {
		return fmt.Errorf("geração de %s: o gateway respondeu HTTP %d", nouns.singular, response.StatusCode)
	}
	code, message := gatewayErrorCode(payload)
	switch {
	case response.StatusCode == 402 || code == "insufficient_paid_balance" || code == "insufficient_paid":
		return fmt.Errorf("saldo recarregado insuficiente para %s; bônus não vale para imagem e vídeo. Recarregue o saldo e tente de novo", nouns.generate)
	case response.StatusCode == 404 || code == "model_not_found":
		return fmt.Errorf("modelo de %s não encontrado. Confira o id do modelo e tente de novo", nouns.singular)
	case response.StatusCode == 403 || code == "model_not_allowed":
		return fmt.Errorf("a sua chave não tem acesso a esse modelo de %s. Confira o catálogo no painel e tente de novo", nouns.singular)
	case response.StatusCode == 400 && code == "model_not_supported_on_endpoint":
		return fmt.Errorf("esse modelo não gera %s. Escolha um modelo de %s do catálogo", nouns.plural, nouns.singular)
	case response.StatusCode == 410:
		return fmt.Errorf("o conteúdo expirou no gateway")
	case response.StatusCode == 429:
		return fmt.Errorf("limite de pedidos do gateway atingido (HTTP 429); aguarde e tente de novo")
	case response.StatusCode >= 500:
		if strings.TrimSpace(message) != "" {
			return fmt.Errorf("instabilidade no gateway (HTTP %d): %s; tente de novo em instantes", response.StatusCode, truncateInline(message, 200))
		}
		return fmt.Errorf("instabilidade no gateway (HTTP %d); tente de novo em instantes", response.StatusCode)
	case strings.TrimSpace(message) != "":
		return fmt.Errorf("o gateway recusou a geração (HTTP %d): %s", response.StatusCode, truncateInline(message, 200))
	default:
		return fmt.Errorf("o gateway recusou a geração (HTTP %d)", response.StatusCode)
	}
}

// gatewayErrorCode extracts the machine code and human message from the error
// shapes the gateway emits: {"error":{"message","code"}} or {"error":"code"}.
func gatewayErrorCode(payload []byte) (code, message string) {
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil || len(envelope.Error) == 0 {
		return "", ""
	}
	var nested struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(envelope.Error, &nested); err == nil {
		return strings.TrimSpace(nested.Code), strings.TrimSpace(nested.Message)
	}
	var flat string
	if err := json.Unmarshal(envelope.Error, &flat); err == nil {
		return strings.TrimSpace(flat), ""
	}
	return "", strings.TrimSpace(string(envelope.Error))
}

// unwrapURLError drops the *url.Error operation+URL wrapper: the URL carries
// the storage signature, so only the underlying cause is kept.
func unwrapURLError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err
	}
	return err
}

// downloadWithRetry fetches the pre-signed file up to three times on network
// failures and HTTP 5xx. The generation is already charged at this point, so a
// persistent failure says so in Portuguese instead of vanishing. 4xx and
// invalid content fail at once.
func (c *Client) downloadWithRetry(ctx context.Context, rawURL string) (ImageFile, error) {
	const attempts = 3
	var err error
	var file ImageFile
	for attempt := 1; attempt <= attempts; attempt++ {
		var downloadErr *downloadError
		file, err = c.downloadImage(ctx, rawURL)
		if err == nil {
			return file, nil
		}
		if !errors.As(err, &downloadErr) || !downloadErr.retryable {
			return ImageFile{}, err
		}
		if attempt < attempts {
			if sleepErr := sleepContext(ctx, downloadRetryPause); sleepErr != nil {
				return ImageFile{}, &downloadError{reason: "download da imagem cancelado"}
			}
		}
	}
	return ImageFile{}, err
}

// chargedError wraps any post-200 failure — download or inline bytes — in a
// single sentence: the generation was already charged when the gateway
// answered 200. The motive is already redacted, with no signed URL.
func chargedError(err error) error {
	return fmt.Errorf("a imagem foi gerada e cobrada, mas não chegou: %s", err)
}

func sleepContext(ctx context.Context, pause time.Duration) error {
	timer := time.NewTimer(pause)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// downloadImage fetches the pre-signed file with a headerless client: no
// Authorization, no x-api-key. The query string carries the storage signature,
// so every error redacts it. The Content-Type header never refuses: object
// storage often answers binary/octet-stream, so only the sniffed bytes decide.
func (c *Client) downloadImage(ctx context.Context, rawURL string) (ImageFile, error) {
	fail := func(reason string, retryable bool) (ImageFile, error) {
		return ImageFile{}, &downloadError{reason: fmt.Sprintf("download da imagem %s: %s", redactURL(rawURL), reason), retryable: retryable}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return ImageFile{}, &downloadError{reason: "download da imagem: endereço inválido"}
	}
	request.Header.Set("Accept", "image/*")
	response, err := c.download.Do(request)
	if err != nil {
		// *url.Error.Error() replays the whole signed URL: keep only the cause.
		return fail(fmt.Sprintf("sem resposta (%v)", unwrapURLError(err)), true)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fail(fmt.Sprintf("HTTP %d", response.StatusCode), response.StatusCode >= 500)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDownloadBytes+1))
	if err != nil {
		return fail(fmt.Sprintf("leitura interrompida (%v)", unwrapURLError(err)), true)
	}
	extension, reason := checkImageBytes(data)
	if reason != "" {
		return fail(reason, false)
	}
	return ImageFile{Data: data, Extension: extension}, nil
}

// decodeInlineImage decodes an inline base64 generation with the same cap
// and type filter as the pre-signed download.
func decodeInlineImage(encoded string) (ImageFile, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return ImageFile{}, fmt.Errorf("imagem inline inválida (%v)", err)
	}
	extension, reason := checkImageBytes(data)
	if reason != "" {
		return ImageFile{}, fmt.Errorf("geração de imagem: %s", reason)
	}
	return ImageFile{Data: data, Extension: extension}, nil
}

// checkImageBytes enforces the shared shape of a generated image: non-empty,
// within 50 MB, and a displayable image type sniffed from the bytes. It
// returns the extension and, on failure, the reason without any prefix so
// each caller (inline or download) words its own error.
func checkImageBytes(data []byte) (extension, reason string) {
	if len(data) == 0 {
		return "", "a imagem veio vazia"
	}
	if len(data) > maxDownloadBytes {
		return "", "a imagem passou de 50 MB, cancelada"
	}
	detected := sniffImageType(data)
	extension, ok := imageExtension(detected)
	if !ok {
		return "", fmt.Sprintf("o gateway devolveu %s, esperado imagem", detected)
	}
	return extension, ""
}

// sniffImageType sniffs the image type from the bytes. http.DetectContentType
// does not recognize WebP, so RIFF....WEBP gets an explicit check before
// giving up.
func sniffImageType(data []byte) string {
	if detected := http.DetectContentType(data); detected != "application/octet-stream" && detected != "text/plain; charset=utf-8" {
		return detected
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	return "application/octet-stream"
}

// imageExtension maps the gateway image types to file extensions. Anything
// outside image/* — or an image subtype the CLI cannot show or save — is
// refused instead of guessed.
func imageExtension(mediaType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "image/png":
		return ".png", true
	case "image/jpeg":
		return ".jpg", true
	case "image/webp":
		return ".webp", true
	case "image/gif":
		return ".gif", true
	default:
		return "", false
	}
}

// redactURL strips the query string, fragment anduserinfo from a pre-signed
// URL: the signature must never reach an error or a log.
func redactURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "(endereço de download inválido)"
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.User = nil
	return parsed.String()
}

// redactTransportError keeps transport failures short; request URLs never flow
// through here because callers redact before formatting.
func redactTransportError(err error) error {
	return fmt.Errorf("%s", truncateInline(err.Error(), 200))
}

func truncateInline(value string, max int) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > max {
		return value[:max] + "…"
	}
	return value
}
