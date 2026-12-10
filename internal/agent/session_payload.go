package agent

import "github.com/quebragalho-dev/quebragalho-cli/internal/sessions"

func (event PermissionEvent) SessionPayloadInput() sessions.PermissionEventInput {
	return sessions.PermissionEventInput{
		ToolCallID:        event.ToolCallID,
		ToolName:          event.ToolName,
		Action:            string(event.Action),
		DecisionAction:    string(event.DecisionAction),
		Permission:        event.Permission,
		PermissionGranted: event.PermissionGranted,
		PermissionMode:    string(event.PermissionMode),
		Autonomy:          event.Autonomy,
		SideEffect:        event.SideEffect,
		Reason:            event.Reason,
		Scope:             event.Scope,
		DecisionReason:    event.DecisionReason,
		Risk:              event.Risk,
		Block:             event.Block,
		GrantMatched:      event.GrantMatched,
		Grant:             event.Grant,
		CommandPrefix:     event.CommandPrefix,
		JudgeModel:        event.JudgeModel,
		JudgeProbability:  event.JudgeProbability,
		JudgeNote:         event.JudgeNote,
	}
}
