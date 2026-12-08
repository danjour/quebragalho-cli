package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/execution"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const defaultConnectTimeout = 8 * time.Second

type RegisterOptions struct {
	PermissionStore  *PermissionStore
	Autonomy         PermissionAutonomy
	AdvertiseInAuto  bool
	ClientFactory    func(context.Context, Server) (ToolClient, error)
	ConnectTimeout   time.Duration
	ProjectRoot      string
	ProjectApprovals *ProjectApprovals
	Execution        *execution.Runner
	WorkspaceRoot    string
}

type SkippedServer struct {
	Name                string
	Err                 error
	UnconfiguredDefault bool
}

type Runtime struct {
	clients     []ToolClient
	cancels     []context.CancelFunc
	skipped     []SkippedServer
	registry    *tools.Registry
	options     RegisterOptions
	servers     []Server
	factory     func(context.Context, Server) (ToolClient, error)
	lifeCtx     context.Context
	lifeCancel  context.CancelFunc
	disabled    map[string]bool
	serverTools map[string][]string
	liveClients map[string]*mcpServerConn
	changes     []CatalogChange
	refreshMu   sync.Mutex
	closed      bool
	once        sync.Once
	err         error
}

func (runtime *Runtime) Skipped() []SkippedServer {
	if runtime == nil {
		return nil
	}
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	return append([]SkippedServer{}, runtime.skipped...)
}

var unsafeToolNameChars = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func RegisterTools(ctx context.Context, registry *tools.Registry, cfg config.MCPConfig, options RegisterOptions) (*Runtime, error) {
	if registry == nil {
		return nil, fmt.Errorf("MCP tool registry is required")
	}
	servers, err := NormalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{
		registry:    registry,
		options:     options,
		factory:     nil,
		serverTools: make(map[string][]string),
		liveClients: make(map[string]*mcpServerConn),
		disabled:    make(map[string]bool),
	}
	lifeCtx, lifeCancel := context.WithCancel(ctx)
	runtime.lifeCtx = lifeCtx
	runtime.lifeCancel = lifeCancel
	for name, raw := range cfg.Servers {
		if raw.Disabled {
			runtime.disabled[name] = true
		}
	}
	approvals := options.ProjectApprovals
	if approvals == nil && strings.TrimSpace(options.ProjectRoot) != "" {
		loaded, err := OpenProjectApprovals()
		if err == nil {
			approvals = loaded
		}
	}
	servers, approvalSkips := FilterUnapproved(servers, options.ProjectRoot, approvals)
	runtime.skipped = append(runtime.skipped, approvalSkips...)
	for index := range servers {
		expanded, _ := servers[index].WithExpandedEnv()
		servers[index] = expanded
	}
	if len(servers) == 0 {
		return runtime, nil
	}

	factory := options.ClientFactory
	if factory == nil {
		factory = func(ctx context.Context, server Server) (ToolClient, error) {
			return ConnectWithOptions(ctx, server, ConnectOptions{Execution: options.Execution, WorkspaceRoot: options.WorkspaceRoot})
		}
	}
	runtime.factory = factory
	runtime.servers = servers

	timeout := options.ConnectTimeout
	if timeout <= 0 {
		timeout = connectTimeout()
	}

	type connectResult struct {
		client   ToolClient
		remote   []RemoteTool
		cancel   context.CancelFunc
		err      error
		timedOut bool
	}
	results := make([]connectResult, len(servers))
	var wg sync.WaitGroup
	for index := range servers {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			server := servers[index]
			serverCtx, cancel := context.WithCancel(ctx)
			done := make(chan connectResult, 1)
			go func() {
				client, remote, err := connectAndList(serverCtx, factory, server)
				done <- connectResult{client: client, remote: remote, err: err}
			}()
			select {
			case res := <-done:
				if res.err != nil {
					cancel()
				} else {
					res.cancel = cancel
				}
				results[index] = res
			case <-time.After(timeout):
				cancel()
				go func() {
					if res := <-done; res.client != nil {
						_ = res.client.Close()
					}
				}()
				results[index] = connectResult{err: fmt.Errorf("connect timed out after %s", timeout), timedOut: true}
			}
		}(index)
	}
	wg.Wait()

	staged := make([]*registryTool, 0)
	stagedNames := make(map[string]struct{})
	var retryLater []Server
	for index, server := range servers {
		res := results[index]
		if res.err != nil {
			runtime.skipped = append(runtime.skipped, SkippedServer{Name: server.Name, Err: redactError(server, res.err), UnconfiguredDefault: server.UnconfiguredDefault})
			if (server.Type == ServerTypeHTTP || server.Type == ServerTypeSSE) && (res.timedOut || isConnectBudgetError(res.err) || isTransientConnectError(context.Background(), res.err)) {
				retryLater = append(retryLater, server)
			}
			continue
		}
		conn := newMCPServerConn(server, res.client)
		conn.reconnect = func(context.Context) (ToolClient, error) {
			return factory(runtime.lifeCtx, server)
		}
		serverTools, validateErr := buildServerTools(registry, server, res.remote, conn, options, stagedNames, nil)
		if validateErr != nil {
			if res.cancel != nil {
				res.cancel()
			}
			_ = res.client.Close()
			runtime.skipped = append(runtime.skipped, SkippedServer{Name: server.Name, Err: validateErr, UnconfiguredDefault: server.UnconfiguredDefault})
			continue
		}
		runtime.clients = append(runtime.clients, conn)
		if res.cancel != nil {
			runtime.cancels = append(runtime.cancels, res.cancel)
		}
		runtime.liveClients[server.Name] = conn
		for _, tool := range serverTools {
			stagedNames[tool.Name()] = struct{}{}
			staged = append(staged, tool)
			runtime.serverTools[server.Name] = append(runtime.serverTools[server.Name], tool.Name())
		}
	}
	registered := make([]tools.Tool, 0, len(staged))
	for index := range staged {
		registered = append(registered, staged[index])
	}
	registry.RegisterBatch(registered)
	for _, server := range retryLater {
		go runtime.retryServerInBackground(server)
	}
	return runtime, nil
}

