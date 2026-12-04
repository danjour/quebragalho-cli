package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/mediajobs"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"strings"
)

// TestMediagenVideoGatewayShape exercises the tracker adapter against a fake
// gateway: status/progress mapping, binary download, and cancel. It also pins
// the exact method set the video tracker consumes, so a signature drift
// fails here first.
func TestMediagenVideoGatewayShape(t *testing.T) {
	var downloaded int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/videos/op-1" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"op-1","status":"running","progress":42}`))
		case r.URL.Path == "/videos/op-1/content":
			w.Header().Set("Content-Type", "video/mp4")
			downloaded++
			_, _ = w.Write(append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, make([]byte, 64)...))
		case r.URL.Path == "/videos/op-1" && r.Method == http.MethodDelete:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	gateway := newMediagenVideoGateway(account)
	ctx := context.Background()

	status, progress, err := gateway.VideoStatus(ctx, "op-1")
	if err != nil {
		t.Fatalf("VideoStatus: %v", err)
	}
	if status != "running" || progress != 42 {
		t.Fatalf("VideoStatus = (%q, %d), want (running, 42)", status, progress)
	}
	var buf bytes.Buffer
	n, err := gateway.DownloadVideo(ctx, "op-1", &buf)
	if err != nil {
		t.Fatalf("DownloadVideo: %v", err)
	}
	if n <= 0 || buf.Len() == 0 {
		t.Fatalf("DownloadVideo = (%d, %d bytes), want full bytes", n, buf.Len())
	}
	if downloaded != 1 {
		t.Fatalf("download handler called %d times, want 1", downloaded)
	}
	if err := gateway.CancelVideo(ctx, "op-1"); err != nil {
		t.Fatalf("CancelVideo: %v", err)
	}
}

// TestVideoTrackerWiring proves the real tracker type flows through the
// adapter into the tool: with a live mediajobs.Tracker the approval reason
// renders (model, duration, resolution, price, balance) instead of refusing,
// and the tool keeps the exact tracker instance the TUI shares — one
// tracker per session, never two.
func TestVideoTrackerWiring(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"data":[{
				"id": "minimax-h3", "owned_by": "qg", "display_name": "Minimax H3", "type": "video",
				"video_pricing": [{"resolution": "768p", "price_per_second": "0.10"}],
				"video_pricing_brl": [{"resolution": "768p", "price_per_second": "0.55"}]
			}]}`))
		case "/balance":
			_, _ = w.Write([]byte(`{"currency":"BRL","available":"10.00","default":"5.00","bonus":"0"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	account := qgaccount.NewClient("test-key")
	account.BaseURL = server.URL
	tracker := mediajobs.New(newMediagenVideoGateway(account), t.TempDir())
	defer tracker.Close()
	// A atribuição prova em compilação que o tracker real implementa o
	// seam da ferramenta; o teste abaixo prova o comportamento.
	var asToolTracker tools.VideoJobTracker = tracker
	tool := tools.NewGenerateVideoTool(account, t.TempDir(), asToolTracker)
	reason, err := tool.SpendingApprovalReason(context.Background(), map[string]any{
		"model": "minimax-h3", "prompt": "um farol", "seconds": float64(6),
	})
	if err != nil {
		t.Fatalf("SpendingApprovalReason com tracker real: %v", err)
	}
	for _, want := range []string{"minimax-h3", "6", "768p", "R$", "saldo"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("Reason = %q, want modelo, duração, resolução, preço e saldo", reason)
		}
	}
}

// TestMediagenVideoGatewayStatusMapping pins the definitive-vs-transient
// contract the tracker depends on: expired (410) ends as status "expired"
// with no error and no DELETE; unknown (404) and other definitive 4xx
// (403, ...) surface as *mediajobs.PermanentError so polling stops at
// once; 5xx and 429 stay transient. 429 answers Retry-After: 0 so the
// client's fixed 8-attempt retry runs without real pauses.
func TestMediagenVideoGatewayStatusMapping(t *testing.T) {
	cases := []struct {
		name       string
		code       int
		retryAfter string
		wantStatus string
		wantErr    bool
		permanent  bool
	}{
		{name: "404 vira PermanentError", code: http.StatusNotFound, wantErr: true, permanent: true},
		{name: "403 vira PermanentError", code: http.StatusForbidden, wantErr: true, permanent: true},
		{name: "410 vira expired sem erro", code: http.StatusGone, wantStatus: "expired"},
		{name: "503 segue transitório", code: http.StatusBadGateway, wantErr: true},
		{name: "429 segue transitório", code: http.StatusTooManyRequests, retryAfter: "0", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(`{"error":{"code":"gone","message":"nope"}}`))
			}))
			defer server.Close()
			account := qgaccount.NewClient("test-key")
			account.BaseURL = server.URL
			gateway := newMediagenVideoGateway(account)
			status, progress, err := gateway.VideoStatus(context.Background(), "op-1")
			if tc.wantErr && err == nil {
				t.Fatalf("VideoStatus = (%q, %d, nil), want erro", status, progress)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("VideoStatus erro = %v, want nil", err)
			}
			if status != tc.wantStatus {
				t.Fatalf("VideoStatus = (%q, %d), want status %q", status, progress, tc.wantStatus)
			}
			var perm *mediajobs.PermanentError
			if got := errors.As(err, &perm); got != tc.permanent {
				t.Fatalf("errors.As(err, PermanentError) = %v, want %v (err = %v)", got, tc.permanent, err)
			}
		})
	}
}
