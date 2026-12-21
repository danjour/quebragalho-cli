package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func TestRunSessionsListsLineageAndTree(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: sequenceClockCLI([]time.Time{
		time.Date(2026, 6, 4, 19, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 4, 19, 0, 1, 0, time.UTC),
		time.Date(2026, 6, 4, 19, 0, 2, 0, time.UTC),
		time.Date(2026, 6, 4, 19, 0, 3, 0, time.UTC),
		time.Date(2026, 6, 4, 19, 0, 4, 0, time.UTC),
	})})
	root, err := store.Create(sessions.CreateInput{SessionID: "root", Title: "Root session"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	child, err := store.CreateChild(root.SessionID, sessions.ChildInput{
		SessionID: "child",
		Title:     "Review child",
		Tag:       "specialist",
		Depth:     1,
		AgentName: "code-review",
		TaskID:    "task-7",
	})
	if err != nil {
		t.Fatalf("CreateChild returned error: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "list"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions list exit = %d, stderr = %q", exitCode, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Sessões QG") || !strings.Contains(output, root.SessionID) || !strings.Contains(output, child.SessionID) || !strings.Contains(output, "code-review") || !strings.Contains(output, "tag=specialist") || !strings.Contains(output, "depth=1") {
		t.Fatalf("sessions list output = %q, want root, child, and agent", output)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "lineage", child.SessionID}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions lineage exit = %d, stderr = %q", exitCode, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "root -> child") {
		t.Fatalf("sessions lineage output = %q, want root-to-child path", got)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "tree", root.SessionID, "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions tree exit = %d, stderr = %q", exitCode, stderr.String())
	}
	var tree sessions.TreeNode
	if err := json.Unmarshal(stdout.Bytes(), &tree); err != nil {
		t.Fatalf("sessions tree JSON did not decode: %v\n%s", err, stdout.String())
	}
	if tree.Session.SessionID != root.SessionID || len(tree.Children) != 1 || tree.Children[0].Session.SessionID != child.SessionID {
		t.Fatalf("sessions tree JSON = %#v, want root with one child", tree)
	}
}

func TestRunSessionsPlansRewindAndCompaction(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "plan", Title: "Plan session"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	for _, content := range []string{"alpha", "beta", "gamma", "delta"} {
		if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]string{"content": content}}); err != nil {
			t.Fatal(err)
		}
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "rewind-plan", session.SessionID, "--sequence", "2", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions rewind-plan exit = %d, stderr = %q", exitCode, stderr.String())
	}
	var rewind sessions.RewindPlan
	if err := json.Unmarshal(stdout.Bytes(), &rewind); err != nil {
		t.Fatalf("rewind-plan JSON did not decode: %v\n%s", err, stdout.String())
	}
	if rewind.TargetEventID != "plan:2" || rewind.KeptCount != 2 || rewind.DroppedCount != 2 {
		t.Fatalf("unexpected rewind plan: %#v", rewind)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "compact-plan", session.SessionID, "--preserve-last", "1", "--max-prompt-chars", "500", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions compact-plan exit = %d, stderr = %q", exitCode, stderr.String())
	}
	var compact sessions.CompactionPlan
	if err := json.Unmarshal(stdout.Bytes(), &compact); err != nil {
		t.Fatalf("compact-plan JSON did not decode: %v\n%s", err, stdout.String())
	}
	if compact.CompactableCount != 3 || compact.PreservedCount != 1 || !strings.Contains(compact.SummaryPrompt, "alpha") {
		t.Fatalf("unexpected compaction plan: %#v", compact)
	}
}

func TestRunSessionsRewindIsReachableAndHonorsExcludeTarget(t *testing.T) {
	makeStore := func() (*sessions.Store, string) {
		store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})
		session, err := store.Create(sessions.CreateInput{SessionID: "rw", Title: "Rewind", Cwd: t.TempDir()})
		if err != nil {
			t.Fatalf("Create returned error: %v", err)
		}
		for _, content := range []string{"alpha", "beta", "gamma", "delta"} {
			if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]string{"content": content}}); err != nil {
				t.Fatal(err)
			}
		}
		return store, session.SessionID
	}
	remainingAfterRewind := func(extra ...string) int {
		store, id := makeStore()
		var stdout, stderr bytes.Buffer
		args := append([]string{"sessions", "rewind", id, "--sequence", "2"}, extra...)
		if ec := runWithDeps(args, &stdout, &stderr, appDeps{
			newSessionStore: func() *sessions.Store { return store },
		}); ec != exitSuccess {
			t.Fatalf("sessions rewind %v exit = %d, stderr = %q", extra, ec, stderr.String())
		}
		events, err := store.ReadEvents(id)
		if err != nil {
			t.Fatal(err)
		}
		return len(events)
	}

	keepTarget := remainingAfterRewind()
	excludeTarget := remainingAfterRewind("--exclude-target")
	if excludeTarget >= keepTarget {
		t.Fatalf("--exclude-target should keep fewer events than keep-target: keep=%d exclude=%d", keepTarget, excludeTarget)
	}
}