func (runtime *Runtime) retryServerInBackground(server Server) {
	if server.Type != ServerTypeHTTP && server.Type != ServerTypeSSE {
		return
	}
	for attempt := 2; attempt <= maxConnectAttempts; attempt++ {
		if !sleepForReconnect(runtime.lifeCtx, attempt-1) {
			return
		}
		if runtime.backgroundDone(server.Name) {
			return
		}
		attemptCtx, cancel := context.WithCancel(runtime.lifeCtx)
		bound := time.AfterFunc(connectTimeout(), cancel)
		client, remote, err := connectAndList(attemptCtx, runtime.factory, server)
		timedOut := !bound.Stop()
		if timedOut {
			if err == nil {
				_ = client.Close()
			}
			err = fmt.Errorf("connect timed out after %s", connectTimeout())
		}
		if err == nil {
			runtime.adoptBackgroundServer(server, client, remote, cancel)
			return
		}
		transient := timedOut || isConnectBudgetError(err) || isTransientConnectError(runtime.lifeCtx, err)
		cancel()
		if !transient {
			runtime.noteBackgroundFailure(server, err)
			return
		}
		runtime.noteBackgroundFailure(server, err)
	}
}

func (runtime *Runtime) backgroundDone(name string) bool {
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	return runtime.closed || runtime.liveClients[name] != nil
}

func (runtime *Runtime) noteBackgroundFailure(server Server, err error) {
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	if runtime.closed || runtime.liveClients[server.Name] != nil {
		return
	}
	runtime.replaceSkippedLocked(SkippedServer{Name: server.Name, Err: redactError(server, err), UnconfiguredDefault: server.UnconfiguredDefault})
}

func (runtime *Runtime) adoptBackgroundServer(server Server, client ToolClient, remote []RemoteTool, cancel context.CancelFunc) {
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	if runtime.closed || runtime.liveClients[server.Name] != nil {
		cancel()
		_ = client.Close()
		return
	}
	if err := runtime.adoptRelistLocked(server, client, remote); err != nil {
		runtime.replaceSkippedLocked(SkippedServer{Name: server.Name, Err: redactError(server, err), UnconfiguredDefault: server.UnconfiguredDefault})
		cancel()
		_ = client.Close()
		return
	}
	runtime.cancels = append(runtime.cancels, cancel)
	runtime.dropSkippedLocked(server.Name)
}

