package agent

import (
	"context"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/jsonschema"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
)

const defaultMaxSchemaRetries = 2

type turnCompletionStage struct {
	options       *Options
	turn          *turnState
	guards        *guardState
	task          *taskState
	policy        *completionPolicy
	diagnostics   *asyncDiagnostics
	schema        *jsonschema.Schema
	schemaRetries int
	// schemaValidated is set only when the final answer passed schema; Run
	// reports every other schema run as incomplete.
	schemaValidated bool
}

func (s *turnCompletionStage) finishWithoutToolCalls(ctx context.Context, collected qgruntime.CollectedStream, result *Result) bool {
	if collected.FinishReason == qgruntime.FinishReasonPermissionDenied && len(collected.ToolCalls) == 0 {
		result.FinishReason = collected.FinishReason
		result.FinalAnswer = collected.Text
		result.Incomplete = true
		result.IncompleteReason = "permission denied"
		result.Messages = s.turn.snapshot()
		s.turn.emitStep(*s.options)
		return true
	}
	if collected.DroppedToolCalls > 0 {
		s.turn.appendSuffixNote(droppedToolCallNotice)
		return false
	}
	if s.guards.observeTurn(collected) {
		result.FinalAnswer = noOutputStopAnswer(result.Turns)
		result.Messages = s.turn.snapshot()
		s.turn.emitStep(*s.options)
		return true
	}
	// A response of only the next-message block has no visible output once
	// the block is stripped, so it takes the same no-output nudge.
	if strings.TrimSpace(storedAssistantText(collected.Text, s.options.SuggestNextMessage)) == "" {
		s.turn.appendSuffixNote("Your previous response had no visible output and no tool calls. " +
			"Continue the task by using a tool or reply with your final answer.")
		return false
	}
	evaluation := completionEvaluation{Decision: CompletionComplete}
	if s.options.RequireCompletionSignal {
		completionContext := s.task.completionContext(s.turn.messages, s.guards.pendingPlanItems())
		evaluation = s.policy.evaluate(collected.Text, completionContext)
		// With a schema, completion is only known once the answer validates.
		if s.schema == nil || evaluation.Decision != CompletionComplete {
			s.task.observe(taskStateEvent{kind: taskStateEventCompletion, completion: evaluation})
		}
		switch evaluation.Decision {
		case CompletionIncomplete:
			result.Incomplete = true
			result.IncompleteReason = evaluation.Reason
			result.FinalAnswer = collected.Text
			result.Messages = s.turn.snapshot()
			s.turn.emitStep(*s.options)
			return true
		case CompletionUncertain:
			switch evaluation.Action {
			case completionActionContinue:
				s.options.Trace.Counter(trace.CounterCompletionNudges, 1)
				s.turn.appendSuffixNote(continueNudge(evaluation.Reason))
			case completionActionSemanticCheck:
				s.options.Trace.Counter(trace.CounterAcceptanceChecks, 1)
				s.turn.appendSuffixNote(acceptanceVerificationNudge(completionContext.Objective))
			}
			return false
		case CompletionComplete:
		}
	} else if s.schema == nil {
		s.task.observe(taskStateEvent{kind: taskStateEventCompletion, completion: evaluation})
	}
	if nudge := s.diagnostics.drainFinal(ctx); nudge != "" {
		s.turn.appendSuffixNote(nudge)
		return false
	}
	if s.schema != nil {
		normalized, err := s.schema.ValidateText(collected.Text)
		if err == nil {
			s.schemaValidated = true
			s.task.observe(taskStateEvent{kind: taskStateEventCompletion, completion: evaluation})
			result.FinalAnswer = normalized
			result.Messages = s.turn.snapshot()
			s.turn.emitStep(*s.options)
			return true
		}
		maxRetries := s.options.MaxSchemaRetries
		if maxRetries <= 0 {
			maxRetries = defaultMaxSchemaRetries
		}
		if s.schemaRetries < maxRetries {
			s.schemaRetries++
			s.turn.appendSuffixNote("Your previous response did not match the required JSON Schema (" + err.Error() + "). " +
				"Reply with ONLY valid JSON matching the schema, with no surrounding prose or markdown fences.")
			return false
		}
		result.Incomplete = true
		result.IncompleteReason = "output did not match json schema: " + err.Error()
		result.FinalAnswer = collected.Text
		result.Messages = s.turn.snapshot()
		s.turn.emitStep(*s.options)
		return true
	}
	result.FinalAnswer = collected.Text
	result.Messages = s.turn.snapshot()
	s.turn.emitStep(*s.options)
	return true
}
