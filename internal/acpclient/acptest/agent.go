// Package acptest is a scripted ACP agent for tests. A test re-executes its own
// binary with the environment variable Env set and calls Serve from a test
// function, so no real agent is needed.
package acptest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// Env selects the behavior when a test binary re-executes itself as the agent.
const Env = "ACPTEST_AGENT_BEHAVIOR"

// Behaviors, selected by the value of Env.
const (
	// Echo answers a prompt with a thought, a tool call, a permission request
	// (reporting the outcome) and the prompt text echoed back.
	Echo = "echo"
	// AuthFirst fails session/new with auth_required until authenticate runs.
	AuthFirst = "auth-first"
	// TerminalLogin only offers a terminal login method, so session/new keeps
	// failing with auth_required.
	TerminalLogin = "terminal-login"
	// TwoMethods offers two agent-handled login methods ("oauth" and "api-key").
	TwoMethods = "two-methods"
	// Hang never finishes a turn until it receives session/cancel.
	Hang = "hang"
	// Crash exits when the first prompt arrives.
	Crash = "crash"
	// OldProtocol answers initialize with an unsupported protocol version.
	OldProtocol = "old-protocol"
)

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

// ServeFromEnv runs the agent with the behavior named by Env.
func ServeFromEnv() { Serve(os.Stdin, os.Stdout, os.Getenv(Env)) }

// Serve runs the agent until in reaches EOF.
func Serve(in io.Reader, out io.Writer, behavior string) {
	agent := &agent{out: out, behavior: behavior, permissionReply: make(chan string, 1), cancelled: make(chan struct{})}
	reader := bufio.NewReader(in)
	for {
		line, err := reader.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			var msg message
			if json.Unmarshal(trimmed, &msg) == nil {
				agent.handle(msg)
			}
		}
		if err != nil {
			return
		}
	}
}

type agent struct {
	out      io.Writer
	behavior string

	writeMu sync.Mutex

	authenticated   bool
	sessions        int
	closedSessions  int
	permissionReply chan string
	cancelOnce      sync.Once
	cancelled       chan struct{}
}

func (a *agent) send(value map[string]any) {
	value["jsonrpc"] = "2.0"
	data, _ := json.Marshal(value)
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	_, _ = a.out.Write(append(data, '\n'))
}

func (a *agent) reply(id json.RawMessage, result any) {
	a.send(map[string]any{"id": json.RawMessage(id), "result": result})
}

func (a *agent) fail(id json.RawMessage, code int, text string) {
	a.send(map[string]any{"id": json.RawMessage(id), "error": map[string]any{"code": code, "message": text}})
}

func (a *agent) update(sessionID string, update map[string]any) {
	a.send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": sessionID, "update": update}})
}

func textChunk(kind, text string) map[string]any {
	return map[string]any{"sessionUpdate": kind, "content": map[string]any{"type": "text", "text": text}}
}

func (a *agent) handle(msg message) {
	switch {
	case msg.Method == "initialize":
		version := 1
		if a.behavior == OldProtocol {
			version = 99
		}
		var methods []map[string]any
		switch a.behavior {
		case AuthFirst:
			methods = []map[string]any{{"id": "agent-login", "name": "Agent login"}}
		case TerminalLogin:
			methods = []map[string]any{{"id": "terminal-login", "name": "Sign in from a terminal", "type": "terminal"}}
		case TwoMethods:
			methods = []map[string]any{{"id": "oauth", "name": "OAuth"}, {"id": "api-key", "name": "API key"}}
		}
		a.reply(msg.ID, map[string]any{
			"protocolVersion": version,
			"agentInfo":       map[string]any{"name": "fake-agent", "version": "1.0.0"},
			"authMethods":     methods,
			"agentCapabilities": map[string]any{
				"promptCapabilities":  map[string]any{"image": true},
				"sessionCapabilities": map[string]any{"close": map[string]any{}},
			},
		})
	case msg.Method == "authenticate":
		var params struct {
			MethodID string `json:"methodId"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		a.authenticated = params.MethodID != "terminal-login"
		a.reply(msg.ID, map[string]any{})
	case msg.Method == "session/new":
		if (a.behavior == AuthFirst || a.behavior == TerminalLogin || a.behavior == TwoMethods) && !a.authenticated {
			a.fail(msg.ID, -32000, "Authentication required")
			return
		}
		a.sessions++
		a.reply(msg.ID, map[string]any{"sessionId": fmt.Sprintf("sess-%d", a.sessions)})
	case msg.Method == "session/prompt":
		go a.prompt(msg)
	case msg.Method == "session/cancel":
		a.cancelOnce.Do(func() { close(a.cancelled) })
	case msg.Method == "session/close":
		a.closedSessions++
		a.reply(msg.ID, map[string]any{})
	case msg.Method == "" && len(msg.ID) > 0:
		// The response to the permission request.
		var result struct {
			Outcome struct {
				Outcome  string `json:"outcome"`
				OptionID string `json:"optionId"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(msg.Result, &result)
		select {
		case a.permissionReply <- result.Outcome.Outcome + ":" + result.Outcome.OptionID:
		default:
		}
	}
}

func (a *agent) prompt(msg message) {
	var params struct {
		SessionID string `json:"sessionId"`
		Prompt    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(msg.Params, &params)
	switch a.behavior {
	case Crash:
		fmt.Fprintln(os.Stderr, "fake agent: boom")
		os.Exit(3)
	case Hang:
		<-a.cancelled
		a.reply(msg.ID, map[string]any{"stopReason": "cancelled"})
		return
	}

	var texts []string
	images := 0
	for _, block := range params.Prompt {
		switch block.Type {
		case "text":
			texts = append(texts, block.Text)
		case "image":
			images++
		}
	}
	a.update(params.SessionID, textChunk("agent_thought_chunk", "thinking"))
	a.update(params.SessionID, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-1", "title": "Read secrets.txt"})
	a.send(map[string]any{
		"id": "perm-1", "method": "session/request_permission",
		"params": map[string]any{
			"sessionId": params.SessionID,
			"toolCall":  map[string]any{"toolCallId": "call-1"},
			"options": []map[string]any{
				{"optionId": "allow-once", "name": "Allow", "kind": "allow_once"},
				{"optionId": "reject-once", "name": "Reject", "kind": "reject_once"},
			},
		},
	})
	outcome := <-a.permissionReply
	a.update(params.SessionID, textChunk("agent_message_chunk", fmt.Sprintf("pid=%d\nclosed=%d\n", os.Getpid(), a.closedSessions)))
	a.update(params.SessionID, textChunk("agent_message_chunk", "permission="+outcome+"\n"))
	a.update(params.SessionID, textChunk("agent_message_chunk", fmt.Sprintf("images=%d\n", images)))
	a.update(params.SessionID, textChunk("agent_message_chunk", "echo:"+strings.Join(texts, "\n")))
	a.reply(msg.ID, map[string]any{"stopReason": "end_turn"})
}
