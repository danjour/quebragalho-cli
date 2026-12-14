// Package acpclient is a minimal Agent Client Protocol client: it launches an
// ACP agent that the user installed (for example the official Gemini CLI in
// ACP mode), performs the handshake and runs prompt turns over stdio.
//
// The client advertises no filesystem or terminal capability and rejects every
// permission request, so the agent gets nothing from this client: no file
// access, no terminal and no approval for what it asks to do. What the agent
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
		SessionCapabilities struct {
			// Close is non-null when the agent supports session/close.
			Close json.RawMessage `json:"close"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"`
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
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *tailBuffer

	writeMu sync.Mutex

	mu       sync.Mutex
	nextID   int64
	pending  map[int64]chan message
	handlers map[string]func(Update)

	done    chan struct{}
	readErr error
}

// Start launches the agent. The process lives until Close or until it exits.
func Start(launch Launch) (*Client, error) {
	if strings.TrimSpace(launch.Command) == "" {
		return nil, errors.New("acpclient: empty agent command")
	}
	cmd := exec.Command(launch.Command, launch.Args...)
	cmd.Dir = launch.Dir
	cmd.Env = launch.Env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &tailBuffer{limit: stderrTail}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", launch.Command, err)
	}
	client := &Client{
		cmd:      cmd,
		stdin:    stdin,
		stderr:   stderr,
		pending:  make(map[int64]chan message),
		handlers: make(map[string]func(Update)),
		done:     make(chan struct{}),
	}
	go client.readLoop(stdout)
	return client, nil
}

// Done is closed when the agent process has gone away.
func (c *Client) Done() <-chan struct{} { return c.done }

// Diagnostics returns the tail of the agent's stderr, for error messages.
func (c *Client) Diagnostics() string { return strings.TrimSpace(c.stderr.String()) }

func (c *Client) readLoop(stdout io.Reader) {
	reader := bufio.NewReader(stdout)
	var loopErr error
	for {
		line, err := reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			c.handleLine(trimmed)
		}
		if err != nil {
			loopErr = err
			break
		}
	}
	_ = c.cmd.Wait()
	c.mu.Lock()
	c.readErr = loopErr
	pending := c.pending
	c.pending = make(map[int64]chan message)
	c.mu.Unlock()
	close(c.done)
	for _, ch := range pending {
		close(ch)
	}
}

func (c *Client) handleLine(line []byte) {
	var msg message
	if err := json.Unmarshal(line, &msg); err != nil {
		return
	}
	switch {
	case msg.Method == "" && len(msg.ID) > 0:
		var id int64
		if err := json.Unmarshal(msg.ID, &id); err != nil {
			return
		}
		c.mu.Lock()
		ch := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- msg
		}
	case msg.Method != "" && len(msg.ID) > 0:
		c.handleRequest(msg)
	case msg.Method == "session/update":
		c.handleUpdate(msg.Params)
	}
}

type updateParams struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		Kind    string `json:"sessionUpdate"`
		Title   string `json:"title"`
		Content struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"update"`
}

func (c *Client) handleUpdate(params json.RawMessage) {
	var parsed updateParams
	if err := json.Unmarshal(params, &parsed); err != nil {
		return
	}
	c.mu.Lock()
	handler := c.handlers[parsed.SessionID]
	c.mu.Unlock()
	if handler == nil {
		return
	}
	update := Update{Kind: parsed.Update.Kind, Title: parsed.Update.Title}
	if parsed.Update.Content.Type == "text" {
		update.Text = parsed.Update.Content.Text
	}
	handler(update)
}

type permissionParams struct {
	Options []struct {
		ID   string `json:"optionId"`
		Kind string `json:"kind"`
	} `json:"options"`
}

func (c *Client) handleRequest(msg message) {
	if msg.Method != "session/request_permission" {
		c.write(message{JSONRPC: "2.0", ID: msg.ID, Error: &Error{Code: codeMethodNotFound, Message: "method not supported: " + msg.Method}})
		return
	}
	// The client has no way to show the operation to the user, so nothing the
	// agent asks permission for is allowed.
	outcome := map[string]any{"outcome": "cancelled"}
	var params permissionParams
	if err := json.Unmarshal(msg.Params, &params); err == nil {
		for _, kind := range []string{"reject_once", "reject_always"} {
			for _, option := range params.Options {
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
	c.write(message{JSONRPC: "2.0", ID: msg.ID, Result: result})
}

func (c *Client) write(msg message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(append(data, '\n'))
	return err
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
	if err := c.write(message{JSONRPC: "2.0", ID: idRaw, Method: method, Params: raw}); err != nil {
		return c.exitErrorOr(err)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case resp, ok := <-ch:
		if !ok {
			return c.exitError()
		}
		if resp.Error != nil {
			return resp.Error
		}
		if result != nil && len(resp.Result) > 0 {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	}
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
		"clientCapabilities": map[string]any{},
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

// NewSession opens a conversation. cwd must be absolute.
func (c *Client) NewSession(ctx context.Context, cwd string) (string, error) {
	var result struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call(ctx, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}}, &result); err != nil {
		return "", err
	}
	if result.SessionID == "" {
		return "", errors.New("the agent returned no session id")
	}
	return result.SessionID, nil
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
		}
		err := c.call(callCtx, "session/prompt", map[string]any{"sessionId": sessionID, "prompt": blocks}, &result)
		finished <- outcome{result.StopReason, err}
	}()

	select {
	case res := <-finished:
		return res.stopReason, res.err
	case <-ctx.Done():
		_ = c.write(message{JSONRPC: "2.0", Method: "session/cancel", Params: mustJSON(map[string]any{"sessionId": sessionID})})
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

// Close ends the agent process.
func (c *Client) Close() error {
	_ = c.stdin.Close()
	select {
	case <-c.done:
		return nil
	case <-time.After(closeGrace):
	}
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	<-c.done
	return nil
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
