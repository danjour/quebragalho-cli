package sessions

import (
	"encoding/json"
	"testing"
)

func TestToolCallIdentityRetainsLegacyToolCallID(t *testing.T) {
	event := Event{Type: EventToolCall, Payload: json.RawMessage(`{"toolCallId":"legacy-call","name":"write_file","arguments":"{\"path\":\"notes.txt\"}"}`)}
	projected := toolCallIdentity(event)
	var payload map[string]any
	if err := json.Unmarshal(projected.Payload, &payload); err != nil {
		t.Fatalf("decode projected payload: %v", err)
	}
	if payload["toolCallId"] != "legacy-call" {
		t.Fatalf("legacy toolCallId missing from projected payload: %#v", payload)
	}
}
