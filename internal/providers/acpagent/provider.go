// Package acpagent is a qgruntime.Provider backed by an official client that
// the user installed and signed in to, driven over the Agent Client Protocol.
//
// The client owns the login and makes the model calls; QG never sees a token.
// The client runs its own tools in the session's working directory, outside
// qg's sandbox: whatever it does without asking (reading files, searching)
// is not governed by qg. What it asks permission for follows qg's permission
// mode (see package acpclient), and qg's subagent MCP server is offered to it.
package acpagent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/providerio"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const defaultIdleTimeout = 2 * time.Minute

// maxPendingEvents bounds undrained stream events and maxBufferedChars bounds
// their total text. A prompt handler runs on the client's read loop, so push
// must never block it; excess events are counted and reported.
const (
	maxPendingEvents = 256
	maxBufferedChars = 1 << 20
)

// Spec says which official client to run and how to help the user with it.
type Spec struct {
	ProviderID string
	// Name is the display name used in messages.
	Name    string
	Command string
	Args    []string
	// InstallHint and LoginHint complete the messages for a missing client and
	// for a client that is not signed in.
	InstallHint string
	LoginHint   string
	// AuthMethod is the agent-handled authentication method picked when the
	// provider was connected. It is replayed if the client asks to authenticate
	// again after it restarts.
	AuthMethod string
}

// SpecFor builds the Spec of a catalog entry for an official client. authMethod
// is the method the profile was connected with, if any.
func SpecFor(descriptor providercatalog.Descriptor, authMethod string) (Spec, error) {
	if descriptor.Agent == nil {
		return Spec{}, fmt.Errorf("%s does not sign in through an official client", descriptor.ID)
	}
	return Spec{
		ProviderID:  descriptor.ID,
		Name:        descriptor.Name,
		Command:     descriptor.Agent.Command,
		Args:        append([]string(nil), descriptor.Agent.Args...),
		InstallHint: descriptor.Agent.InstallHintText(),
		LoginHint:   descriptor.Agent.LoginHintText(),
		AuthMethod:  strings.TrimSpace(authMethod),
	}, nil
}

type Options struct {
	Spec
	// Cwd is the working directory of every session; the process directory by
	// default.
	Cwd string
	// Env is the base environment of the client; the process environment by
	// default. Variables that belong to QG are removed from it.
	Env           []string
	ClientVersion string
	IdleTimeout   time.Duration
	// LookPath resolves Command; exec.LookPath by default.
	LookPath func(string) (string, error)
	Model    string
	Account  string
}

// NotInstalledError means the official client is not on PATH.
type NotInstalledError struct{ Spec Spec }

func (e *NotInstalledError) Error() string {
	if e.Spec.InstallHint != "" {
		return i18n.T(i18n.FinalACPNotInstalledHint, e.Spec.Name, e.Spec.Command, e.Spec.InstallHint)
	}
	return i18n.T(i18n.FinalACPNotInstalled, e.Spec.Name, e.Spec.Command)
}

// LoginRequiredError means the client is installed but not signed in, or
// offers several ways to sign in and none was chosen.
type LoginRequiredError struct {
	Spec    Spec
	Methods []acpclient.AuthMethod
}

func (e *LoginRequiredError) Error() string {
	if len(e.Methods) > 1 {
		ids := make([]string, 0, len(e.Methods))
		for _, method := range e.Methods {
			ids = append(ids, method.ID)
		}
		if e.Spec.LoginHint != "" {
			return i18n.T(i18n.FinalACPLoginHintMethods, e.Spec.Name, e.Spec.LoginHint, strings.Join(ids, ", "))
		}
		return i18n.T(i18n.FinalACPLoginMethods, e.Spec.Name, strings.Join(ids, ", "))
	}
	if e.Spec.LoginHint != "" {
		return i18n.T(i18n.FinalACPLoginHint, e.Spec.Name, e.Spec.LoginHint)
	}
	return i18n.T(i18n.FinalACPLoginRequired, e.Spec.Name)
}

type Provider struct {
	options Options

	mu       sync.Mutex
	client   *acpclient.Client
	init     acpclient.InitializeResult
	active   int
	idle     *time.Timer
	cleanups sync.WaitGroup
	closed   bool

	commandQuotaMu sync.Mutex
	commandQuota   providerquota.Snapshot
	commandQuotaAt time.Time

	clientToolMu     sync.Mutex
	clientToolEvents int
}

var _ qgruntime.Provider = (*Provider)(nil)

func New(options Options) (*Provider, error) {
	if strings.TrimSpace(options.Command) == "" {
		return nil, errors.New("acpagent: no client command")
	}
	if options.IdleTimeout <= 0 {
		options.IdleTimeout = defaultIdleTimeout
	}
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	return &Provider{options: options}, nil
}

func (p *Provider) ClientToolEvents() int {
	p.clientToolMu.Lock()
	defer p.clientToolMu.Unlock()
	return p.clientToolEvents
}

// Close ends the client process.
func (p *Provider) Close() error {
	p.mu.Lock()
	p.closed = true
	client := p.client
	p.client = nil
	if p.idle != nil {
		p.idle.Stop()
	}
	p.mu.Unlock()
	p.cleanups.Wait()
	if client != nil {
		return client.Close()
	}
	return nil
}

