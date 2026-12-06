//go:build race

package tui

import "testing"

func skipSingleGoroutineLayoutTestUnderRace(t *testing.T) {
	t.Helper()
	t.Skip("single-goroutine layout rendering test; run without -race (covered on macOS and Windows)")
}
