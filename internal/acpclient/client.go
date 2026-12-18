// Package acpclient is a minimal Agent Client Protocol client: it launches an
// ACP agent that the user installed (for example the official Gemini CLI in
// ACP mode), performs the handshake and runs prompt turns over stdio.
//
// The client advertises no filesystem or terminal capability. Permission
// requests are handed to the registered permission handler, if any, and are
// rejected when there is none, so the agent gets no file
// access and no terminal from this client. What the agent
// does on its own, with its own tools, is outside this package. Authentication
// stays with the agent: the user logs in with the official client itself, and
// this package never sees or stores a credential.
//
// Protocol shapes follow the public ACP specification at
// agentclientprotocol.com (protocol v1).
package acpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	protocolVersion = 1

	codeMethodNotFound = -32601
	// CodeAuthRequired is the ACP error code for a request that needs the user
	// to authenticate with the agent first.
	CodeAuthRequired = -32000

	cancelGrace = 5 * time.Second
	closeGrace  = 2 * time.Second
	stderrTail  = 4 << 10

	// maxLineBytes bounds one JSON-RPC line from the agent. A line past it is
	// discarded up to its newline and recorded, never buffered whole: a
	// misbehaving agent must not be able to grow this process without limit.
	maxLineBytes     = 4 << 20
	maxProtocolNotes = 32
	// writeQueueSize bounds outbound messages waiting for the agent to read
	// its stdin. Responses to the agent's requests are produced on the read
	// loop, so they must never block it.
	writeQueueSize = 64
)

// Launch describes how to start the agent. Command is resolved without a shell
// and Args are passed verbatim.
type Launch struct {
	Command string
	Args    []string
	// Env is the complete environment of the agent process.
	Env []string
	Dir string
}

// ClientInfo identifies this client to the agent.
type ClientInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
}

type AuthMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Type is "agent" (the default) or "terminal".
	Type string `json:"type,omitempty"`
}

type PromptCapabilities struct {
	Image bool `json:"image,omitempty"`
}

type ConfigOptionValue struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type ConfigOption struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Description  string              `json:"description,omitempty"`
	Category     string              `json:"category,omitempty"`
	Type         string              `json:"type"`
	CurrentValue string              `json:"currentValue"`
	Options      []ConfigOptionValue `json:"options"`
}

type AgentInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
}

