package acpagent_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient/acptest"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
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

func options(behavior string) acpagent.Options {
	return acpagent.Options{
		Spec: acpagent.Spec{
			Name:        "Fake CLI",
			Command:     "fake-agent",
			InstallHint: "install the fake",
			LoginHint:   "sign in to the fake",
		},
		Cwd:      os.TempDir(),
		Env:      append(os.Environ(), acptest.Env+"="+behavior),
		LookPath: func(string) (string, error) { return os.Args[0], nil },
	}
}

func newProvider(t *testing.T, options acpagent.Options) *acpagent.Provider {
	t.Helper()
	options.Args = []string{"-test.run=^TestFakeAgentProcess$"}
	provider, err := acpagent.New(options)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

type streamed struct {
	text, reasoning string
	done            *qgruntime.StreamEvent
	errors          []string
}

func collect(t *testing.T, events <-chan qgruntime.StreamEvent) streamed {
	t.Helper()
	var out streamed
	timeout := time.After(30 * time.Second)
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return out
			}
			switch event.Type {
			case qgruntime.StreamEventText:
				out.text += event.Content
			case qgruntime.StreamEventReasoning:
				out.reasoning += event.Content
			case qgruntime.StreamEventDone:
				copied := event
				out.done = &copied
			case qgruntime.StreamEventError:
				out.errors = append(out.errors, event.Error)
			}
		case <-timeout:
			t.Fatal("the stream did not finish")
		}
	}
}

func conversation() qgruntime.CompletionRequest {
	return qgruntime.CompletionRequest{
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "Be brief."},
			{Role: qgruntime.MessageRoleUser, Content: "first question"},
			{Role: qgruntime.MessageRoleAssistant, Content: "first answer", ToolCalls: []qgruntime.ToolCall{{Name: "read_file", Arguments: `{"path":"a.go"}`}}},
			{Role: qgruntime.MessageRoleTool, Content: "file body"},
			{Role: qgruntime.MessageRoleUser, Content: "second question"},
		},
		Tools: []qgruntime.ToolDefinition{{Name: "read_file"}},
	}
}

func TestTheAgentsAnswerStreamsAsEventsAndItsToolUseStaysVisible(t *testing.T) {
	provider := newProvider(t, options(acptest.Echo))
	events, err := provider.StreamCompletion(context.Background(), conversation())
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	got := collect(t, events)
	if len(got.errors) != 0 || got.done == nil {
		t.Fatalf("stream ended with errors %v, done %v", got.errors, got.done)
	}
	if !strings.Contains(got.reasoning, "thinking") || !strings.Contains(got.reasoning, "→ Read secrets.txt") {
		t.Errorf("reasoning = %q, want the agent's thought and its tool use", got.reasoning)
	}
	if !strings.Contains(got.text, "permission=selected:reject-once") {
		t.Errorf("the agent's permission request was not refused: %q", got.text)
	}
	for _, want := range []string{
		"Be brief.", "User:\nfirst question", "Assistant:\nfirst answer", `[tool call read_file {"path":"a.go"}]`,
		"Tool result:\nfile body", "User:\nsecond question", "Reply as the assistant to the last user message.",
	} {
		if !strings.Contains(got.text, want) {
			t.Errorf("the agent did not receive %q in the prompt: %q", want, got.text)
		}
	}
}

func TestImagesReachAnAgentThatAcceptsThem(t *testing.T) {
	provider := newProvider(t, options(acptest.Echo))
	request := qgruntime.CompletionRequest{Messages: []qgruntime.Message{{
		Role: qgruntime.MessageRoleUser, Content: "look",
		Images: []qgruntime.ImageBlock{{MediaType: "image/png", Data: []byte{1, 2, 3}}},
	}}}
	events, err := provider.StreamCompletion(context.Background(), request)
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	if got := collect(t, events); !strings.Contains(got.text, "images=1") {
		t.Fatalf("text = %q, want one image delivered", got.text)
	}
}