func connectAndList(ctx context.Context, factory func(context.Context, Server) (ToolClient, error), server Server) (ToolClient, []RemoteTool, error) {
	client, err := factory(ctx, server)
	if err != nil {
		return nil, nil, err
	}
	remoteTools, err := client.ListTools(ctx)
	if err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("list MCP tools for %s: %w", server.Name, err)
	}
	return client, remoteTools, nil
}

func buildServerTools(registry *tools.Registry, server Server, remoteTools []RemoteTool, conn *mcpServerConn, options RegisterOptions, stagedNames map[string]struct{}, keep map[string]bool) ([]*registryTool, error) {
	serverTools := make([]*registryTool, 0, len(remoteTools))
	localNames := make(map[string]struct{})
	filtered := false
	for _, remote := range remoteTools {
		if strings.TrimSpace(remote.Name) == "" {
			return nil, fmt.Errorf("MCP server %s returned a tool without a name", server.Name)
		}
		if !serverToolAllowed(server, remote.Name) {
			filtered = true
			continue
		}
		built := newRegistryTool(server, remote, conn, options)
		tool := &built
		if existing, ok := registry.Get(tool.Name()); ok && !keep[tool.Name()] {
			return nil, fmt.Errorf("MCP tool %s from %s conflicts with existing tool %s", remote.Name, server.Name, existing.Name())
		}
		if _, ok := stagedNames[tool.Name()]; ok {
			return nil, fmt.Errorf("MCP tool %s from %s conflicts with another MCP tool named %s", remote.Name, server.Name, tool.Name())
		}
		if _, ok := localNames[tool.Name()]; ok {
			return nil, fmt.Errorf("MCP tool %s from %s conflicts with another tool from the same server", remote.Name, server.Name)
		}
		localNames[tool.Name()] = struct{}{}
		serverTools = append(serverTools, tool)
	}
	if len(serverTools) == 0 && filtered {
		return nil, fmt.Errorf("MCP server %s has no tools left after enabled_tools/disabled_tools filtering", server.Name)
	}
	return serverTools, nil
}

func serverToolAllowed(server Server, remoteName string) bool {
	for _, denied := range server.DisabledTools {
		if denied == remoteName {
			return false
		}
	}
	if len(server.EnabledTools) == 0 {
		return true
	}
	for _, allowed := range server.EnabledTools {
		if allowed == remoteName {
			return true
		}
	}
	return false
}

func (runtime *Runtime) Close() error {
	if runtime == nil {
		return nil
	}
	runtime.once.Do(func() {
		runtime.refreshMu.Lock()
		runtime.closed = true
		runtime.refreshMu.Unlock()
		for _, client := range runtime.clients {
			if err := client.Close(); err != nil && runtime.err == nil {
				runtime.err = err
			}
		}
		for _, cancel := range runtime.cancels {
			cancel()
		}
		if runtime.lifeCancel != nil {
			runtime.lifeCancel()
		}
	})
	return runtime.err
}

func (runtime *Runtime) CatalogChanges() []CatalogChange {
	if runtime == nil {
		return nil
	}
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	return append([]CatalogChange{}, runtime.changes...)
}

func (runtime *Runtime) RefreshPendingTools(ctx context.Context) (bool, error) {
	if runtime == nil || runtime.registry == nil {
		return false, nil
	}
	type pendingRelist struct {
		server Server
		conn   *mcpServerConn
	}
	var pending []pendingRelist
	runtime.refreshMu.Lock()
	if runtime.closed {
		runtime.refreshMu.Unlock()
		return false, nil
	}
	for _, server := range runtime.servers {
		conn, ok := runtime.liveClients[server.Name]
		if !ok || conn == nil {
			continue
		}
		select {
		case <-conn.ToolsStale():
			pending = append(pending, pendingRelist{server: server, conn: conn})
		default:
		}
	}
	runtime.refreshMu.Unlock()
	changed := false
	for _, item := range pending {
		updated, err := runtime.relistServer(ctx, item.server, item.conn)
		if err != nil {
			item.conn.markToolsStale()
			continue
		}
		changed = changed || updated
	}
	return changed, nil
}

