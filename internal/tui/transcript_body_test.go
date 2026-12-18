package tui

import (
	"fmt"
	"strings"
	"testing"
)

func TestTranscriptBodyItemsRepresentEmptyState(t *testing.T) {
	m := mouseTestModel()
	width := m.chatColumnWidth()

	items := m.transcriptBodyItems(width, "", false)
	layout := layoutTranscriptBodyItems(items)

	if len(layout.spans) != 1 || layout.spans[0].kind != transcriptBodyItemEmpty {
		t.Fatalf("spans = %#v, want one empty-state item", layout.spans)
	}
	if layout.spans[0].height != len(layout.lines) || layout.spans[0].height == 0 {
		t.Fatalf("empty-state span = %#v lines=%d, want positive span covering all lines", layout.spans[0], len(layout.lines))
	}
	if len(layout.selectable) != 0 {
		t.Fatalf("empty state should not expose selectable transcript text: %#v", layout.selectable)
	}
}

func TestTranscriptBodyItemsShiftSelectableLinesByItemStart(t *testing.T) {
	m := mouseTestModel()
	m.transcript = appendRow(m.transcript, rowUser, "hello")
	width := m.chatColumnWidth()

	layout := layoutTranscriptBodyItems(m.transcriptBodyItems(width, "", false))

	if len(layout.spans) != 1 || layout.spans[0].kind != transcriptBodyItemRow {
		t.Fatalf("spans = %#v, want one transcript row item", layout.spans)
	}
	rowSpan := layout.spans[0]
	if rowSpan.height != 2 {
		t.Fatalf("user row height = %d, want blank-delimiter + text", rowSpan.height)
	}
	if len(layout.selectable) != 1 {
		t.Fatalf("selectable lines = %#v, want one user text line", layout.selectable)
	}
	if got, want := layout.selectable[0].bodyY, rowSpan.startY+1; got != want {
		t.Fatalf("selectable bodyY = %d, want item start + user padding = %d", got, want)
	}
	if layout.selectable[0].rowIndex != len(m.transcript)-1 || layout.selectable[0].text != "hello" {
		t.Fatalf("selectable line = %#v, want user row text", layout.selectable[0])
	}
}

func TestTranscriptBodyItemsKeepPendingInterimSelectableLocal(t *testing.T) {
	m := mouseTestModel()
	m.pending = true
	m.streamingReasoning = []byte("private thought")
	width := m.chatColumnWidth()

	layout := layoutTranscriptBodyItems(m.transcriptBodyItems(width, "", false))

	if len(layout.spans) != 2 {
		t.Fatalf("spans = %#v, want separator plus pending interim", layout.spans)
	}
	if layout.spans[0].kind != transcriptBodyItemSeparator || layout.spans[0].height != 1 {
		t.Fatalf("first span = %#v, want one-line separator", layout.spans[0])
	}
	pendingSpan := layout.spans[1]
	if pendingSpan.kind != transcriptBodyItemPendingInterim || pendingSpan.height == 0 {
		t.Fatalf("pending span = %#v, want rendered interim item", pendingSpan)
	}
	if len(layout.selectable) != 1 || !layout.selectable[0].live || !layout.selectable[0].toggle {
		t.Fatalf("selectable lines = %#v, want live streaming reasoning toggle", layout.selectable)
	}
	if layout.selectable[0].bodyY != pendingSpan.startY {
		t.Fatalf("streaming selectable bodyY = %d, want pending item start %d", layout.selectable[0].bodyY, pendingSpan.startY)
	}
}

func TestTranscriptBodyLayoutVisibleLinesUsesViewportWindow(t *testing.T) {
	layout := transcriptBodyLayout{lines: []string{"qg", "one", "two", "three"}}
	window := newTranscriptViewport(layout.totalLines(), 2, 1).window()

	got := layout.visibleLines(window)
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("visible lines = %#v, want [one two]", got)
	}
	got[0] = "mutated"
	if layout.lines[1] != "one" {
		t.Fatalf("visibleLines should return a copy, layout lines = %#v", layout.lines)
	}
}

func TestMeasureTranscriptBodyItemsUsesHeightCache(t *testing.T) {
	cache := newTranscriptBodyHeightCache(8)
	renders := 0
	item := transcriptBodyItem{
		kind:              transcriptBodyItemRow,
		rowIndex:          7,
		heightCacheKey:    transcriptBlockBodyHeightCacheKey(transcriptBodyItemRow, "stable-row"),
		heightCacheStable: true,
		render: func(int) transcriptBodyRenderedItem {
			renders++
			return transcriptBodyRenderedItem{lines: []string{"one", "two"}}
		},
	}

	first := measureTranscriptBodyItems([]transcriptBodyItem{item}, cache)
	second := measureTranscriptBodyItems([]transcriptBodyItem{item}, cache)

	if renders != 1 {
		t.Fatalf("renders = %d, want first measure only", renders)
	}
	if first.totalLines() != 2 || second.totalLines() != 2 {
		t.Fatalf("total lines = %d/%d, want cached height 2", first.totalLines(), second.totalLines())
	}
}