func (p *Provider) StreamCompletion(ctx context.Context, request qgruntime.CompletionRequest) (<-chan qgruntime.StreamEvent, error) {
	client, init, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	session, err := p.newSession(ctx, client, init, request)
	if err != nil {
		p.release()
		return nil, err
	}
	var denialMu sync.Mutex
	var denied bool
	var deniedTitle string
	var sawVisibleText bool
	client.SetPermissionHandler(session, func(permCtx context.Context, req acpclient.PermissionRequest) (acpclient.PermissionChoice, error) {
		choice, err := p.decidePermission(permCtx, request, req)
		if choice == acpclient.PermissionRejectOnce || choice == acpclient.PermissionRejectAlways || choice == acpclient.PermissionCancelled {
			denialMu.Lock()
			if !denied {
				denied = true
				deniedTitle = strings.TrimSpace(req.Title)
				if deniedTitle == "" {
					deniedTitle = strings.TrimSpace(req.Name)
				}
			}
			denialMu.Unlock()
		}
		return choice, err
	})
	p.applyPermissionMode(ctx, client, session, request.PermissionMode)
	p.applyReasoningEffort(ctx, client, session, request.ReasoningEffort)
	blocks := promptBlocks(request.Messages, init.AgentCapabilities.PromptCapabilities.Image)

	events := make(chan qgruntime.StreamEvent, 64)
	go func() {
		defer client.RemovePermissionHandler(session)
		queue := newEventQueue()
		forwarded := make(chan struct{})
		go func() {
			defer close(forwarded)
			queue.drain(func(event qgruntime.StreamEvent) { providerio.SendEvent(ctx, events, event) })
		}()

		var firstMu sync.Mutex
		var firstChunk time.Time
		limitFilter := &limitTextFilter{}
		emitText := func(content string) {
			queue.push(qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: content})
		}
		clientTools := newClientToolTracker()
		toolUpdateSeen := map[string]struct{}{}
		stop, err := client.Prompt(ctx, session, blocks, func(update acpclient.Update) {
			if update.Kind == "tool_call" || update.Kind == "tool_call_update" {
				p.clientToolMu.Lock()
				p.clientToolEvents++
				p.clientToolMu.Unlock()
			}
			clientTools.record(update)
			if event, ok := streamEvent(update, toolUpdateSeen); ok {
				if event.Type == qgruntime.StreamEventText && strings.TrimSpace(event.Content) != "" {
					denialMu.Lock()
					sawVisibleText = true
					denialMu.Unlock()
				}
				if event.Content != "" && (event.Type == qgruntime.StreamEventText || event.Type == qgruntime.StreamEventReasoning) {
					firstMu.Lock()
					if firstChunk.IsZero() {
						firstChunk = time.Now()
					}
					firstMu.Unlock()
				}
				if event.Type == qgruntime.StreamEventText {
					limitFilter.text(event.Content, emitText)
					return
				}
				limitFilter.flush(emitText)
				queue.push(event)
			}
		})
		toolsUsed := clientTools.snapshot()
		limitFilter.finish(err != nil && p.isUsageLimitError(err), emitText)
		denialMu.Lock()
		permissionDenied := err == nil && denied && !sawVisibleText
		deniedTool := deniedTitle
		denialMu.Unlock()
		if permissionDenied {
			clientName := strings.TrimSpace(p.options.Name)
			if clientName == "" {
				clientName = strings.TrimSpace(p.options.ProviderID)
			}
			queue.push(qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: i18n.T(i18n.FinalACPDeniedPermission, clientName, deniedTool)})
		}
		p.commandQuotaMu.Lock()
		p.commandQuota = providerquota.Snapshot{}
		p.commandQuotaAt = time.Time{}
		p.commandQuotaMu.Unlock()
		if err == nil {
			firstMu.Lock()
			first := firstChunk
			firstMu.Unlock()
			if usageEvent := p.usageSnapshot(client, session, first); usageEvent != nil {
				queue.push(*usageEvent)
			}
		}
		queue.close()
		<-forwarded

		switch {
		case ctx.Err() != nil:
			providerio.SendEvent(ctx, events, qgruntime.StreamEvent{Type: qgruntime.StreamEventError, Error: "provider stream error: " + ctx.Err().Error(), ClientTools: toolsUsed})
		case err != nil:
			event := qgruntime.StreamEvent{Type: qgruntime.StreamEventError, Error: p.describe(err), ClientTools: toolsUsed}
			if !p.isUsageLimitError(err) {
				event.Err = err
			}
			providerio.SendEvent(ctx, events, event)
		default:
			reason := finishReason(stop)
			if permissionDenied {
				reason = qgruntime.FinishReasonPermissionDenied
			}
			providerio.SendEvent(ctx, events, qgruntime.StreamEvent{Type: qgruntime.StreamEventDone, FinishReason: reason, ClientTools: toolsUsed})
		}
		close(events)
		p.mu.Lock()
		cleanup := !p.closed
		if cleanup {
			p.cleanups.Add(1)
		}
		p.mu.Unlock()
		if cleanup && init.CanCloseSessions() {
			// Every request is a fresh session, so free it rather than let the
			// client keep a copy of the whole history per turn.
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = client.CloseSession(closeCtx, session)
			cancel()
		}
		client.ForgetSession(session)
		p.release()
		if cleanup {
			p.cleanups.Done()
		}
	}()
	return events, nil
}

