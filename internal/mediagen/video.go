package mediagen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

const (
	// Video job statuses returned by GET /v1/videos/{id}.
	VideoStatusQueued    = "queued"
	VideoStatusRunning   = "running"
	VideoStatusCompleted = "completed"
	VideoStatusFailed    = "failed"
	VideoStatusExpired   = "expired"
	// maxVideoBytes caps a downloaded MP4 at 1 GB.
	maxVideoBytes = 1 << 30
	// videoSniffLen is the prefix read before accepting a download: enough
	// for the MP4 ftyp box check without committing to the whole file.
	videoSniffLen = 512
	// maxVideoJobIDLength bounds job ids before they enter a request path.
	maxVideoJobIDLength = 128
	// maxVideoStatusAttempts caps transient-failure retries of one status
	// fetch. Polling to completion is the caller's loop, not this retry.
	maxVideoStatusAttempts = 8
	// videoStatusRetryPause is the pause between status retries. A 429
	// Retry-After overrides it, capped below.
	videoStatusRetryPause = 2 * time.Second
	// videoRetryAfterCap caps an honored Retry-After so a hostile header
	// cannot stall the caller beyond this.
	videoRetryAfterCap = 30 * time.Second
)

// VideoRequest describes one video job. Seconds is the requested duration;
// AspectRatio "" omits the field. Reference images are a later slice.
type VideoRequest struct {
	Model       string
	Prompt      string
	Seconds     int
	Resolution  string
	AspectRatio string
	// InputReference is the optional first frame: an https URL or a
	// data:image/<png|jpeg|webp>;base64 URI. Empty omits the field.
	InputReference string
}

// VideoJob is one snapshot of GET /v1/videos/{id}.
type VideoJob struct {
	ID       string
	Status   string
	Progress int
}

// Done reports a terminal job: completed, failed or expired.
func (j VideoJob) Done() bool {
	switch j.Status {
	case VideoStatusCompleted, VideoStatusFailed, VideoStatusExpired:
		return true
	default:
		return false
	}
}

// GatewayStatusError carries the HTTP status of a definitive gateway
// refusal (unknown or expired video job, other 4xx) so callers can branch
// on the status — via errors.As — without matching Portuguese text. The
// message stays the same Portuguese the tools and tracker already surface;
// only the status rides along for classification.
type GatewayStatusError struct {
	StatusCode int
	err        error
}

func (e *GatewayStatusError) Error() string {
	if e == nil || e.err == nil {
		return "resposta definitiva do gateway"
	}
	return e.err.Error()
}