func TestVisibleTranscriptBodyLayoutRendersOnlyIntersectingItems(t *testing.T) {
	cache := newTranscriptBodyHeightCache(8)
	renders := [3]int{}
	items := []transcriptBodyItem{
		countingTranscriptBodyItem("a", []string{"a0", "a1"}, &renders[0]),
		countingTranscriptBodyItem("b", []string{"b0", "b1"}, &renders[1]),
		countingTranscriptBodyItem("c", []string{"c0", "c1"}, &renders[2]),
	}

	metrics := measureTranscriptBodyItems(items, cache)
	window := transcriptViewportWindow{start: 2, end: 4, height: 2}
	layout := layoutVisibleTranscriptBodyItems(items, metrics, window)

	if got, want := renders, [3]int{1, 2, 1}; got != want {
		t.Fatalf("renders after first visible layout = %#v, want %#v", got, want)
	}
	if len(layout.lines) != 2 || layout.lines[0] != "b0" || layout.lines[1] != "b1" {
		t.Fatalf("visible lines = %#v, want b item only", layout.lines)
	}

	metrics = measureTranscriptBodyItems(items, cache)
	_ = layoutVisibleTranscriptBodyItems(items, metrics, window)

	if got, want := renders, [3]int{1, 3, 1}; got != want {
		t.Fatalf("renders after cached measure = %#v, want only visible item rerendered %#v", got, want)
	}
}

func TestVisibleTranscriptBodyLayoutKeepsSelectableBodyYAbsolute(t *testing.T) {
	items := []transcriptBodyItem{
		transcriptBlankBodyItem(),
		{
			kind:              transcriptBodyItemRow,
			rowIndex:          3,
			heightCacheKey:    transcriptBlockBodyHeightCacheKey(transcriptBodyItemRow, "selectable-row"),
			heightCacheStable: true,
			render: func(startBodyY int) transcriptBodyRenderedItem {
				return transcriptBodyRenderedItem{
					lines: []string{"top", "hit", "bottom"},
					selectable: []transcriptSelectableLine{{
						bodyY:    startBodyY + 1,
						rowIndex: 3,
						text:     "hit",
					}},
				}
			},
		},
	}
	metrics := measureTranscriptBodyItems(items, newTranscriptBodyHeightCache(8))
	window := transcriptViewportWindow{start: 2, end: 3, height: 1}

	layout := layoutVisibleTranscriptBodyItems(items, metrics, window)

	if len(layout.lines) != 1 || layout.lines[0] != "hit" {
		t.Fatalf("visible lines = %#v, want selected item line", layout.lines)
	}
	if len(layout.selectable) != 1 || layout.selectable[0].bodyY != 2 {
		t.Fatalf("selectable = %#v, want absolute bodyY 2", layout.selectable)
	}
}

func TestScrollableTranscriptItemsViewMatchesFullLayout(t *testing.T) {
	m := mouseTestModel()
	m.height = 14
	m.chatScrollOffset = 2
	m.transcript = appendRow(m.transcript, rowUser, "please inspect this request")
	m.transcript = appendRow(m.transcript, rowAssistant, "first response line\nsecond response line\nthird response line")
	m.transcript = appendRow(m.transcript, rowUser, "follow up")
	width := m.chatColumnWidth()
	header := m.pinnedTitleBar(width)
	footer := m.footerView(width)
	items := m.transcriptBodyItems(width, "", false)
	full := layoutTranscriptBodyItems(items)

	got := m.scrollableTranscriptItemsView(header, items, footer, width, "", false)
	want := m.scrollableTranscriptLayoutView(header, full, footer, width, "")

	if got != want {
		t.Fatalf("visible item view changed output\nwant:\n%s\n\ngot:\n%s", want, got)
	}
}

func streamingInterimCharacterizationModel() model {
	m := mouseTestModel()
	m.pending = true
	parts := make([]string, 180)
	for index := range parts {
		parts[index] = fmt.Sprintf("paragraph %03d xxxxxxxx %s", index, strings.TrimSpace(strings.Repeat("word ", index%5+1)))
	}
	m.streamingText = []byte(strings.Join(parts, "\n\n"))
	return m
}