func (runtime *Runtime) relistServer(ctx context.Context, server Server, conn *mcpServerConn) (bool, error) {
	listCtx, cancel := context.WithTimeout(ctx, connectTimeout())
	remote, err := conn.ListTools(listCtx)
	cancel()
	if err != nil {
		if conn.reconnect == nil || !redialable(ctx, err) {
			return false, err
		}
		fresh, freshErr := conn.reconnect(context.Background())
		if freshErr != nil {
			return false, freshErr
		}
		conn.swap(fresh)
		listCtx, cancel = context.WithTimeout(ctx, connectTimeout())
		remote, err = conn.ListTools(listCtx)
		cancel()
		if err != nil {
			return false, err
		}
	}
	runtime.refreshMu.Lock()
	defer runtime.refreshMu.Unlock()
	return runtime.applyRelistLocked(server, remote, conn)
}

func (runtime *Runtime) adoptRelistLocked(server Server, fresh ToolClient, remote []RemoteTool) error {
	if _, ok := legalMemberTransition(runtime.membershipLocked(server.Name), memberEventAdopt); !ok {
		return disabledServerError(server.Name)
	}
	conn, ok := runtime.liveClients[server.Name]
	if !ok || conn == nil {
		conn = newMCPServerConn(server, fresh)
		conn.reconnect = func(context.Context) (ToolClient, error) {
			return runtime.factory(runtime.lifeCtx, server)
		}
		runtime.liveClients[server.Name] = conn
		runtime.clients = append(runtime.clients, conn)
	} else {
		conn.swap(fresh)
	}
	_, err := runtime.applyRelistLocked(server, remote, conn)
	return err
}

func (runtime *Runtime) applyRelistLocked(server Server, remote []RemoteTool, conn *mcpServerConn) (bool, error) {
	keep := make(map[string]bool, len(runtime.serverTools[server.Name]))
	for _, name := range runtime.serverTools[server.Name] {
		keep[name] = true
	}
	current := make(map[string]struct{})
	for _, tool := range runtime.registry.All() {
		if !keep[tool.Name()] {
			current[tool.Name()] = struct{}{}
		}
	}
	rebuilt, err := buildServerTools(runtime.registry, server, remote, conn, runtime.options, current, keep)
	if err != nil {
		return false, err
	}
	old := make(map[string]bool, len(runtime.serverTools[server.Name]))
	for _, name := range runtime.serverTools[server.Name] {
		old[name] = true
	}
	next := make([]string, 0, len(rebuilt))
	for _, tool := range rebuilt {
		next = append(next, tool.Name())
		delete(old, tool.Name())
	}
	removed := make([]string, 0, len(old))
	for name := range old {
		removed = append(removed, name)
		runtime.registry.Unregister(name)
	}
	added := make([]string, 0)
	registered := make([]tools.Tool, 0, len(rebuilt))
	for _, tool := range rebuilt {
		registered = append(registered, tool)
		if !keep[tool.Name()] {
			added = append(added, tool.Name())
		}
	}
	runtime.registry.RegisterBatch(registered)
	runtime.serverTools[server.Name] = next
	changed := len(added) > 0 || len(removed) > 0
	if changed {
		runtime.changes = append(runtime.changes, CatalogChange{
			Server:  server.Name,
			At:      time.Now(),
			Added:   added,
			Removed: removed,
			Reason:  catalogChangedReason,
		})
	}
	return changed, nil
}

type registryTool struct {
	name       string
	server     Server
	remote     RemoteTool
	conn       *mcpServerConn
	parameters tools.Schema
	safety     tools.Safety
}

type mcpServerConn struct {
	mu        sync.Mutex
	server    Server
	client    ToolClient
	reconnect func(context.Context) (ToolClient, error)
	redialMu  sync.Mutex
	state     connState
	inflight  map[ToolClient]int
	retired   []ToolClient
}

func newMCPServerConn(server Server, client ToolClient) *mcpServerConn {
	return &mcpServerConn{server: server, client: client, state: connAlive, inflight: map[ToolClient]int{}}
}

