package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxConnectAttempts = 5

var connectBackoffFor = func(attempt int) time.Duration {
	return time.Duration(1<<uint(attempt-1)) * time.Second
}

type MCPHTTPStatusError struct {
	Server     string
	Transport  ServerType
	Status     int
	Detail     string
	RetryAfter string
}

func (err *MCPHTTPStatusError) Error() string {
	if strings.TrimSpace(err.Detail) == "" {
		return fmt.Sprintf("MCP %s server %s returned HTTP %d", err.Transport, err.Server, err.Status)
	}
	return fmt.Sprintf("MCP %s server %s returned HTTP %d: %s", err.Transport, err.Server, err.Status, err.Detail)
}

func isTransientConnectError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	var timeout *ToolTimeoutError
	if errors.As(err, &timeout) {
		return false
	}
	var budget *connectBudgetError
	if errors.As(err, &budget) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var status *MCPHTTPStatusError
	if errors.As(err, &status) {
		return status.Status == 408 || status.Status == 425 || status.Status == 429 || status.Status >= 500
	}
	var rpcErr *MCPRequestError
	if errors.As(err, &rpcErr) {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) {
			return false
		}
		if urlErr.Timeout() {
			return true
		}
		if isRefusedDialErrno(urlErr.Err) || isResetErrno(urlErr.Err) || isClosedPipeErrno(urlErr.Err) {
			return true
		}
		message := strings.ToLower(urlErr.Err.Error())
		for _, token := range []string{"connection refused", "connection reset", "broken pipe", "unexpected eof", "eof"} {
			if strings.Contains(message, token) {
				return true
			}
		}
		return false
	}
	if isRefusedDialErrno(err) || isResetErrno(err) || isClosedPipeErrno(err) {
		return true
	}
	message := strings.ToLower(err.Error())
	for _, token := range []string{"connection refused", "connection reset", "broken pipe", "unexpected eof"} {
		if strings.Contains(message, token) {
			return true
		}
	}
	return false
}

func isConnectBudgetError(err error) bool {
	var budget *connectBudgetError
	return errors.As(err, &budget)
}

func connectWithRetry(ctx context.Context, factory func(context.Context, Server) (ToolClient, error), server Server, timeout time.Duration) (ToolClient, []RemoteTool, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	var err error
	for attempt := 1; ; attempt++ {
		var client ToolClient
		var remote []RemoteTool
		client, remote, err = connectAndList(ctx, factory, server)
		if err == nil {
			return client, remote, nil
		}
		if server.Type != ServerTypeHTTP && server.Type != ServerTypeSSE {
			return nil, nil, err
		}
		if attempt >= maxConnectAttempts || !isTransientConnectError(ctx, err) {
			return nil, nil, err
		}
		backoff := connectBackoffFor(attempt)
		if !deadline.IsZero() && time.Now().Add(backoff).After(deadline) {
			return nil, nil, err
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil, err
		case <-timer.C:
		}
	}
}

func sleepForReconnect(ctx context.Context, attempt int) bool {
	timer := time.NewTimer(connectBackoffFor(attempt))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func retryAfterDelay(raw string, now time.Time) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs < 0 {
			secs = 0
		}
		return time.Duration(secs) * time.Second, true
	}
	if date, err := time.Parse(time.RFC1123, raw); err == nil {
		delay := date.Sub(now)
		if delay < 0 {
			delay = 0
		}
		return delay, true
	}
	return 0, false
}

func sleepForStatusRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type MCPRequestError struct {
	Method  string
	Code    int
	Message string
}

func (err *MCPRequestError) Error() string {
	return fmt.Sprintf("MCP %s failed: %s", err.Method, err.Message)
}

var errMCPNotDelivered = errors.New("MCP request was not delivered")

type notDeliveredError struct {
	err error
}

func (err *notDeliveredError) Error() string { return err.err.Error() }
func (err *notDeliveredError) Unwrap() error { return err.err }
func (err *notDeliveredError) Is(target error) bool {
	return target == errMCPNotDelivered
}

func markNotDelivered(err error) error {
	if err == nil {
		return nil
	}
	return &notDeliveredError{err: err}
}

func isDialPhaseError(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	if isRefusedDialErrno(err) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "connection refused") ||
		strings.Contains(message, "no such host")
}

func redialable(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	var timeout *ToolTimeoutError
	if errors.As(err, &timeout) {
		return false
	}
	var budget *connectBudgetError
	if errors.As(err, &budget) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, errMCPStreamClosed) {
		return true
	}
	return isDeadTransportError(err)
}

func isDeadTransportError(err error) bool {
	var rpcErr *MCPRequestError
	if errors.As(err, &rpcErr) {
		return false
	}
	if errors.Is(err, errMCPClientClosed) {
		return true
	}
	var status *MCPHTTPStatusError
	if errors.As(err, &status) {
		return status.Status == 408 || status.Status == 425 || status.Status == 429 || status.Status >= 500
	}
	if isRefusedDialErrno(err) || isResetErrno(err) || isClosedPipeErrno(err) {
		return true
	}
	message := strings.ToLower(err.Error())
	for _, token := range []string{"eof", "broken pipe", "connection refused", "connection reset", "connection closed", "use of closed"} {
		if strings.Contains(message, token) {
			return true
		}
	}
	return false
}
