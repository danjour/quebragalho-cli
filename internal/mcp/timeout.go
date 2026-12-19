package mcp

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

const defaultToolTimeout = 60 * time.Second

type ToolTimeoutError struct {
	Server  string
	Tool    string
	Timeout time.Duration
}

func (err *ToolTimeoutError) Error() string {
	return i18n.T(i18n.FinalMCPToolTimeout, err.Tool, err.Server, formatTimeoutDuration(err.Timeout))
}

func formatTimeoutDuration(duration time.Duration) string {
	if duration%time.Second == 0 {
		return fmt.Sprintf("%ds", duration/time.Second)
	}
	return duration.Round(time.Millisecond).String()
}

const maxMCPTimeoutMillis = 3600000

func clampMCPTimeoutMillis(millis int) int {
	if millis <= 0 {
		return 0
	}
	if millis > maxMCPTimeoutMillis {
		return maxMCPTimeoutMillis
	}
	return millis
}

func toolTimeoutFor(server Server) time.Duration {
	if server.Timeout > 0 {
		return time.Duration(clampMCPTimeoutMillis(server.Timeout)) * time.Millisecond
	}
	if env := toolTimeoutFromEnv("MCP_TOOL_TIMEOUT"); env > 0 {
		return env
	}
	return defaultToolTimeout
}

func toolTimeoutFromEnv(key string) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	millis, err := strconv.Atoi(raw)
	if err != nil || millis <= 0 {
		return 0
	}
	return time.Duration(clampMCPTimeoutMillis(millis)) * time.Millisecond
}

func withToolTimeout(parent context.Context, server Server) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, toolTimeoutFor(server))
}

func mapTimeoutError(parent, bounded context.Context, server Server, tool string, err error) error {
	if err == nil {
		return nil
	}
	if bounded.Err() == context.DeadlineExceeded && parent.Err() == nil {
		return &ToolTimeoutError{Server: server.Name, Tool: tool, Timeout: toolTimeoutFor(server)}
	}
	return err
}

func connectTimeout() time.Duration {
	if env := toolTimeoutFromEnv("MCP_TIMEOUT"); env > 0 {
		return env
	}
	return defaultConnectTimeout
}

func initializeTimeoutValue() time.Duration {
	if env := toolTimeoutFromEnv("MCP_TIMEOUT"); env > 0 {
		return env
	}
	return initializeTimeout
}