func (p *Provider) describe(err error) string {
	if acpclient.IsAuthRequired(err) {
		return (&LoginRequiredError{Spec: p.options.Spec}).Error()
	}
	var rpc *acpclient.Error
	if errors.As(err, &rpc) {
		message := strings.TrimSpace(rpc.Message)
		if text, ok := p.limitText(message); ok {
			return text
		}
		if message != "" {
			return fmt.Sprintf("%s: %s", p.options.Name, message)
		}
	}
	return fmt.Sprintf("%s: %s", p.options.Name, err.Error())
}

func finishReason(stop string) string {
	switch stop {
	case "max_tokens":
		return qgruntime.FinishReasonLength
	case "refusal":
		return qgruntime.FinishReasonContentFilter
	default:
		return ""
	}
}

type clientToolTracker struct {
	mu   sync.Mutex
	list []qgruntime.ClientToolUse
	byID map[string]int
}

func newClientToolTracker() *clientToolTracker {
	return &clientToolTracker{byID: map[string]int{}}
}

func clientToolTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "succeeded", "success", "ok", "failed", "error", "cancelled", "canceled":
		return true
	}
	return false
}

func (tracker *clientToolTracker) setStatus(index int, status string) {
	status = strings.TrimSpace(status)
	if status == "" || clientToolTerminal(tracker.list[index].Status) {
		return
	}
	tracker.list[index].Status = status
}

func (tracker *clientToolTracker) record(update acpclient.Update) {
	if update.Kind != "tool_call" && update.Kind != "tool_call_update" {
		return
	}
	title := strings.TrimSpace(update.Title)
	id := strings.TrimSpace(update.ToolCallID)
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if id != "" {
		if index, ok := tracker.byID[id]; ok {
			if title != "" && strings.TrimSpace(tracker.list[index].Title) == "" {
				tracker.list[index].Title = title
			}
			tracker.setStatus(index, update.Status)
			return
		}
	}
	if update.Kind == "tool_call_update" && id == "" && title != "" {
		for index := range tracker.list {
			if tracker.list[index].Title == title {
				if id != "" {
					tracker.byID[id] = index
				}
				tracker.setStatus(index, update.Status)
				return
			}
		}
	}
	if len(tracker.list) >= qgruntime.MaxClientToolsPerMessage || (title == "" && id == "") {
		return
	}
	index := len(tracker.list)
	tracker.list = append(tracker.list, qgruntime.ClientToolUse{Title: title, Status: strings.TrimSpace(update.Status)})
	if id != "" {
		tracker.byID[id] = index
	}
}

func (tracker *clientToolTracker) snapshot() []qgruntime.ClientToolUse {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	return qgruntime.NormalizeClientToolUses(tracker.list)
}

func streamEvent(update acpclient.Update, toolUpdateSeen map[string]struct{}) (qgruntime.StreamEvent, bool) {
	switch update.Kind {
	case "agent_message_chunk":
		if update.Text != "" {
			return qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: update.Text}, true
		}
	case "agent_thought_chunk":
		if update.Text != "" {
			return qgruntime.StreamEvent{Type: qgruntime.StreamEventReasoning, Content: update.Text}, true
		}
	case "tool_call":
		if update.Title != "" {
			return qgruntime.StreamEvent{Type: qgruntime.StreamEventReasoning, Content: "→ " + update.Title + "\n"}, true
		}
	case "tool_call_update":
		if line := toolCallUpdateEvidence(update, toolUpdateSeen); line != "" {
			return qgruntime.StreamEvent{Type: qgruntime.StreamEventReasoning, Content: line}, true
		}
	}
	return qgruntime.StreamEvent{}, false
}

func toolCallUpdateEvidence(update acpclient.Update, seen map[string]struct{}) string {
	status := strings.TrimSpace(update.Status)
	text := strings.TrimSpace(update.Text)
	terminal := false
	switch strings.ToLower(status) {
	case "completed", "complete", "succeeded", "success", "ok", "failed", "error", "cancelled", "canceled":
		terminal = true
	}
	if !terminal {
		return ""
	}
	if id := strings.TrimSpace(update.ToolCallID); id != "" && seen != nil {
		if _, ok := seen[id]; ok {
			return ""
		}
		seen[id] = struct{}{}
	}
	if runes := []rune(text); len(runes) > 1000 {
		text = string(runes[:1000]) + "…"
	}
	label := strings.TrimSpace(update.Title)
	if status != "" {
		if label != "" {
			label += " (" + status + ")"
		} else {
			label = status
		}
	}
	if label == "" {
		label = text
		text = ""
	}
	line := "→ " + label
	if text != "" {
		line += ": " + text
	}
	return line + "\n"
}

