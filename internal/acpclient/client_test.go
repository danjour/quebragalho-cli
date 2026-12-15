package acpclient_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient"
	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient/acptest"
)

// TestFakeAgentProcess is the agent side: the other tests re-execute this test
// binary to run it.
func TestFakeAgentProcess(t *testing.T) {
	if os.Getenv(acptest.Env) == "" {
		t.Skip("only runs as the agent process of the other tests")
	}
	acptest.ServeFromEnv()
	os.Exit(0)
}

func startAgent(t *testing.T, behavior string) *acpclient.Client {
	t.Helper()
	client, err := acpclient.Start(acpclient.Launch{
		Command: os.Args[0],
		Args:    []string{"-test.run=^TestFakeAgentProcess$"},
		Env:     append(os.Environ(), acptest.Env+"="+behavior),
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

var testInfo = acpclient.ClientInfo{Name: "qg-test", Version: "0"}

func TestPromptStreamsUpdatesAndRejectsEveryPermissionRequest(t *testing.T) {
	client := startAgent(t, acptest.Echo)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	init, err := client.Initialize(ctx, testInfo)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !init.AgentCapabilities.PromptCapabilities.Image {
		t.Fatalf("image capability not reported: %+v", init)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	var mu sync.Mutex
	var updates []acpclient.Update
	stop, err := client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(update acpclient.Update) {
		mu.Lock()
		updates = append(updates, update)
		mu.Unlock()
	})
	if err != nil || stop != "end_turn" {
		t.Fatalf("Prompt = %q, %v", stop, err)
	}

	var message, thought strings.Builder
	var toolTitles []string
	for _, update := range updates {
		switch update.Kind {
		case "agent_message_chunk":
			message.WriteString(update.Text)
		case "agent_thought_chunk":
			thought.WriteString(update.Text)
		case "tool_call":
			toolTitles = append(toolTitles, update.Title)
		}
	}
	if thought.String() != "thinking" {
		t.Errorf("thought = %q", thought.String())
	}
	if len(toolTitles) != 1 || toolTitles[0] != "Read secrets.txt" {
		t.Errorf("tool calls = %v", toolTitles)
	}
	got := message.String()
	if !strings.Contains(got, "permission=selected:reject-once") {
		t.Errorf("the permission request was not rejected: %q", got)
	}
	if !strings.HasSuffix(got, "echo:hi") {
		t.Errorf("message = %q, want it to end with the echoed prompt", got)
	}
}

func TestAuthRequiredIsReportedUntilTheAgentAuthenticates(t *testing.T) {
	client := startAgent(t, acptest.AuthFirst)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	init, err := client.Initialize(ctx, testInfo)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if len(init.AuthMethods) != 1 || init.AuthMethods[0].ID != "agent-login" {
		t.Fatalf("auth methods = %+v", init.AuthMethods)
	}
	if _, err := client.NewSession(ctx, t.TempDir()); !acpclient.IsAuthRequired(err) {
		t.Fatalf("NewSession error = %v, want auth_required", err)
	}
	if err := client.Authenticate(ctx, "agent-login"); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if _, err := client.NewSession(ctx, t.TempDir()); err != nil {
		t.Fatalf("NewSession after login: %v", err)
	}
}

func TestCancellingTheContextCancelsTheTurn(t *testing.T) {
	client := startAgent(t, acptest.Hang)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	turnCtx, stopTurn := context.WithCancel(ctx)
	time.AfterFunc(200*time.Millisecond, stopTurn)
	started := time.Now()
	stop, err := client.Prompt(turnCtx, session, []acpclient.ContentBlock{acpclient.Text("wait")}, func(acpclient.Update) {})
	if err == nil || stop != "cancelled" {
		t.Fatalf("Prompt = %q, %v, want a cancelled turn", stop, err)
	}
	if elapsed := time.Since(started); elapsed > 4*time.Second {
		t.Fatalf("cancelling took %v, want the agent's confirmation right away", elapsed)
	}
}

func TestAnAgentThatDiesMidTurnReportsItsStderr(t *testing.T) {
	client := startAgent(t, acptest.Crash)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	_, err = client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(acpclient.Update) {})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Prompt error = %v, want the agent's stderr", err)
	}
	select {
	case <-client.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done was not closed after the agent exited")
	}
}

func TestAnUnsupportedProtocolVersionIsRejected(t *testing.T) {
	client := startAgent(t, acptest.OldProtocol)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err == nil || !strings.Contains(err.Error(), "protocol version") {
		t.Fatalf("Initialize error = %v", err)
	}
}

func TestAnAgentThatDiesLeavingAChildDoesNotHangCallsOrClose(t *testing.T) {
	client := startAgent(t, acptest.LeavesChild)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(acpclient.Update) {})
	}()
	select {
	case <-client.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("Done never closed: the wait is blocked behind a descendant holding stdout")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Prompt never returned after the agent died")
	}
	closed := make(chan error, 1)
	go func() { closed <- client.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close hung on a descendant holding stdout")
	}
	var pid int
	if _, err := fmt.Sscanf(client.Diagnostics(), "child-pid=%d", &pid); err != nil || pid <= 1 {
		t.Fatalf("agent failed to start its descendant: %s", client.Diagnostics())
	}
	deadline := time.Now().Add(3 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			if child, err := os.FindProcess(pid); err == nil {
				_ = child.Kill()
				_ = child.Release()
			}
			t.Fatalf("agent's child %d survived Close", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAnAgentThatStopsReadingStdinDoesNotFreezeTheReadLoop(t *testing.T) {
	client := startAgent(t, acptest.NoReadAfterPrompt)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var saw bool
	stop, err := client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(u acpclient.Update) {
		if strings.Contains(u.Text, "flooded") {
			saw = true
		}
	})
	if err != nil || stop != "end_turn" || !saw {
		t.Fatalf("Prompt = %q, err %v, saw %v; the read loop wedged on permission replies", stop, err, saw)
	}
}

func TestAGiantLineIsDiscardedAndRecorded(t *testing.T) {
	client := startAgent(t, acptest.GiantLine)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var text string
	stop, err := client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(u acpclient.Update) { text += u.Text })
	if err != nil || stop != "end_turn" || !strings.Contains(text, "after-giant") {
		t.Fatalf("Prompt = %q, err %v, text %q", stop, err, text)
	}
	if diag := client.Diagnostics(); !strings.Contains(diag, "discarded") {
		t.Fatalf("Diagnostics = %q, want the oversized-line note", diag)
	}
}

func TestProtocolGarbageIsRecordedInDiagnostics(t *testing.T) {
	client := startAgent(t, acptest.DirtyProtocol)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := client.Initialize(ctx, testInfo); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	session, err := client.NewSession(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var text string
	if _, err := client.Prompt(ctx, session, []acpclient.ContentBlock{acpclient.Text("hi")}, func(u acpclient.Update) { text += u.Text }); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if !strings.Contains(text, "dirty-ok") {
		t.Fatalf("text = %q, want the turn to survive garbage lines", text)
	}
	diag := client.Diagnostics()
	if !strings.Contains(diag, "invalid JSON") || !strings.Contains(diag, "unknown id") {
		t.Fatalf("Diagnostics = %q, want invalid-JSON and unknown-id notes", diag)
	}
}

func TestStartFailsClearlyWhenTheCommandDoesNotExist(t *testing.T) {
	if _, err := acpclient.Start(acpclient.Launch{Command: "qg-no-such-agent-binary"}); err == nil {
		t.Fatal("Start succeeded for a missing binary")
	}
	if _, err := acpclient.Start(acpclient.Launch{}); err == nil {
		t.Fatal("Start succeeded without a command")
	}
}
