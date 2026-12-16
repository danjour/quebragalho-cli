package agent

import (
	"context"
	"errors"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func executeAskUser(ctx context.Context, registry *tools.Registry, call ToolCall, args map[string]any, permissionMode PermissionMode, options Options) (ToolResult, error) {
	questions, err := tools.ParseAskUserQuestions(args)
	if err != nil {
		return ToolResult{
			ToolCallID: call.ID,
			Name:       call.Name,
			Status:     tools.StatusError,
			Output:     "Error: Invalid arguments for ask_user: " + err.Error(),
		}, nil
	}

	if options.OnAskUser == nil {
		return askUserFallbackResult(ctx, registry, call, args, permissionMode, options), nil
	}

	header, _ := args["header"].(string)
	request := AskUserRequest{
		ToolCallID: call.ID,
		Header:     strings.TrimSpace(header),
		Questions:  toAgentAskUserQuestions(questions),
	}
	dispatchAskUser(ctx, options, request)
	response, err := options.OnAskUser(ctx, request)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Status:     tools.StatusError,
				Output:     "Error: ask_user canceled: " + err.Error(),
			}, err
		}
		return askUserFallbackResult(ctx, registry, call, args, permissionMode, options), nil
	}

	output, redacted := scrubInterceptedOutput(tools.FormatAskUserAnswers(questions, response.Answers))
	humanAnswer := ""
	if response.Human {
		humanAnswer = scrubHumanAnswer(response.Answers)
	}
	return ToolResult{
		ToolCallID:  call.ID,
		Name:        call.Name,
		Status:      tools.StatusOK,
		Output:      output,
		Redacted:    redacted,
		HumanAnswer: humanAnswer,
	}, nil
}

func scrubHumanAnswer(answers []string) string {
	kept := make([]string, 0, len(answers))
	for _, answer := range answers {
		if strings.TrimSpace(answer) == "" {
			continue
		}
		kept = append(kept, strings.TrimSpace(answer))
	}
	if len(kept) == 0 {
		return ""
	}
	scrubbed := redaction.RedactString(strings.Join(kept, "\n"), redaction.Options{})
	return scrubbed
}

func askUserFallbackResult(ctx context.Context, registry *tools.Registry, call ToolCall, args map[string]any, permissionMode PermissionMode, options Options) ToolResult {
	if _, ok := registry.Get(call.Name); ok {
		result := registry.RunWithOptions(ctx, call.Name, args, tools.RunOptions{
			PermissionGranted: true,
			PermissionMode:    string(permissionMode),
			Autonomy:          options.Autonomy,
			Sandbox:           options.Sandbox,
			ToolCallID:        call.ID,
			SessionID:         options.SessionID,
			Provider:          options.ProviderName,
			Model:             options.Model,
			ModelRoles:        options.ModelRoles,
			ReasoningEffort:   options.ReasoningEffort,
			Depth:             options.Depth,
			Cwd:               options.Cwd,
		})
		return ToolResult{
			ToolCallID:      call.ID,
			Name:            call.Name,
			Status:          result.Status,
			Output:          result.ModelOutput(),
			Truncated:       result.Truncated,
			Meta:            result.Meta,
			Redacted:        result.Redacted,
			ChangedFiles:    result.ChangedFiles,
			FileDiffs:       result.FileDiffs,
			ChangeSummaries: result.ChangeSummaries,
			Display:         result.HumanDisplay(),
			Outcome:         result.Outcome,
		}
	}
	return ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Status:     tools.StatusOK,
		Output:     tools.AskUserNonInteractiveMessage(),
	}
}

func toAgentAskUserQuestions(questions []tools.AskUserQuestion) []AskUserQuestion {
	converted := make([]AskUserQuestion, len(questions))
	for index, question := range questions {
		converted[index] = AskUserQuestion{
			Question:           question.Question,
			Header:             question.Header,
			Options:            append([]string{}, question.Options...),
			OptionDescriptions: append([]string{}, question.OptionDescriptions...),
			Recommended:        question.Recommended,
			MultiSelect:        question.MultiSelect,
		}
	}
	return converted
}