func (p *Provider) usageSnapshot(client *acpclient.Client, session string, firstChunk time.Time) *qgruntime.StreamEvent {
	promptUsage, _ := client.SessionPromptUsage(session)
	ctxInfo, _ := client.SessionUsage(session)
	input := promptUsage.InputTokens + promptUsage.CachedReadTokens + promptUsage.CachedWriteTokens
	output := promptUsage.OutputTokens + promptUsage.ThoughtTokens
	reasoning := promptUsage.ThoughtTokens
	if input < 0 {
		input = 0
	}
	if output < 0 {
		output = 0
	}
	if reasoning < 0 {
		reasoning = 0
	}
	if reasoning > output {
		reasoning = output
	}
	if input == 0 && output == 0 && ctxInfo.Used == 0 && ctxInfo.Size == 0 {
		return nil
	}
	var elapsed time.Duration
	if !firstChunk.IsZero() {
		elapsed = time.Since(firstChunk)
	}
	modelID := strings.TrimSpace(ctxInfo.ModelID)
	if modelID == "" {
		if choice := acpclient.ModelConfigOption(client.SessionConfigOptions(session)); choice != nil {
			if current := strings.TrimSpace(choice.CurrentValue); current != "" && !strings.EqualFold(current, "default") {
				modelID = current
			}
		}
	}
	if modelID == "" {
		if want := strings.TrimSpace(p.options.Model); want != "" && !strings.EqualFold(want, "default") {
			modelID = want
		}
	}
	providerID := strings.TrimSpace(p.options.ProviderID)
	if providerID == "" {
		providerID = strings.TrimSpace(p.options.Name)
	}
	if ctxInfo.Size > 0 {
		clientID := ""
		if choice := acpclient.ModelConfigOption(client.SessionConfigOptions(session)); choice != nil {
			clientID = strings.TrimSpace(choice.CurrentValue)
		}
		if clientID == "" {
			clientID = strings.TrimSpace(p.options.Model)
		}
		RememberAgentWindow(providerID, clientID, ctxInfo.ModelID, ctxInfo.Size)
	}
	return &qgruntime.StreamEvent{
		Type: qgruntime.StreamEventUsage,
		Usage: qgruntime.Usage{
			ModelID:           modelID,
			Elapsed:           elapsed,
			InputTokens:       input,
			PromptTokens:      input,
			CachedInputTokens: promptUsage.CachedReadTokens,
			CacheWriteTokens:  promptUsage.CachedWriteTokens,
			OutputTokens:      output,
			CompletionTokens:  output,
			ReasoningTokens:   reasoning,
			ContextUsed:       ctxInfo.Used,
			ContextWindow:     ctxInfo.Size,
		},
	}
}

// acquire returns a live client, starting and initializing one when needed,
// and marks it in use until release.
func (p *Provider) acquire(ctx context.Context) (*acpclient.Client, acpclient.InitializeResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, acpclient.InitializeResult{}, errors.New("acpagent: provider is closed")
	}
	if p.client != nil {
		select {
		case <-p.client.Done():
			p.client = nil
		default:
		}
	}
	if p.client == nil {
		client, init, err := p.start(ctx)
		if err != nil {
			return nil, acpclient.InitializeResult{}, err
		}
		p.client, p.init = client, init
	}
	if p.idle != nil {
		p.idle.Stop()
	}
	p.active++
	return p.client, p.init, nil
}

func (p *Provider) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active--
	if p.active > 0 || p.client == nil {
		return
	}
	client := p.client
	p.idle = time.AfterFunc(p.options.IdleTimeout, func() {
		p.mu.Lock()
		if p.active != 0 || p.client != client {
			p.mu.Unlock()
			return
		}
		// Serialize idle teardown with Close so shutdown cannot return
		// while this process is still alive.
		_ = client.Close()
		p.client = nil
		p.mu.Unlock()
	})
}

func (p *Provider) start(ctx context.Context) (*acpclient.Client, acpclient.InitializeResult, error) {
	return startClient(ctx, p.options)
}

func startClient(ctx context.Context, options Options) (*acpclient.Client, acpclient.InitializeResult, error) {
	path, err := options.LookPath(options.Command)
	if err != nil {
		return nil, acpclient.InitializeResult{}, &NotInstalledError{Spec: options.Spec}
	}
	if !filepath.IsAbs(path) {
		return nil, acpclient.InitializeResult{}, fmt.Errorf("%s: refused a relative client path %q; the client must resolve to an absolute path", options.Name, path)
	}
	cwd := options.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	env := options.Env
	if env == nil {
		env = os.Environ()
	}
	env, err = agentaccounts.Env(options.ProviderID, options.Account, env)
	if err != nil {
		return nil, acpclient.InitializeResult{}, err
	}
	client, err := acpclient.Start(acpclient.Launch{Command: path, Args: options.Args, Env: ScrubEnv(env), Dir: cwd})
	if err != nil {
		return nil, acpclient.InitializeResult{}, fmt.Errorf("%s: %w", options.Name, err)
	}
	init, err := client.Initialize(ctx, acpclient.ClientInfo{Name: "qg", Title: "Quebra Galho", Version: options.ClientVersion})
	if err != nil {
		_ = client.Close()
		return nil, acpclient.InitializeResult{}, fmt.Errorf("%s: %w", options.Name, err)
	}
	return client, init, nil
}

