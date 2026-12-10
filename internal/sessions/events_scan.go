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

	reader := bufio.NewReader(file)
	lineNumber := 0
	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return false, fmt.Errorf("read qg session events: %w", readErr)
		}
		if len(line) > 0 {
			lineNumber++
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
				if stop != nil && stop(event) {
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
