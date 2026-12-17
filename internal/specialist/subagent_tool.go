package specialist

import (
	"context"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const SubagentToolName = "subagent"

type SubagentTool struct {
	executor         Executor
	cwd              string
	permissionMode   string
	depth            int
	callingSessionID string
	taskRoleModel    string
}

type SubagentToolOptions struct {
	Cwd              string
	PermissionMode   string
	Depth            int
	CallingSessionID string
	TaskRoleModel    string
}

func NewSubagentTool(executor Executor, options SubagentToolOptions) *SubagentTool {
	return &SubagentTool{
		executor:         executor,
		cwd:              options.Cwd,
		permissionMode:   options.PermissionMode,
		depth:            options.Depth,
		callingSessionID: options.CallingSessionID,
		taskRoleModel:    options.TaskRoleModel,
	}
}

func (tool *SubagentTool) Name() string {
	return SubagentToolName
}

func (tool *SubagentTool) Description() string {
	return "Launch a QG specialist sub-agent, optionally on another configured provider/model."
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
	mode := strings.TrimSpace(tool.permissionMode)
	result, err := tool.executor.Run(ctx, params, TaskRunOptions{
		ParentSessionID: tool.callingSessionID,
		TaskRoleModel:   tool.taskRoleModel,
		CurrentDepth:    tool.depth,
		Cwd:             tool.cwd,
		PermissionMode:  tool.permissionMode,
		MemberAutonomy:  mode == "auto" || mode == "member-auto" || mode == "member",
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