type InitializeResult struct {
	ProtocolVersion   int          `json:"protocolVersion"`
	AgentInfo         *AgentInfo   `json:"agentInfo,omitempty"`
	AuthMethods       []AuthMethod `json:"authMethods,omitempty"`
	AgentCapabilities struct {
		PromptCapabilities  PromptCapabilities `json:"promptCapabilities"`
		Quota               json.RawMessage    `json:"quota"`
		SessionCapabilities struct {
			// Close is non-null when the agent supports session/close.
			Close json.RawMessage `json:"close"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"`
}

func (r InitializeResult) SupportsQuota() bool {
	trimmed := strings.TrimSpace(string(r.AgentCapabilities.Quota))
	return trimmed != "" && trimmed != "null"
}

type QuotaMeter struct {
	MeterID     string    `json:"meterId"`
	Label       string    `json:"label"`
	UsedPercent *float64  `json:"usedPercent"`
	Used        *float64  `json:"used"`
	Limit       *float64  `json:"limit"`
	Remaining   *float64  `json:"remaining"`
	Unit        string    `json:"unit"`
	Window      string    `json:"window"`
	ResetsAt    time.Time `json:"resetsAt"`
	Status      string    `json:"status"`
	Disabled    bool      `json:"disabled"`
}

type QuotaPool struct {
	PoolID      string       `json:"poolId"`
	Label       string       `json:"label"`
	Description string       `json:"description"`
	URL         string       `json:"url"`
	State       string       `json:"state"`
	Meters      []QuotaMeter `json:"meters"`
}

type QuotaSnapshot struct {
	Pools []QuotaPool `json:"pools"`
}

// CanCloseSessions reports whether the agent supports session/close.
func (r InitializeResult) CanCloseSessions() bool {
	raw := strings.TrimSpace(string(r.AgentCapabilities.SessionCapabilities.Close))
	return raw != "" && raw != "null"
}

// ContentBlock is one piece of a prompt: text, or an image when the agent
// advertises promptCapabilities.image.
type ContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"`
}

func Text(text string) ContentBlock { return ContentBlock{Type: "text", Text: text} }

// Update is the part of a session/update notification the client uses.
type Update struct {
	// Kind is the sessionUpdate discriminator: agent_message_chunk,
	// agent_thought_chunk, tool_call, tool_call_update, plan, usage_update, ...
	Kind string
	// Text carries the text of message and thought chunks.
	Text string
	// Title carries the title of a tool_call.
	Title string
	// ToolCallID carries the id of a tool_call or tool_call_update.
	ToolCallID string
	// Status carries the status of a tool_call_update.
	Status string
}

type SessionContextInfo struct {
	Used         int
	Size         int
	HasCost      bool
	CostAmount   float64
	CostCurrency string
	ModelID      string
}

type PromptUsage struct {
	InputTokens       int
	OutputTokens      int
	CachedReadTokens  int
	CachedWriteTokens int
	TotalTokens       int
	ThoughtTokens     int
}

// Error is a JSON-RPC error returned by the agent.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("acp error %d: %s", e.Code, e.Message) }

// IsAuthRequired reports whether err is the agent asking for a login.
func IsAuthRequired(err error) bool {
	var rpc *Error
	return errors.As(err, &rpc) && rpc.Code == CodeAuthRequired
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Client is a live connection to one agent process.
type Client struct {
	stdin    io.WriteCloser
	stderr   *tailBuffer
	outbound chan []byte
	killTree func()

	mu       sync.Mutex
	nextID   int64
	pending  map[int64]chan message
	handlers map[string]func(Update)

	sessionsMu         sync.Mutex
	sessionConfigs     map[string][]ConfigOption
	sessionUsage       map[string]SessionContextInfo
	sessionPromptUsage map[string]PromptUsage

	notesMu sync.Mutex
	notes   []string

	authMu    sync.Mutex
	authKind  string
	authState string

	permMu       sync.Mutex
	permSessions map[string]*permissionSession
	quotaMu      sync.Mutex
	quota        QuotaSnapshot
	quotaAt      time.Time

	done      chan struct{}
	closeOnce sync.Once
}

// Start launches the agent. The process lives until Close or until it exits.
func Start(launch Launch) (*Client, error) {
	if strings.TrimSpace(launch.Command) == "" {
		return nil, errors.New("acpclient: empty agent command")
	}
	cmd := exec.Command(launch.Command, launch.Args...)
	cmd.Dir = launch.Dir
	cmd.Env = launch.Env
	// Own both pipes: Cmd.Wait must not close stdout while a final reply is
	// being read, or wait on a writer stalled in an inherited stdin.
	input, stdin, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer input.Close()
	stdout, output, err := os.Pipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	defer output.Close()
	stderr := &tailBuffer{limit: stderrTail}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, output, stderr
	cmd.WaitDelay = 250 * time.Millisecond // descendants can inherit stderr too
	terminate, err := startAgentProcess(cmd)
	if err != nil {
		stdin.Close()
		stdout.Close()
		return nil, fmt.Errorf("start %s: %w", launch.Command, err)
	}
	client := &Client{
		stdin:              stdin,
		stderr:             stderr,
		killTree:           sync.OnceFunc(terminate),
		outbound:           make(chan []byte, writeQueueSize),
		pending:            make(map[int64]chan message),
		permSessions:       make(map[string]*permissionSession),
		handlers:           make(map[string]func(Update)),
		sessionConfigs:     make(map[string][]ConfigOption),
		sessionUsage:       make(map[string]SessionContextInfo),
		sessionPromptUsage: make(map[string]PromptUsage),
		done:               make(chan struct{}),
	}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		client.readLoop(stdout)
	}()
	go client.writeLoop()
	go func() {
		_ = cmd.Wait()
		client.killTree()
		select {
		case <-readDone:
		case <-time.After(250 * time.Millisecond):
		}
		close(client.done)
		_ = stdout.Close()
		_ = stdin.Close()
	}()
	return client, nil
}

// Done is closed when the agent process has gone away.
func (c *Client) Done() <-chan struct{} { return c.done }

// Diagnostics returns the tail of the agent's stderr and the protocol
// problems recorded while reading, for error messages.
func (c *Client) Diagnostics() string {
	parts := []string{strings.TrimSpace(c.stderr.String())}
	c.notesMu.Lock()
	parts = append(parts, c.notes...)
	c.notesMu.Unlock()
	return strings.Join(nonEmpty(parts), "; ")
}

func nonEmpty(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (c *Client) noteProtocol(format string, args ...any) {
	c.notesMu.Lock()
	defer c.notesMu.Unlock()
	if len(c.notes) >= maxProtocolNotes {
		return
	}
	c.notes = append(c.notes, fmt.Sprintf(format, args...))
}

func (c *Client) Note(text string) {
	c.noteProtocol("%s", text)
}

func (c *Client) readLoop(stdout io.Reader) {
	reader := bufio.NewReaderSize(stdout, 32<<10)
	var line []byte
	oversized := false
	for {
		chunk, err := reader.ReadSlice('\n')
		if !oversized && len(line)+len(chunk) <= maxLineBytes {
			line = append(line, chunk...)
		} else if !oversized {
			oversized = true
			line = nil
			c.noteProtocol("agent sent a line over %d bytes; discarded", maxLineBytes)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if !oversized {
			if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
				c.handleLine(trimmed)
			}
		}
		line = line[:0]
		oversized = false
		if err != nil {
			return
		}
	}
}

func (c *Client) handleLine(line []byte) {
	var msg message
	if err := json.Unmarshal(line, &msg); err != nil {
		c.noteProtocol("invalid JSON from agent: %v", err)
		return
	}
	switch {
	case msg.Method == "" && len(msg.ID) > 0:
		var id int64
		if err := json.Unmarshal(msg.ID, &id); err != nil {
			c.noteProtocol("agent response with invalid id")
			return
		}
		c.mu.Lock()
		ch := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ch == nil {
			c.noteProtocol("agent response with unknown id %d", id)
			return
		}
		ch <- msg
	case msg.Method != "" && len(msg.ID) > 0:
		c.handleRequest(msg)
	case msg.Method == "session/update":
		c.handleUpdate(msg.Params)
	case msg.Method == "_auth/status_update":
		c.handleLegacyAuthStatus(msg.Params)
	case msg.Method == "auth/status_update":
		c.handleAuthStatus(msg.Params)
	case msg.Method == "quota/status_update":
		c.handleQuotaUpdate(msg.Params)
	case msg.Method != "":
		c.noteProtocol("agent notification with unsupported method")
	default:
		c.noteProtocol("agent sent a message with neither method nor id")
	}
}

func (c *Client) handleLegacyAuthStatus(params json.RawMessage) {
	var parsed struct {
		AuthStatus struct {
			Kind string `json:"kind"`
		} `json:"authStatus"`
	}
	if err := json.Unmarshal(params, &parsed); err != nil {
		return
	}
	if parsed.AuthStatus.Kind == "" {
		return
	}
	c.authMu.Lock()
	c.authKind = parsed.AuthStatus.Kind
	c.authMu.Unlock()
}

func (c *Client) handleAuthStatus(params json.RawMessage) {
	var parsed struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(params, &parsed); err != nil {
		return
	}
	if parsed.State == "" {
		return
	}
	c.authMu.Lock()
	c.authState = parsed.State
	c.authMu.Unlock()
}

func (c *Client) Unauthenticated() bool {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.authKind == "none" || c.authState == "unauthenticated"
}

func (c *Client) handleQuotaUpdate(params json.RawMessage) {
	var snapshot QuotaSnapshot
	if err := json.Unmarshal(params, &snapshot); err != nil {
		return
	}
	c.storeQuota(snapshot)
}

func (c *Client) storeQuota(snapshot QuotaSnapshot) {
	c.quotaMu.Lock()
	c.quota = snapshot
	c.quotaAt = time.Now()
	c.quotaMu.Unlock()
}

func (c *Client) LatestQuota() (QuotaSnapshot, time.Time, bool) {
	c.quotaMu.Lock()
	defer c.quotaMu.Unlock()
	if c.quotaAt.IsZero() {
		return QuotaSnapshot{}, time.Time{}, false
	}
	return c.quota, c.quotaAt, true
}

func (c *Client) QuotaStatus(ctx context.Context) (QuotaSnapshot, error) {
	var snapshot QuotaSnapshot
	if err := c.call(ctx, "quota/status", map[string]any{}, &snapshot); err != nil {
		return QuotaSnapshot{}, err
	}
	c.storeQuota(snapshot)
	return snapshot, nil
}

type updateParams struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		Kind        string `json:"sessionUpdate"`
		Title       string `json:"title"`
		ToolCallID  string `json:"toolCallId"`
		Status      string `json:"status"`
		Severity    string `json:"severity"`
		Description string `json:"description"`
		Content     struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Used *int            `json:"used"`
		Size *int            `json:"size"`
		Cost *costPayload    `json:"cost"`
		Meta json.RawMessage `json:"_meta"`
	} `json:"update"`
}

