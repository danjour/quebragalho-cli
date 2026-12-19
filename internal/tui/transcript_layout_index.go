package tui

import (
	"strings"
)

const transcriptLayoutVirtualMinItems = 256

const transcriptLayoutVirtualMinScreens = 4

type transcriptLayoutGen struct {
	width          int
	detailed       bool
	themeRev       int
	specialistsRev int
	selectedFile   string
	sourceKey      string
	rowsLen        int
	itemsLen       int
}

type transcriptLayoutState struct {
	indexes map[string]*transcriptLayoutIndex
}

func newTranscriptLayoutState() *transcriptLayoutState {
	return &transcriptLayoutState{indexes: map[string]*transcriptLayoutIndex{}}
}

type transcriptLayoutIndex struct {
	gen               transcriptLayoutGen
	items             []transcriptBodyItem
	heights           []int
	keys              []transcriptHeightKey
	measured          []bool
	est               []int
	prefix            []int
	spansCache        []transcriptBodyItemSpan
	prefixDirty       bool
	nextRow           []int
	anchorIdx         int
	anchorLocal       int
	anchorOrd         int
	anchorNextRow     int
	anchorAtBottom    bool
	anchored          bool
	lastDerivedOffset int
	complete          bool
}

func (idx *transcriptLayoutIndex) heightAt(index int) int {
	if idx.measured[index] {
		return idx.heights[index]
	}
	return idx.est[index]
}

func (idx *transcriptLayoutIndex) rebuildPrefix() {
	if !idx.prefixDirty && len(idx.prefix) == len(idx.items)+1 {
		return
	}
	idx.prefix = make([]int, len(idx.items)+1)
	for index := range idx.items {
		idx.prefix[index+1] = idx.prefix[index] + idx.heightAt(index)
	}
	idx.prefixDirty = false
}

func (idx *transcriptLayoutIndex) total() int {
	idx.rebuildPrefix()
	return idx.prefix[len(idx.items)]
}

func (idx *transcriptLayoutIndex) derivedOffset(height int) int {
	if height <= 0 {
		height = 1
	}
	if idx.anchorAtBottom || len(idx.items) == 0 {
		return 0
	}
	idx.rebuildPrefix()
	total := idx.prefix[len(idx.items)]
	maxOffset := maxInt(0, total-height)
	offset := total - height - (idx.prefix[idx.anchorIdx] + idx.anchorLocal)
	return clampInt(offset, 0, maxOffset)
}

func (idx *transcriptLayoutIndex) setAnchor(index int, local int, bottom bool) {
	idx.anchorIdx = clampInt(index, 0, maxInt(0, len(idx.items)-1))
	idx.anchorLocal = maxInt(0, local)
	idx.anchorAtBottom = bottom
	idx.anchored = true
	idx.anchorOrd = 0
	if len(idx.items) > 0 {
		item := idx.items[idx.anchorIdx]
		idx.anchorNextRow = item.rowIndex
		if idx.anchorIdx < len(idx.nextRow) {
			idx.anchorNextRow = idx.nextRow[idx.anchorIdx]
		}
		for i := 0; i < idx.anchorIdx; i++ {
			if idx.items[i].kind == item.kind && idx.items[i].rowIndex == item.rowIndex && idx.nextRow[i] == idx.anchorNextRow {
				idx.anchorOrd++
			}
		}
	}
}

func (idx *transcriptLayoutIndex) anchorFromOffset(offset int, height int) {
	if len(idx.items) == 0 {
		idx.anchored = true
		idx.anchorAtBottom = true
		return
	}
	if height <= 0 {
		height = 1
	}
	idx.rebuildPrefix()
	total := idx.prefix[len(idx.items)]
	if offset <= 0 || total <= height {
		idx.setAnchor(len(idx.items)-1, 0, true)
		idx.lastDerivedOffset = 0
		return
	}
	target := clampInt(total-height-offset, 0, total-1)
	index := 0
	for index < len(idx.items)-1 && idx.prefix[index+1] <= target {
		index++
	}
	for index < len(idx.items)-1 && idx.heightAt(index) == 0 {
		index++
	}
	local := target - idx.prefix[index]
	if idx.heightAt(index) == 0 {
		local = 0
	}
	idx.setAnchor(index, local, false)
	idx.lastDerivedOffset = idx.derivedOffset(height)
}

