package acp

import (
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func (a *Agent) prepareContinuation(sess *acpSession, userText string, opts *agent.Options) (string, int, bool) {
	store := a.deps.Store
	if store == nil {
		return buildPrompt(sess.snapshotHistory(), userText), 0, false
	}
	meta, err := store.Get(sess.id)
	if err != nil || meta == nil || !sessions.IsResumableKind(meta.SessionKind) {
		return buildPrompt(sess.snapshotHistory(), userText), 0, false
	}
	prepared := sessions.PreparedExec{Mode: sessions.ModeResume, Session: *meta, Store: store}
	opts.Continuation, opts.LoadedDeferredTools, _ = sessions.LoadResumeContinuation(prepared, opts.Model, opts.ProviderName, "")
	if agent.ContinuationFitsContext(userText, *opts) {
		return userText, meta.EventCount, true
	}
	opts.Continuation = nil
	opts.LoadedDeferredTools = nil
	return buildPrompt(sess.snapshotHistory(), userText), meta.EventCount, true
}

func (a *Agent) saveContinuation(opts *agent.Options, seq int, messages []qgruntime.Message, loaded []string) {
	if len(messages) == 0 {
		return
	}
	err := a.deps.Store.Continuations().Write(sessions.ContinuationSnapshot{
		SessionID:       opts.SessionID,
		ModelID:         opts.Model,
		Provider:        opts.ProviderName,
		ReasoningEffort: opts.ReasoningEffort,
		EventSeq:        seq,
		Messages:        sessions.RepairOrphanToolCalls(messages),
		LoadedTools:     loaded,
	})
	a.warnPersistence(nil, "save session continuation", "", err, false)
}