func TestRunSessionsValidatesArgs(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "children", "missing"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitUsage {
		t.Fatalf("sessions children exit = %d, want usage", exitCode)
	}
	if !strings.Contains(stderr.String(), "Sessão QG não encontrada: missing") {
		t.Fatalf("sessions children stderr = %q, want missing-session error", stderr.String())
	}

	for _, test := range []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{name: "unknown command", args: []string{"sessions", "foo"}, wantStderr: `comando sessions desconhecido "foo"`},
		{name: "list extra arg", args: []string{"sessions", "list", "extra"}, wantStderr: "sessions list não aceita argumentos posicionais"},
		{name: "rewind flag on list", args: []string{"sessions", "list", "--sequence", "2"}, wantStderr: "só valem para sessions rewind-plan"},
		{name: "compaction flag on tree", args: []string{"sessions", "tree", "root", "--preserve-last", "2"}, wantStderr: "só valem para sessions compact-plan"},
		{name: "empty event flag", args: []string{"sessions", "list", "--event="}, wantStderr: "--event precisa de um valor"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			exitCode := runWithDeps(test.args, &stdout, &stderr, appDeps{
				newSessionStore: func() *sessions.Store {
					return store
				},
			})
			if exitCode != exitUsage {
				t.Fatalf("%v exit = %d, want usage", test.args, exitCode)
			}
			if !strings.Contains(stderr.String(), test.wantStderr) {
				t.Fatalf("%v stderr = %q, want %q", test.args, stderr.String(), test.wantStderr)
			}
		})
	}
}