func (idx *transcriptLayoutIndex) measure(m model, index int) int {
	if idx.measured[index] && idx.items[index].heightCacheStable && idx.keys[index] == idx.items[index].heightCacheKey {
		return idx.heights[index]
	}
	return idx.measureItem(m, index)
}

func (idx *transcriptLayoutIndex) measureItem(m model, index int) int {
	height := transcriptBodyItemHeight(idx.items[index], m.transcriptBodyHeights)
	if !idx.measured[index] || idx.heights[index] != height || idx.keys[index] != idx.items[index].heightCacheKey {
		idx.heights[index] = height
		idx.keys[index] = idx.items[index].heightCacheKey
		idx.measured[index] = true
		idx.prefixDirty = true
		idx.spansCache = nil
		idx.complete = false
	}
	return height
}

func (idx *transcriptLayoutIndex) ensureCore(m model, height int) {
	if len(idx.items) == 0 {
		return
	}
	if height <= 0 {
		height = 1
	}
	margin := 2 * height
	if idx.anchorAtBottom {
		idx.anchorIdx = len(idx.items) - 1
		idx.anchorLocal = 0
		acc := 0
		for index := len(idx.items) - 1; index >= 0 && acc < height+margin; index-- {
			acc += idx.measure(m, index)
		}
		idx.complete = idx.complete && idx.allMeasured()
		idx.rebuildPrefix()
		idx.lastDerivedOffset = 0
		return
	}
	idx.anchorIdx = clampInt(idx.anchorIdx, 0, len(idx.items)-1)
	anchorHeight := idx.measure(m, idx.anchorIdx)
	if anchorHeight > 0 && idx.anchorLocal >= anchorHeight {
		idx.anchorLocal = anchorHeight - 1
	}
	forward := anchorHeight - idx.anchorLocal
	for index := idx.anchorIdx + 1; index < len(idx.items) && forward < height+margin; index++ {
		forward += idx.measure(m, index)
	}
	backTarget := margin
	if forward < height {
		backTarget += height - forward
	}
	backward := idx.anchorLocal
	for index := idx.anchorIdx - 1; index >= 0 && backward < backTarget; index-- {
		backward += idx.measure(m, index)
	}
	idx.complete = idx.complete && idx.allMeasured()
	idx.rebuildPrefix()
	idx.lastDerivedOffset = idx.derivedOffset(height)
}

func (idx *transcriptLayoutIndex) allMeasured() bool {
	for _, measured := range idx.measured {
		if !measured {
			return false
		}
	}
	return len(idx.items) > 0
}

func (idx *transcriptLayoutIndex) completeAll(m model) {
	if idx.complete {
		return
	}
	for index := range idx.items {
		idx.measureItem(m, index)
	}
	idx.complete = true
	idx.rebuildPrefix()
}

func (idx *transcriptLayoutIndex) spans() []transcriptBodyItemSpan {
	idx.rebuildPrefix()
	if idx.spansCache != nil && len(idx.spansCache) == len(idx.items) {
		return idx.spansCache
	}
	spans := make([]transcriptBodyItemSpan, len(idx.items))
	for index, item := range idx.items {
		spans[index] = transcriptBodyItemSpan{
			kind:     item.kind,
			rowIndex: item.rowIndex,
			startY:   idx.prefix[index],
			height:   idx.heightAt(index),
		}
	}
	idx.spansCache = spans
	return spans
}

func transcriptLayoutItemsPrefix(prefix []transcriptBodyItem, items []transcriptBodyItem) bool {
	if len(items) < len(prefix) {
		return false
	}
	for index, item := range prefix {
		if items[index].kind != item.kind || items[index].rowIndex != item.rowIndex {
			return false
		}
	}
	return true
}

