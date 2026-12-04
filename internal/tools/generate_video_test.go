package tools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

// fakeVideoGateway serves the QG endpoints behind a video generation:
// catalog, balance, creations. Counters prove what the tool did and did
// not touch on the network.
type fakeVideoGateway struct {
	modelsHits      *int32
	generationsHits *int32
	cancelsHits     *int32
	balance         string
	catalog         string
	failCreate      int
	failCancel      int
}

func (fake *fakeVideoGateway) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(fake.modelsHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fake.catalog))
	})
	mux.HandleFunc("/balance", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fake.balance))
	})
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(fake.generationsHits, 1)
		w.Header().Set("Content-Type", "application/json")
		if fake.failCreate != 0 {
			w.WriteHeader(fake.failCreate)
			_, _ = w.Write([]byte(`{"error":{"code":"upstream_unavailable","message":"upstream outcome is uncertain"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"op-test-1","status":"queued","progress":0,"seconds":"6","resolution":"768p"}`))
	})
	mux.HandleFunc("/videos/", func(w http.ResponseWriter, r *http.Request) {
		if fake.cancelsHits != nil {
			atomic.AddInt32(fake.cancelsHits, 1)
		}
		w.Header().Set("Content-Type", "application/json")
		if fake.failCancel != 0 {
			w.WriteHeader(fake.failCancel)
			_, _ = w.Write([]byte(`{"error":{"code":"upstream_unavailable","message":"cancel failed"}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	return mux
}

const fakeVideoCatalog = `{"data":[{
	"id": "minimax-h3",
	"owned_by": "qg",
	"display_name": "Minimax H3",
	"type": "video",
	"video_pricing": [{"resolution": "768p", "price_per_second": "0.10"}, {"resolution": "1080p", "price_per_second": "0.20"}],
	"video_pricing_brl": [{"resolution": "768p", "price_per_second": "0.55"}, {"resolution": "1080p", "price_per_second": "1.20"}]
},{
	"id": "seedance-2.5",
	"owned_by": "qg",
	"display_name": "Seedance 2.5",
	"type": "video",
	"video_pricing": [{"resolution": "720p", "price_per_second": "0.08"}],
	"video_pricing_brl": [{"resolution": "720p", "price_per_second": "0.44"}]
}]}`

const fakeVideoBalance = `{"currency":"BRL","available":"10.00","default":"5.00","bonus":"0"}`
const fakeVideoShortBalance = `{"currency":"BRL","available":"0.10","default":"0.10","bonus":"0"}`

type fakeVideoTracker struct {
	calls int
	last  trackedVideoCall
	err   error
}

type trackedVideoCall struct {
	id, model, display, prompt, resolution, cost string
	seconds                                      int
}

func (t *fakeVideoTracker) TrackVideo(jobID, model, display, prompt string, seconds int, resolution, costBRL string) error {
	t.calls++
	t.last = trackedVideoCall{id: jobID, model: model, display: display, prompt: prompt, seconds: seconds, resolution: resolution, cost: costBRL}
	return t.err
}

func newFakeVideoTool(t *testing.T, catalog, balance string, tracker *fakeVideoTracker, workspace string) (*GenerateVideoTool, *int32, *int32) {
	t.Helper()
	var modelsHits, generationsHits int32
	gateway := &fakeVideoGateway{modelsHits: &modelsHits, generationsHits: &generationsHits, balance: balance, catalog: catalog}
	server := httptest.NewServer(gateway.handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	if tracker == nil {
		tracker = &fakeVideoTracker{}
	}
	return NewGenerateVideoTool(account, workspace, tracker), &modelsHits, &generationsHits
}

func newFakeVideoToolWithFail(t *testing.T, catalog, balance string, tracker *fakeVideoTracker, workspace string, failCreate int) (*GenerateVideoTool, *int32, *int32) {
	t.Helper()
	var modelsHits, generationsHits int32
	gateway := &fakeVideoGateway{modelsHits: &modelsHits, generationsHits: &generationsHits, balance: balance, catalog: catalog, failCreate: failCreate}
	server := httptest.NewServer(gateway.handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	if tracker == nil {
		tracker = &fakeVideoTracker{}
	}
	return NewGenerateVideoTool(account, workspace, tracker), &modelsHits, &generationsHits
}

func TestVideoApprovalReason(t *testing.T) {
	tool, _, _ := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	reason, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	for _, want := range []string{"minimax-h3", "6", "768p", "R$", "saldo"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("Reason = %q, want modelo, duração, resolução, preço e saldo", reason)
		}
	}
}

func TestVideoApprovalRejectsUnknownModel(t *testing.T) {
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	_, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "modelo-que-nao-existe", "prompt": "x", "seconds": float64(6),
	})
	if err == nil || !strings.Contains(err.Error(), "não é um modelo de vídeo") {
		t.Fatalf("err = %v, want recusa em português sem gerar", err)
	}
	if n := atomic.LoadInt32(generations); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
}

func TestVideoApprovalRejectsShortBalance(t *testing.T) {
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoShortBalance, nil, t.TempDir())
	_, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "x", "seconds": float64(6),
	})
	if err == nil || !strings.Contains(err.Error(), "saldo recarregado insuficiente") {
		t.Fatalf("err = %v, want recusa de saldo em português", err)
	}
	if n := atomic.LoadInt32(generations); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
}

func TestVideoApprovalRequiresTracker(t *testing.T) {
	tool, modelsHits, generationsHits := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	tool.tracker = nil
	_, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "x", "seconds": float64(6),
	})
	if err == nil || !strings.Contains(err.Error(), "acompanhar o progresso") {
		t.Fatalf("err = %v, want recusa sem tracker, sem rede", err)
	}
	if n := atomic.LoadInt32(modelsHits); n != 0 {
		t.Fatalf("catálogo consultado %d vezes, want 0", n)
	}
	if n := atomic.LoadInt32(generationsHits); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
}

func TestVideoRunRegistersAndReturns(t *testing.T) {
	tracker := &fakeVideoTracker{}
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, tracker, t.TempDir())
	if _, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol ao entardecer", "seconds": float64(6),
	}); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol ao entardecer", "seconds": float64(6),
	})
	if result.Status != StatusOK {
		t.Fatalf("Run = (%v, %q), want ok", result.Status, result.Output)
	}
	if n := atomic.LoadInt32(generations); n != 1 {
		t.Fatalf("geração chamada %d vezes, want exatamente 1", n)
	}
	if tracker.calls != 1 {
		t.Fatalf("TrackVideo chamado %d vezes, want 1", tracker.calls)
	}
	got := tracker.last
	if got.id == "" || got.model != "minimax-h3" || got.seconds != 6 || got.resolution != "768p" || got.cost == "" {
		t.Fatalf("TrackVideo = %+v, want job, modelo, duração, resolução e custo", got)
	}
	if result.Meta[MediaModelMetaKey] == "" || result.Meta[MediaCostBRLMetaKey] == "" {
		t.Fatalf("Meta = %#v, want modelo e custo", result.Meta)
	}
	if !strings.Contains(result.Output, "Do not call generate_video again") {
		t.Fatalf("Output = %q, want aviso de não repetir", result.Output)
	}
}

func TestVideoRunGatewayErrorDoesNotRetry(t *testing.T) {
	tool, _, generations := newFakeVideoToolWithFail(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir(), http.StatusServiceUnavailable)
	if _, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	}); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if result.Status != StatusError {
		t.Fatalf("Run = (%v, %q), want erro", result.Status, result.Output)
	}
	if !strings.Contains(result.Output, "Do not retry") {
		t.Fatalf("Output = %q, want instrução de não repetir", result.Output)
	}
	if strings.Contains(result.Output, "usuário Do not retry") {
		t.Fatalf("Output = %q, want frases separadas por pontuação", result.Output)
	}
	if n := atomic.LoadInt32(generations); n != 1 {
		t.Fatalf("geração chamada %d vezes, want exatamente 1 (sem retry)", n)
	}
}

func TestVideoRejectsInvalidSeconds(t *testing.T) {
	for _, seconds := range []any{float64(0), float64(-3), float64(2.5), "seis", "", nil} {
		tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
		result := tool.Run(context.Background(), map[string]any{
			"model": "minimax-h3", "prompt": "um farol", "seconds": seconds,
		})
		if result.Status != StatusError || !strings.Contains(result.Output, "duração inválida") {
			t.Fatalf("seconds=%#v: Run = (%v, %q), want recusa de duração", seconds, result.Status, result.Output)
		}
		if n := atomic.LoadInt32(generations); n != 0 {
			t.Fatalf("seconds=%#v: geração chamada %d vezes, want 0", seconds, n)
		}
	}
}

func TestVideoRejectsBadAspectRatio(t *testing.T) {
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6), "aspect_ratio": "4:3",
	})
	if result.Status != StatusError || !strings.Contains(result.Output, "proporção inválida") {
		t.Fatalf("Run = (%v, %q), want recusa de proporção", result.Status, result.Output)
	}
	if n := atomic.LoadInt32(generations); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
}

func TestVideoRejectsResolutionWithoutPrice(t *testing.T) {
	tool, _, _ := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	_, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6), "resolution": "4K",
	})
	if err == nil || !strings.Contains(err.Error(), "Sem preço") {
		t.Fatalf("err = %v, want recusa de resolução sem preço", err)
	}
}

func TestVideoExplicitResolutionWins(t *testing.T) {
	tracker := &fakeVideoTracker{}
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, tracker, t.TempDir())
	if _, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(2), "resolution": "1080p",
	}); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(2), "resolution": "1080p",
	})
	if result.Status != StatusOK {
		t.Fatalf("Run = (%v, %q), want ok", result.Status, result.Output)
	}
	if n := atomic.LoadInt32(generations); n != 1 {
		t.Fatalf("geração chamada %d vezes, want exatamente 1", n)
	}
	if tracker.last.resolution != "1080p" {
		t.Fatalf("resolução = %q, want a explícita (não a padrão)", tracker.last.resolution)
	}
}

func TestVideoRequiresTracker(t *testing.T) {
	tool, modelsHits, generationsHits := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, nil, t.TempDir())
	tool.tracker = nil
	_, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if err == nil || !strings.Contains(err.Error(), "acompanhar o progresso") {
		t.Fatalf("err = %v, want recusa sem tracker e sem rede", err)
	}
	if n := atomic.LoadInt32(modelsHits); n != 0 {
		t.Fatalf("catálogo consultado %d vezes, want 0", n)
	}
	if n := atomic.LoadInt32(generationsHits); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
}

// TestVideoTrackFailureCancelsJob: TrackVideo falhou depois do CreateVideo,
// então a ferramenta devolve a reserva (DELETE) em vez de deixar o job
// órfão sendo cobrado: exatamente 1 POST e 1 DELETE, recusa em português
// com o job id e a reserva devolvida.
func TestVideoTrackFailureCancelsJob(t *testing.T) {
	var modelsHits, generationsHits, cancelsHits int32
	server := httptest.NewServer((&fakeVideoGateway{
		modelsHits: &modelsHits, generationsHits: &generationsHits, cancelsHits: &cancelsHits,
		balance: fakeVideoBalance, catalog: fakeVideoCatalog,
	}).handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	tool := NewGenerateVideoTool(account, t.TempDir(), &fakeVideoTracker{err: errors.New("tracker encerrado")})
	if _, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	}); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if result.Status != StatusError {
		t.Fatalf("Run = (%v, %q), want recusa após falha do tracker", result.Status, result.Output)
	}
	for _, want := range []string{"op-test-1", "reserva foi devolvida", "Do not retry"} {
		if !strings.Contains(result.Output, want) {
			t.Fatalf("Output = %q, want job id, reserva devolvida e sem retentativa", result.Output)
		}
	}
	if n := atomic.LoadInt32(&generationsHits); n != 1 {
		t.Fatalf("geração chamada %d vezes, want exatamente 1 POST", n)
	}
	if n := atomic.LoadInt32(&cancelsHits); n != 1 {
		t.Fatalf("cancelamento chamado %d vezes, want exatamente 1 DELETE", n)
	}
}

// TestVideoTrackFailureCancelFailsToo: nem o tracker nem o cancelamento
// funcionaram — a mensagem avisa que o vídeo pode ser cobrado, com o job
// id para conferência no gateway. Também 1 POST + 1 DELETE, sem retentativa.
func TestVideoTrackFailureCancelFailsToo(t *testing.T) {
	var modelsHits, generationsHits, cancelsHits int32
	server := httptest.NewServer((&fakeVideoGateway{
		modelsHits: &modelsHits, generationsHits: &generationsHits, cancelsHits: &cancelsHits,
		balance: fakeVideoBalance, catalog: fakeVideoCatalog, failCancel: http.StatusBadGateway,
	}).handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	tool := NewGenerateVideoTool(account, t.TempDir(), &fakeVideoTracker{err: errors.New("tracker encerrado")})
	if _, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	}); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	result := tool.Run(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if result.Status != StatusError {
		t.Fatalf("Run = (%v, %q), want recusa após falha dupla", result.Status, result.Output)
	}
	for _, want := range []string{"op-test-1", "pode ser cobrado", "Do not retry"} {
		if !strings.Contains(result.Output, want) {
			t.Fatalf("Output = %q, want job id, aviso de cobrança e sem retentativa", result.Output)
		}
	}
	if n := atomic.LoadInt32(&generationsHits); n != 1 {
		t.Fatalf("geração chamada %d vezes, want exatamente 1 POST", n)
	}
	if n := atomic.LoadInt32(&cancelsHits); n != 1 {
		t.Fatalf("cancelamento chamado %d vezes, want exatamente 1 DELETE", n)
	}
}

// TestVideoRefusesWhenPriceRisesAfterApproval pins the approved==executed
// rule: the catalog raises the per-second price between SpendingApprovalReason
// and Run, so the run must refuse before CreateVideo — zero POST, in
// Portuguese, asking for a fresh approval.
func TestVideoRefusesWhenPriceRisesAfterApproval(t *testing.T) {
	catalogLow := strings.Replace(fakeVideoCatalog, `"price_per_second": "0.55"`, `"price_per_second": "0.10"`, 1)
	var modelsHits, generationsHits int32
	gateway := &fakeVideoGateway{modelsHits: &modelsHits, generationsHits: &generationsHits, balance: fakeVideoBalance, catalog: catalogLow}
	server := httptest.NewServer(gateway.handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	tool := NewGenerateVideoTool(account, t.TempDir(), &fakeVideoTracker{})
	args := map[string]any{"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6)}
	if _, err := tool.SpendingApprovalReason(context.Background(), args); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	gateway.catalog = fakeVideoCatalog
	result := tool.Run(context.Background(), args)
	if result.Status != StatusError {
		t.Fatalf("Run = (%v, %q), want recusa após alta de preço", result.Status, result.Output)
	}
	if !strings.Contains(result.Output, "o preço mudou desde a aprovação; peça de novo") {
		t.Fatalf("Output = %q, want recusa de preço em português", result.Output)
	}
	if strings.Contains(result.Output, "Do not retry") {
		t.Fatalf("Output = %q, want erro simples: nada foi criado nem gasto", result.Output)
	}
	if n := atomic.LoadInt32(&generationsHits); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0 POST", n)
	}
}

// TestVideoRunsWhenPriceDropsAfterApproval: a cheaper recalculation still
// honors the approval (the user pays less, never more).
func TestVideoRunsWhenPriceDropsAfterApproval(t *testing.T) {
	var modelsHits, generationsHits int32
	gateway := &fakeVideoGateway{modelsHits: &modelsHits, generationsHits: &generationsHits, balance: fakeVideoBalance, catalog: fakeVideoCatalog}
	server := httptest.NewServer(gateway.handler())
	t.Cleanup(server.Close)
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	tracker := &fakeVideoTracker{}
	tool := NewGenerateVideoTool(account, t.TempDir(), tracker)
	args := map[string]any{"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6)}
	if _, err := tool.SpendingApprovalReason(context.Background(), args); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	catalogLow := strings.Replace(fakeVideoCatalog, `"price_per_second": "0.55"`, `"price_per_second": "0.10"`, 1)
	gateway.catalog = catalogLow
	result := tool.Run(context.Background(), args)
	if result.Status != StatusOK {
		t.Fatalf("Run = (%v, %q), want ok com preço menor", result.Status, result.Output)
	}
	if n := atomic.LoadInt32(&generationsHits); n != 1 {
		t.Fatalf("geração chamada %d vezes, want 1 POST", n)
	}
	if tracker.calls != 1 {
		t.Fatalf("TrackVideo chamado %d vezes, want 1", tracker.calls)
	}
}

// TestVideoQuoteIsSingleUse: one approval releases exactly one run; a
// second Run with the same arguments refuses without a fresh approval and
// creates nothing.
func TestVideoQuoteIsSingleUse(t *testing.T) {
	tracker := &fakeVideoTracker{}
	tool, _, generations := newFakeVideoTool(t, fakeVideoCatalog, fakeVideoBalance, tracker, t.TempDir())
	args := map[string]any{"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6)}
	if _, err := tool.SpendingApprovalReason(context.Background(), args); err != nil {
		t.Fatalf("SpendingApprovalReason: %v", err)
	}
	if result := tool.Run(context.Background(), args); result.Status != StatusOK {
		t.Fatalf("primeiro Run = (%v, %q), want ok", result.Status, result.Output)
	}
	second := tool.Run(context.Background(), args)
	if second.Status != StatusError {
		t.Fatalf("segundo Run = (%v, %q), want recusa sem nova aprovação", second.Status, second.Output)
	}
	if !strings.Contains(second.Output, "o preço mudou desde a aprovação; peça de novo") {
		t.Fatalf("Output = %q, want recusa de preço em português", second.Output)
	}
	if n := atomic.LoadInt32(generations); n != 1 {
		t.Fatalf("geração chamada %d vezes, want 1 POST total", n)
	}
}

// TestJoinNoRetrySeparator pins the sentence boundary between a gateway
// error and the no-retry instruction: ". " after a bare message, a single
// space when the message already ends with punctuation — never glued.
func TestJoinNoRetrySeparator(t *testing.T) {
	cases := []struct {
		name string
		msg  string
		want string
	}{
		{"ponto final pede só espaço", "falhou.", "falhou. Do not retry this generation without asking the user first."},
		{"exclamação pede só espaço", "falhou!", "falhou! Do not retry this generation without asking the user first."},
		{"interrogação pede só espaço", "falhou?", "falhou? Do not retry this generation without asking the user first."},
		{"reticências pedem só espaço", "falhou…", "falhou… Do not retry this generation without asking the user first."},
		{"sem pontuação ganha ponto", "falhou", "falhou. Do not retry this generation without asking the user first."},
		{"espaço final é aparado", "falhou.  ", "falhou. Do not retry this generation without asking the user first."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := joinNoRetry(tc.msg); got != tc.want {
				t.Fatalf("joinNoRetry(%q) = %q, want %q", tc.msg, got, tc.want)
			}
		})
	}
}