func (conn *mcpServerConn) transition(event connEvent, arg ToolClient) (snapshot ToolClient, toClose []ToolClient, ok bool) {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	next, legal := legalConnTransition(conn.state, event)
	if !legal {
		return nil, nil, false
	}
	switch event {
	case connEventAcquire:
		if conn.client == nil {
			return nil, nil, false
		}
		if conn.inflight == nil {
			conn.inflight = map[ToolClient]int{}
		}
		conn.inflight[conn.client]++
		return conn.client, nil, true
	case connEventRelease:
		if conn.inflight != nil && conn.inflight[arg] > 0 {
			conn.inflight[arg]--
			if conn.inflight[arg] == 0 {
				delete(conn.inflight, arg)
				if arg != nil && arg != conn.client {
					for i, old := range conn.retired {
						if old == arg {
							conn.retired = append(conn.retired[:i], conn.retired[i+1:]...)
							toClose = append(toClose, arg)
							break
						}
					}
				}
			}
		}
		return nil, toClose, true
	case connEventMarkDead:
		if conn.client != arg {
			return nil, nil, false
		}
		conn.state = next
		return nil, nil, true
	case connEventSwap:
		fresh := arg
		if fresh == nil {
			return nil, nil, false
		}
		old := conn.client
		if old != nil {
			conn.retired = append(conn.retired, old)
		}
		conn.client = fresh
		conn.state = next
		if conn.inflight == nil {
			conn.inflight = map[ToolClient]int{}
		}
		if _, seen := conn.inflight[fresh]; !seen {
			conn.inflight[fresh] = 0
		}
		if old != nil && conn.inflight[old] == 0 {
			for i, entry := range conn.retired {
				if entry == old {
					conn.retired = append(conn.retired[:i], conn.retired[i+1:]...)
					toClose = append(toClose, old)
					break
				}
			}
		}
		return nil, toClose, true
	case connEventClose:
		if conn.state == connClosed {
			return nil, nil, false
		}
		conn.state = next
		if conn.client != nil {
			toClose = append(toClose, conn.client)
			conn.client = nil
		}
		toClose = append(toClose, conn.retired...)
		conn.retired = nil
		return nil, toClose, true
	}
	return nil, nil, false
}

func (conn *mcpServerConn) acquire() (ToolClient, bool) {
	snapshot, toClose, ok := conn.transition(connEventAcquire, nil)
	for _, stale := range toClose {
		_ = stale.Close()
	}
	if !ok || snapshot == nil {
		return nil, false
	}
	return snapshot, true
}

func (conn *mcpServerConn) release(client ToolClient) {
	_, toClose, ok := conn.transition(connEventRelease, client)
	if !ok {
		return
	}
	for _, stale := range toClose {
		_ = stale.Close()
	}
}

func (conn *mcpServerConn) call(ctx context.Context, name string, args map[string]any) (CallToolResult, error) {
	client, ok := conn.acquire()
	if !ok || client == nil {
		return CallToolResult{}, fmt.Errorf("MCP server %s has no live connection", conn.server.Name)
	}
	defer conn.release(client)
	return client.CallTool(ctx, name, args)
}

func (conn *mcpServerConn) swap(client ToolClient) {
	_, toClose, ok := conn.transition(connEventSwap, client)
	if !ok {
		if client != nil {
			_ = client.Close()
		}
		return
	}
	for _, stale := range toClose {
		_ = stale.Close()
	}
}

func (conn *mcpServerConn) isDead() bool {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.state == connDead
}

func (conn *mcpServerConn) markDeadIfCurrent(failed ToolClient) {
	_, _, _ = conn.transition(connEventMarkDead, failed)
}

func (conn *mcpServerConn) redialIfCurrent(ctx context.Context, failed ToolClient) (bool, error) {
	conn.redialMu.Lock()
	defer conn.redialMu.Unlock()
	if cur := conn.current(); cur != failed {
		return false, nil
	}
	type outcome struct {
		client ToolClient
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		fresh, err := conn.reconnect(context.Background())
		done <- outcome{fresh, err}
	}()
	select {
	case out := <-done:
		if out.err != nil {
			return false, out.err
		}
		if out.client == nil {
			return false, fmt.Errorf("MCP server %s reconnect returned no client", conn.server.Name)
		}
		conn.swap(out.client)
		return true, nil
	case <-ctx.Done():
		go func() {
			if out := <-done; out.err == nil && out.client != nil {
				_ = out.client.Close()
			}
		}()
		return false, ctx.Err()
	}
}

