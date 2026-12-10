package sessions

import (
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestCheckContinuationFreshnessUsesPreloadedEvents(t *testing.T) {
	events := []Event{
		{Sequence: 1, Type: EventMessage},
		{Sequence: 2, Type: EventUsage},
	}
	snap := &ContinuationSnapshot{
		EventSeq: 1,
		Messages: []qgruntime.Message{{Role: qgruntime.MessageRoleSystem, Content: "system"}},
	}
	fresh, delta := CheckContinuationFreshness(events, snap)
	if !fresh || len(delta) != 1 || delta[0].Sequence != 2 {
		t.Fatalf("fresh=%v delta=%#v, want fresh with the usage delta", fresh, delta)
	}

	staleEvents := append(append([]Event{}, events...), Event{Sequence: 3, Type: EventMessage})
	fresh, delta = CheckContinuationFreshness(staleEvents, snap)
	if fresh || len(delta) != 2 {
		t.Fatalf("fresh=%v delta=%#v, want stale with both delta events", fresh, delta)
	}

	fresh, delta = CheckContinuationFreshness(nil, snap)
	if !fresh || delta != nil {
		t.Fatalf("empty events fresh=%v delta=%#v, want fresh nil delta", fresh, delta)
	}
	snap.EventSeq = 4
	fresh, _ = CheckContinuationFreshness(events, snap)
	if fresh {
		t.Fatal("snapshot ahead of the event head must be stale")
	}
}