func (e *GatewayStatusError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

// CreateVideo opens one video job (POST /v1/videos) and never retries it: a
// repeated POST could reserve the balance twice. A network or 5xx failure
// therefore says the job may already exist and must not be repeated without
// asking the user.
func (c *Client) CreateVideo(ctx context.Context, req VideoRequest) (VideoJob, error) {
	if c.account == nil {
		return VideoJob{}, fmt.Errorf("geração de vídeo indisponível: sem conta do QG")
	}
	if strings.TrimSpace(req.Model) == "" {
		return VideoJob{}, fmt.Errorf("geração de vídeo: informe o modelo (ex.: minimax-h3)")
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return VideoJob{}, fmt.Errorf("geração de vídeo: descreva a cena")
	}
	if req.Seconds <= 0 {
		return VideoJob{}, fmt.Errorf("geração de vídeo: duração inválida, informe os segundos (ex.: 6)")
	}
	if strings.TrimSpace(req.Resolution) == "" {
		return VideoJob{}, fmt.Errorf("geração de vídeo: informe a resolução (ex.: 768p)")
	}
	body, err := json.Marshal(videoCreateBody(req))
	if err != nil {
		return VideoJob{}, fmt.Errorf("geração de vídeo: %v", err)
	}
	endpoint := strings.TrimRight(c.account.BaseURL, "/") + "/videos"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return VideoJob{}, fmt.Errorf("geração de vídeo: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	setGatewayAuth(request, c.account.APIKey)
	response, err := c.gateway.Do(request)
	if err != nil {
		return VideoJob{}, fmt.Errorf("não foi possível confirmar a criação do vídeo (%v); o pedido pode ter sido criado e reservado — não repita sem perguntar ao usuário", redactTransportError(err))
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 500 {
		io.Copy(io.Discard, io.LimitReader(response.Body, errorBodyLimit))
		return VideoJob{}, fmt.Errorf("o gateway respondeu HTTP %d e o pedido pode ter sido criado e reservado — não repita sem perguntar ao usuário", response.StatusCode)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return VideoJob{}, c.gatewayVideoError(response)
	}
	var payload struct {
		ID       string `json:"id"`
		Status   string `json:"status"`
		Progress int    `json:"progress"`
	}
	// Um 2xx malformado também pode ter criado e reservado: o gateway aceitou
	// o pedido mas a resposta não trouxe o id, então vale o mesmo aviso dos
	// outros caminhos incertos.
	if err := json.NewDecoder(io.LimitReader(response.Body, errorBodyLimit)).Decode(&payload); err != nil {
		return VideoJob{}, fmt.Errorf("o gateway aceitou o pedido mas a resposta veio ilegível (%v); o vídeo pode ter sido criado e reservado — não repita sem perguntar ao usuário", err)
	}
	if strings.TrimSpace(payload.ID) == "" {
		return VideoJob{}, fmt.Errorf("o gateway aceitou o pedido mas não devolveu o id do job; o vídeo pode ter sido criado e reservado — não repita sem perguntar ao usuário")
	}
	return VideoJob{ID: payload.ID, Status: payload.Status, Progress: payload.Progress}, nil
}

// videoCreateBody renders the POST fields: seconds as a JSON number,
// aspect_ratio and input_reference only when set.
func videoCreateBody(req VideoRequest) map[string]any {
	body := map[string]any{
		"model":      strings.TrimSpace(req.Model),
		"prompt":     req.Prompt,
		"seconds":    req.Seconds,
		"resolution": strings.TrimSpace(req.Resolution),
	}
	if strings.TrimSpace(req.AspectRatio) != "" {
		body["aspect_ratio"] = strings.TrimSpace(req.AspectRatio)
	}
	if strings.TrimSpace(req.InputReference) != "" {
		body["input_reference"] = strings.TrimSpace(req.InputReference)
	}
	return body
}

// VideoStatus fetches one job snapshot, retrying network failures, HTTP 5xx
// and 429 (honoring Retry-After up to a cap) with a short, ctx-cancelable
// pause. Anything else — including 4xx — fails at once.
func (c *Client) VideoStatus(ctx context.Context, id string) (VideoJob, error) {
	if err := checkVideoJobID(id); err != nil {
		return VideoJob{}, err
	}
	if c.account == nil {
		return VideoJob{}, fmt.Errorf("consulta de vídeo indisponível: sem conta do QG")
	}
	var err error
	var job VideoJob
	for attempt := 1; attempt <= maxVideoStatusAttempts; attempt++ {
		var wait time.Duration
		var retry bool
		job, wait, retry, err = c.fetchVideoStatus(ctx, id)
		if err == nil {
			return job, nil
		}
		if !retry || attempt == maxVideoStatusAttempts {
			return VideoJob{}, err
		}
		if sleepErr := sleepContext(ctx, wait); sleepErr != nil {
			return VideoJob{}, fmt.Errorf("consulta de status interrompida: %v", sleepErr)
		}
	}
	return VideoJob{}, err
}

// fetchVideoStatus performs one GET /v1/videos/{id}. A positive wait means
// "retry after waiting"; a non-positive wait means the error is final.
func (c *Client) fetchVideoStatus(ctx context.Context, id string) (VideoJob, time.Duration, bool, error) {
	endpoint := strings.TrimRight(c.account.BaseURL, "/") + "/videos/" + id
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return VideoJob{}, 0, false, fmt.Errorf("consulta de vídeo: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	setGatewayAuth(request, c.account.APIKey)
	response, err := c.gateway.Do(request)
	if err != nil {
		return VideoJob{}, videoStatusRetryPause, true, fmt.Errorf("consulta de vídeo sem resposta (%v)", redactTransportError(err))
	}
	defer func() { _ = response.Body.Close() }()
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		var payload struct {
			ID       string `json:"id"`
			Status   string `json:"status"`
			Progress int    `json:"progress"`
		}
		if err := json.NewDecoder(io.LimitReader(response.Body, errorBodyLimit)).Decode(&payload); err != nil {
			return VideoJob{}, 0, false, fmt.Errorf("consulta de vídeo: resposta inválida do gateway (%v)", err)
		}
		if strings.TrimSpace(payload.ID) == "" {
			payload.ID = id
		}
		return VideoJob{ID: payload.ID, Status: payload.Status, Progress: payload.Progress}, 0, false, nil
	case response.StatusCode == 429:
		return VideoJob{}, videoRetryPause(response.Header), true, fmt.Errorf("consulta de vídeo: limite de pedidos do gateway (HTTP 429)")
	case response.StatusCode >= 500:
		return VideoJob{}, videoStatusRetryPause, true, fmt.Errorf("consulta de vídeo: instabilidade no gateway (HTTP %d)", response.StatusCode)
	case response.StatusCode == http.StatusNotFound:
		return VideoJob{}, 0, false, &GatewayStatusError{StatusCode: response.StatusCode, err: fmt.Errorf("o job de vídeo não existe mais no gateway")}
	case response.StatusCode == http.StatusGone:
		return VideoJob{}, 0, false, &GatewayStatusError{StatusCode: response.StatusCode, err: fmt.Errorf("o vídeo expirou no gateway")}
	default:
		if response.StatusCode >= 400 && response.StatusCode < 500 {
			return VideoJob{}, 0, false, &GatewayStatusError{StatusCode: response.StatusCode, err: c.gatewayVideoError(response)}
		}
		return VideoJob{}, 0, false, c.gatewayVideoError(response)
	}
}

// videoRetryPause honors Retry-After in seconds up to a cap; anything else
// (absent, dates, garbage) falls back to the short pause.
func videoRetryPause(header http.Header) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After"))); err == nil && secs >= 0 {
		if wait := time.Duration(secs) * time.Second; wait <= videoRetryAfterCap {
			return wait
		}
		return videoRetryAfterCap
	}
	return videoStatusRetryPause
}

// maxVideoDownloadAttempts caps download retries. Only attempts that wrote
// nothing are repeated: once bytes land in w, the caller owns the partial
// file and deletes it.
const maxVideoDownloadAttempts = 3

// videoDownloadError is one download attempt: reason without any charged
// wrapper (DownloadVideo adds it once), retryable only while nothing was
// written, and the pause before the next try.
type videoDownloadError struct {
	reason    string
	retryable bool
	wait      time.Duration
}

func (e *videoDownloadError) Error() string { return e.reason }

// DownloadVideo fetches GET /v1/videos/{id}/content with gateway auth (the
// gateway client refuses redirects) and streams the MP4 into w. The MP4
// signature (ftyp box) is checked on the first bytes before the rest is
// written; over 1 GB fails. A network failure, HTTP 5xx or 429 before any
// byte is written retries up to 3 times with a short, ctx-cancelable pause
// (429 honors Retry-After up to a cap). Anything written, 410, 4xx and a
// non-MP4 body fail at once. Every failure is charged-aware: the job already
// completed, so the video was billed.
func (c *Client) DownloadVideo(ctx context.Context, id string, w io.Writer) (int64, error) {
	if err := checkVideoJobID(id); err != nil {
		return 0, err
	}
	if c.account == nil {
		return 0, fmt.Errorf("download de vídeo indisponível: sem conta do QG")
	}
	if w == nil {
		return 0, fmt.Errorf("download de vídeo: destino inválido")
	}
	var err error
	var written int64
	for attempt := 1; attempt <= maxVideoDownloadAttempts; attempt++ {
		var downloadErr *videoDownloadError
		written, err = c.tryDownloadVideo(ctx, id, w)
		if err == nil {
			return written, nil
		}
		if !errors.As(err, &downloadErr) || !downloadErr.retryable || written > 0 || attempt == maxVideoDownloadAttempts {
			return written, chargedVideoError(err)
		}
		if sleepErr := sleepContext(ctx, downloadErr.wait); sleepErr != nil {
			return written, chargedVideoError(fmt.Errorf("download interrompido: %v", sleepErr))
		}
	}
	return written, chargedVideoError(err)
}

// tryDownloadVideo performs one content fetch. The error is a
// *videoDownloadError when the failure is classified; retryable is set only
// for failures before any byte reaches w.
func (c *Client) tryDownloadVideo(ctx context.Context, id string, w io.Writer) (int64, error) {
	fail := func(reason string, retryable bool, wait time.Duration) (int64, error) {
		return 0, &videoDownloadError{reason: reason, retryable: retryable, wait: wait}
	}
	endpoint := strings.TrimRight(c.account.BaseURL, "/") + "/videos/" + id + "/content"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fail("endereço inválido", false, 0)
	}
	request.Header.Set("Accept", "video/mp4")
	setGatewayAuth(request, c.account.APIKey)
	response, err := c.gateway.Do(request)
	if err != nil {
		if errors.Is(err, errUnsafeRedirect) {
			return fail(fmt.Sprintf("redirecionamento recusado (%v)", err), false, 0)
		}
		return fail(fmt.Sprintf("sem resposta (%v)", unwrapURLError(err)), true, videoStatusRetryPause)
	}
	defer func() { _ = response.Body.Close() }()
	switch {
	case response.StatusCode == http.StatusGone:
		return fail("o vídeo expirou no gateway", false, 0)
	case response.StatusCode == http.StatusTooManyRequests:
		return fail(c.gatewayVideoError(response).Error(), true, videoRetryPause(response.Header))
	case response.StatusCode >= 500:
		return fail(c.gatewayVideoError(response).Error(), true, videoStatusRetryPause)
	case response.StatusCode < 200 || response.StatusCode >= 300:
		return fail(c.gatewayVideoError(response).Error(), false, 0)
	}
	probe := make([]byte, videoSniffLen)
	n, _ := io.ReadFull(response.Body, probe)
	probe = probe[:n]
	if !isMP4(probe) {
		return fail("o gateway devolveu um arquivo que não é MP4", false, 0)
	}
	var written int64
	if wn, err := w.Write(probe); err != nil {
		return int64(wn), &videoDownloadError{reason: fmt.Sprintf("falha ao salvar (%v)", err)}
	} else {
		written += int64(wn)
	}
	copied, err := io.CopyN(w, response.Body, maxVideoBytes+1-written)
	written += copied
	if err == nil {
		return written, &videoDownloadError{reason: "o vídeo passou de 1 GB, cancelado"}
	}
	if err != io.EOF {
		// Retryable in principle (network), but DownloadVideo only repeats
		// attempts that wrote nothing, so a partial file never grows garbage.
		return written, &videoDownloadError{reason: fmt.Sprintf("leitura interrompida (%v)", unwrapURLError(err)), retryable: true, wait: videoStatusRetryPause}
	}
	return written, nil
}