func TestEachRequestsSessionIsClosedWhenTheAgentSupportsIt(t *testing.T) {
	provider := newProvider(t, options(acptest.Echo))
	ask := func() string {
		events, err := provider.StreamCompletion(context.Background(), conversation())
		if err != nil {
			t.Fatalf("StreamCompletion: %v", err)
		}
		return collect(t, events).text
	}
	if first := ask(); !strings.Contains(first, "closed=0") {
		t.Fatalf("first request saw %q, want nothing closed yet", first)
	}
	if second := ask(); !strings.Contains(second, "closed=1") {
		t.Fatalf("second request saw %q, want the first request's session closed", second)
	}
}

func pidOf(t *testing.T, text string) string {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "pid=") {
			return line
		}
	}
	t.Fatalf("no pid in %q", text)
	return ""
}

func TestOneAgentProcessServesSeveralRequestsUntilItIdles(t *testing.T) {
	opts := options(acptest.Echo)
	opts.IdleTimeout = 150 * time.Millisecond
	provider := newProvider(t, opts)

	ask := func() string {
		events, err := provider.StreamCompletion(context.Background(), conversation())
		if err != nil {
			t.Fatalf("StreamCompletion: %v", err)
		}
		return pidOf(t, collect(t, events).text)
	}
	first, second := ask(), ask()
	if first != second {
		t.Fatalf("the second request started another process: %s then %s", first, second)
	}
	time.Sleep(600 * time.Millisecond)
	if third := ask(); third == first {
		t.Fatalf("the idle agent process was not ended: %s again", third)
	}
}

func TestClientRejectsRelativeExecutable(t *testing.T) {
	opts := options(acptest.Echo)
	opts.LookPath = func(string) (string, error) { return "./fake-agent", nil }
	_, err := acpagent.Probe(context.Background(), opts, "")
	if err == nil || !strings.Contains(err.Error(), "absolute path") {
		t.Fatalf("relative agent path: %v", err)
	}
}

func TestAMissingClientSaysHowToInstallIt(t *testing.T) {
	opts := options(acptest.Echo)
	opts.LookPath = func(string) (string, error) { return "", errors.New("not found") }
	provider := newProvider(t, opts)
	_, err := provider.StreamCompletion(context.Background(), conversation())
	var missing *acpagent.NotInstalledError
	if !errors.As(err, &missing) {
		t.Fatalf("error = %v, want NotInstalledError", err)
	}
	for _, want := range []string{"Fake CLI", "fake-agent", "install the fake"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q lacks %q", err.Error(), want)
		}
	}
}

func TestALoginTheClientCannotDoItselfPointsAtTheClient(t *testing.T) {
	for _, behavior := range []string{acptest.TerminalLogin, acptest.TwoMethods} {
		t.Run(behavior, func(t *testing.T) {
			provider := newProvider(t, options(behavior))
			_, err := provider.StreamCompletion(context.Background(), conversation())
			var login *acpagent.LoginRequiredError
			if !errors.As(err, &login) {
				t.Fatalf("error = %v, want LoginRequiredError", err)
			}
			if !strings.Contains(err.Error(), "sign in to the fake") {
				t.Errorf("message %q lacks the login hint", err.Error())
			}
		})
	}
}

func TestTheMethodChosenAtConnectTimeSignsInAgain(t *testing.T) {
	opts := options(acptest.TwoMethods)
	opts.AuthMethod = "api-key"
	provider := newProvider(t, opts)
	events, err := provider.StreamCompletion(context.Background(), conversation())
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	if got := collect(t, events); got.done == nil {
		t.Fatalf("no answer: %+v", got)
	}
}

func TestCancellingEndsTheStreamWithAnError(t *testing.T) {
	provider := newProvider(t, options(acptest.Hang))
	ctx, cancel := context.WithCancel(context.Background())
	events, err := provider.StreamCompletion(ctx, conversation())
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	time.AfterFunc(200*time.Millisecond, cancel)
	got := collect(t, events)
	if got.done != nil || len(got.errors) != 1 || !strings.Contains(got.errors[0], "context canceled") {
		t.Fatalf("a cancelled turn ended with done=%v errors=%v, want one cancellation error", got.done, got.errors)
	}
}