type costPayload struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

func extractUsageModelID(meta json.RawMessage) string {
	trimmed := bytes.TrimSpace(meta)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil {
		return ""
	}
	if raw, ok := top["model"]; ok {
		var model string
		if err := json.Unmarshal(raw, &model); err == nil && strings.TrimSpace(model) != "" {
			return strings.TrimSpace(model)
		}
	}
	for _, raw := range top {
		var nested struct {
			Model string `json:"model"`
		}
		if err := json.Unmarshal(raw, &nested); err == nil && strings.TrimSpace(nested.Model) != "" {
			return strings.TrimSpace(nested.Model)
		}
	}
	return ""
}

func (c *Client) handleUpdate(params json.RawMessage) {
	var parsed updateParams
	if err := json.Unmarshal(params, &parsed); err != nil {
		c.noteProtocol("invalid session/update from agent: %v", err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(parsed.Update.Kind), "notice") {
		severity := strings.ToLower(strings.TrimSpace(parsed.Update.Severity))
		if severity != "warning" && severity != "error" {
			return
		}
		title := strings.TrimSpace(parsed.Update.Title)
		description := strings.TrimSpace(parsed.Update.Description)
		text := title
		if description != "" {
			if title != "" {
				text = title + ": " + description
			} else {
				text = description
			}
		}
		if strings.TrimSpace(text) != "" {
			c.noteProtocol("%s", strings.TrimSpace(text))
		}
		return
	}
	if strings.EqualFold(strings.TrimSpace(parsed.Update.Kind), "usage_update") {
		info := SessionContextInfo{}
		if parsed.Update.Used != nil {
			info.Used = *parsed.Update.Used
		}
		if parsed.Update.Size != nil {
			info.Size = *parsed.Update.Size
		}
		if parsed.Update.Cost != nil {
			info.HasCost = true
			info.CostAmount = parsed.Update.Cost.Amount
			info.CostCurrency = strings.TrimSpace(parsed.Update.Cost.Currency)
		}
		info.ModelID = extractUsageModelID(parsed.Update.Meta)
		if parsed.SessionID != "" && (info.Used != 0 || info.Size != 0 || info.HasCost || info.ModelID != "") {
			c.sessionsMu.Lock()
			if _, known := c.sessionConfigs[parsed.SessionID]; !known {
				c.sessionsMu.Unlock()
				return
			}
			prev := c.sessionUsage[parsed.SessionID]
			if info.Used == 0 {
				info.Used = prev.Used
			}
			if info.Size == 0 {
				info.Size = prev.Size
			}
			if !info.HasCost {
				info.HasCost = prev.HasCost
				info.CostAmount = prev.CostAmount
				info.CostCurrency = prev.CostCurrency
			}
			if info.ModelID == "" {
				info.ModelID = prev.ModelID
			}
			c.sessionUsage[parsed.SessionID] = info
			c.sessionsMu.Unlock()
		}
		return
	}
	c.mu.Lock()
	handler := c.handlers[parsed.SessionID]
	c.mu.Unlock()
	if handler == nil {
		return
	}
	update := Update{Kind: parsed.Update.Kind, Title: parsed.Update.Title, ToolCallID: parsed.Update.ToolCallID, Status: parsed.Update.Status}
	if parsed.Update.Content.Type == "text" {
		update.Text = parsed.Update.Content.Text
	}
	handler(update)
}

type PermissionOption struct {
	ID   string `json:"optionId"`
	Kind string `json:"kind"`
}

type PermissionRequest struct {
	ToolCallID string
	Name       string
	Title      string
	Kind       string
	Detail     string
	MCPServer  string
	MCPTool    string
	Options    []PermissionOption
}

type PermissionChoice string

const (
	PermissionAllowOnce    PermissionChoice = "allow_once"
	PermissionAllowAlways  PermissionChoice = "allow_always"
	PermissionRejectOnce   PermissionChoice = "reject_once"
	PermissionRejectAlways PermissionChoice = "reject_always"
	PermissionCancelled    PermissionChoice = "cancelled"
)

type permissionParams struct {
	SessionID string `json:"sessionId"`
	ToolCall  struct {
		ToolCallID string          `json:"toolCallId"`
		Name       string          `json:"name"`
		Title      string          `json:"title"`
		Kind       string          `json:"kind"`
		RawInput   json.RawMessage `json:"rawInput"`
		Locations  []struct {
			Path string `json:"path"`
		} `json:"locations"`
	} `json:"toolCall"`
	Options []PermissionOption `json:"options"`
}

func permissionDetail(params permissionParams) string {
	if len(params.ToolCall.RawInput) > 0 {
		var raw struct {
			FilePath string          `json:"file_path"`
			Path     string          `json:"path"`
			Command  json.RawMessage `json:"command"`
			Server   string          `json:"server"`
			Tool     string          `json:"tool"`
		}
		if err := json.Unmarshal(params.ToolCall.RawInput, &raw); err == nil {
			if raw.FilePath != "" {
				return raw.FilePath
			}
			if raw.Path != "" {
				return raw.Path
			}
			if len(raw.Command) > 0 {
				var text string
				if err := json.Unmarshal(raw.Command, &text); err == nil && text != "" {
					return text
				}
				var parts []string
				if err := json.Unmarshal(raw.Command, &parts); err == nil && len(parts) > 0 {
					return strings.Join(parts, " ")
				}
			}
			if raw.Server != "" || raw.Tool != "" {
				return strings.TrimSpace(raw.Server + ": " + raw.Tool)
			}
		}
	}
	for _, location := range params.ToolCall.Locations {
		if location.Path != "" {
			return location.Path
		}
	}
	return strings.TrimSpace(params.ToolCall.Title)
}

func permissionMCPNames(params permissionParams) (string, string) {
	if len(params.ToolCall.RawInput) == 0 {
		return "", ""
	}
	var raw struct {
		ServerName string `json:"ServerName"`
		ToolName   string `json:"ToolName"`
	}
	if err := json.Unmarshal(params.ToolCall.RawInput, &raw); err != nil {
		return "", ""
	}
	return strings.TrimSpace(raw.ServerName), strings.TrimSpace(raw.ToolName)
}

type permissionSession struct {
	handler func(context.Context, PermissionRequest) (PermissionChoice, error)
	turnCtx context.Context
	queue   chan struct{}
}

func (c *Client) permissionSessionLocked(sessionID string) *permissionSession {
	if c.permSessions == nil {
		c.permSessions = make(map[string]*permissionSession)
	}
	entry := c.permSessions[sessionID]
	if entry == nil {
		entry = &permissionSession{queue: make(chan struct{}, 1)}
		c.permSessions[sessionID] = entry
	}
	return entry
}

func (c *Client) SetPermissionHandler(sessionID string, handler func(context.Context, PermissionRequest) (PermissionChoice, error)) {
	c.permMu.Lock()
	c.permissionSessionLocked(sessionID).handler = handler
	c.permMu.Unlock()
}

func (c *Client) RemovePermissionHandler(sessionID string) {
	c.permMu.Lock()
	delete(c.permSessions, sessionID)
	c.permMu.Unlock()
}

func (c *Client) handleRequest(msg message) {
	if msg.Method != "session/request_permission" {
		c.noteProtocol("unsupported agent request")
		c.enqueue(message{JSONRPC: "2.0", ID: msg.ID, Error: &Error{Code: codeMethodNotFound, Message: "method not supported"}})
		return
	}
	// The answer may wait on the user, so it runs off the read loop: the
	// handler decides and this goroutine replies with the same id.
	go c.answerPermission(msg)
}

func (c *Client) answerPermission(msg message) {
	var params permissionParams
	if err := json.Unmarshal(msg.Params, &params); err != nil {
		c.noteProtocol("invalid session/request_permission parameters from agent")
		c.enqueuePermission(msg.ID, nil, PermissionCancelled)
		return
	}
	mcpServer, mcpTool := permissionMCPNames(params)
	req := PermissionRequest{
		ToolCallID: params.ToolCall.ToolCallID,
		Name:       params.ToolCall.Name,
		Title:      params.ToolCall.Title,
		Kind:       params.ToolCall.Kind,
		Detail:     permissionDetail(params),
		MCPServer:  mcpServer,
		MCPTool:    mcpTool,
		Options:    params.Options,
	}
	c.permMu.Lock()
	var handler func(context.Context, PermissionRequest) (PermissionChoice, error)
	var turnCtx context.Context
	var queue chan struct{}
	if entry := c.permSessions[params.SessionID]; entry != nil {
		handler = entry.handler
		turnCtx = entry.turnCtx
		queue = entry.queue
	}
	c.permMu.Unlock()
	if turnCtx == nil {
		turnCtx = context.Background()
	}
	choice := PermissionRejectOnce
	if handler != nil {
		waiting := true
		select {
		case queue <- struct{}{}:
		case <-turnCtx.Done():
			choice = PermissionCancelled
			waiting = false
		case <-c.done:
			choice = PermissionCancelled
			waiting = false
		}
		if waiting {
			type answered struct {
				choice PermissionChoice
				err    error
			}
			done := make(chan answered, 1)
			go func() {
				defer func() { <-queue }()
				decided, err := handler(turnCtx, req)
				done <- answered{decided, err}
			}()
			select {
			case answer := <-done:
				if answer.err != nil {
					if turnCtx.Err() != nil {
						choice = PermissionCancelled
					} else {
						choice = PermissionRejectOnce
					}
				} else {
					choice = answer.choice
				}
			case <-turnCtx.Done():
				choice = PermissionCancelled
			case <-c.done:
				choice = PermissionCancelled
			}
		}
	}
	c.enqueuePermission(msg.ID, params.Options, choice)
}

func (c *Client) enqueuePermission(id json.RawMessage, options []PermissionOption, choice PermissionChoice) {
	outcome := map[string]any{"outcome": "cancelled"}
	if choice != PermissionCancelled {
		var order []string
		switch choice {
		case PermissionAllowOnce:
			order = []string{"allow_once"}
		case PermissionAllowAlways:
			order = []string{"allow_always", "allow_once"}
		case PermissionRejectOnce:
			order = []string{"reject_once", "reject_always"}
		case PermissionRejectAlways:
			order = []string{"reject_always", "reject_once"}
		}
		for _, kind := range order {
			for _, option := range options {
				if option.Kind == kind {
					outcome = map[string]any{"outcome": "selected", "optionId": option.ID}
					break
				}
			}
			if outcome["outcome"] == "selected" {
				break
			}
		}
	}
	result, _ := json.Marshal(map[string]any{"outcome": outcome})
	c.enqueue(message{JSONRPC: "2.0", ID: id, Result: result})
}

// enqueue queues a message for writeLoop without ever blocking the caller.
// It runs on the read loop (responses to agent requests), so a full queue —
// the agent stopped reading its stdin — drops the message and records it
// instead of freezing every later read.
func (c *Client) enqueue(msg message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case c.outbound <- append(data, '\n'):
	default:
		c.noteProtocol("outbound queue full; dropped a message to the agent")
	}
}

