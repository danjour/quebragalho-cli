package cli

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/quebragalho-dev/quebragalho-cli/internal/mediagen"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediajobs"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

// mediagenVideoGateway adapts *mediagen.Client to the video tracker's Gateway
// shape (status/progress polling, binary-safe download, cancellation). The
// method set must keep matching mediajobs.Gateway exactly — the compile-time
// assertion below breaks the build otherwise. Definitive gateway answers
// stay definitive through the adapter: 404/4xx surface as PermanentError
// (the tracker ends the job at once) and expiry surfaces as status expired
// (the tracker downloads nothing and reports the window honestly).
type mediagenVideoGateway struct {
	client *mediagen.Client
}

var _ mediajobs.Gateway = (*mediagenVideoGateway)(nil)

// newMediagenVideoGateway wraps an account client for video job tracking.
// A nil account still yields an adapter; its calls fail closed inside the
// media client instead of touching the gateway.
func newMediagenVideoGateway(account *qgaccount.Client) *mediagenVideoGateway {
	return &mediagenVideoGateway{client: mediagen.NewClient(account)}
}

// VideoStatus polls one job, returning its status and progress. Definitive
// gateway refusals are classified without matching message text:
//   - 410 (expired: the reservation already settled itself) comes back as
//     status "expired" with a nil error, so the tracker ends the job with
//     the expired message and never DELETEs;
//   - 404 and the other definitive 4xx (400, 401, 403, ...) wrap in
//     *mediajobs.PermanentError, so the tracker stops at once instead of
//     polling five minutes toward a false "may still be charged";
//   - network failures, 5xx and 429 pass through untouched as transient
//     errors the tracker keeps polling through.
func (g *mediagenVideoGateway) VideoStatus(ctx context.Context, id string) (string, int, error) {
	job, err := g.client.VideoStatus(ctx, id)
	if err != nil {
		var statusErr *mediagen.GatewayStatusError
		if errors.As(err, &statusErr) {
			switch {
			case statusErr.StatusCode == http.StatusGone:
				return "expired", 0, nil
			case statusErr.StatusCode == http.StatusNotFound ||
				(statusErr.StatusCode >= 400 && statusErr.StatusCode < 500):
				return "", 0, &mediajobs.PermanentError{Err: err}
			}
		}
		return "", 0, err
	}
	return job.Status, job.Progress, nil
}

// DownloadVideo streams the finished MP4 into w.
func (g *mediagenVideoGateway) DownloadVideo(ctx context.Context, id string, w io.Writer) (int64, error) {
	return g.client.DownloadVideo(ctx, id, w)
}

// CancelVideo cancels a queued or running job, releasing its reservation.
func (g *mediagenVideoGateway) CancelVideo(ctx context.Context, id string) error {
	return g.client.CancelVideo(ctx, id)
}
