package acpagent

import (
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestDelayedConsumerPreservesConsecutiveTokensAndReasoning(t *testing.T) {
	q := newEventQueue()
	const count = 6000
	for _, part := range []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: "a"},
		{Type: qgruntime.StreamEventReasoning, Content: "b"},
		{Type: qgruntime.StreamEventText, Content: "c"},
	} {
		for range count {
			q.push(part)
		}
	}
	q.close()
	var text strings.Builder
	q.drain(func(e qgruntime.StreamEvent) {
		switch e.Type {
		case qgruntime.StreamEventText:
			text.WriteString(e.Content)
		case qgruntime.StreamEventReasoning:
			if e.Content != strings.Repeat("b", count) || text.String() != strings.Repeat("a", count) {
				t.Fatal("reasoning lost or reordered")
			}
			text.WriteString("|")
		default:
			t.Fatalf("unexpected event: %+v", e)
		}
	})
	if text.String() != strings.Repeat("a", count)+"|"+strings.Repeat("c", count) {
		t.Fatal("text lost or reordered behind a slow consumer")
	}
}