func assertStreamingInterimMatchesFullLayout(t *testing.T, m model, adjust func(model, int) model) {
	t.Helper()
	width := m.chatColumnWidth()
	header := m.pinnedTitleBar(width)
	footer := m.footerView(width)
	items := m.transcriptBodyItems(width, "", false)
	metrics := measureTranscriptBodyItems(items, m.transcriptBodyHeights)
	frame := m.scrollableTranscriptFrame(header, footer)
	maxOffset := transcriptViewportForLayout(metrics, frame, 0).maxOffset()
	for _, offset := range []int{0, maxOffset / 2, maxOffset} {
		caseModel := m
		if adjust != nil {
			caseModel = adjust(caseModel, offset)
		}
		items := caseModel.transcriptBodyItems(width, "", false)
		full := layoutTranscriptBodyItems(items)
		caseModel.chatScrollOffset = offset
		got := caseModel.scrollableTranscriptItemsView(header, items, footer, width, "", false)
		want := caseModel.scrollableTranscriptLayoutView(header, full, footer, width, "")
		if got != want {
			t.Fatalf("offset=%d: visible streaming item view changed output\nwant:\n%s\n\ngot:\n%s", offset, want, got)
		}
	}
}

func TestScrollableStreamingInterimMatchesFullLayout(t *testing.T) {
	reasoning := "first reasoning step\nsecond reasoning step with enough text to wrap in the live reasoning block\nthird reasoning step"
	toolArgs := `{"path":"internal/out.go","content":"package main\n\nfunc main() {}\n"}`

	t.Run("text", func(t *testing.T) {
		assertStreamingInterimMatchesFullLayout(t, streamingInterimCharacterizationModel(), nil)
	})
	t.Run("reasoning collapsed", func(t *testing.T) {
		m := streamingInterimCharacterizationModel()
		m.streamingReasoning = []byte(reasoning)
		assertStreamingInterimMatchesFullLayout(t, m, nil)
	})
	t.Run("reasoning expanded", func(t *testing.T) {
		m := streamingInterimCharacterizationModel()
		m.streamingReasoning = []byte(reasoning)
		m.streamingReasoningExpanded = true
		assertStreamingInterimMatchesFullLayout(t, m, nil)
	})
	t.Run("tool call writing", func(t *testing.T) {
		m := streamingInterimCharacterizationModel()
		decoder := newStreamingDecoder()
		decoder.feed(toolArgs)
		m.streamCallID = "call-write"
		m.streamCallName = "write_file"
		m.streamCallDecoder = decoder
		assertStreamingInterimMatchesFullLayout(t, m, nil)
	})
	t.Run("selection active", func(t *testing.T) {
		m := streamingInterimCharacterizationModel()
		m.streamingReasoning = []byte(reasoning)
		m.streamingReasoningExpanded = true
		m.transcriptSelection = transcriptSelectionState{
			active: true,
			anchor: transcriptSelectionPoint{bodyY: 0, x: 0},
			cursor: transcriptSelectionPoint{bodyY: 1000, x: 100},
		}
		assertStreamingInterimMatchesFullLayout(t, m, nil)
	})
	t.Run("hover", func(t *testing.T) {
		m := streamingInterimCharacterizationModel()
		m.streamingReasoning = []byte(reasoning)
		m.streamingReasoningExpanded = true
		m.hover = hoverTarget{kind: hoverTranscript, bodyY: 1}
		assertStreamingInterimMatchesFullLayout(t, m, nil)
	})
}

func TestStreamingFrameStylesOnlyVisibleLines(t *testing.T) {
	resetStreamingMarkdownCache()
	t.Cleanup(resetStreamingMarkdownCache)
	m := mouseTestModel()
	m.pending = true
	parts := make([]string, 240)
	for index := range parts {
		parts[index] = fmt.Sprintf("unique paragraph number %03d with plain text", index)
	}
	m.streamingText = []byte(strings.Join(parts, "\n\n"))
	width := m.chatColumnWidth()
	header := m.pinnedTitleBar(width)
	footer := m.footerView(width)
	items := m.transcriptBodyItems(width, "", false)
	_ = m.scrollableTranscriptItemsView(header, items, footer, width, "", false)

	streamMarkdownCache.mu.Lock()
	styled := len(streamMarkdownCache.ink.lines) + len(streamMarkdownCache.marker.lines)
	streamMarkdownCache.mu.Unlock()
	if styled > 100 {
		t.Fatalf("streaming frame styled %d lines, want at most the visible viewport budget of 100", styled)
	}
}

func countingTranscriptBodyItem(key string, lines []string, renders *int) transcriptBodyItem {
	return transcriptBodyItem{
		kind:              transcriptBodyItemRow,
		heightCacheKey:    transcriptBlockBodyHeightCacheKey(transcriptBodyItemRow, key),
		heightCacheStable: true,
		render: func(int) transcriptBodyRenderedItem {
			(*renders)++
			return transcriptBodyRenderedItem{lines: append([]string(nil), lines...)}
		},
	}
}