func (conn *mcpServerConn) current() ToolClient {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.client
}

func (conn *mcpServerConn) ListTools(ctx context.Context) ([]RemoteTool, error) {
	client, ok := conn.acquire()
	if !ok || client == nil {
		return nil, fmt.Errorf("MCP server %s has no live connection", conn.server.Name)
	}
	defer conn.release(client)
	return client.ListTools(ctx)
}

func (conn *mcpServerConn) CallTool(ctx context.Context, name string, args map[string]any) (CallToolResult, error) {
	return conn.call(ctx, name, args)
}

func (conn *mcpServerConn) Close() error {
	_, toClose, ok := conn.transition(connEventClose, nil)
	if !ok {
		return nil
	}
	var err error
	for _, client := range toClose {
		if cerr := client.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}
	return err
}

func (conn *mcpServerConn) ToolsStale() <-chan struct{} {
	client := conn.current()
	if notifier, ok := client.(staleNotifier); ok {
		return notifier.ToolsStale()
	}
	return nil
}

func (conn *mcpServerConn) markToolsStale() {
	client := conn.current()
	if notifier, ok := client.(staleNotifier); ok {
		notifier.markToolsStale()
	}
}

func newRegistryTool(server Server, remote RemoteTool, conn *mcpServerConn, options RegisterOptions) registryTool {
	remote.Name = strings.TrimSpace(remote.Name)
	name := registryToolName(server.Name, remote.Name)
	permission := tools.PermissionPrompt
	if isPersistentlyApproved(options.PermissionStore, server, remote.Name, defaultAutonomy(options.Autonomy)) {
		permission = tools.PermissionAllow
	}
	tool := registryTool{
		name:       name,
		server:     server,
		remote:     remote,
		conn:       conn,
		parameters: SchemaFromMCP(remote.InputSchema),
		safety: tools.Safety{
			SideEffect:      tools.SideEffectNetwork,
			Permission:      permission,
			Reason:          fmt.Sprintf("MCP tool %s/%s runs through the configured %s server.", server.Name, remote.Name, server.Type),
			AdvertiseInAuto: options.AdvertiseInAuto,
		},
	}
	return tool
}

func (tool *registryTool) callRemote(ctx context.Context, args map[string]any) (CallToolResult, error) {
	if tool.conn == nil {
		return CallToolResult{}, fmt.Errorf("MCP server %s has no live connection", tool.server.Name)
	}
	return tool.conn.call(ctx, tool.remote.Name, args)
}

func (tool registryTool) Name() string {
	return tool.name
}

func (tool registryTool) Description() string {
	if strings.TrimSpace(tool.remote.Description) != "" {
		return tool.remote.Description
	}
	return fmt.Sprintf("Call MCP tool %s/%s", tool.server.Name, tool.remote.Name)
}

func (tool registryTool) Parameters() tools.Schema {
	return tool.parameters
}

func (tool registryTool) Safety() tools.Safety {
	return tool.safety
}

func (tool registryTool) Deferred() bool {
	return true
}

func (tool registryTool) MCPServerName() string {
	return tool.server.Name
}

func (tool *registryTool) errorResult(err error) tools.Result {
	output := "Error: MCP tool " + tool.server.Name + "/" + tool.remote.Name + " failed: " + err.Error()
	return tools.Result{
		Status: tools.StatusError,
		Output: tool.server.Redact(output),
		Meta:   tool.meta(),
	}
}

func (tool *registryTool) heal(ctx context.Context) error {
	maxAttempts := 1
	if tool.server.Type != ServerTypeStdio {
		maxAttempts = maxConnectAttempts
	}
	dead := tool.conn.current()
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if tool.server.Type != ServerTypeStdio && attempt > 1 && !sleepForReconnect(ctx, attempt-1) {
			return ctx.Err()
		}
		_, err = tool.conn.redialIfCurrent(ctx, dead)
		if err != nil {
			if !isTransientConnectError(ctx, err) {
				return err
			}
			continue
		}
		return nil
	}
	if err != nil {
		return err
	}
	return ctx.Err()
}