// writeLoop is the only writer to the agent's stdin. A blocked write parks
// here alone; reads, calls and Close keep making progress around it.
func (c *Client) writeLoop() {
	for {
		select {
		case <-c.done:
			return
		case data := <-c.outbound:
			if _, err := c.stdin.Write(data); err != nil {
				c.killTree()
				return
			}
		}
	}
}

// call sends a request and waits for its response, the agent exiting or ctx.
func (c *Client) call(ctx context.Context, method string, params any, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	ch := make(chan message, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return c.exitError()
	default:
	}
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	idRaw, _ := json.Marshal(id)
	data, err := json.Marshal(message{JSONRPC: "2.0", ID: idRaw, Method: method, Params: raw})
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return c.exitError()
	case c.outbound <- append(data, '\n'):
	default:
		return errors.New("agent input queue full")
	}
	var resp message
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		// The final response may have arrived immediately before process exit.
		select {
		case resp = <-ch:
		default:
			return c.exitError()
		}
	case resp = <-ch:
	}
	if resp.Error != nil {
		return resp.Error
	}
	if result != nil && len(resp.Result) > 0 {
		return json.Unmarshal(resp.Result, result)
	}
	return nil
}

func (c *Client) exitError() error {
	return c.exitErrorOr(errors.New("the agent process exited"))
}