func (m model) transcriptLayoutSourceKey() string {
	if m.subchat.active {
		return "subchat:" + m.subchat.childSessionID
	}
	if m.fileView.active {
		return "file:" + m.fileView.path
	}
	return "main"
}

func (m model) transcriptLayoutRows() []transcriptRow {
	if m.subchat.active {
		return m.subchat.childRows
	}
	return m.transcript
}

func (idx *transcriptLayoutIndex) usable(height int) bool {
	if idx == nil || len(idx.items) <= transcriptLayoutVirtualMinItems {
		return false
	}
	if height <= 0 {
		height = 1
	}
	return idx.total() > transcriptLayoutVirtualMinScreens*height
}

func (m model) ensureTranscriptLayoutIndex(items []transcriptBodyItem, width int, detailed bool, height int) *transcriptLayoutIndex {
	if m.layoutState == nil {
		return nil
	}
	sourceKey := m.transcriptLayoutSourceKey()
	for key := range m.layoutState.indexes {
		if key != sourceKey && key != "main" {
			delete(m.layoutState.indexes, key)
		}
	}
	if len(items) == 0 {
		return nil
	}
	rows := m.transcriptLayoutRows()
	gen := transcriptLayoutGen{
		width:          width,
		detailed:       detailed,
		themeRev:       themeRevision,
		specialistsRev: m.specialists.revision,
		selectedFile:   m.selectedFile,
		sourceKey:      sourceKey,
		rowsLen:        len(rows),
		itemsLen:       len(items),
	}
	current := m.layoutState.indexes[sourceKey]
	if current != nil && current.gen == gen {
		if current.complete {
			for index, item := range items {
				if index >= len(current.keys) || !item.heightCacheStable || current.keys[index] != item.heightCacheKey {
					current.complete = false
					break
				}
			}
		}
		current.items = items
		if !current.anchored || m.chatScrollOffset != current.lastDerivedOffset {
			current.anchorFromOffset(m.chatScrollOffset, height)
		}
		return current
	}
	if current != nil && current.gen.detailed == gen.detailed && current.gen.width == gen.width &&
		current.gen.themeRev == gen.themeRev && current.gen.specialistsRev == gen.specialistsRev &&
		current.gen.selectedFile == gen.selectedFile && current.gen.sourceKey == gen.sourceKey &&
		len(items) > len(current.items) && transcriptLayoutItemsPrefix(current.items, items) {
		oldLen := len(current.items)
		current.gen = gen
		current.items = items
		current.heights = append(current.heights, make([]int, len(items)-oldLen)...)
		current.keys = append(current.keys, make([]transcriptHeightKey, len(items)-oldLen)...)
		current.measured = append(current.measured, make([]bool, len(items)-oldLen)...)
		current.est = append(current.est, make([]int, len(items)-oldLen)...)
		current.nextRow = append(current.nextRow, make([]int, len(items)-oldLen)...)
		nextRow := gen.rowsLen
		for index := len(items) - 1; index >= oldLen; index-- {
			if items[index].rowIndex >= 0 {
				nextRow = items[index].rowIndex
			}
			current.nextRow[index] = nextRow
		}
		minRow := len(rows)
		for index := oldLen; index < len(items); index++ {
			if items[index].rowIndex >= 0 && items[index].rowIndex < minRow {
				minRow = items[index].rowIndex
			}
		}
		exploreRemaining := exploreResultRemaining(rows, minRow)
		for index := oldLen; index < len(items); index++ {
			current.est[index] = maxInt(0, estimateTranscriptItemHeight(m, items[index], rows, transcriptContentWidth(width), detailed, exploreRemainingCount(exploreRemaining, items[index].rowIndex)))
		}
		current.prefixDirty = true
		current.complete = false
		if !current.anchored || m.chatScrollOffset != current.lastDerivedOffset {
			current.anchorFromOffset(m.chatScrollOffset, height)
		}
		return current
	}
	next := &transcriptLayoutIndex{
		gen:         gen,
		items:       items,
		heights:     make([]int, len(items)),
		keys:        make([]transcriptHeightKey, len(items)),
		measured:    make([]bool, len(items)),
		est:         make([]int, len(items)),
		nextRow:     make([]int, len(items)),
		prefixDirty: true,
	}
	nextRow := gen.rowsLen
	for index := len(items) - 1; index >= 0; index-- {
		if items[index].rowIndex >= 0 {
			nextRow = items[index].rowIndex
		}
		next.nextRow[index] = nextRow
	}
	contentWidth := transcriptContentWidth(width)
	exploreRemaining := exploreResultRemaining(rows, 0)
	for index, item := range items {
		est := estimateTranscriptItemHeight(m, item, rows, contentWidth, detailed, exploreRemainingCount(exploreRemaining, item.rowIndex))
		if current != nil && current.gen.detailed == gen.detailed && index < len(current.items) &&
			current.items[index].kind == item.kind && current.items[index].rowIndex == item.rowIndex {
			oldHeight := current.heightAt(index)
			if oldHeight > 0 && current.gen.width > 0 && width > 0 {
				est = maxInt(1, (oldHeight*current.gen.width+width-1)/width)
			}
		}
		next.est[index] = maxInt(0, est)
	}
	if current != nil && current.anchored && m.chatScrollOffset != current.lastDerivedOffset {
		current.anchorFromOffset(m.chatScrollOffset, height)
	}
	if current != nil && current.anchored && len(current.items) > 0 {
		oldIdx := clampInt(current.anchorIdx, 0, len(current.items)-1)
		oldItem := current.items[oldIdx]
		found := -1
		ord := 0
		for index, item := range items {
			if item.kind == oldItem.kind && item.rowIndex == oldItem.rowIndex && next.nextRow[index] == current.anchorNextRow {
				if ord == current.anchorOrd {
					found = index
					break
				}
				ord++
			}
		}
		if found >= 0 {
			next.setAnchor(found, current.anchorLocal, current.anchorAtBottom)
		} else if current.anchorAtBottom {
			next.setAnchor(len(items)-1, 0, true)
		} else {
			next.setAnchor(minInt(oldIdx, len(items)-1), current.anchorLocal, false)
		}
		next.lastDerivedOffset = next.derivedOffset(height)
	}
	m.layoutState.indexes[sourceKey] = next
	if !next.anchored {
		next.anchorFromOffset(m.chatScrollOffset, height)
	}
	return next
}

