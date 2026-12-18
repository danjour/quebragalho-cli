package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const (
	jsonRPCMethodNotFound = -32601
	jsonRPCInvalidParams  = -32602
	jsonRPCInternalError  = -32603
)

var progressNotificationInterval = 15 * time.Second

type ServeOptions struct {
	Name              string
	Version           string
	PermissionGranted bool
	WorkspaceRoot     string
	Scope             tools.PathScope
	OnLoopEnd         func()
}

func Serve(ctx context.Context, input io.Reader, output io.Writer, registry *tools.Registry, options ServeOptions) error {
	if registry == nil {
		return errors.New("MCP server tool registry is required")
	}
	reader := newMessageReader(input)
	writer := newMessageWriter(output)
	resolvedOptions := options.withDefaults()
	server := toolServer{
		registry:      registry,
		options:       resolvedOptions,
		writer:        writer,
		workspaceRoot: resolvedOptions.WorkspaceRoot,
		scope:         resolvedOptions.Scope,
	}

	loopCtx, loopCancel := context.WithCancel(ctx)
	defer loopCancel()
	var loopEndOnce sync.Once
	notifyLoopEnd := func() {
		loopEndOnce.Do(func() {
			if resolvedOptions.OnLoopEnd != nil {
				resolvedOptions.OnLoopEnd()
			}
		})
	}
	defer notifyLoopEnd()

	type readResult struct {
		message rpcMessage
		err     error
	}
	reads := make(chan readResult)
	go func() {
		defer close(reads)
		for {
			message, err := reader.read()
			select {
			case reads <- readResult{message: message, err: err}:
			case <-loopCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	var mu sync.Mutex
	inFlight := map[string]context.CancelFunc{}
	var calls sync.WaitGroup
	callErrors := make(chan error, 1)
	requestKey := func(id any) string {
		raw, err := json.Marshal(id)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	cancelInFlight := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, cancel := range inFlight {
			cancel()
		}
	}
	finishCalls := func(cancel bool) error {
		if cancel {
			cancelInFlight()
		}
		calls.Wait()
		select {
		case err := <-callErrors:
			return err
		default:
			return nil
		}
	}

	for {
		select {
		case <-ctx.Done():
			_ = finishCalls(true)
			return ctx.Err()
		case result, ok := <-reads:
			if !ok {
				notifyLoopEnd()
				loopCancel()
				return finishCalls(false)
			}
			if result.err != nil {
				if errors.Is(result.err, io.EOF) {
					notifyLoopEnd()
					return finishCalls(false)
				}
				_ = finishCalls(true)
				return result.err
			}
			message := result.message
			if message.Method == "notifications/cancelled" {
				var params struct {
					RequestID any `json:"requestId"`
				}
				if err := json.Unmarshal(message.Params, &params); err == nil && params.RequestID != nil {
					mu.Lock()
					if cancel, found := inFlight[requestKey(params.RequestID)]; found {
						cancel()
					}
					mu.Unlock()
				}
				continue
			}
			if message.Method == "tools/call" && message.ID != nil {
				callCtx, cancel := context.WithCancel(loopCtx)
				key := requestKey(message.ID)
				mu.Lock()
				inFlight[key] = cancel
				mu.Unlock()
				calls.Add(1)
				go func() {
					defer calls.Done()
					defer cancel()
					defer func() {
						mu.Lock()
						delete(inFlight, key)
						mu.Unlock()
					}()
					if err := server.handle(callCtx, message); err != nil {
						select {
						case callErrors <- err:
						default:
						}
					}
				}()
				continue
			}
			if err := server.handle(loopCtx, message); err != nil {
				_ = finishCalls(true)
				return err
			}
		}
	}
}

func (options ServeOptions) withDefaults() ServeOptions {
	if strings.TrimSpace(options.Name) == "" {
		options.Name = "qg"
	}
	if strings.TrimSpace(options.Version) == "" {
		options.Version = "dev"
	}
	if strings.TrimSpace(options.WorkspaceRoot) == "" {
		if cwd, err := os.Getwd(); err == nil {
			options.WorkspaceRoot = cwd
		}
	}
	return options
}

func (server toolServer) negotiatedProtocolVersion(rawParams json.RawMessage) string {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(rawParams, &params); err == nil && knownMCPProtocolVersion(params.ProtocolVersion) {
		return params.ProtocolVersion
	}
	return latestMCPProtocolVersion()
}

type toolServer struct {
	registry      *tools.Registry
	options       ServeOptions
	writer        *messageWriter
	workspaceRoot string
	scope         tools.PathScope
}

func (server toolServer) handle(ctx context.Context, message rpcMessage) error {
	if message.ID == nil && strings.HasPrefix(message.Method, "notifications/") {
		return nil
	}
	if message.ID == nil {
		return nil
	}

	switch message.Method {
	case "initialize":
		return server.writeResult(message.ID, map[string]any{
			"protocolVersion": server.negotiatedProtocolVersion(message.Params),
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    server.options.Name,
				"version": server.options.Version,
			},
		})
	case "tools/list":
		return server.writeResult(message.ID, map[string]any{
			"tools": server.remoteTools(),
		})
	case "tools/call":
		result, err := server.callTool(ctx, message.Params)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return server.writeError(message.ID, jsonRPCInvalidParams, err.Error())
		}
		return server.writeResult(message.ID, result)
	case "resources/list":
		return server.writeResult(message.ID, map[string]any{
			"resources": server.listResources(),
		})
	case "resources/read":
		contents, code, err := server.readResource(message.Params)
		if err != nil {
			return server.writeError(message.ID, code, err.Error())
		}
		return server.writeResult(message.ID, map[string]any{
			"contents": contents,
		})
	case "prompts/list":
		return server.writeResult(message.ID, map[string]any{
			"prompts": listPrompts(),
		})
	case "prompts/get":
		result, code, err := getPrompt(message.Params)
		if err != nil {
			return server.writeError(message.ID, code, err.Error())
		}
		return server.writeResult(message.ID, result)
	case "ping":
		return server.writeResult(message.ID, map[string]any{})
	default:
		return server.writeError(message.ID, jsonRPCMethodNotFound, "method not found")
	}
}

func (server toolServer) remoteTools() []RemoteTool {
	registered := server.registry.All()
	sort.Slice(registered, func(left int, right int) bool {
		return registered[left].Name() < registered[right].Name()
	})

	remote := make([]RemoteTool, 0, len(registered))
	for _, tool := range registered {
		remote = append(remote, RemoteTool{
			Name:        tool.Name(),
			Description: tool.Description(),
			InputSchema: SchemaToMCP(tool.Parameters()),
		})
	}
	return remote
}

func (server toolServer) callTool(ctx context.Context, rawParams json.RawMessage) (CallToolResult, error) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
		Meta      struct {
			ProgressToken json.RawMessage `json:"progressToken"`
		} `json:"_meta"`
	}
	if len(rawParams) > 0 {
		if err := json.Unmarshal(rawParams, &params); err != nil {
			return CallToolResult{}, fmt.Errorf("invalid tools/call params: %w", err)
		}
	}
	params.Name = strings.TrimSpace(params.Name)
	if params.Name == "" {
		return CallToolResult{}, errors.New("tools/call requires a tool name")
	}
	if params.Arguments == nil {
		params.Arguments = map[string]any{}
	}
	if len(params.Meta.ProgressToken) > 0 && string(params.Meta.ProgressToken) != "null" {
		stopProgress := server.startProgressNotifications(ctx, params.Meta.ProgressToken)
		defer stopProgress()
	}

	result := server.registry.RunWithOptions(ctx, params.Name, params.Arguments, tools.RunOptions{
		PermissionGranted: server.options.PermissionGranted,
	})
	return CallToolResult{
		Content: []Content{{Type: "text", Text: result.Output}},
		IsError: result.Status != tools.StatusOK,
	}, nil
}