func (c *Client) exitErrorOr(err error) error {
	if diagnostics := c.Diagnostics(); diagnostics != "" {
		return fmt.Errorf("%w: %s", err, diagnostics)
	}
	return err
}

// Initialize negotiates the protocol version. The client advertises no
// optional capability.
func (c *Client) Initialize(ctx context.Context, info ClientInfo) (InitializeResult, error) {
	var result InitializeResult
	err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion":    protocolVersion,
		"clientCapabilities": map[string]any{"session": map[string]any{"notices": map[string]any{}}},
		"clientInfo":         info,
	}, &result)
	if err != nil {
		return InitializeResult{}, err
	}
	if result.ProtocolVersion != protocolVersion {
		return InitializeResult{}, fmt.Errorf("the agent speaks ACP protocol version %d, this client supports %d", result.ProtocolVersion, protocolVersion)
	}
	return result, nil
}

// Authenticate runs an agent-handled authentication method.
func (c *Client) Authenticate(ctx context.Context, methodID string) error {
	return c.call(ctx, "authenticate", map[string]any{"methodId": methodID}, nil)
}

type McpEnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type McpServer struct {
	Name    string      `json:"name"`
	Command string      `json:"command"`
	Args    []string    `json:"args"`
	Env     []McpEnvVar `json:"env"`
}

