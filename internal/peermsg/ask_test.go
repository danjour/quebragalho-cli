package peermsg

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

type askCallResult struct {
	result AskResult
	err    error
}

func callAsk(service *Service, ctx context.Context, to, summary, body string, timeout time.Duration) <-chan askCallResult {
	result := make(chan askCallResult, 1)
	go func() {
		ask, err := service.Ask(ctx, to, summary, body, timeout)
		result <- askCallResult{result: ask, err: err}
	}()
	return result
}

func replaceHandler(service *Service, handler Handler) {
	service.mu.Lock()
	service.handler = handler
	service.mu.Unlock()
}

type handshakeTimeoutTransport struct{ *memoryTransport }

func (transport *handshakeTimeoutTransport) Dial(ctx context.Context, endpoint string) (net.Conn, error) {
	conn, err := transport.memoryTransport.Dial(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return handshakeTimeoutConn{Conn: conn}, nil
}

type handshakeTimeoutConn struct{ net.Conn }

func (conn handshakeTimeoutConn) Read([]byte) (int, error) {
	return 0, handshakeTimeoutError{}
}

type handshakeTimeoutError struct{}

func (handshakeTimeoutError) Error() string   { return "i/o timeout" }
func (handshakeTimeoutError) Timeout() bool   { return true }
func (handshakeTimeoutError) Temporary() bool { return true }

func TestAskSessionHandshakeTimeoutReportsUncertainDelivery(t *testing.T) {
	root := t.TempDir()
	transport := &handshakeTimeoutTransport{memoryTransport: newMemoryTransport()}
	responder := newStartedService(t, root, transport, 9512, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9511, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	delivered := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { delivered <- message; return true })

	result, err := asker.Ask(context.Background(), "responder", "status", "question", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != AskTimeout || !result.DeliveryUncertain || result.RequestStatus != "" {
		t.Fatalf("handshake timeout result = %#v", result)
	}
	select {
	case message := <-delivered:
		if !message.ExpectsReply || message.ID != result.MessageID {
			t.Fatalf("delivered question = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("question did not reach the receiver during the uncertain handshake")
	}
}

func TestAskSessionWaitsForMatchingReply(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9302, Identity{
		SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting,
	})
	asker := newStartedService(t, root, transport, 9301, Identity{
		SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting,
	})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 2)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })
	consumed := make(chan InboundMessage, 1)
	asker.SetAskReplyHandler(func(message InboundMessage) { consumed <- message })

	askCh := callAsk(asker, context.Background(), "responder", "status", "Are the tests green?", 2*time.Second)
	var question InboundMessage
	select {
	case question = <-questions:
		if !question.ExpectsReply || question.ID == "" {
			t.Fatalf("question = %#v", question)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "answer", "yes, green", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-askCh:
		if call.err != nil {
			t.Fatal(call.err)
		}
		if call.result.Status != AskReplied || call.result.MessageID != question.ID || call.result.Reply.Body != "yes, green" || call.result.Reply.InReplyTo != question.ID {
			t.Fatalf("ask result = %#v", call.result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ask did not finish after matching reply")
	}
	select {
	case message := <-unmatched:
		t.Fatalf("matching reply reached the inbox: %#v", message)
	default:
	}
	select {
	case message := <-consumed:
		if message.InReplyTo != question.ID || message.Body != "yes, green" {
			t.Fatalf("consumed reply event = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("consumed reply did not emit the ask reply event")
	}
}

func TestAskSessionIgnoresSameReplyIDFromAnotherPeer(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9313, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	intruder := newStartedService(t, root, transport, 9312, Identity{SessionID: "intruder", Name: "intruder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9311, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 2)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })

	askCh := callAsk(asker, context.Background(), "responder", "status", "reply only for me", 2*time.Second)
	var question InboundMessage
	select {
	case question = <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if _, err := intruder.SendWithOptions(context.Background(), "asker", "spoof", "spoofed", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-unmatched:
		if message.From.SessionID != "intruder" || message.InReplyTo != question.ID {
			t.Fatalf("unmatched message = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("same id from another peer did not reach the inbox")
	}
	select {
	case call := <-askCh:
		t.Fatalf("ask consumed another peer's reply: %#v", call)
	case <-time.After(30 * time.Millisecond):
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "answer", "correct", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskReplied || call.result.Reply.Body != "correct" {
			t.Fatalf("ask result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ask did not finish after the correct peer replied")
	}
}

func TestAskSessionTimeoutAndLateReplyGoesToInbox(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9322, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9321, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 1)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })

	askCh := callAsk(asker, context.Background(), "responder", "status", "slow question", 500*time.Millisecond)
	var question InboundMessage
	select {
	case question = <-questions:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	select {
	case call := <-askCh:
		if call.err != nil {
			t.Fatal(call.err)
		}
		if call.result.Status != AskTimeout || call.result.RequestStatus != DeliveryAccepted {
			t.Fatalf("timeout result = %#v", call.result)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ask did not time out")
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "late", "too late", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-unmatched:
		if message.InReplyTo != question.ID || message.Body != "too late" {
			t.Fatalf("late message = %#v", message)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("late reply did not reach the inbox")
	}
}

func TestAskSessionContextCancelStopsWaiting(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9332, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9331, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	ctx, cancel := context.WithCancel(context.Background())
	askCh := callAsk(asker, ctx, "responder", "status", "question", 2*time.Second)
	select {
	case <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	cancel()
	select {
	case call := <-askCh:
		if !errors.Is(call.err, context.Canceled) {
			t.Fatalf("cancel error = %v", call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ask did not stop after context cancellation")
	}
}

func TestAskSessionRejectsPeerTurns(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	asker := newStartedService(t, root, transport, 9341, Identity{SessionID: "asker", Name: "asker"})
	ctx := WithInboundMessage(context.Background(), InboundMessage{HopChain: []string{"11111111"}})
	if _, err := asker.Ask(ctx, "responder", "nested", "question", time.Second); err == nil || !strings.Contains(err.Error(), "peer turn") {
		t.Fatalf("peer-turn ask error = %v", err)
	}
}

func TestAskSessionRejectsWhenOwnPolicyRefusesReplies(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	asker := newService(t, root, transport, 9351, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	asker.policy = InboundPolicyRefuse
	if err := asker.Start(func(InboundMessage) bool { return true }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = asker.Close() })
	if _, err := asker.Ask(context.Background(), "responder", "status", "question", time.Second); err == nil || !strings.Contains(err.Error(), "inbound policy") {
		t.Fatalf("refuse-policy ask error = %v", err)
	}
}

func TestAskSessionAllowsOnlyOneInFlight(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9362, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9361, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	askCh := callAsk(asker, ctx, "responder", "first", "first question", 2*time.Second)
	select {
	case <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first ask")
	}
	if _, err := asker.Ask(context.Background(), "responder", "second", "second question", time.Second); err == nil || !strings.Contains(err.Error(), "already in flight") {
		t.Fatalf("second ask error = %v", err)
	}
	cancel()
	<-askCh
}

func TestAskSessionCrossAskIsRefusedImmediately(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	first := newStartedService(t, root, transport, 9371, Identity{SessionID: "first", Name: "first", PermissionClass: PermissionPrompting})
	second := newStartedService(t, root, transport, 9372, Identity{SessionID: "second", Name: "second", PermissionClass: PermissionPrompting})
	firstQuestions := make(chan InboundMessage, 1)
	secondQuestions := make(chan InboundMessage, 1)
	replaceHandler(first, func(message InboundMessage) bool { firstQuestions <- message; return true })
	replaceHandler(second, func(message InboundMessage) bool { secondQuestions <- message; return true })
	firstCtx, firstCancel := context.WithCancel(context.Background())
	defer firstCancel()
	firstAsk := callAsk(first, firstCtx, "second", "question", "first asks", 2*time.Second)
	select {
	case <-secondQuestions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first ask")
	}
	secondAsk := callAsk(second, context.Background(), "first", "counterquestion", "second asks", 2*time.Second)
	select {
	case call := <-secondAsk:
		if call.err == nil || !strings.Contains(call.err.Error(), "deadlock") {
			t.Fatalf("cross ask result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cross ask was not refused immediately")
	}
	select {
	case message := <-firstQuestions:
		t.Fatalf("cross ask was delivered while first session waited: %#v", message)
	case <-time.After(30 * time.Millisecond):
	}
	firstCancel()
	<-firstAsk
}

func TestAskSessionHeldRequestEndsOnDeniedOrExpired(t *testing.T) {
	for _, test := range []struct {
		name       string
		resolution DeliveryStatus
		want       AskStatus
	}{
		{name: "denied", resolution: DeliveryDenied, want: AskDenied},
		{name: "expired", resolution: DeliveryExpired, want: AskExpired},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			transport := newMemoryTransport()
			responder := newStartedService(t, root, transport, 9382, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
			asker := newStartedService(t, root, transport, 9381, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionBypass})
			held := make(chan InboundMessage, 1)
			replaceHandler(responder, func(message InboundMessage) bool { held <- message; return true })
			askCh := callAsk(asker, context.Background(), "responder", "approval", "needs approval", 2*time.Second)
			var message InboundMessage
			select {
			case message = <-held:
				if !message.RequiresApproval {
					t.Fatalf("message was not held: %#v", message)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for held ask")
			}
			if err := responder.ResolveHeld(context.Background(), message.ID, test.resolution); err != nil {
				t.Fatal(err)
			}
			select {
			case call := <-askCh:
				if call.err != nil || call.result.Status != test.want || call.result.RequestStatus != test.resolution {
					t.Fatalf("ask result = %#v err=%v", call.result, call.err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("ask did not wake on terminal held status")
			}
		})
	}
}

func TestAskSessionHeldRequestCanBeApprovedThenAnswered(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9392, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newService(t, root, transport, 9391, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionBypass})
	asker.policy = InboundPolicyAccept
	if err := asker.Start(func(InboundMessage) bool { return true }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = asker.Close() })
	held := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { held <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "approval", "needs approval", 2*time.Second)
	var message InboundMessage
	select {
	case message = <-held:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for held ask")
	}
	if err := responder.ResolveHeld(context.Background(), message.ID, DeliveryDelivered); err != nil {
		t.Fatal(err)
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "answer", "approved answer", SendOptions{InReplyTo: message.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskReplied || call.result.Reply.Body != "approved answer" {
			t.Fatalf("ask result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("approved ask was not answered")
	}
}

func TestAskSessionHeldReplyFollowsApprovalPathAndAskStops(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newService(t, root, transport, 9402, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionBypass})
	responder.policy = InboundPolicyAccept
	if err := responder.Start(func(InboundMessage) bool { return true }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = responder.Close() })
	asker := newStartedService(t, root, transport, 9401, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	heldReplies := make(chan InboundMessage, 1)
	replaceHandler(asker, func(message InboundMessage) bool { heldReplies <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "status", "question", 2*time.Second)
	var question InboundMessage
	select {
	case question = <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "answer", "held answer", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-heldReplies:
		if !message.RequiresApproval || message.InReplyTo != question.ID || message.Body != "held answer" {
			t.Fatalf("held reply = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("held reply did not follow the approval path")
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskHeld || call.result.MessageID != question.ID {
			t.Fatalf("ask result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ask did not stop when its reply was held")
	}
}

func TestAskSessionSecondReplyGoesToInbox(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9412, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9411, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 1)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "status", "question", 2*time.Second)
	var question InboundMessage
	select {
	case question = <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "first", "first answer", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	if call := <-askCh; call.err != nil || call.result.Status != AskReplied {
		t.Fatalf("first ask result = %#v err=%v", call.result, call.err)
	}
	if _, err := responder.SendWithOptions(context.Background(), "asker", "second", "second answer", SendOptions{InReplyTo: question.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-unmatched:
		if message.Body != "second answer" || message.InReplyTo != question.ID {
			t.Fatalf("second reply = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second reply did not reach the inbox")
	}
}

func TestAskSessionCloseWakesWaiter(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9422, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9421, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "status", "question", 2*time.Second)
	select {
	case <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if err := asker.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-askCh:
		if call.err == nil || !strings.Contains(call.err.Error(), "closed") {
			t.Fatalf("close result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("close did not wake the ask")
	}
}

func TestAskSessionReturnsRefusedWhenPeerPolicyRefuses(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newService(t, root, transport, 9442, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	responder.policy = InboundPolicyRefuse
	if err := responder.Start(func(InboundMessage) bool { return true }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = responder.Close() })
	asker := newStartedService(t, root, transport, 9441, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	result, err := asker.Ask(context.Background(), "responder", "status", "question", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != AskRefused || result.RequestStatus != DeliveryRefused {
		t.Fatalf("refused result = %#v", result)
	}
}

func TestAskSessionTimeoutReportsHeldRequest(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9452, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9451, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionBypass})
	held := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { held <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "approval", "needs approval", 500*time.Millisecond)
	select {
	case message := <-held:
		if !message.RequiresApproval {
			t.Fatalf("message was not held: %#v", message)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for held ask")
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskTimeout || call.result.RequestStatus != DeliveryHeld {
			t.Fatalf("held timeout result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ask did not time out while held")
	}
}

func TestAskSessionKeepsMessageSizeLimit(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	asker := newStartedService(t, root, transport, 9461, Identity{SessionID: "asker", Name: "asker"})
	oversized := strings.Repeat("x", maxMessageBytes+1)
	if _, err := asker.Ask(context.Background(), "responder", "too large", oversized, time.Second); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized ask error = %v", err)
	}
}

func TestAskSessionRejectsTimeoutAboveCeiling(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	asker := newStartedService(t, root, transport, 9431, Identity{SessionID: "asker", Name: "asker"})
	if _, err := asker.Ask(context.Background(), "responder", "status", "question", MaxAskTimeout+time.Second); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("timeout ceiling error = %v", err)
	}
}

func TestAskSessionUnknownReplyIDGoesToInbox(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9472, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9471, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 1)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	askCh := callAsk(asker, ctx, "responder", "status", "question", 2*time.Second)
	select {
	case <-questions:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	unknownID := "fedcba0987654321fedcba0987654321"
	if _, err := responder.SendWithOptions(context.Background(), "asker", "unknown", "unknown answer", SendOptions{InReplyTo: unknownID}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-unmatched:
		if message.InReplyTo != unknownID || message.Body != "unknown answer" {
			t.Fatalf("unknown-id reply = %#v", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("unknown-id reply did not reach the inbox")
	}
	select {
	case call := <-askCh:
		t.Fatalf("ask consumed an unknown reply id: %#v", call)
	case <-time.After(30 * time.Millisecond):
	}
	cancel()
	<-askCh
}

func TestAskSessionIdenticalRepliesToDifferentQuestionsAreNotDeduplicated(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9482, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9481, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 2)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	questionBodies := []string{"first question", "second question"}
	for index := range 2 {
		askCh := callAsk(asker, context.Background(), "responder", "status", questionBodies[index], 2*time.Second)
		var question InboundMessage
		select {
		case question = <-questions:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for ask question %d", index)
		}
		if _, err := responder.SendWithOptions(context.Background(), "asker", "answer", "ok", SendOptions{InReplyTo: question.ID}); err != nil {
			t.Fatalf("reply %d: %v", index, err)
		}
		select {
		case call := <-askCh:
			if call.err != nil || call.result.Status != AskReplied || call.result.Reply.Body != "ok" || call.result.Reply.InReplyTo != question.ID {
				t.Fatalf("ask %d result = %#v err=%v", index, call.result, call.err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("identical reply %d was deduplicated or lost", index)
		}
	}
}

func TestAskSessionOldPeerReplyDegradesToInboxAndTimeout(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9492, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9491, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionPrompting})
	questions := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { questions <- message; return true })
	unmatched := make(chan InboundMessage, 1)
	replaceHandler(asker, func(message InboundMessage) bool { unmatched <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "status", "question", 500*time.Millisecond)
	select {
	case <-questions:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for ask question")
	}
	if _, err := responder.Send(context.Background(), "asker", "ordinary answer", "unpaired answer"); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-unmatched:
		if message.InReplyTo != "" || message.Body != "unpaired answer" {
			t.Fatalf("unpaired reply = %#v", message)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("unpaired old-peer reply did not reach the inbox")
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskTimeout {
			t.Fatalf("old-peer ask result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ask without a paired reply did not time out")
	}
}

func TestAskSessionTimeoutReportsDeliveredRequest(t *testing.T) {
	root := t.TempDir()
	transport := newMemoryTransport()
	responder := newStartedService(t, root, transport, 9502, Identity{SessionID: "responder", Name: "responder", PermissionClass: PermissionPrompting})
	asker := newStartedService(t, root, transport, 9501, Identity{SessionID: "asker", Name: "asker", PermissionClass: PermissionBypass})
	held := make(chan InboundMessage, 1)
	replaceHandler(responder, func(message InboundMessage) bool { held <- message; return true })
	askCh := callAsk(asker, context.Background(), "responder", "approval", "needs approval", time.Second)
	var message InboundMessage
	select {
	case message = <-held:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for held ask")
	}
	if err := responder.ResolveHeld(context.Background(), message.ID, DeliveryDelivered); err != nil {
		t.Fatal(err)
	}
	delivered := false
	for range 180 {
		asker.mu.RLock()
		waiter := asker.askWaiters[message.ID]
		status := DeliveryStatus("")
		if waiter != nil {
			status = waiter.requestStatus
		}
		asker.mu.RUnlock()
		if status == DeliveryDelivered {
			delivered = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !delivered {
		t.Fatal("delivered status did not reach the ask waiter")
	}
	select {
	case call := <-askCh:
		if call.err != nil || call.result.Status != AskTimeout || call.result.RequestStatus != DeliveryDelivered {
			t.Fatalf("delivered timeout result = %#v err=%v", call.result, call.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ask did not time out after delivery without a reply")
	}
}