func (tool *registryTool) Run(ctx context.Context, args map[string]any) tools.Result {
	if tool.conn == nil {
		return tools.Result{
			Status: tools.StatusError,
			Output: "Error: MCP tool " + tool.server.Name + "/" + tool.remote.Name + " failed: no live connection",
			Meta:   tool.meta(),
		}
	}
	if tool.conn.isDead() {
		if err := tool.heal(ctx); err != nil {
			return tool.errorResult(err)
		}
	}
	deadline := time.Now().Add(toolTimeoutFor(tool.server))
	before := tool.conn.current()
	result, err := tool.callRemote(ctx, args)
	if ctx.Err() != nil && err != nil {
		return tool.errorResult(err)
	}
	maxReconnects := 1
	if tool.server.Type != ServerTypeStdio {
		maxReconnects = maxConnectAttempts
	}
	for attempt := 1; err != nil && attempt <= maxReconnects; attempt++ {
		var httpStatus *MCPHTTPStatusError
		if errors.As(err, &httpStatus) && httpStatus.Status == http.StatusTooManyRequests {
			delay := connectBackoffFor(attempt)
			if retry, ok := retryAfterDelay(httpStatus.RetryAfter, time.Now()); ok {
				delay = retry
			}
			if delay > time.Until(deadline) {
				break
			}
			if !sleepForStatusRetry(ctx, delay) {
				err = ctx.Err()
				break
			}
			result, err = tool.callRemote(ctx, args)
			continue
		}
		if tool.conn.reconnect == nil || !errors.Is(err, errMCPNotDelivered) {
			var answered *MCPHTTPStatusError
			if !errors.As(err, &answered) && isDeadTransportError(err) {
				tool.conn.markDeadIfCurrent(before)
			}
			break
		}
		if tool.server.Type != ServerTypeStdio && attempt > 1 && !sleepForReconnect(ctx, attempt-1) {
			err = ctx.Err()
			break
		}
		_, reconnectErr := tool.conn.redialIfCurrent(ctx, before)
		if reconnectErr != nil {
			err = reconnectErr
			if !isTransientConnectError(ctx, reconnectErr) {
				break
			}
			continue
		}
		before = tool.conn.current()
		result, err = tool.callRemote(ctx, args)
	}
	if err != nil {
		return tool.errorResult(err)
	}
	status := tools.StatusOK
	if result.IsError {
		status = tools.StatusError
	}
	output := TextContent(result.Content)
	if dropped := DroppedContentSummary(result.Content); dropped != "" {
		note := "[qg] this server also returned " + dropped + ", which QG cannot forward yet. Retrying cannot recover this payload."
		if output == "" {
			note = "[qg] this server returned " + dropped + ", which QG cannot forward yet. Retrying cannot recover this payload."
		}
		output = strings.TrimSpace(output + "\n\n" + note)
	}
	if output == "" {
		output = "(empty MCP tool result)"
	}
	return tools.Result{
		Status: status,
		Output: output,
		Meta:   tool.meta(),
	}
}

func (tool registryTool) meta() map[string]string {
	return map[string]string{
		"mcp.server":   tool.server.Name,
		"mcp.tool":     tool.remote.Name,
		"mcp.identity": tool.server.Identity,
	}
}

// RegistryToolPrefix is the prefix every tool of serverName gets in the tool
// registry.
func RegistryToolPrefix(serverName string) string {
	return "mcp_" + sanitizeToolNamePart(serverName) + "_"
}

func registryToolName(serverName string, toolName string) string {
	serverPart := sanitizeToolNamePart(serverName)
	toolPart := sanitizeToolNamePart(toolName)
	if toolPart == "" {
		toolPart = "tool"
	}
	return "mcp_" + serverPart + "_" + toolPart
}

func sanitizeToolNamePart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "_")
	value = unsafeToolNameChars.ReplaceAllString(value, "_")
	value = strings.Trim(value, "_")
	if value == "" {
		return "server"
	}
	return value
}

func isPersistentlyApproved(store *PermissionStore, server Server, toolName string, autonomy PermissionAutonomy) bool {
	if store == nil {
		return false
	}
	approved, err := store.IsToolPersistentlyApproved(CheckToolInput{
		ServerName:        server.Name,
		ServerIdentity:    server.Identity,
		ToolName:          toolName,
		RequestedAutonomy: autonomy,
	})
	return err == nil && approved
}
