package cli

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/permissionjudge"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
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
