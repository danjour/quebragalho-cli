package agent

import (
	"context"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/trace"
)

type modelSwitchStage struct {
	options   *Options
	turn      *turnState
	planner   *contextPlanner
	compactor *compactionState
	lifecycle *runLifecycle
}

func (s *modelSwitchStage) apply(ctx context.Context, requestedModel string) {
	if requestedModel == "" || (s.options.ModelSessionSwitcher == nil && s.options.ModelSwitcher == nil) {
		return
	}
	var newSessions qgruntime.TurnSessionProvider
	var switchErr error
	if s.options.ModelSessionSwitcher != nil {
		newSessions, switchErr = s.options.ModelSessionSwitcher(ctx, requestedModel)
	} else {
		var newProvider Provider
		newProvider, switchErr = s.options.ModelSwitcher(ctx, requestedModel)
		if switchErr == nil && newProvider != nil {
			newSessions = qgruntime.NewProviderTurnSessionProvider(newProvider, qgruntime.ProviderCapabilities{})
		}
	}
	if switchErr != nil {
		s.turn.appendSuffixNote(escalationFailedNoticePrefix + " (" + requestedModel + "): " + switchErr.Error() + ". Continuing on " + s.options.Model + ".")
	} else if newSessions != nil {
		newSession, openErr := newSessions.OpenTurnSession(ctx)
		if openErr != nil {
			s.turn.appendSuffixNote(escalationFailedNoticePrefix + " (" + requestedModel + "): " + openErr.Error() + ". Continuing on " + s.options.Model + ".")
		} else {
			s.lifecycle.closeSession()
			s.lifecycle.session = newSession
			s.lifecycle.prewarmSession(ctx)
			s.lifecycle.useSessionProvider()
			s.options.Model = requestedModel
			s.options.Trace.Counter(trace.CounterModelSwitches, 1)
			window := 0
			if s.options.ContextWindowFor != nil {
				window = s.options.ContextWindowFor(requestedModel)
			}
			if window > 0 && s.compactor.enabled {
				s.options.ContextWindow = window
				s.planner.config.contextWindow = window
			}
			s.compactor.switchModel(requestedModel, window)
		}
	}
}
