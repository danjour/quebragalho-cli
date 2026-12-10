package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type permissionRunState struct {
	mu       sync.Mutex
	cleanups []func()
}

func (state *permissionRunState) add(cleanup func()) {
	if state == nil || cleanup == nil {
		return
	}
	state.mu.Lock()
	state.cleanups = append(state.cleanups, cleanup)
	state.mu.Unlock()
}

func (state *permissionRunState) cleanup() {
	if state == nil {
		return
	}
	state.mu.Lock()
	cleanups := state.cleanups
	state.cleanups = nil
	state.mu.Unlock()
	for i := len(cleanups) - 1; i >= 0; i-- {
		cleanups[i]()
	}
}

type runLifecycle struct {
	options     *Options
	session     qgruntime.TurnSession
	provider    Provider
	permissions *permissionRunState
}

func newRunLifecycle(options *Options) *runLifecycle {
	return &runLifecycle{options: options}
}

func (l *runLifecycle) openSession(ctx context.Context, provider Provider) error {
	turnSessions := l.options.TurnSessionProvider
	if turnSessions == nil {
		turnSessions = qgruntime.NewProviderTurnSessionProvider(provider, qgruntime.ProviderCapabilities{})
	}
	session, sessionErr := turnSessions.OpenTurnSession(ctx)
	if sessionErr != nil {
		return fmt.Errorf("agent: open turn session: %w", sessionErr)
	}
	l.session = session
	return nil
}

func (l *runLifecycle) prewarmSession(ctx context.Context) {
	_ = l.session.Prewarm(ctx)
}

func (l *runLifecycle) useSessionProvider() {
	l.provider = sessionProvider{session: l.session}
}

func (l *runLifecycle) closeSession() {
	_ = l.session.Close()
}

func (l *runLifecycle) cleanupPermissions() {
	l.permissions.cleanup()
}

func (l *runLifecycle) sessionEnd(ctx context.Context, result *Result, runErr *error) {
	dispatchSessionEnd(context.WithoutCancel(ctx), *l.options, *result, *runErr)
}