// isMP4 checks the ftyp box at bytes 4..8: size (4 bytes) then "ftyp".
func isMP4(prefix []byte) bool {
	return len(prefix) >= 8 && string(prefix[4:8]) == "ftyp"
}

// CancelVideo deletes a job (DELETE /v1/videos/{id}). A missing job (404) or
// an expired one (410) is already gone, not an error; anything else is
// translated like any gateway failure.
func (c *Client) CancelVideo(ctx context.Context, id string) error {
	if err := checkVideoJobID(id); err != nil {
		return err
	}
	if c.account == nil {
		return fmt.Errorf("cancelamento de vídeo indisponível: sem conta do QG")
	}
	endpoint := strings.TrimRight(c.account.BaseURL, "/") + "/videos/" + id
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("cancelamento de vídeo: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	setGatewayAuth(request, c.account.APIKey)
	response, err := c.gateway.Do(request)
	if err != nil {
		return fmt.Errorf("cancelamento de vídeo sem resposta (%v)", redactTransportError(err))
	}
	defer func() { _ = response.Body.Close() }()
	io.Copy(io.Discard, io.LimitReader(response.Body, errorBodyLimit))
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		return nil
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return nil
	default:
		return c.gatewayVideoError(response)
	}
}

// checkVideoJobID keeps job ids from becoming path injections: the gateway
// mints opaque tokens, so anything else never reaches the network.
func checkVideoJobID(id string) error {
	if len(id) == 0 || len(id) > maxVideoJobIDLength {
		return fmt.Errorf("id de job de vídeo inválido")
	}
	for _, r := range id {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return fmt.Errorf("id de job de vídeo inválido")
	}
	return nil
}

