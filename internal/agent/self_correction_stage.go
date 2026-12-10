package agent

import "context"

type selfCorrectionStage struct {
	options *Options
	turn    *turnState
	task    *taskState
}

func (s *selfCorrectionStage) afterEdit(ctx context.Context, changedFiles []string) {
	if s.options.SelfCorrect != nil && len(changedFiles) > 0 {
		feedback, selfCorrectOutcome := s.options.SelfCorrect.AfterEdit(ctx, dedupeStrings(changedFiles))
		s.task.observe(taskStateEvent{kind: taskStateEventVerification, verification: selfCorrectOutcome})
		if feedback != "" {
			s.turn.appendSuffixNote(feedback)
		}
	}
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