func TestRunSessionsListFiltersByKind(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: sequenceClockCLI([]time.Time{
		time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 8, 12, 0, 1, 0, time.UTC),
	})})
	if _, err := store.Create(sessions.CreateInput{SessionID: "regular", Title: "Regular"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(sessions.CreateInput{
		SessionID:   "draft",
		SessionKind: sessions.SessionKindSpecDraft,
		Title:       "Spec draft",
		SpecID:      "2026-06-08-spec-draft",
		SpecStatus:  sessions.SpecStatusDraft,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(sessions.CreateInput{SessionID: "side", SessionKind: sessions.SessionKindSide, Title: "BTW side"}); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "list", "--kind", "spec-draft"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions list --kind exit = %d, stderr = %q", exitCode, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "draft") || strings.Contains(output, "regular") || !strings.Contains(output, "spec=draft") {
		t.Fatalf("filtered sessions output = %q", output)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "list", "--kind", "side"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitSuccess || !strings.Contains(stdout.String(), "side") || strings.Contains(stdout.String(), "regular") {
		t.Fatalf("sessions list --kind side exit=%d stdout=%q stderr=%q", exitCode, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "tree", "draft", "--kind", "spec-draft"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store {
			return store
		},
	})
	if exitCode != exitUsage || !strings.Contains(stderr.String(), "--kind só vale para sessions list") {
		t.Fatalf("expected --kind validation error, exit=%d stderr=%q", exitCode, stderr.String())
	}
}

func TestRunSessionsRmDeletesByID(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})
	first, err := store.Create(sessions.CreateInput{SessionID: "qg_rm_1", Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(sessions.CreateInput{SessionID: "qg_rm_2", Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "rm", first.SessionID, second.SessionID}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions rm exit = %d, stderr = %q", exitCode, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Sessão "+first.SessionID+" excluída.") || !strings.Contains(output, "Sessão "+second.SessionID+" excluída.") {
		t.Fatalf("sessions rm output = %q", output)
	}
	for _, id := range []string{first.SessionID, second.SessionID} {
		if loaded, _ := store.Get(id); loaded != nil {
			t.Fatalf("session %s still exists after rm", id)
		}
	}

	third, err := store.Create(sessions.CreateInput{SessionID: "qg_rm_3", Title: "Third"})
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "delete", third.SessionID}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions delete alias exit = %d, stderr = %q", exitCode, stderr.String())
	}
	if loaded, _ := store.Get(third.SessionID); loaded != nil {
		t.Fatal("sessions delete alias did not remove the session")
	}
}

func TestRunSessionsRmReportsMissingLockedAndJSON(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})
	victim, err := store.Create(sessions.CreateInput{SessionID: "qg_rm_ok", Title: "OK"})
	if err != nil {
		t.Fatal(err)
	}
	locked, err := store.Create(sessions.CreateInput{SessionID: "qg_rm_locked", Title: "Locked"})
	if err != nil {
		t.Fatal(err)
	}
	lock, err := store.TryAcquireSessionLock(locked.SessionID)
	if err != nil {
		t.Fatalf("TryAcquireSessionLock: %v", err)
	}
	defer lock.Release()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "rm", victim.SessionID, "ghost", locked.SessionID}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitCrash {
		t.Fatalf("sessions rm mixed exit = %d, want crash", exitCode)
	}
	if loaded, _ := store.Get(victim.SessionID); loaded != nil {
		t.Fatal("unlocked session was not deleted")
	}
	if loaded, _ := store.Get(locked.SessionID); loaded == nil {
		t.Fatal("locked session was deleted")
	}
	errText := stderr.String()
	if !strings.Contains(errText, "Sessão QG não encontrada: ghost") {
		t.Fatalf("missing-session error missing from stderr: %q", errText)
	}
	if !strings.Contains(errText, "em uso por outro processo") {
		t.Fatalf("locked-session error missing from stderr: %q", errText)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "rm", "ghost2", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitUsage {
		t.Fatalf("sessions rm --json missing exit = %d, want usage", exitCode)
	}
	var report struct {
		Deleted []string `json:"deleted"`
		Errors  []struct {
			SessionID string `json:"sessionId"`
			Error     string `json:"error"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("sessions rm --json did not decode: %v\n%s", err, stdout.String())
	}
	if len(report.Deleted) != 0 || len(report.Errors) != 1 || report.Errors[0].SessionID != "ghost2" {
		t.Fatalf("sessions rm --json report = %#v", report)
	}
}

func TestRunSessionsPruneDeletesByAgeAndKeep(t *testing.T) {
	now := time.Now()
	mutable := now.Add(-200 * time.Hour)
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: func() time.Time { return mutable }})
	if _, err := store.Create(sessions.CreateInput{SessionID: "qg_prune_old", Title: "Old"}); err != nil {
		t.Fatal(err)
	}
	mutable = now
	if _, err := store.Create(sessions.CreateInput{SessionID: "qg_prune_new", Title: "New"}); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "prune", "--older-than", "7d"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions prune exit = %d, stderr = %q", exitCode, stderr.String())
	}
	if loaded, _ := store.Get("qg_prune_old"); loaded != nil {
		t.Fatal("old session survived prune --older-than 7d")
	}
	if loaded, _ := store.Get("qg_prune_new"); loaded == nil {
		t.Fatal("new session was pruned")
	}
	if !strings.Contains(stdout.String(), "1") {
		t.Fatalf("prune output = %q", stdout.String())
	}
}

func TestRunSessionsPruneKeepDryRunJSONAndValidation(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: sequenceClockCLI([]time.Time{
		time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 8, 12, 0, 1, 0, time.UTC),
		time.Date(2026, 6, 8, 12, 0, 2, 0, time.UTC),
	})})
	for _, id := range []string{"qg_pk_1", "qg_pk_2", "qg_pk_3"} {
		if _, err := store.Create(sessions.CreateInput{SessionID: id, Title: id}); err != nil {
			t.Fatal(err)
		}
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "prune", "--keep", "1", "--dry-run", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions prune --dry-run exit = %d, stderr = %q", exitCode, stderr.String())
	}
	var result sessions.PruneResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("prune JSON did not decode: %v\n%s", err, stdout.String())
	}
	if !result.DryRun || len(result.Deleted) != 2 || result.Kept != 1 {
		t.Fatalf("prune dry-run result = %#v", result)
	}
	for _, id := range []string{"qg_pk_1", "qg_pk_2", "qg_pk_3"} {
		if loaded, _ := store.Get(id); loaded == nil {
			t.Fatalf("dry-run removed %s", id)
		}
	}

	stdout.Reset()
	stderr.Reset()
	exitCode = runWithDeps([]string{"sessions", "prune", "--keep", "1"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitSuccess {
		t.Fatalf("sessions prune --keep exit = %d, stderr = %q", exitCode, stderr.String())
	}
	if loaded, _ := store.Get("qg_pk_3"); loaded == nil {
		t.Fatal("newest session was pruned by --keep 1")
	}
	for _, id := range []string{"qg_pk_1", "qg_pk_2"} {
		if loaded, _ := store.Get(id); loaded != nil {
			t.Fatalf("%s survived prune --keep 1", id)
		}
	}

	for _, test := range []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{name: "no criteria", args: []string{"sessions", "prune"}, wantStderr: "sessions prune exige --older-than ou --keep"},
		{name: "bad duration", args: []string{"sessions", "prune", "--older-than", "banana"}, wantStderr: "valor inválido para --older-than"},
		{name: "positional arg", args: []string{"sessions", "prune", "extra"}, wantStderr: "sessions prune não aceita argumentos posicionais"},
		{name: "prune flag on list", args: []string{"sessions", "list", "--keep", "2"}, wantStderr: "só valem para sessions prune"},
		{name: "dry-run on rm", args: []string{"sessions", "rm", "qg_pk_3", "--dry-run"}, wantStderr: "só valem para sessions prune"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			exitCode := runWithDeps(test.args, &stdout, &stderr, appDeps{
				newSessionStore: func() *sessions.Store { return store },
			})
			if exitCode != exitUsage {
				t.Fatalf("%v exit = %d, want usage", test.args, exitCode)
			}
			if !strings.Contains(stderr.String(), test.wantStderr) {
				t.Fatalf("%v stderr = %q, want %q", test.args, stderr.String(), test.wantStderr)
			}
		})
	}
}

func TestSessionsCompletionsIncludeManageSubcommands(t *testing.T) {
	contexts := completionContexts(completionRoot)
	found := false
	for _, context := range contexts {
		if context.path != "sessions" && context.path != "session" {
			continue
		}
		found = true
		set := map[string]bool{}
		for _, candidate := range context.candidates {
			set[candidate] = true
		}
		for _, want := range []string{"rm", "delete", "remove", "prune"} {
			if !set[want] {
				t.Fatalf("sessions completions %v missing %q", context.candidates, want)
			}
		}
	}
	if !found {
		t.Fatal("sessions completion context not found")
	}
}

func sequenceClockCLI(values []time.Time) func() time.Time {
	index := 0
	return func() time.Time {
		if index >= len(values) {
			return values[len(values)-1]
		}
		value := values[index]
		index++
		return value
	}
}

func TestFormatCompactionPlanTruncadoSimNao(t *testing.T) {
	truncated := formatCompactionPlan(sessions.CompactionPlan{SessionID: "s1", Truncated: true})
	if !strings.Contains(truncated, "truncado: sim") {
		t.Fatalf("truncated plan must show sim:\n%s", truncated)
	}
	if strings.Contains(truncated, "truncado: true") {
		t.Fatalf("truncated plan leaked English bool:\n%s", truncated)
	}
	plain := formatCompactionPlan(sessions.CompactionPlan{SessionID: "s1", Truncated: false})
	if !strings.Contains(plain, "truncado: não") {
		t.Fatalf("non-truncated plan must show não:\n%s", plain)
	}
}

func TestRunSessionsRewindMissingCwdMessage(t *testing.T) {
	store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir(), Now: fixedCLITime("2026-06-04T19:30:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "nocwd", Title: "NoCwd", Cwd: ""})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AppendEvent(session.SessionID, sessions.AppendEventInput{Type: sessions.EventMessage, Payload: map[string]string{"content": "hi"}}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"sessions", "rewind", session.SessionID, "--sequence", "1"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
	})
	if exitCode != exitUsage {
		t.Fatalf("exit = %d, want usage", exitCode)
	}
	if !strings.Contains(stderr.String(), "a sessão não tem pasta de trabalho registrada (cwd); não é possível restaurar os arquivos") {
		t.Fatalf("rewind cwd message = %q", stderr.String())
	}
}
