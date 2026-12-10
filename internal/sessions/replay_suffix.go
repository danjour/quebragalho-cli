package sessions

import (
	"bytes"
	"encoding/json"
	"os"
)

const rehydrateSuffixWindow = 64 * 1024
const rehydrateSuffixMargin = 16

type suffixLine struct {
	offset int64
	data   []byte
}

func (store *Store) readRehydratedSuffix(sessionID string, path string, size int64, endsWithNewline bool) ([]Event, bool) {
	if size == 0 {
		return []Event{}, true
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	window := int64(rehydrateSuffixWindow)
	if window > size {
		window = size
	}
	for {
		windowStart := size - window
		buf := make([]byte, window)
		if _, err := file.ReadAt(buf, windowStart); err != nil {
			return nil, false
		}
		compaction, compactionOffset, compactionLine, found, corrupt, torn := findSuffixCompaction(buf, windowStart, size, endsWithNewline)
		if torn || corrupt {
			return nil, false
		}
		if !found {
			if window == size {
				return nil, false
			}
			window *= 2
			if window > size {
				window = size
			}
			continue
		}
		payload, err := decodeCompactionPayload(compaction)
		if err != nil {
			return nil, false
		}
		need := payload.PreservedCount
		if len(payload.PreservedEvents) > need {
			need = len(payload.PreservedEvents)
		}
		need += rehydrateSuffixMargin
		suffixStart, ok := suffixStartOffset(buf, windowStart, size, compactionOffset, need)
		if !ok {
			if window == size {
				suffixStart = 0
			} else {
				window *= 2
				if window > size {
					window = size
				}
				continue
			}
		}
		var suffixBytes []byte
		if suffixStart >= windowStart {
			suffixBytes = buf[suffixStart-windowStart:]
		} else {
			suffixBytes = nil
		}
		if suffixBytes == nil {
			if window == size {
				suffixStart = 0
				suffixBytes = buf
			} else {
				window = size - suffixStart
				if window <= 0 || window > size {
					window = size
				}
				continue
			}
		}
		_ = compactionLine
		suffixEvents, ok := decodeSuffixEvents(suffixBytes, endsWithNewline)
		if !ok {
			return nil, false
		}
		rehydrated, err := RehydrateEvents(suffixEvents)
		if err != nil {
			return nil, false
		}
		if suffixStart == 0 {
			return rehydrated, true
		}
		if validateSuffixCoverage(sessionID, suffixEvents, compaction, payload) {
			return rehydrated, true
		}
		return nil, false
	}
}

func findSuffixCompaction(buf []byte, windowStart int64, size int64, endsWithNewline bool) (Event, int64, []byte, bool, bool, bool) {
	lines := splitSuffixLines(buf, windowStart, size)
	lastSeen := false
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		trimmed := bytes.TrimSpace(line.data)
		if len(trimmed) == 0 {
			continue
		}
		var probe struct {
			Type EventType `json:"type"`
		}
		if err := json.Unmarshal(trimmed, &probe); err != nil {
			if !lastSeen && !endsWithNewline && i == len(lines)-1 {
				return Event{}, 0, nil, false, false, true
			}
			if !lastSeen {
				isLast := true
				for j := i + 1; j < len(lines); j++ {
					if len(bytes.TrimSpace(lines[j].data)) > 0 {
						isLast = false
						break
					}
				}
				if isLast && !endsWithNewline {
					return Event{}, 0, nil, false, false, true
				}
			}
			return Event{}, 0, nil, false, true, false
		}
		lastSeen = true
		if probe.Type != EventCompaction {
			continue
		}
		var event Event
		if err := json.Unmarshal(trimmed, &event); err != nil {
			return Event{}, 0, nil, false, true, false
		}
		return event, line.offset, trimmed, true, false, false
	}
	return Event{}, 0, nil, false, false, false
}

func splitSuffixLines(buf []byte, windowStart int64, size int64) []suffixLine {
	lines := []suffixLine{}
	start := 0
	skipFirst := windowStart > 0
	for i := 0; i < len(buf); i++ {
		if buf[i] == '\n' {
			if start == 0 && skipFirst {
				start = i + 1
				continue
			}
			lines = append(lines, suffixLine{offset: windowStart + int64(start), data: buf[start : i+1]})
			start = i + 1
		}
	}
	if start < len(buf) {
		if start != 0 || !skipFirst {
			lines = append(lines, suffixLine{offset: windowStart + int64(start), data: buf[start:]})
		}
	}
	if windowStart == 0 && len(lines) == 0 && len(bytes.TrimSpace(buf)) > 0 {
		lines = append(lines, suffixLine{offset: 0, data: buf})
	}
	return lines
}