// newSession opens a session, authenticating once with the method chosen at
// connect time when the client asks for a login.
func (p *Provider) newSession(ctx context.Context, client *acpclient.Client, init acpclient.InitializeResult, request qgruntime.CompletionRequest) (string, error) {
	servers := subagentServers(p.sessionCwd(), request)
	session, _, err := openSession(ctx, client, init, p.options, p.options.AuthMethod, servers)
	if err != nil {
		return "", err
	}
	p.applyProfileModel(ctx, client, session)
	return session, nil
}

func (p *Provider) sessionCwd() string {
	if p.options.Cwd != "" {
		return p.options.Cwd
	}
	cwd, _ := os.Getwd()
	return cwd
}

func subagentServers(cwd string, request qgruntime.CompletionRequest) []acpclient.McpServer {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return nil
	}
	mode := strings.TrimSpace(request.PermissionMode)
	if mode == "" {
		mode = "auto"
	}
	args := []string{"serve", "--mcp", "--subagents", "--cwd", cwd, "--permission-mode", mode, "--depth", strconv.Itoa(request.Depth)}
	if sessionID := strings.TrimSpace(request.SessionID); sessionID != "" {
		args = append(args, "--calling-session-id", sessionID)
	}
	return []acpclient.McpServer{{
		Name:    "qg",
		Command: exe,
		Args:    args,
		Env:     []acpclient.McpEnvVar{{Name: "QG_SUBAGENT_ENV", Value: subagentEnvJSON()}},
	}}
}