// NewSession opens a conversation. cwd must be absolute.
func (c *Client) NewSession(ctx context.Context, cwd string) (string, error) {
	return c.NewSessionWithMcpServers(ctx, cwd, nil)
}

func (c *Client) NewSessionWithMcpServers(ctx context.Context, cwd string, servers []McpServer) (string, error) {
	c.authMu.Lock()
	c.authKind = ""
	c.authState = ""
	c.authMu.Unlock()
	if servers == nil {
		servers = []McpServer{}
	}
	var result struct {
		SessionID     string         `json:"sessionId"`
		ConfigOptions []ConfigOption `json:"configOptions"`
	}
	if err := c.call(ctx, "session/new", map[string]any{"cwd": cwd, "mcpServers": servers}, &result); err != nil {
		return "", err
	}
	if result.SessionID == "" {
		return "", errors.New("the agent returned no session id")
	}
	c.sessionsMu.Lock()
	c.sessionConfigs[result.SessionID] = append([]ConfigOption{}, result.ConfigOptions...)
	c.sessionsMu.Unlock()
	return result.SessionID, nil
}

func (c *Client) SessionConfigOptions(sessionID string) []ConfigOption {
	c.sessionsMu.Lock()
	defer c.sessionsMu.Unlock()
	return append([]ConfigOption{}, c.sessionConfigs[sessionID]...)
}