func suffixStartOffset(buf []byte, windowStart int64, size int64, compactionOffset int64, need int) (int64, bool) {
	lines := []suffixLine{}
	start := 0
	skipFirst := windowStart > 0
	for i := 0; i < len(buf); i++ {
		if buf[i] == '\n' {
			if start == 0 && skipFirst {
				start = i + 1
				continue
			}
			off := windowStart + int64(start)
			if off >= compactionOffset {
				break
			}
			lines = append(lines, suffixLine{offset: off, data: buf[start : i+1]})
			start = i + 1
		}
	}
	if windowStart == 0 && need <= 0 {
		return 0, true
	}
	count := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if len(bytes.TrimSpace(lines[i].data)) == 0 {
			continue
		}
		count++
		if count > need {
			return lines[i].offset, true
		}
	}
	if windowStart == 0 {
		return 0, true
	}
	if count < need {
		return 0, false
	}
	for i := 0; i < len(lines); i++ {
		if len(bytes.TrimSpace(lines[i].data)) > 0 {
			return lines[i].offset, true
		}
	}
	return 0, false
}

func decodeSuffixEvents(suffixBytes []byte, endsWithNewline bool) ([]Event, bool) {
	events := []Event{}
	start := 0
	lastNonEmpty := -1
	segments := [][]byte{}
	for i := 0; i < len(suffixBytes); i++ {
		if suffixBytes[i] == '\n' {
			segments = append(segments, suffixBytes[start:i+1])
			start = i + 1
		}
	}
	if start < len(suffixBytes) {
		segments = append(segments, suffixBytes[start:])
	}
	for _, seg := range segments {
		if len(bytes.TrimSpace(seg)) > 0 {
			lastNonEmpty = len(segments) - 1
			break
		}
	}
	for idx := len(segments) - 1; idx >= 0; idx-- {
		if len(bytes.TrimSpace(segments[idx])) > 0 {
			lastNonEmpty = idx
			break
		}
	}
	for idx, seg := range segments {
		trimmed := bytes.TrimSpace(seg)
		if len(trimmed) == 0 {
			continue
		}
		var event Event
		if err := json.Unmarshal(trimmed, &event); err != nil {
			if idx == lastNonEmpty && !endsWithNewline {
				return nil, false
			}
			return nil, false
		}
		events = append(events, event)
	}
	return events, true
}

func validateSuffixCoverage(sessionID string, suffixEvents []Event, compaction Event, payload CompactionPayload) bool {
	if len(suffixEvents) == 0 {
		return false
	}
	compactionIndex := -1
	for i := len(suffixEvents) - 1; i >= 0; i-- {
		if suffixEvents[i].ID == compaction.ID {
			compactionIndex = i
			break
		}
	}
	if compactionIndex < 0 {
		return false
	}
	for i := 1; i < len(suffixEvents); i++ {
		if suffixEvents[i].Sequence != suffixEvents[i-1].Sequence+1 {
			return false
		}
	}
	firstSeq := suffixEvents[0].Sequence
	if firstSeq <= 1 {
		return true
	}
	if len(payload.CompactableEvents) > 0 {
		if !compactableCoversPrefix(sessionID, payload.CompactableEvents, compaction.Sequence, firstSeq) {
			return false
		}
	} else {
		if payload.CompactedThroughSequence <= 0 {
			return false
		}
		if firstSeq-1 > payload.CompactedThroughSequence {
			return false
		}
	}
	for _, ref := range payload.PreservedEvents {
		if ref.ID == "" {
			continue
		}
		found := false
		for _, event := range suffixEvents[:compactionIndex] {
			if event.ID == ref.ID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func compactableCoversPrefix(sessionID string, refs []EventRef, compactionSeq int, firstSuffixSeq int) bool {
	if len(refs) == 0 {
		return false
	}
	if refs[0].Sequence != 1 {
		return false
	}
	if !suffixIDMatches(refs[0].ID, sessionID, 1) {
		return false
	}
	for i := 1; i < len(refs); i++ {
		if refs[i].Sequence != refs[i-1].Sequence+1 {
			return false
		}
		if !suffixIDMatches(refs[i].ID, sessionID, refs[i].Sequence) {
			return false
		}
	}
	lastSeq := refs[len(refs)-1].Sequence
	if lastSeq >= compactionSeq {
		return false
	}
	if firstSuffixSeq-1 > lastSeq {
		return false
	}
	return true
}

func suffixIDMatches(id string, sessionID string, seq int) bool {
	if seq <= 0 {
		return false
	}
	if len(id) <= len(sessionID)+1 {
		return false
	}
	for i := 0; i < len(sessionID); i++ {
		if id[i] != sessionID[i] {
			return false
		}
	}
	if id[len(sessionID)] != ':' {
		return false
	}
	suffix := id[len(sessionID)+1:]
	if len(suffix) == 0 || len(suffix) > 10 {
		return false
	}
	value := 0
	for i := 0; i < len(suffix); i++ {
		c := suffix[i]
		if c < '0' || c > '9' {
			return false
		}
		if i == 0 && len(suffix) > 1 && c == '0' {
			return false
		}
		value = value*10 + int(c-'0')
		if value > seq {
			return false
		}
	}
	return value == seq
}
