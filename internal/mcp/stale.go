package mcp

import (
	"sync"
	"time"
)

const toolsListChangedMethod = "notifications/tools/list_changed"

const catalogChangedReason = "ferramentas mudaram"

type staleNotifier interface {
	ToolsStale() <-chan struct{}
	markToolsStale()
}

type staleSignal struct {
	mu sync.Mutex
	ch chan struct{}
}

func (signal *staleSignal) ToolsStale() <-chan struct{} {
	signal.mu.Lock()
	defer signal.mu.Unlock()
	if signal.ch == nil {
		signal.ch = make(chan struct{}, 1)
	}
	return signal.ch
}

func (signal *staleSignal) markToolsStale() {
	signal.mu.Lock()
	defer signal.mu.Unlock()
	if signal.ch == nil {
		signal.ch = make(chan struct{}, 1)
	}
	select {
	case signal.ch <- struct{}{}:
	default:
	}
}

type CatalogChange struct {
	Server  string
	At      time.Time
	Added   []string
	Removed []string
	Reason  string
}
