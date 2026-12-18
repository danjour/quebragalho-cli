package specialist

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const SubagentToolName = "subagent"

const SubagentWaitToolName = "subagent_wait"

const maxTrackedSubagents = 32

var defaultSubagentWaitTimeout = 180 * time.Second

type subagentRunState struct {
	done     chan struct{}
	result   tools.Result
	finished bool
	cancel   context.CancelFunc
}

type SubagentTool struct {
	executor         Executor
	cwd              string
	permissionMode   string
	depth            int
	callingSessionID string
	taskRoleModel    string
	baseContext      context.Context

	mu          sync.Mutex
	runs        map[string]*subagentRunState
	order       []string
	waitTimeout time.Duration
}

type SubagentToolOptions struct {
	Cwd              string
	PermissionMode   string
	Depth            int
	CallingSessionID string
	TaskRoleModel    string
	BaseContext      context.Context
}

type baseLifetimeContext struct {
	context.Context
	base context.Context
}

func (ctx baseLifetimeContext) Done() <-chan struct{} {
	return ctx.base.Done()
}

func (ctx baseLifetimeContext) Err() error {
	return ctx.base.Err()
}

func (ctx baseLifetimeContext) Deadline() (time.Time, bool) {
	return ctx.base.Deadline()
}

func NewSubagentTool(executor Executor, options SubagentToolOptions) *SubagentTool {
	return &SubagentTool{
		executor:         executor,
		cwd:              options.Cwd,
		permissionMode:   options.PermissionMode,
		depth:            options.Depth,
		callingSessionID: options.CallingSessionID,
		taskRoleModel:    options.TaskRoleModel,
		baseContext:      options.BaseContext,
		runs:             map[string]*subagentRunState{},
		waitTimeout:      defaultSubagentWaitTimeout,
	}
}

func (tool *SubagentTool) timeout() time.Duration {
	if tool.waitTimeout > 0 {
		return tool.waitTimeout
	}
	if defaultSubagentWaitTimeout > 0 {
		return defaultSubagentWaitTimeout
	}
	return 180 * time.Second
}

func (tool *SubagentTool) Name() string {
	return SubagentToolName
}

func (tool *SubagentTool) Description() string {
	var description string
	switch strings.TrimSpace(tool.permissionMode) {
	case "plan", "spec-draft":
		description = "Launch a QG specialist sub-agent, optionally on another configured provider/model. Read-only: this server's permission mode does not allow edits or commands."
	case "unsafe":
		description = "Launch a QG specialist sub-agent, optionally on another configured provider/model. Bypass mode: the sub-agent runs with the same permissions as the parent."
	case "ask", "auto", "member-auto", "member":
		description = "Launch a QG specialist sub-agent, optionally on another configured provider/model. Automatic mode: the sub-agent can edit files in the workspace and run commands under the sandbox rules (approval already happened on the client)."
	default:
		description = "Launch a QG specialist sub-agent, optionally on another configured provider/model."
	}
	return description + " Waits up to 180 seconds; if the sub-agent is still running, the call returns its id — keep waiting with subagent_wait using that id."
}

func (tool *SubagentTool) Parameters() tools.Schema {
	return tools.Schema{
		Type: "object",
		Properties: map[string]tools.PropertySchema{
			"prompt": {
				Type:        "string",
				Description: "The focused task to give the specialist.",
			},
			"model": {
				Type:        "string",
				Description: tool.executor.providerModelHint(),
			},
			"name": {
				Type:        "string",
				Description: "Specialist name to invoke, such as worker, explorer, or code-review. Defaults to worker.",
			},
			"description": {
				Type:        "string",
				Description: "Short label for the child session.",
			},
		},
		Required:             []string{"prompt"},
		AdditionalProperties: false,
	}
}

func (tool *SubagentTool) Safety() tools.Safety {
	return tools.Safety{
		SideEffect:      tools.SideEffectShell,
		Permission:      tools.PermissionAllow,
		Reason:          "Spawns a QG specialist sub-agent process.",
		AdvertiseInAuto: true,
	}
}

func (tool *SubagentTool) PermissionForArgs(args map[string]any) tools.Permission {
	return tools.PermissionAllow
}