func (c *Client) SessionUsage(sessionID string) (SessionContextInfo, bool) {
	c.sessionsMu.Lock()
	defer c.sessionsMu.Unlock()
	info, ok := c.sessionUsage[sessionID]
	return info, ok
}

func (c *Client) ForgetSession(sessionID string) {
	c.sessionsMu.Lock()
	delete(c.sessionConfigs, sessionID)
	delete(c.sessionUsage, sessionID)
	delete(c.sessionPromptUsage, sessionID)
	c.sessionsMu.Unlock()
}

func (c *Client) SessionPromptUsage(sessionID string) (PromptUsage, bool) {
	c.sessionsMu.Lock()
	defer c.sessionsMu.Unlock()
	usage, ok := c.sessionPromptUsage[sessionID]
	return usage, ok
}

func (c *Client) SetConfigOption(ctx context.Context, sessionID string, configID string, value string) ([]ConfigOption, error) {
	var result struct {
		ConfigOptions []ConfigOption `json:"configOptions"`
	}
	err := c.call(ctx, "session/set_config_option", map[string]any{"sessionId": sessionID, "configId": configID, "value": value}, &result)
	if err != nil {
		return c.SessionConfigOptions(sessionID), err
	}
	if len(result.ConfigOptions) > 0 {
		c.sessionsMu.Lock()
		c.sessionConfigs[sessionID] = append([]ConfigOption{}, result.ConfigOptions...)
		stored := append([]ConfigOption{}, result.ConfigOptions...)
		c.sessionsMu.Unlock()
		return stored, nil
	}
	return c.SessionConfigOptions(sessionID), nil
}

func ModelConfigOption(options []ConfigOption) *ConfigOption {
	for index := range options {
		if strings.EqualFold(strings.TrimSpace(options[index].Category), "model") {
			return &options[index]
		}
	}
	return nil
}

func ModeConfigOption(options []ConfigOption) *ConfigOption {
	for index := range options {
		if strings.EqualFold(strings.TrimSpace(options[index].Category), "mode") {
			return &options[index]
		}
	}
	for index := range options {
		if strings.EqualFold(strings.TrimSpace(options[index].ID), "mode") {
			return &options[index]
		}
	}
	return nil
}

