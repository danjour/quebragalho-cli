package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/peermsg"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func TestPeerAskPromptRequiresOneTaggedFinalReply(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(sessions.CreateInput{SessionID: "receiver", Title: "Receiver", Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(context.Background(), Options{
		Provider:       &fakeProvider{},
		ProviderName:   "test",
		ModelName:      "test-model",
		SessionStore:   store,
		PermissionMode: agent.PermissionModeAsk,
	})
	m.activeSession = session
	messageID := "0123456789abcdef0123456789abcdef"
	message := peermsg.InboundMessage{
		ID:           messageID,
		ExpectsReply: true,
		From: peermsg.Peer{
			Identity: peermsg.Identity{SessionID: "sender", Name: "Builder"},
			Ref:      "abcd1234",
		},
		Body: "Are the tests green?",
	}
	next, cmd := m.handlePeerMessage(message)
	if cmd == nil || !next.pending {
		t.Fatal("ask message should start a turn")
	}
	events, err := store.ReadEvents("receiver")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %#v", events)
	}
	var payload map[string]any
	if err := json.Unmarshal(events[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	content, _ := payload["content"].(string)
	for _, want := range []string{
		`expects-reply="true"`,
		"sender is blocked waiting for exactly one final response",
		`in_reply_to="` + messageID + `"`,
		"Do not send interim replies",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("ask prompt missing %q:\n%s", want, content)
		}
	}
}

func TestPeerAskReplyRowShowsConsumedReply(t *testing.T) {
	m := newModel(context.Background(), Options{})
	message := peermsg.InboundMessage{
		ID:        "fedcba0987654321fedcba0987654321",
		InReplyTo: "0123456789abcdef0123456789abcdef",
		From: peermsg.Peer{
			Identity: peermsg.Identity{SessionID: "sender", Name: "Builder"},
			Ref:      "abcd1234",
		},
		Body: "Yes, green.",
	}
	next := m.handlePeerAskReply(message)
	if len(next.transcript) == 0 {
		t.Fatal("ask reply did not add a transcript row")
	}
	last := next.transcript[len(next.transcript)-1]
	if last.kind != rowSystem || !strings.Contains(last.text, "Resposta de Builder [abcd1234]") || !strings.Contains(last.text, message.InReplyTo) {
		t.Fatalf("ask reply row = %#v", last)
	}
}
