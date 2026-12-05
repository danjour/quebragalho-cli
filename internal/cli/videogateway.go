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

type mediagenVideoGateway struct {
	client *mediagen.Client
}

var _ mediajobs.Gateway = (*mediagenVideoGateway)(nil)

func newMediagenVideoGateway(account *qgaccount.Client) *mediagenVideoGateway {
	return &mediagenVideoGateway{client: mediagen.NewClient(account)}
}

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

func (g *mediagenVideoGateway) DownloadVideo(ctx context.Context, id string, w io.Writer) (int64, error) {
	return g.client.DownloadVideo(ctx, id, w)
}

func (g *mediagenVideoGateway) CancelVideo(ctx context.Context, id string) error {
	return g.client.CancelVideo(ctx, id)
}