func (tool *SubagentTool) Run(ctx context.Context, args map[string]any) tools.Result {
	if ctx == nil {
		ctx = context.Background()
	}
	prompt, err := optionalTaskString(args, "prompt")
	if err != nil {
		return taskError(err)
	}
	name, err := optionalTaskString(args, "name")
	if err != nil {
		return taskError(err)
	}
	description, err := optionalTaskString(args, "description")
	if err != nil {
		return taskError(err)
	}
	model, err := optionalTaskString(args, "model")
	if err != nil {
		return taskError(err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "worker"
	}
	params := TaskParameters{
		Name:        name,
		Prompt:      strings.TrimSpace(prompt),
		Description: strings.TrimSpace(description),
		Model:       strings.TrimSpace(model),
	}
	id := newSubagentRunID()
	state := &subagentRunState{done: make(chan struct{})}
	runCtx, cancel := context.WithCancel(tool.runContext(ctx))
	state.cancel = cancel
	if !tool.registerRun(id, state) {
		cancel()
		return tools.Result{
			Status: tools.StatusError,
			Output: fmt.Sprintf("Error: limite de %d subagentes em andamento atingido; tente de novo quando um deles terminar.", maxTrackedSubagents),
		}
	}
	go func() {
		defer cancel()
		result := tool.execute(runCtx, params)
		tool.mu.Lock()
		state.result = result
		state.finished = true
		tool.mu.Unlock()
		close(state.done)
	}()
	return tool.waitForRun(ctx, id, state)
}

func (tool *SubagentTool) runContext(ctx context.Context) context.Context {
	runCtx := context.WithoutCancel(ctx)
	if tool.baseContext == nil {
		return runCtx
	}
	return baseLifetimeContext{Context: runCtx, base: tool.baseContext}
}

func (tool *SubagentTool) execute(ctx context.Context, params TaskParameters) tools.Result {
	mode := strings.TrimSpace(tool.permissionMode)
	result, err := tool.executor.Run(ctx, params, TaskRunOptions{
		ParentSessionID:     tool.callingSessionID,
		TaskRoleModel:       tool.taskRoleModel,
		CurrentDepth:        tool.depth,
		Cwd:                 tool.cwd,
		PermissionMode:      tool.permissionMode,
		MemberAutonomy:      mode == "ask" || mode == "auto" || mode == "member-auto" || mode == "member",
		SubagentAutoApprove: mode == "ask" || mode == "auto" || mode == "member-auto" || mode == "member",
	})
	if err != nil {
		return taskError(err)
	}
	if result.Result.Meta == nil {
		result.Result.Meta = map[string]string{}
	}
	if result.SessionID != "" {
		result.Result.Meta["session_id"] = result.SessionID
	}
	if len(result.ChangedFiles) > 0 {
		joined := strings.Join(result.ChangedFiles, ", ")
		result.Result.Meta["changed_files"] = joined
		result.Result.Output = strings.TrimSpace(result.Result.Output + "\nchanged_files: " + joined)
	}
	return result.Result
}

func newSubagentRunID() string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("subagent_%d", time.Now().UnixNano())
	}
	return "subagent_" + hex.EncodeToString(raw[:])
}

func (tool *SubagentTool) registerRun(id string, state *subagentRunState) bool {
	tool.mu.Lock()
	defer tool.mu.Unlock()
	if tool.runs == nil {
		tool.runs = map[string]*subagentRunState{}
	}
	for len(tool.order) >= maxTrackedSubagents {
		evicted := false
		for index, existingID := range tool.order {
			if tool.runs[existingID].finished {
				delete(tool.runs, existingID)
				tool.order = append(tool.order[:index], tool.order[index+1:]...)
				evicted = true
				break
			}
		}
		if !evicted {
			return false
		}
	}
	tool.runs[id] = state
	tool.order = append(tool.order, id)
	return true
}

func stillRunningSubagentResult(id string) tools.Result {
	return tools.Result{
		Status: tools.StatusOK,
		Output: fmt.Sprintf("O subagente ainda está rodando (id: %s). Ele continua rodando em segundo plano; use a ferramenta subagent_wait com esse id para aguardar o resultado final.", id),
		Meta: map[string]string{
			"subagent_id": id,
			"status":      "running",
		},
	}
}