func subagentEnvJSON() string {
	values := map[string]*string{}
	for _, key := range []string{"HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"} {
		if value, ok := os.LookupEnv(key); ok {
			value := value
			values[key] = &value
		} else {
			values[key] = nil
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func modeCandidates(mode string) []string {
	switch strings.TrimSpace(mode) {
	case "plan", "spec-draft":
		return []string{"plan", "read-only"}
	case "ask":
		return []string{"default", "read-only"}
	case "auto", "member-auto":
		return []string{"auto", "acceptEdits", "agent", "workspace-write"}
	case "unsafe":
		return []string{"bypassPermissions", "agent-full-access"}
	}
	return nil
}

func (p *Provider) applyPermissionMode(ctx context.Context, client *acpclient.Client, session string, mode string) {
	candidates := modeCandidates(mode)
	if len(candidates) == 0 {
		return
	}
	notApplied := func() {
		if strings.EqualFold(strings.TrimSpace(mode), "unsafe") {
			return
		}
		client.Note("permission mode " + strings.TrimSpace(mode) + " not offered by " + p.options.Name + "; using the client default")
	}
	choice := acpclient.ModeConfigOption(client.SessionConfigOptions(session))
	if choice == nil {
		notApplied()
		return
	}
	id := strings.TrimSpace(choice.ID)
	if id == "" {
		notApplied()
		return
	}
	for _, candidate := range candidates {
		for _, offered := range choice.Options {
			value := strings.TrimSpace(offered.Value)
			if value == "" || !strings.EqualFold(value, candidate) {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(choice.CurrentValue), value) {
				return
			}
			if _, err := client.SetConfigOption(ctx, session, id, value); err != nil {
				client.Note("could not set mode " + value + ": " + err.Error())
			}
			return
		}
	}
	notApplied()
}

func isOfferedQGSubagent(cwd string, request qgruntime.CompletionRequest, req acpclient.PermissionRequest) bool {
	mcpServer := strings.TrimSpace(req.MCPServer)
	mcpTool := strings.TrimSpace(req.MCPTool)
	var isSubagent bool
	if mcpServer != "" || mcpTool != "" {
		isSubagent = mcpServer == "qg" && (mcpTool == "subagent" || mcpTool == "subagent_wait")
	} else {
		isSubagent = strings.TrimSpace(req.Name) == "mcp__qg__subagent" ||
			strings.TrimSpace(req.Title) == "mcp__qg__subagent" ||
			strings.TrimSpace(req.Name) == "mcp__qg__subagent_wait" ||
			strings.TrimSpace(req.Title) == "mcp__qg__subagent_wait"
	}
	if !isSubagent {
		return false
	}
	for _, server := range subagentServers(cwd, request) {
		if server.Name == "qg" {
			return true
		}
	}
	return false
}

func (p *Provider) decidePermission(ctx context.Context, request qgruntime.CompletionRequest, req acpclient.PermissionRequest) (acpclient.PermissionChoice, error) {
	if (strings.TrimSpace(request.PermissionMode) != "ask" || request.OnPermissionRequest == nil) && isOfferedQGSubagent(p.sessionCwd(), request, req) {
		return acpclient.PermissionAllowOnce, nil
	}
	switch strings.TrimSpace(request.PermissionMode) {
	case "plan", "spec-draft":
		return acpclient.PermissionRejectOnce, nil
	case "unsafe":
		return acpclient.PermissionAllowOnce, nil
	case "ask", "auto", "member-auto":
	default:
		return acpclient.PermissionRejectOnce, nil
	}
	if request.OnPermissionRequest == nil {
		return acpclient.PermissionRejectOnce, nil
	}
	decisions := []string{"allow", "deny"}
	for _, option := range req.Options {
		if option.Kind == "allow_always" {
			decisions = append(decisions, "allow_for_session")
			break
		}
	}
	decision, err := request.OnPermissionRequest(ctx, qgruntime.PermissionRequest{
		ToolCallID:         req.ToolCallID,
		ProviderName:       p.options.Name,
		ToolName:           req.Name,
		Title:              req.Title,
		Kind:               req.Kind,
		Detail:             req.Detail,
		PermissionMode:     request.PermissionMode,
		AvailableDecisions: decisions,
	})
	if err != nil {
		if ctx.Err() != nil {
			return acpclient.PermissionCancelled, nil
		}
		return acpclient.PermissionRejectOnce, nil
	}
	switch strings.TrimSpace(decision.Action) {
	case "allow", "allow_with_strict_auto_review":
		return acpclient.PermissionAllowOnce, nil
	case "allow_for_session", "always_allow":
		return acpclient.PermissionAllowAlways, nil
	case "cancel":
		return acpclient.PermissionCancelled, nil
	default:
		return acpclient.PermissionRejectOnce, nil
	}
}

func (p *Provider) applyProfileModel(ctx context.Context, client *acpclient.Client, session string) {
	want := strings.TrimSpace(p.options.Model)
	if want == "" || strings.EqualFold(want, "default") {
		return
	}
	options := client.SessionConfigOptions(session)
	choice := acpclient.ModelConfigOption(options)
	if choice == nil {
		return
	}
	if strings.EqualFold(strings.TrimSpace(choice.CurrentValue), want) {
		return
	}
	for _, candidate := range choice.Options {
		if strings.TrimSpace(candidate.Value) == want {
			if _, err := client.SetConfigOption(ctx, session, choice.ID, want); err != nil {
				client.Note("could not set model " + want + ": " + err.Error())
			}
			return
		}
	}
	client.Note("model " + want + " not offered by " + p.options.Name + "; using the client default")
}

func (p *Provider) applyReasoningEffort(ctx context.Context, client *acpclient.Client, session string, want string) {
	options := client.SessionConfigOptions(session)
	thought := acpclient.ThoughtLevelOption(options)
	if thought == nil {
		return
	}
	id := strings.TrimSpace(thought.ID)
	if id == "" {
		return
	}
	current := strings.TrimSpace(thought.CurrentValue)
	offered := map[string]string{}
	hasDefault := false
	for _, candidate := range thought.Options {
		value := strings.TrimSpace(candidate.Value)
		if value == "" {
			continue
		}
		if strings.EqualFold(value, "default") {
			hasDefault = true
		}
		lower := strings.ToLower(value)
		if _, ok := offered[lower]; !ok {
			offered[lower] = value
		}
	}
	wantTrim := strings.TrimSpace(want)
	if wantTrim == "" || strings.EqualFold(wantTrim, "auto") || strings.EqualFold(wantTrim, "default") {
		if !hasDefault {
			return
		}
		if strings.EqualFold(current, "default") {
			return
		}
		defVal := "default"
		if v, ok := offered["default"]; ok {
			defVal = v
		}
		if _, err := client.SetConfigOption(ctx, session, id, defVal); err != nil {
			client.Note("could not set reasoning effort default: " + err.Error())
		}
		return
	}
	lowWant := strings.ToLower(wantTrim)
	if strings.EqualFold(current, wantTrim) {
		return
	}
	if v, ok := offered[lowWant]; ok {
		if strings.EqualFold(current, v) {
			return
		}
		if _, err := client.SetConfigOption(ctx, session, id, v); err != nil {
			client.Note("could not set reasoning effort " + wantTrim + ": " + err.Error())
		}
		return
	}
	client.Note("reasoning effort " + wantTrim + " not offered by " + p.options.Name + "; using the client default")
}

// openSession opens a session. When the client asks for a login it
// authenticates with authMethod (or the only method the client offers) and
// returns the method it used; a client that is already signed in uses none.
func openSession(ctx context.Context, client *acpclient.Client, init acpclient.InitializeResult, options Options, authMethod string, servers []acpclient.McpServer) (session string, used string, err error) {
	cwd := options.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	session, err = client.NewSessionWithMcpServers(ctx, cwd, servers)
	if err == nil {
		return session, "", nil
	}
	if !acpclient.IsAuthRequired(err) {
		return "", "", fmt.Errorf("%s: %w", options.Name, err)
	}
	method, ok := chooseAuthMethod(init.AuthMethods, authMethod)
	if !ok {
		return "", "", &LoginRequiredError{Spec: options.Spec, Methods: agentMethods(init.AuthMethods)}
	}
	if err := client.Authenticate(ctx, method); err != nil {
		return "", "", fmt.Errorf("%s: %w", options.Name, err)
	}
	session, err = client.NewSessionWithMcpServers(ctx, cwd, servers)
	if acpclient.IsAuthRequired(err) {
		return "", "", &LoginRequiredError{Spec: options.Spec, Methods: agentMethods(init.AuthMethods)}
	}
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", options.Name, err)
	}
	return session, method, nil
}

// agentMethods keeps the methods the client authenticates by itself; a
// terminal method needs the user to sign in with the client directly.
func agentMethods(methods []acpclient.AuthMethod) []acpclient.AuthMethod {
	var kept []acpclient.AuthMethod
	for _, method := range methods {
		if method.Type == "" || method.Type == "agent" {
			kept = append(kept, method)
		}
	}
	return kept
}

// chooseAuthMethod returns wanted when the client advertises it as an
// agent-handled method; with nothing wanted it returns the only such method.
func chooseAuthMethod(methods []acpclient.AuthMethod, wanted string) (string, bool) {
	candidates := agentMethods(methods)
	for _, method := range candidates {
		if wanted != "" && method.ID == wanted {
			return method.ID, true
		}
	}
	if wanted == "" && len(candidates) == 1 {
		return candidates[0].ID, true
	}
	return "", false
}

// ScrubEnv drops the variables that configure QG itself, so the client never
// inherits a QG credential. The client's own variables are left alone.
func ScrubEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "QG_") || strings.HasPrefix(upper, "QUEBRAGALHO_") {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}

// ProbeResult is what connecting a provider learns about the client. None of it
// is a credential.
type ProbeResult struct {
	AgentName    string
	AgentVersion string
	// AuthMethod is the method that had to be used to sign in, empty when the
	// client was already signed in.
	AuthMethod string
	ModelID    string
	ModelName  string
}

// Probe starts the client, opens a session and, when the client asks for a
// login, authenticates with authMethod (or the only method it offers).
func Probe(ctx context.Context, options Options, authMethod string) (ProbeResult, error) {
	client, init, err := startClient(ctx, options)
	if err != nil {
		return ProbeResult{}, err
	}
	defer client.Close()

	result := ProbeResult{}
	if init.AgentInfo != nil {
		result.AgentName, result.AgentVersion = init.AgentInfo.Name, init.AgentInfo.Version
	}
	session, used, err := openSession(ctx, client, init, options, authMethod, nil)
	if err != nil {
		return ProbeResult{}, err
	}
	if client.Unauthenticated() {
		return ProbeResult{}, &LoginRequiredError{Spec: options.Spec, Methods: agentMethods(init.AuthMethods)}
	}
	result.AuthMethod = used
	choice := acpclient.ModelConfigOption(client.SessionConfigOptions(session))
	if choice != nil {
		current := strings.TrimSpace(choice.CurrentValue)
		if current == "" || strings.EqualFold(current, "default") {
			for _, candidate := range choice.Options {
				value := strings.TrimSpace(candidate.Value)
				if value == "" || strings.EqualFold(value, "default") {
					continue
				}
				current = value
				break
			}
		}
		result.ModelID = current
		for _, candidate := range choice.Options {
			if strings.TrimSpace(candidate.Value) == current {
				result.ModelName = strings.TrimSpace(candidate.Name)
				break
			}
		}
	}
	if init.CanCloseSessions() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = client.CloseSession(closeCtx, session)
		cancel()
	}
	return result, nil
}

