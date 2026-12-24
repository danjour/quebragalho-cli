package tui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

const streamCoalesceInterval = 33 * time.Millisecond

type coalesceKind uint8

const (
	coalesceText coalesceKind = iota
	coalesceReasoning
	coalesceToolDelta
)

type textCoalescer struct {
	forward   func(tea.Msg) // downstream sink (external sink + program.Send)
	afterFunc func(fn func()) coalesceTimer

	mu     sync.Mutex
	kind   coalesceKind
	buf    []byte
	runID  int
	toolID string
	timer  coalesceTimer
}

type coalesceTimer interface {
	Stop() bool
}

func newTextCoalescer(forward func(tea.Msg)) *textCoalescer {
	return &textCoalescer{
		forward: forward,
		afterFunc: func(fn func()) coalesceTimer {
			return time.AfterFunc(streamCoalesceInterval, fn)
		},
	}
}

func (c *textCoalescer) send(msg tea.Msg) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var kind coalesceKind
	var runID int
	var toolID string
	var chunk string

	switch m := msg.(type) {
	case agentTextMsg:
		kind, runID, chunk = coalesceText, m.runID, m.delta
	case agentReasoningMsg:
		kind, runID, chunk = coalesceReasoning, m.runID, m.delta
	case toolCallStreamDeltaMsg:
		kind, runID, toolID, chunk = coalesceToolDelta, m.runID, m.id, m.fragment
	default:
		c.drainAndForwardLocked()
		c.forward(msg)
		return
	}

	if len(c.buf) > 0 && (kind != c.kind || runID != c.runID || toolID != c.toolID) {
		c.drainAndForwardLocked()
	}
	c.kind = kind
	c.runID = runID
	c.toolID = toolID
	c.buf = append(c.buf, chunk...)
	if c.timer == nil {
		c.timer = c.afterFunc(c.flush)
	}
}

func (c *textCoalescer) flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drainAndForwardLocked()
}

func (c *textCoalescer) drainAndForwardLocked() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if len(c.buf) == 0 {
		return
	}
	var msg tea.Msg
	switch c.kind {
	case coalesceText:
		msg = agentTextMsg{runID: c.runID, delta: string(c.buf)}
	case coalesceReasoning:
		msg = agentReasoningMsg{runID: c.runID, delta: string(c.buf)}
	case coalesceToolDelta:
		msg = toolCallStreamDeltaMsg{runID: c.runID, id: c.toolID, fragment: string(c.buf)}
	}
	c.buf = c.buf[:0]
	c.forward(msg)
}