func (server toolServer) startProgressNotifications(ctx context.Context, token json.RawMessage) func() {
	done := make(chan struct{})
	finished := make(chan struct{})
	var stopped atomic.Bool
	go func() {
		defer close(finished)
		var progress int64
		send := func() bool {
			raw, err := json.Marshal(map[string]any{"progressToken": token, "progress": progress})
			if err != nil {
				return false
			}
			message := rpcMessage{Method: "notifications/progress", Params: raw}
			written := make(chan error, 1)
			go func() {
				written <- server.writer.writeUnless(message, stopped.Load)
			}()
			select {
			case err := <-written:
				return err == nil
			case <-ctx.Done():
				return false
			case <-done:
				return false
			}
		}
		if !send() {
			return
		}
		interval := progressNotificationInterval
		if interval <= 0 {
			interval = 15 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				progress++
				if !send() {
					return
				}
			}
		}
	}()
	return func() {
		stopped.Store(true)
		close(done)
		<-finished
	}
}

func (server toolServer) writeResult(id any, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return server.writeError(id, jsonRPCInternalError, err.Error())
	}
	return server.writer.write(rpcMessage{ID: id, Result: raw})
}

func (server toolServer) writeError(id any, code int, message string) error {
	return server.writer.write(rpcMessage{ID: id, Error: &rpcError{Code: code, Message: message}})
}
