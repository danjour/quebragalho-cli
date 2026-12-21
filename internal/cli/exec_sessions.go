package cli

import (
	"encoding/json"
	"fmt"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"io"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/accountswitch"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

type execSessionRecorder struct {
	prepared              sessions.PreparedExec
	lastSeq               int
	err                   error
	deferredUsage         []sessions.AppendEventInput
	deferFirstCheckpoint  bool
	pendingCheckpoint     *sessions.ContinuationSnapshot
	firstCheckpointStored bool
}

func newExecSessionRecorder(prepared sessions.PreparedExec) execSessionRecorder {
	return execSessionRecorder{
		prepared:             prepared,
		lastSeq:              prepared.Session.EventCount,
		deferFirstCheckpoint: prepared.Mode == sessions.ModeNew,
	}
}

func (recorder *execSessionRecorder) captureCheckpoint(workspaceRoot string, call agent.ToolCall) (sessions.Event, bool) {
	if recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		return sessions.Event{}, false
	}
	var args map[string]any
	if call.Arguments != "" {
		_ = json.Unmarshal([]byte(call.Arguments), &args)
	}
	targets := tools.MutationTargets(workspaceRoot, call.Name, args)
	if len(targets) == 0 {
		return sessions.Event{}, false
	}
	event, err := recorder.prepared.Store.CaptureToolCheckpoint(recorder.prepared.Session.SessionID, workspaceRoot, call.Name, targets)
	if err != nil || event.Type == "" {
		return sessions.Event{}, false
	}
	if event.Sequence > recorder.lastSeq {
		recorder.lastSeq = event.Sequence
	}
	return event, true
}

func shouldUseExecSession(options execOptions) bool {
	return options.outputFormat == execOutputStreamJSON ||
		options.resume != "" ||
		options.resumeLatest ||
		options.fork != "" ||
		options.initSessionID != ""
}

func preflightExecSessionWithStore(options execOptions, store *sessions.Store) error {
	if options.resume == "" && !options.resumeLatest && options.fork == "" {
		return nil
	}
	if (options.resume != "" || options.resumeLatest) && options.fork != "" {
		return execUsageError{"Use either --resume or --fork, not both."}
	}

	if store == nil {
		store = sessions.NewStore(sessions.StoreOptions{})
	}
	switch {
	case options.fork != "":
		session, err := store.Get(options.fork)
		if err != nil {
			return err
		}
		if session == nil {
			return execUsageError{"QG session not found: " + options.fork}
		}
	case options.resume != "":
		session, err := store.Get(options.resume)
		if err != nil {
			return err
		}
		if session == nil {
			return execUsageError{"QG session not found: " + options.resume}
		}
		if !session.CanResumeExec(options.tag, options.callingSessionID) {
			return execUsageError{"QG session is not resumable: " + options.resume}
		}
	case options.resumeLatest:
		latest, err := store.LatestResumable()
		if err != nil {
			return err
		}
		if latest == nil {
			return execUsageError{"No QG sessions available to resume."}
		}
	}
	return nil
}

func applyExecSessionProviderAccount(options execOptions, store *sessions.Store, profile *config.ProviderProfile) {
	if store == nil || profile == nil {
		return
	}
	catalogID := providercatalog.NormalizeID(profile.CatalogID)
	if !agentaccounts.Supported(catalogID) {
		if descriptor, ok := providercatalog.Get(profile.Name); ok && agentaccounts.Supported(descriptor.ID) {
			catalogID = descriptor.ID
		} else {
			return
		}
	}
	session := execAccountSourceSession(options, store)
	if session == nil {
		return
	}
	targetID, ok := session.ProviderAccounts[catalogID]
	if !ok || strings.TrimSpace(targetID) == "" {
		return
	}
	account, found := accountswitch.Resolve(catalogID, targetID)
	if !found {
		return
	}
	if agentaccounts.IsSistema(account.ID) {
		profile.Account = ""
		return
	}
	profile.Account = account.ID
}

func execAccountSourceSession(options execOptions, store *sessions.Store) *sessions.Metadata {
	sessionID := strings.TrimSpace(options.fork)
	if sessionID == "" {
		sessionID = strings.TrimSpace(options.resume)
	}
	if sessionID == "" {
		sessionID = strings.TrimSpace(options.callingSessionID)
	}
	if sessionID != "" {
		session, err := store.Get(sessionID)
		if err != nil {
			return nil
		}
		return session
	}
	if options.resumeLatest {
		session, err := store.LatestResumable()
		if err != nil {
			return nil
		}
		return session
	}
	return nil
}

func createSessionTitle(prompt string) string {
	title := strings.Join(strings.Fields(prompt), " ")
	if len(title) > 80 {
		title = cutRuneBoundary(title, 80)
	}
	if title == "" {
		return "QG exec session"
	}
	return title
}

