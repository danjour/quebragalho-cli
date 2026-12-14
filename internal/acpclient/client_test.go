package acpclient_test

import (
	"context"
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

func TestStartFailsClearlyWhenTheCommandDoesNotExist(t *testing.T) {
	if _, err := acpclient.Start(acpclient.Launch{Command: "qg-no-such-agent-binary"}); err == nil {
		t.Fatal("Start succeeded for a missing binary")
	}
	if _, err := acpclient.Start(acpclient.Launch{}); err == nil {
		t.Fatal("Start succeeded without a command")
	}
}