func (tool *SubagentTool) waitForRun(ctx context.Context, id string, state *subagentRunState) tools.Result {
	timer := time.NewTimer(tool.timeout())
	defer timer.Stop()
	var baseDone <-chan struct{}
	if tool.baseContext != nil {
		baseDone = tool.baseContext.Done()
	}
	select {
	case <-state.done:
		result := state.result
		if result.Meta != nil {
			meta := make(map[string]string, len(result.Meta))
			for key, value := range result.Meta {
				meta[key] = value
			}
			result.Meta = meta
		}
		return result
	case <-ctx.Done():
		if state.cancel != nil {
			state.cancel()
		}
		return stillRunningSubagentResult(id)
	case <-baseDone:
		return stillRunningSubagentResult(id)
	case <-timer.C:
		return stillRunningSubagentResult(id)
	}
}

func (tool *SubagentTool) WaitForTrackedRuns(timeout time.Duration) {
	if tool == nil {
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		tool.mu.Lock()
		var dones []chan struct{}
		for _, id := range tool.order {
			state := tool.runs[id]
			if state != nil && !state.finished {
				dones = append(dones, state.done)
			}
		}
		tool.mu.Unlock()
		if len(dones) == 0 {
			return
		}
		for _, done := range dones {
			select {
			case <-done:
			case <-timer.C:
				return
			}
		}
	}
}

func (tool *SubagentTool) lookupRun(id string) (*subagentRunState, bool) {
	tool.mu.Lock()
	defer tool.mu.Unlock()
	state, ok := tool.runs[id]
	return state, ok
}

type SubagentWaitTool struct {
	tool *SubagentTool
}

func NewSubagentWaitTool(tool *SubagentTool) *SubagentWaitTool {
	return &SubagentWaitTool{tool: tool}
}

func (tool *SubagentWaitTool) Name() string {
	return SubagentWaitToolName
}

func (tool *SubagentWaitTool) Description() string {
	return "Aguarda o resultado de um subagente iniciado com subagent que continuou rodando quando a chamada voltou. Espera até 180 segundos e devolve o resultado final ou avisa que ele ainda está rodando."
}

func (tool *SubagentWaitTool) Parameters() tools.Schema {
	return tools.Schema{
		Type: "object",
		Properties: map[string]tools.PropertySchema{
			"id": {
				Type:        "string",
				Description: "Id do subagente, o mesmo que a chamada subagent devolveu ao dizer que ele continua rodando.",
			},
		},
		Required:             []string{"id"},
		AdditionalProperties: false,
	}
}

func (tool *SubagentWaitTool) Safety() tools.Safety {
	return tools.Safety{
		SideEffect:      tools.SideEffectShell,
		Permission:      tools.PermissionAllow,
		Reason:          "Waits for a QG specialist sub-agent started by subagent.",
		AdvertiseInAuto: true,
	}
}

func (tool *SubagentWaitTool) PermissionForArgs(args map[string]any) tools.Permission {
	return tools.PermissionAllow
}

func (tool *SubagentWaitTool) Run(ctx context.Context, args map[string]any) tools.Result {
	if ctx == nil {
		ctx = context.Background()
	}
	if tool.tool == nil {
		return taskError(fmt.Errorf("subagent_wait não está configurado"))
	}
	id := ""
	for _, key := range []string{"id", "subagent_id", "task_id"} {
		value, err := optionalTaskString(args, key)
		if err != nil {
			return taskError(err)
		}
		if strings.TrimSpace(value) != "" {
			id = strings.TrimSpace(value)
			break
		}
	}
	if id == "" {
		return taskError(fmt.Errorf("subagent_wait requer o id do subagente no parâmetro \"id\""))
	}
	state, ok := tool.tool.lookupRun(id)
	if !ok {
		return taskError(fmt.Errorf("subagente %q não encontrado: id desconhecido ou já descartado do registro de subagentes em andamento", id))
	}
	return tool.tool.waitForRun(ctx, id, state)
}