func execSessionTitle(options execOptions, prompt string) string {
	if title := strings.TrimSpace(options.sessionTitle); title != "" {
		return title
	}
	return createSessionTitle(prompt)
}

func specialistAgentName(sessionTitle string) string {
	title := strings.TrimSpace(sessionTitle)
	if title == "" {
		return ""
	}
	if name, _, ok := strings.Cut(title, ":"); ok {
		return strings.TrimSpace(name)
	}
	return title
}

func (recorder *execSessionRecorder) append(eventType sessions.EventType, payload any) {
	if recorder.err != nil || recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		return
	}
	input := sessions.AppendEventInput{Type: eventType, Payload: payload}
	if eventType == sessions.EventUsage {
		recorder.deferredUsage = append(recorder.deferredUsage, input)
		return
	}
	inputs := append(recorder.deferredUsage, input)
	recorder.deferredUsage = nil
	recorder.appendInputs(inputs)
}

func (recorder *execSessionRecorder) flushDeferredUsage() {
	if recorder.err != nil || len(recorder.deferredUsage) == 0 {
		return
	}
	if recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		recorder.deferredUsage = nil
		return
	}
	inputs := recorder.deferredUsage
	recorder.deferredUsage = nil
	recorder.appendInputs(inputs)
}

func (recorder *execSessionRecorder) appendInputs(inputs []sessions.AppendEventInput) {
	events, err := recorder.prepared.Store.AppendEvents(recorder.prepared.Session.SessionID, inputs)
	if err != nil {
		recorder.err = err
		return
	}
	for _, event := range events {
		if event.Sequence > recorder.lastSeq {
			recorder.lastSeq = event.Sequence
		}
	}
}

func (recorder *execSessionRecorder) saveContinuation(modelID, provider, effort string, messages []qgruntime.Message, loadedTools []string) {
	if recorder.err != nil || recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		return
	}
	if len(messages) == 0 {
		return
	}
	confirmed := sessions.ConfirmedContinuationPrefix(messages)
	if len(confirmed) == 0 {
		return
	}
	snap := sessions.ContinuationSnapshot{
		SessionID:       recorder.prepared.Session.SessionID,
		ModelID:         modelID,
		Provider:        provider,
		ReasoningEffort: effort,
		EventSeq:        recorder.lastSeq,
		Messages:        append([]qgruntime.Message(nil), confirmed...),
		LoadedTools:     append([]string(nil), loadedTools...),
	}
	if recorder.deferFirstCheckpoint && !recorder.firstCheckpointStored {
		recorder.pendingCheckpoint = &snap
		recorder.firstCheckpointStored = true
		return
	}
	recorder.deferFirstCheckpoint = false
	recorder.pendingCheckpoint = nil
	_ = recorder.prepared.Store.Continuations().Write(snap)
}

func (recorder *execSessionRecorder) saveContinuationFinal(modelID, provider, effort string, messages []qgruntime.Message, loadedTools []string) {
	if recorder.err != nil || recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		return
	}
	if !sessions.IsResumableKind(recorder.prepared.Session.SessionKind) || len(messages) == 0 {
		return
	}
	recorder.flushDeferredUsage()
	if recorder.err != nil {
		return
	}
	recorder.deferFirstCheckpoint = false
	recorder.pendingCheckpoint = nil
	repaired := sessions.RepairOrphanToolCalls(messages)
	_ = recorder.prepared.Store.Continuations().Write(sessions.ContinuationSnapshot{
		SessionID:       recorder.prepared.Session.SessionID,
		ModelID:         modelID,
		Provider:        provider,
		ReasoningEffort: effort,
		EventSeq:        recorder.lastSeq,
		Messages:        append([]qgruntime.Message(nil), repaired...),
		LoadedTools:     append([]string(nil), loadedTools...),
	})
}

func (recorder *execSessionRecorder) invalidateContinuation() {
	recorder.pendingCheckpoint = nil
	recorder.deferFirstCheckpoint = false
	if recorder.prepared.Store == nil || recorder.prepared.Session.SessionID == "" {
		return
	}
	_ = recorder.prepared.Store.Continuations().Invalidate(recorder.prepared.Session.SessionID)
}

func (recorder *execSessionRecorder) warnIfRecordingFailed(stderr io.Writer, format execOutputFormat) {
	recorder.flushDeferredUsage()
	if recorder.err != nil {
		if format == execOutputJSON || format == execOutputStreamJSON {
			fmt.Fprintf(stderr, "[qg] WARNING: session not fully recorded: %v\n", recorder.err)
			return
		}
		fmt.Fprint(stderr, helpText(i18n.CLIErrorExecSessionRecording, recorder.err))
	}
}
