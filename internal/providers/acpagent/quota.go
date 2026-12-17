package acpagent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
)

var ErrQuotaUnsupported = errors.New("quota not supported")

func convertQuotaSnapshot(snapshot acpclient.QuotaSnapshot) providerquota.Snapshot {
	out := providerquota.Snapshot{FetchedAt: time.Now()}
	for _, p := range snapshot.Pools {
		pool := providerquota.Pool{
			ID:          strings.TrimSpace(p.PoolID),
			Label:       strings.TrimSpace(p.Label),
			Description: strings.TrimSpace(p.Description),
			URL:         strings.TrimSpace(p.URL),
			State:       strings.TrimSpace(p.State),
		}
		for _, m := range p.Meters {
			meter := providerquota.Meter{
				ID:       strings.TrimSpace(m.MeterID),
				Label:    strings.TrimSpace(m.Label),
				Unit:     strings.TrimSpace(m.Unit),
				Window:   strings.TrimSpace(m.Window),
				Status:   strings.TrimSpace(m.Status),
				Disabled: m.Disabled,
			}
			if m.UsedPercent != nil {
				v := *m.UsedPercent
				meter.UsedPercent = &v
			}
			if m.Used != nil {
				v := *m.Used
				meter.Used = &v
			}
			if m.Limit != nil {
				v := *m.Limit
				meter.Limit = &v
			}
			if m.Remaining != nil {
				v := *m.Remaining
				meter.Remaining = &v
			}
			if !m.ResetsAt.IsZero() {
				meter.ResetsAt = m.ResetsAt
			}
			pool.Meters = append(pool.Meters, meter)
		}
		out.Pools = append(out.Pools, pool)
	}
	return out
}

func closeQuotaSession(ctx context.Context, client *acpclient.Client, init acpclient.InitializeResult, session string) {
	if strings.TrimSpace(session) == "" || !init.CanCloseSessions() {
		return
	}
	closeCtx, closeCancel := context.WithTimeout(ctx, 2*time.Second)
	defer closeCancel()
	_ = client.CloseSession(closeCtx, session)
}

func QuotaFromACP(ctx context.Context, options Options) (providerquota.Snapshot, error) {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tmp, err := os.MkdirTemp("", "qg-quota-")
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	defer os.RemoveAll(tmp)
	launch := options
	launch.Cwd = tmp
	client, init, err := startClient(ctx, launch)
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	defer client.Close()
	if !init.SupportsQuota() {
		return providerquota.Snapshot{}, ErrQuotaUnsupported
	}
	session, err := client.NewSession(ctx, tmp)
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	if client.Unauthenticated() {
		closeQuotaSession(ctx, client, init, session)
		return providerquota.Snapshot{}, &LoginRequiredError{Spec: options.Spec, Methods: agentMethods(init.AuthMethods)}
	}
	snapshot, err := client.QuotaStatus(ctx)
	if err != nil {
		closeQuotaSession(ctx, client, init, session)
		var rpc *acpclient.Error
		if errors.As(err, &rpc) && rpc.Code == -32601 {
			return providerquota.Snapshot{}, ErrQuotaUnsupported
		}
		return providerquota.Snapshot{}, err
	}
	closeQuotaSession(ctx, client, init, session)
	return convertQuotaSnapshot(snapshot), nil
}

func QuotaFromCommand(ctx context.Context, options Options, usageArgs []string, format string) (providerquota.Snapshot, error) {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tmp, err := os.MkdirTemp("", "qg-quota-")
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	defer os.RemoveAll(tmp)
	path, err := options.LookPath(options.Command)
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	if !filepath.IsAbs(path) {
		return providerquota.Snapshot{}, fmt.Errorf("%s: refused a relative client path %q", options.Name, path)
	}
	env := options.Env
	if env == nil {
		env = os.Environ()
	}
	env, err = agentaccounts.Env(options.ProviderID, options.Account, env)
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	cmd := exec.CommandContext(ctx, path, usageArgs...)
	cmd.Env = ScrubEnv(env)
	cmd.Dir = tmp
	cmd.WaitDelay = 2 * time.Second
	output, err := cmd.Output()
	if err != nil {
		return providerquota.Snapshot{}, err
	}
	switch strings.TrimSpace(format) {
	case "antigravity-json":
		return providerquota.ParseAntigravityJSON(output)
	default:
		return providerquota.Snapshot{}, fmt.Errorf("unknown usage format %q", format)
	}
}