func TestProbeReportsTheClientAndTheMethodItHadToUse(t *testing.T) {
	signedIn := newProbeOptions(options(acptest.Echo))
	result, err := acpagent.Probe(context.Background(), signedIn, "")
	if err != nil || result.AgentName != "fake-agent" || result.AuthMethod != "" {
		t.Fatalf("signed-in probe = %+v, %v", result, err)
	}

	needsLogin := newProbeOptions(options(acptest.AuthFirst))
	result, err = acpagent.Probe(context.Background(), needsLogin, "")
	if err != nil || result.AuthMethod != "agent-login" {
		t.Fatalf("probe = %+v, %v, want the only agent method used", result, err)
	}

	ambiguous := newProbeOptions(options(acptest.TwoMethods))
	_, err = acpagent.Probe(context.Background(), ambiguous, "")
	var login *acpagent.LoginRequiredError
	if !errors.As(err, &login) || len(login.Methods) != 2 || !strings.Contains(err.Error(), "--auth-method") {
		t.Fatalf("probe error = %v, want the methods to choose from", err)
	}
	if result, err = acpagent.Probe(context.Background(), ambiguous, "oauth"); err != nil || result.AuthMethod != "oauth" {
		t.Fatalf("probe with a chosen method = %+v, %v", result, err)
	}

	terminal := newProbeOptions(options(acptest.TerminalLogin))
	if _, err = acpagent.Probe(context.Background(), terminal, ""); !errors.As(err, &login) {
		t.Fatalf("terminal-only probe error = %v, want LoginRequiredError", err)
	}
}

func newProbeOptions(opts acpagent.Options) acpagent.Options {
	opts.Args = []string{"-test.run=^TestFakeAgentProcess$"}
	return opts
}

func TestAFloodedTurnIsBoundedAndReportsTheDrop(t *testing.T) {
	provider := newProvider(t, options(acptest.Flood))
	events, err := provider.StreamCompletion(context.Background(), conversation())
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	var reported, done bool
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			t.Fatal("flood stalled the turn")
		case event, ok := <-events:
			if !ok {
				if !reported || !done {
					t.Fatalf("flood loss reported=%v, done=%v", reported, done)
				}
				return
			}
			switch event.Type {
			case qgruntime.StreamEventText:
				if len(event.Content) > 1<<20 {
					t.Fatal("oversized update reached the consumer")
				}
			case qgruntime.StreamEventError:
				reported = reported || strings.Contains(event.Error, "dropped")
			case qgruntime.StreamEventDone:
				done = true
			}
		}
	}
}

func TestCloseEndsAnAgentThatIgnoresEOF(t *testing.T) {
	provider := newProvider(t, options(acptest.IgnoresEOF))
	events, err := provider.StreamCompletion(context.Background(), conversation())
	if err != nil {
		t.Fatalf("StreamCompletion: %v", err)
	}
	got := collect(t, events)
	if !strings.Contains(got.text, "alive") {
		t.Fatalf("text = %q, want the agent's answer", got.text)
	}
	done := make(chan error, 1)
	go func() { done <- provider.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Provider.Close hung on an agent ignoring stdin EOF")
	}
}

func TestScrubEnvRemovesOnlyQGVariables(t *testing.T) {
	got := acpagent.ScrubEnv([]string{"PATH=/bin", "QG_API_KEY=secret", "qg_other=1", "QUEBRAGALHO_API_KEY=secret", "GEMINI_API_KEY=theirs", "HOME=/home/u"})
	want := []string{"PATH=/bin", "GEMINI_API_KEY=theirs", "HOME=/home/u"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ScrubEnv = %v, want %v", got, want)
	}
}