type DiscoveredModel struct {
	ID          string
	Name        string
	Description string
}

func DiscoverModels(ctx context.Context, options Options) ([]DiscoveredModel, string, *acpclient.ConfigOption, error) {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	client, init, err := startClient(ctx, options)
	if err != nil {
		return nil, "", nil, err
	}
	defer client.Close()
	cwd := options.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	session, err := client.NewSession(ctx, cwd)
	if err != nil {
		return nil, "", nil, err
	}
	if client.Unauthenticated() {
		return nil, "", nil, &LoginRequiredError{Spec: options.Spec, Methods: agentMethods(init.AuthMethods)}
	}
	wantModel := strings.TrimSpace(options.Model)
	if wantModel != "" && !strings.EqualFold(wantModel, "default") {
		cached := client.SessionConfigOptions(session)
		if modelChoice := acpclient.ModelConfigOption(cached); modelChoice != nil {
			for _, candidate := range modelChoice.Options {
				if strings.TrimSpace(candidate.Value) == wantModel {
					if !strings.EqualFold(strings.TrimSpace(modelChoice.CurrentValue), wantModel) {
						_, _ = client.SetConfigOption(ctx, session, modelChoice.ID, wantModel)
					}
					break
				}
			}
		}
	}
	cached := client.SessionConfigOptions(session)
	var thought *acpclient.ConfigOption
	if found := acpclient.ThoughtLevelOption(cached); found != nil {
		cp := *found
		cp.Options = append([]acpclient.ConfigOptionValue(nil), found.Options...)
		thought = &cp
	}
	if init.CanCloseSessions() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = client.CloseSession(closeCtx, session)
		cancel()
	}
	choice := acpclient.ModelConfigOption(client.SessionConfigOptions(session))
	if choice == nil {
		return nil, "", nil, errors.New(options.Name + ": the client exposed no model option")
	}
	models := make([]DiscoveredModel, 0, len(choice.Options))
	for _, candidate := range choice.Options {
		if strings.TrimSpace(candidate.Value) == "" {
			continue
		}
		models = append(models, DiscoveredModel{ID: candidate.Value, Name: candidate.Name, Description: candidate.Description})
	}
	return models, choice.CurrentValue, thought, nil
}

func promptBlocks(messages []qgruntime.Message, imagesSupported bool) []acpclient.ContentBlock {
	blocks := []acpclient.ContentBlock{acpclient.Text(renderTranscript(messages))}
	if !imagesSupported {
		return blocks
	}
	for _, message := range messages {
		for _, image := range message.Images {
			blocks = append(blocks, acpclient.ContentBlock{
				Type:     "image",
				MimeType: image.MediaType,
				Data:     base64.StdEncoding.EncodeToString(image.Data),
			})
		}
	}
	return blocks
}

