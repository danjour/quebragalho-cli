//go:build windows

package tui

import (
	tea "charm.land/bubbletea/v2"
)

func sighupShouldWatch() bool {
	return false
}

func watchStatuslineHangup(_ *tea.Program, _ <-chan struct{}) {}
