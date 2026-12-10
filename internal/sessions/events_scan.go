package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

type EventRecord struct {
	Event     Event
	EndOffset int64
}

func (store *Store) ScanEventsUntil(sessionID string, stop func(Event) bool) (bool, error) {
	if !ValidSessionID(sessionID) {
		return false, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	file, err := os.Open(store.eventsPath(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read qg session events: %w", err)
	}
	defer file.Close()

	return scanEventStream(bufio.NewReader(file), sessionID, 0, func(event Event, _ int64) bool {
		return stop != nil && stop(event)
	})
}

func (store *Store) ReadEventRecords(sessionID string, startOffset int64) ([]EventRecord, error) {
	if !ValidSessionID(sessionID) {
		return nil, fmt.Errorf("invalid qg session id %q", sessionID)
	}
	if startOffset < 0 {
		return nil, fmt.Errorf("invalid qg session event offset %d", startOffset)
	}
	file, err := os.Open(store.eventsPath(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []EventRecord{}, nil
		}
		return nil, fmt.Errorf("read qg session events: %w", err)
	}
	defer file.Close()
	if startOffset > 0 {
		if _, err := file.Seek(startOffset, io.SeekStart); err != nil {
			return nil, fmt.Errorf("seek qg session events: %w", err)
		}
	}
	records := []EventRecord{}
	_, err = scanEventStream(bufio.NewReader(file), sessionID, startOffset, func(event Event, endOffset int64) bool {
		records = append(records, EventRecord{Event: event, EndOffset: endOffset})
		return false
	})
	if err != nil {
		return nil, err
	}
	return records, nil
}

func scanEventStream(reader *bufio.Reader, sessionID string, startOffset int64, visit func(Event, int64) bool) (bool, error) {
	lineNumber := 0
	position := startOffset
	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return false, fmt.Errorf("read qg session events: %w", readErr)
		}
		if len(line) > 0 {
			lineNumber++
			position += int64(len(line))
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				var event Event
				if err := json.Unmarshal(line, &event); err != nil {
					torn, tailErr := invalidEventLineIsTornTail(reader, readErr)
					if tailErr != nil {
						return false, fmt.Errorf("read qg session events: %w", tailErr)
					}
					if torn {
						return false, nil
					}
					return false, fmt.Errorf("invalid json in qg session %s %s at line %d: %w", sessionID, EventsFile, lineNumber, err)
				}
				if visit != nil && visit(event, position) {
					return true, nil
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return false, nil
		}
	}
}

func invalidEventLineIsTornTail(reader *bufio.Reader, readErr error) (bool, error) {
	if errors.Is(readErr, io.EOF) {
		return true, nil
	}
	endsWithNewline := true
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			endsWithNewline = line[len(line)-1] == '\n'
			if len(bytes.TrimSpace(line)) > 0 {
				return false, nil
			}
		}
		if errors.Is(err, io.EOF) {
			return !endsWithNewline, nil
		}
		if err != nil {
			return false, err
		}
	}
}