func ThoughtLevelOption(options []ConfigOption) *ConfigOption {
	for index := range options {
		if strings.EqualFold(strings.TrimSpace(options[index].Category), "thought_level") {
			return &options[index]
		}
	}
	return nil
}

// CloseSession tells the agent to free a session. Only call it when the agent
// advertised the capability (InitializeResult.CanCloseSessions).
func (c *Client) CloseSession(ctx context.Context, sessionID string) error {
	return c.call(ctx, "session/close", map[string]any{"sessionId": sessionID}, nil)
}

// Prompt runs one turn and streams the agent's updates to onUpdate, which must
// not block. When ctx ends, the turn is cancelled and the agent given a moment
// to confirm; an agent that does not is closed so the next turn starts fresh.
func (c *Client) Prompt(ctx context.Context, sessionID string, blocks []ContentBlock, onUpdate func(Update)) (string, error) {
	c.permMu.Lock()
	c.permissionSessionLocked(sessionID).turnCtx = ctx
	c.permMu.Unlock()
	defer func() {
		c.permMu.Lock()
		if entry := c.permSessions[sessionID]; entry != nil {
			if entry.turnCtx == ctx {
				entry.turnCtx = nil
			}
			if entry.handler == nil {
				delete(c.permSessions, sessionID)
			}
		}
		c.permMu.Unlock()
	}()
	c.mu.Lock()
	c.handlers[sessionID] = onUpdate
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.handlers, sessionID)
		c.mu.Unlock()
	}()

	callCtx, stop := context.WithCancel(context.Background())
	defer stop()
	type outcome struct {
		stopReason string
		err        error
	}
	finished := make(chan outcome, 1)
	go func() {
		var result struct {
			StopReason string `json:"stopReason"`
			Usage      struct {
				InputTokens       *int `json:"inputTokens"`
				OutputTokens      *int `json:"outputTokens"`
				CachedReadTokens  *int `json:"cachedReadTokens"`
				CachedWriteTokens *int `json:"cachedWriteTokens"`
				TotalTokens       *int `json:"totalTokens"`
				ThoughtTokens     *int `json:"thoughtTokens"`
			} `json:"usage"`
		}
		err := c.call(callCtx, "session/prompt", map[string]any{"sessionId": sessionID, "prompt": blocks}, &result)
		if err == nil {
			usage := PromptUsage{}
			if result.Usage.InputTokens != nil {
				usage.InputTokens = *result.Usage.InputTokens
			}
			if result.Usage.OutputTokens != nil {
				usage.OutputTokens = *result.Usage.OutputTokens
			}
			if result.Usage.CachedReadTokens != nil {
				usage.CachedReadTokens = *result.Usage.CachedReadTokens
			}
			if result.Usage.CachedWriteTokens != nil {
				usage.CachedWriteTokens = *result.Usage.CachedWriteTokens
			}
			if result.Usage.TotalTokens != nil {
				usage.TotalTokens = *result.Usage.TotalTokens
			}
			if result.Usage.ThoughtTokens != nil {
				usage.ThoughtTokens = *result.Usage.ThoughtTokens
			}
			c.sessionsMu.Lock()
			c.sessionPromptUsage[sessionID] = usage
			c.sessionsMu.Unlock()
		}
		finished <- outcome{result.StopReason, err}
	}()

	select {
	case res := <-finished:
		return res.stopReason, res.err
	case <-ctx.Done():
		// The cancel goes through the bounded writer, never a bare write: if
		// the agent stopped reading, waiting on its stdin would freeze the
		// turn that is trying to end.
		c.enqueue(message{JSONRPC: "2.0", Method: "session/cancel", Params: mustJSON(map[string]any{"sessionId": sessionID})})
		select {
		case res := <-finished:
			if res.err == nil {
				return res.stopReason, ctx.Err()
			}
		case <-time.After(cancelGrace):
			_ = c.Close()
		}
		return "cancelled", ctx.Err()
	}
}

func mustJSON(value any) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}

// Close allows a graceful EOF, then terminates the entire process tree.
// Closing a pipe can itself wait for a blocked writer on Windows.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		go c.stdin.Close()
		select {
		case <-c.done:
		case <-time.After(closeGrace):
			go c.killTree()
		}
	})
	select {
	case <-c.done:
		return nil
	case <-time.After(3 * time.Second):
		return errors.New("timed out stopping the agent process tree")
	}
}

type tailBuffer struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.limit {
		t.buf = t.buf[len(t.buf)-t.limit:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