const channelNote = "You are running inside the qg command line tool, in the working directory of this session. " +
	"Use your own tools normally; qg asks the user to approve what needs approval. " +
	"The \"qg\" MCP server offers a \"subagent\" tool that delegates a task to a subagent on another provider or model connected in qg, for when the user asks for subagents from another provider or model."

// renderTranscript flattens the conversation into one prompt. Every request
// opens a fresh session, so the client always receives the whole history that
// qg keeps.
func renderTranscript(messages []qgruntime.Message) string {
	var system, conversation []string
	for _, message := range messages {
		content := strings.TrimSpace(message.Content)
		switch message.Role {
		case qgruntime.MessageRoleSystem:
			if content != "" {
				system = append(system, content)
			}
		case qgruntime.MessageRoleUser:
			conversation = append(conversation, "User:\n"+content)
		case qgruntime.MessageRoleAssistant:
			text := content
			for _, call := range message.ToolCalls {
				text += fmt.Sprintf("\n[tool call %s %s]", call.Name, strings.TrimSpace(call.Arguments))
			}
			if tools := qgruntime.NormalizeClientToolUses(message.ClientTools); len(tools) > 0 {
				parts := make([]string, 0, len(tools))
				for _, tool := range tools {
					label := tool.Title
					if status := clientToolStatusLabel(tool.Status); status != "" {
						label += " (" + status + ")"
					}
					parts = append(parts, label)
				}
				text += "\nFerramentas usadas: " + strings.Join(parts, "; ")
			}
			conversation = append(conversation, "Assistant:\n"+strings.TrimSpace(text))
		case qgruntime.MessageRoleTool:
			conversation = append(conversation, "Tool result:\n"+content)
		}
	}
	var out strings.Builder
	out.WriteString(channelNote)
	if len(system) > 0 {
		out.WriteString("\n\n<instructions>\n" + strings.Join(system, "\n\n") + "\n</instructions>")
	}
	out.WriteString("\n\n" + strings.Join(conversation, "\n\n"))
	out.WriteString("\n\nReply as the assistant to the last user message.")
	return out.String()
}

func clientToolStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return ""
	case "completed", "complete", "succeeded", "success", "ok":
		return i18n.T(i18n.FinalACPToolStatusCompleted)
	case "failed", "error":
		return i18n.T(i18n.FinalACPToolStatusFailed)
	case "pending", "in_progress", "running":
		return ""
	default:
		return strings.TrimSpace(status)
	}
}

type eventQueue struct {
	mu       sync.Mutex
	events   []qgruntime.StreamEvent
	tail     strings.Builder
	chars    int
	dropped  int
	closed   bool
	wake     chan struct{}
	closeCh  chan struct{}
	closeOne sync.Once
}

func newEventQueue() *eventQueue {
	return &eventQueue{wake: make(chan struct{}, 1), closeCh: make(chan struct{})}
}

func (q *eventQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Only text and reasoning events enter this queue. Bound bytes as well as
// count, without repeatedly copying a growing string on the read goroutine.
func (q *eventQueue) push(event qgruntime.StreamEvent) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	n := len(q.events)
	merge := n > 0 && q.events[n-1].Type == event.Type
	switch {
	case q.chars+len(event.Content) > maxBufferedChars || (!merge && n >= maxPendingEvents):
		q.dropped++
	case merge:
		last := &q.events[n-1]
		if q.tail.Len() == 0 {
			q.tail.WriteString(last.Content)
		}
		q.tail.WriteString(event.Content)
		last.Content = q.tail.String()
		q.chars += len(event.Content)
	default:
		q.tail.Reset()
		q.events = append(q.events, event)
		q.chars += len(event.Content)
	}
	q.mu.Unlock()
	q.signal()
}

func (q *eventQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.closeOne.Do(func() { close(q.closeCh) })
	q.signal()
}

// drain hands every event to send, in order, until the queue is closed and
// empty. Dropped events surface as one error event, so a flooded turn ends
// loudly instead of silently losing its tail.
func (q *eventQueue) drain(send func(qgruntime.StreamEvent)) {
	for {
		q.mu.Lock()
		batch, closed, dropped := q.events, q.closed, q.dropped
		q.events = nil
		q.tail.Reset()
		q.chars = 0
		q.dropped = 0
		q.mu.Unlock()
		for _, event := range batch {
			send(event)
		}
		if dropped > 0 {
			send(qgruntime.StreamEvent{Type: qgruntime.StreamEventError, Error: fmt.Sprintf("acpagent: dropped %d stream events from a flooded agent turn", dropped), Err: errEventsDropped})
			send(qgruntime.StreamEvent{Type: qgruntime.StreamEventText, Content: fmt.Sprintf("\n[qg: dropped %d upstream events; the agent flooded]\n", dropped)})
		}
		if len(batch) == 0 {
			if closed {
				return
			}
			select {
			case <-q.wake:
			case <-q.closeCh:
			}
		}
	}
}

var errEventsDropped = errors.New("acpagent: stream events dropped under flood")