// setGatewayAuth signs a gateway request the qgaccount way: Bearer plus
// x-api-key, never in the URL. Content headers stay with each call: GET and
// DELETE carry no body, so they must not send Content-Type.
func setGatewayAuth(request *http.Request, apiKey string) {
	request.Header.Set("Authorization", "Bearer "+apiKey)
	// The gateway accepts either header; send both like qgaccount does.
	request.Header.Set("x-api-key", apiKey)
}

// chargedVideoError wraps any post-completion video failure: the job already
// completed, so the video was billed. The motive is already redacted, with no
// signed URL.
func chargedVideoError(err error) error {
	return fmt.Errorf("o vídeo foi gerado e cobrado, mas não chegou: %s", err)
}

// EstimateVideo quotes seconds at the per-second price of a resolution, in
// both currencies, against the paid ("default") wallet: video models take
// accepts_bonus=false, so bonus never counts. A bad resolution or duration,
// a missing price, an unreadable balance, or a short balance is a Portuguese
// error — never a job.
func EstimateVideo(model qgaccount.ModelInfo, resolution string, seconds int, balance qgaccount.Balance) (Estimate, error) {
	if seconds <= 0 {
		return Estimate{}, fmt.Errorf("duração inválida: informe os segundos do vídeo (ex.: 6)")
	}
	resolution = strings.TrimSpace(resolution)
	if resolution == "" {
		return Estimate{}, fmt.Errorf("resolução inválida: informe a resolução do vídeo (ex.: 768p)")
	}
	usdPerSecond, ok := videoPrice(model.VideoPricing, resolution)
	if !ok {
		return Estimate{}, fmt.Errorf("o modelo %s não tem preço publicado para vídeo em %s. Sem preço, o qg não gera", modelLabel(model), resolution)
	}
	brlPerSecond, ok := videoPrice(model.VideoPricingBRL, resolution)
	if !ok {
		return Estimate{}, fmt.Errorf("o modelo %s não tem preço em reais para vídeo em %s. Sem preço, o qg não gera", modelLabel(model), resolution)
	}
	priceUSD, ok := multiplyPrice(usdPerSecond, seconds)
	if !ok {
		return Estimate{}, fmt.Errorf("o catálogo trouxe um preço inválido para %s. Tente de novo", modelLabel(model))
	}
	priceBRL, ok := multiplyPrice(brlPerSecond, seconds)
	if !ok {
		return Estimate{}, fmt.Errorf("o catálogo trouxe um preço inválido para %s. Tente de novo", modelLabel(model))
	}
	after, ok := subtractDecimals(strings.TrimSpace(balance.Default), strings.TrimSpace(priceBRL))
	if !ok {
		return Estimate{}, fmt.Errorf("não foi possível ler o saldo pago. Tente de novo")
	}
	if strings.HasPrefix(after, "-") {
		return Estimate{}, fmt.Errorf("saldo recarregado insuficiente para gerar o vídeo; bônus não vale para imagem e vídeo. Recarregue o saldo e tente de novo")
	}
	return Estimate{
		ModelID:      model.ID,
		DisplayName:  modelLabel(model),
		Resolution:   resolution,
		Seconds:      seconds,
		PriceUSD:     strings.TrimSpace(priceUSD),
		PriceBRL:     strings.TrimSpace(priceBRL),
		PaidAfterBRL: after,
	}, nil
}

// videoPrice finds the raw per-second price for a resolution. Comparison
// ignores case and surrounding spaces; empty rows never match.
func videoPrice(rows []qgaccount.VideoPriceEntry, resolution string) (string, bool) {
	for _, row := range rows {
		if !strings.EqualFold(strings.TrimSpace(row.Resolution), resolution) {
			continue
		}
		if _, ok := parsePrice(row.PricePerSecond); !ok {
			continue
		}
		return strings.TrimSpace(row.PricePerSecond), true
	}
	return "", false
}

// gatewayVideoError maps a non-2xx video answer to Portuguese, reusing the
// shared media mapping with video nouns.
func (c *Client) gatewayVideoError(response *http.Response) error {
	return gatewayMediaError(response, videoNouns)
}

// videoNouns renders the shared gateway messages for video endpoints.
var videoNouns = mediaNouns{singular: "vídeo", plural: "vídeos", generate: "gerar o vídeo"}