func exploreResultRemaining(rows []transcriptRow, minIndex int) map[int]int {
	remaining := map[int]int{}
	run := 0
	for index := len(rows) - 1; index >= minIndex && index >= 0; index-- {
		row := rows[index]
		if row.kind == rowWelcome {
			continue
		}
		if isSuccessfulExploreResult(row) {
			run++
			remaining[index] = run
		} else {
			run = 0
		}
	}
	return remaining
}

func exploreRemainingCount(remaining map[int]int, rowIndex int) int {
	if count, ok := remaining[rowIndex]; ok {
		return count
	}
	return -1
}

func estimateTranscriptItemHeight(m model, item transcriptBodyItem, rows []transcriptRow, contentWidth int, detailed bool, exploreRemaining int) int {
	if contentWidth < 1 {
		contentWidth = 1
	}
	switch item.kind {
	case transcriptBodyItemSeparator:
		return 1
	case transcriptBodyItemRule:
		return 2
	}
	if item.rowIndex < 0 {
		if item.heightCacheKey.block != "" {
			return strings.Count(item.heightCacheKey.block, "\n") + 1
		}
		if item.measure != nil {
			return 1
		}
		return 8
	}
	if item.rowIndex >= len(rows) {
		return 1
	}
	row := rows[item.rowIndex]
	wrap := func(text string) int {
		if text == "" {
			return 0
		}
		lines := strings.Count(text, "\n") + 1
		wrapped := (len(text) + contentWidth - 1) / contentWidth
		if wrapped > lines {
			lines = wrapped
		}
		return lines
	}
	switch row.kind {
	case rowUser, rowAssistant, rowReasoning, rowSystem, rowError, rowRecap:
		return maxInt(1, wrap(row.text))
	case rowToolCall:
		est := 2 + wrap(row.detail+" "+row.arg)
		if !detailed {
			est = minInt(est, cardBodyMaxLines+3)
		}
		return maxInt(1, est)
	case rowToolResult:
		if isSuccessfulExploreResult(row) {
			group := exploreRemaining
			if group < 0 {
				group = 0
				for index := item.rowIndex; index < len(rows); index++ {
					candidate := rows[index]
					if candidate.kind == rowWelcome {
						continue
					}
					if !isSuccessfulExploreResult(candidate) {
						break
					}
					group++
				}
			}
			if group > 0 {
				return group + 2
			}
		}
		est := 2 + wrap(row.detail)
		if !detailed && row.status != "error" {
			est = minInt(est, cardBodyMaxLines+3)
		}
		return maxInt(1, est)
	case rowPermission, rowAskUser:
		return 6
	case rowSpecialist:
		return 3
	case rowMediaImage:
		if _, rows, ok := m.mediaImageBlock(row.mediaImage, contentWidth); ok {
			return rows
		}
		return 1
	default:
		return maxInt(1, wrap(row.text))
	}
}

