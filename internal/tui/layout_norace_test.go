//go:build !race

package tui

import "testing"

func skipSingleGoroutineLayoutTestUnderRace(t *testing.T) {
	t.Helper()
}
