package tui

import (
	"strings"
	"testing"
)

func TestCompactNowAccepted(t *testing.T) {
	m := model{}

	_, nowText, _, _ := m.handleCompactCommand("now")
	if strings.Contains(nowText, "uso:") {
		t.Fatalf("/compact now must be accepted as a trigger, got usage error: %q", nowText)
	}

	_, statusText, _, _ := m.handleCompactCommand("status")
	if strings.Contains(statusText, "uso:") {
		t.Fatalf("/compact status must not error, got: %q", statusText)
	}

	_, bogusText, _, _ := m.handleCompactCommand("frobnicate")
	if !strings.Contains(bogusText, "uso:") {
		t.Fatalf("/compact frobnicate must report usage, got: %q", bogusText)
	}
}
