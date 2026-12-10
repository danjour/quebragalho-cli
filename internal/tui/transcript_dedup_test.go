package tui

import "testing"

func TestAppendTranscriptRowsDedupMatchesPerRow(t *testing.T) {
	newRows := []transcriptRow{
		{kind: rowToolCall, runID: 1, id: "a"},
		{kind: rowSystem, text: "note"},
		{kind: rowToolCall, runID: 1, id: "a"},
		{kind: rowToolResult, runID: 1, id: "b"},
		{kind: rowSystem, text: "note"},
		{kind: rowToolCall, runID: 2, id: "a"},
	}
	base := initialTranscript()

	want := append([]transcriptRow{}, base...)
	for _, r := range newRows {
		want = appendTranscriptRow(want, r)
	}
	got := appendTranscriptRowsDedup(append([]transcriptRow{}, base...), newRows)

	if len(got) != len(want) {
		t.Fatalf("length mismatch: bulk=%d per-row=%d", len(got), len(want))
	}
	for i := range want {
		if got[i].kind != want[i].kind || got[i].id != want[i].id || got[i].runID != want[i].runID || got[i].text != want[i].text {
			t.Fatalf("row %d differs:\n bulk=%+v\n per =%+v", i, got[i], want[i])
		}
	}
}

func TestInterleaveRowDedupsByRunAndSequence(t *testing.T) {
	rows := initialTranscript()
	live := transcriptRow{kind: rowUser, runID: 7, id: "interleave-7-1", text: "operator interleaves now"}
	rows = appendTranscriptRow(rows, live)
	rows = appendTranscriptRow(rows, live)
	count := 0
	for _, row := range rows {
		if row.kind == rowUser && row.text == "operator interleaves now" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("interleaved row appears %d times, want exactly 1 (live + end-of-turn must dedupe)", count)
	}

	next := transcriptRow{kind: rowUser, runID: 8, id: "interleave-8-1", text: "operator interleaves now"}
	rows = appendTranscriptRow(rows, next)
	count = 0
	for _, row := range rows {
		if row.kind == rowUser && row.text == "operator interleaves now" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("same text in two turns appears %d times, want 2 (run scope must not merge turns)", count)
	}

	other := transcriptRow{kind: rowUser, runID: 8, id: "interleave-8-2", text: "and another thing"}
	rows = appendTranscriptRow(rows, other)
	rows = appendTranscriptRow(rows, other)
	found := 0
	for _, row := range rows {
		if row.kind == rowUser && row.text == "and another thing" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("second interleave of the same run appears %d times, want exactly 1", found)
	}
}

func TestAppendTranscriptRowBranchCopiesDoNotShareRows(t *testing.T) {
	base := appendTranscriptRow(initialTranscript(), transcriptRow{kind: rowToolCall, runID: 1, id: "shared"})
	left := appendTranscriptRow(append([]transcriptRow{}, base...), transcriptRow{kind: rowToolCall, runID: 1, id: "left"})
	right := appendTranscriptRow(append([]transcriptRow{}, base...), transcriptRow{kind: rowToolCall, runID: 1, id: "right"})

	right = appendTranscriptRow(right, transcriptRow{kind: rowToolCall, runID: 1, id: "left"})
	count := 0
	for _, row := range right {
		if row.kind == rowToolCall && row.id == "left" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("right branch has %d left rows, want the row appended to right exactly once", count)
	}
	count = 0
	for _, row := range left {
		if row.kind == rowToolCall && row.id == "right" {
			count++
		}
	}
	if count != 0 {
		t.Fatalf("left branch gained %d right rows, want none", count)
	}
}

func TestAppendTranscriptRowAfterRemovalAcceptsSameKey(t *testing.T) {
	rows := appendTranscriptRow(initialTranscript(), transcriptRow{kind: rowToolCall, runID: 1, id: "removed"})
	rows = rows[:len(rows)-1]
	rows = appendTranscriptRow(rows, transcriptRow{kind: rowToolCall, runID: 1, id: "removed"})
	count := 0
	for _, row := range rows {
		if row.kind == rowToolCall && row.id == "removed" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("reappend after removal appears %d times, want 1", count)
	}
}

func TestAppendTranscriptRowAfterReplacementAcceptsSameKey(t *testing.T) {
	rows := initialTranscript()
	rows = appendTranscriptRow(rows, transcriptRow{kind: rowToolCall, runID: 1, id: "replace-me"})
	rows = appendTranscriptRow(rows, transcriptRow{kind: rowToolCall, runID: 1, id: "tail"})
	rows[1] = transcriptRow{kind: rowToolCall, runID: 1, id: "replacement"}
	rows = appendTranscriptRow(rows, transcriptRow{kind: rowToolCall, runID: 1, id: "replace-me"})
	count := 0
	for _, row := range rows {
		if row.kind == rowToolCall && row.id == "replace-me" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("reappend after replacement appears %d times, want 1", count)
	}
}
