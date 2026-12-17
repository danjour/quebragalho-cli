package cli

import (
	"context"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/permissionjudge"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sandbox"
)

func execPermissionJudge(options execOptions, resolved config.ResolvedConfig) agent.PermissionJudge {
	if !options.permissionJudge {
		return nil
	}
	return newPermissionJudge(resolved)
}

func newPermissionJudge(resolved config.ResolvedConfig) agent.PermissionJudge {
	return newPermissionJudgeForModel(resolved, resolved.Sandbox.DecisionModel)
}

func newPermissionJudgeForModel(resolved config.ResolvedConfig, model string) agent.PermissionJudge {
	model = strings.TrimSpace(model)
	if model == "" || config.ValidateSandboxDecisionModel(model) != nil {
		return nil
	}
	profile, ok := permissionJudgeQGProfile(resolved)
	if !ok {
		return nil
	}
	authed := discoveryCredentialProfile(profile)
	if strings.TrimSpace(authed.APIKey) == "" {
		return nil
	}
	account := qgaccount.NewClient(authed.APIKey)
	if baseURL := strings.TrimSpace(authed.BaseURL); baseURL != "" {
		account.BaseURL = baseURL
	}
	return permissionjudge.New(account, model)
}

func subagentAutoApproveRequest(_ context.Context, request agent.PermissionRequest) (agent.PermissionDecision, error) {
	deny := agent.PermissionDecision{Action: agent.PermissionDecisionDeny, Reason: request.Reason}
	if request.Block != nil || request.SandboxEscalation || request.Risk.Level == sandbox.RiskCritical {
		return deny, nil
	}
	for _, category := range []string{"destructive", "network", "out_of_workspace", "path_escape", "symlink_traversal", "piped_installer", "unparseable_command"} {
		if sandbox.HasRiskCategory(request.Risk, category) {
			return deny, nil
		}
	}
	switch request.ToolName {
	case "write_file", "edit_file", "apply_patch":
	case "exec_command", "bash", "write_stdin":
		if _, ok := request.Args["additional_permissions"]; ok {
			return deny, nil
		}
		if _, ok := request.Args["sandbox_permissions"]; ok {
			return deny, nil
		}
		command, _ := sandbox.ShellCommandFromArgsForTool(request.ToolName, request.Args)
		if sandbox.IsDestructiveShellCommand(command) || sandbox.IsPipedInstallerCommand(command) {
			return deny, nil
		}
	default:
		return deny, nil
	}
	return agent.PermissionDecision{Action: agent.PermissionDecisionAllow, Reason: "subagent-auto-approve"}, nil
}

func permissionJudgeQGProfile(resolved config.ResolvedConfig) (config.ProviderProfile, bool) {
	if resolved.Provider.IsQGProfile() {
		return resolved.Provider, true
	}
	for _, profile := range resolved.Providers {
		if profile.IsQGProfile() {
			return profile, true
		}
	}
	return config.ProviderProfile{}, false
}