func (m model) transcriptVirtualLayout(items []transcriptBodyItem, frame transcriptFrameLayout, width int, detailed bool, complete bool) (transcriptBodyLayout, transcriptViewportWindow, bool) {
	height := frame.bodyRect.height
	idx := m.ensureTranscriptLayoutIndex(items, width, detailed, height)
	if !idx.usable(height) {
		return transcriptBodyLayout{}, transcriptViewportWindow{}, false
	}
	syncedOffset := m.chatScrollOffset
	if complete {
		idx.completeAll(m)
	} else {
		idx.ensureCore(m, height)
	}
	total := idx.total()
	startY := idx.prefix[idx.anchorIdx] + idx.anchorLocal
	if idx.anchorAtBottom || total-startY < height {
		startY = maxInt(0, total-height)
	}
	window := transcriptViewportWindow{
		start:     clampInt(startY, 0, total),
		end:       minInt(total, startY+height),
		height:    height,
		maxOffset: maxInt(0, total-height),
		offset:    idx.derivedOffset(height),
	}
	idx.lastDerivedOffset = syncedOffset
	metrics := transcriptBodyLayout{spans: idx.spans()}
	layout := layoutVisibleTranscriptBodyItems(items, metrics, window)
	return layout, window, true
}

func (m model) completeTranscriptLayoutIndex() model {
	header, items, width := m.transcriptHitTestSource()
	footer := m.footerView(width)
	if m.transcriptDetailed {
		footer = m.detailedTranscriptFooter(width)
	}
	frame := m.scrollableTranscriptFrame(header, footer)
	idx := m.ensureTranscriptLayoutIndex(items, width, m.transcriptDetailed, frame.bodyRect.height)
	if idx != nil {
		idx.completeAll(m)
		if idx.usable(frame.bodyRect.height) {
			derived := idx.derivedOffset(frame.bodyRect.height)
			if derived <= 0 {
				idx.anchorFromOffset(0, frame.bodyRect.height)
				derived = 0
			}
			m.chatScrollOffset = derived
			idx.lastDerivedOffset = derived
			if derived <= 0 {
				m.chatBodyLines = 0
			} else {
				m.chatBodyLines = idx.total()
			}
		}
	}
	return m
}

func (m model) transcriptLayoutIndexForViewport(header string, items []transcriptBodyItem, footer string, width int, detailed bool) (transcriptViewport, *transcriptLayoutIndex, bool) {
	frame := m.scrollableTranscriptFrame(header, footer)
	height := frame.bodyRect.height
	idx := m.ensureTranscriptLayoutIndex(items, width, detailed, height)
	if !idx.usable(height) {
		return transcriptViewport{}, nil, false
	}
	idx.ensureCore(m, height)
	return newTranscriptViewport(idx.total(), height, idx.derivedOffset(height)), idx, true
}
