package sessions

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

const (
	continuationV2TestVersion          = 2
	continuationV2TestDirName          = "continuation"
	continuationV2TestBaseFile         = "base.json"
	continuationV2TestDeltasFile       = "deltas.jsonl"
	continuationV2TestGenerationPrefix = "gen-"
	continuationV2TestMaxDeltaLines    = 512
)

type continuationV2TestManifest struct {
	Version    int    `json:"v"`
	SessionID  string `json:"sessionId"`
	Generation string `json:"generation"`
	BaseCount  int    `json:"baseCount"`
	UpdatedAt  string `json:"updatedAt"`
}

type continuationV2TestMetadata struct {
	Version         int      `json:"v"`
	SessionID       string   `json:"sessionId"`
	Generation      string   `json:"generation"`
	ModelID         string   `json:"modelId"`
	Provider        string   `json:"provider,omitempty"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	GoalKey         string   `json:"goalKey,omitempty"`
	EventSeq        int      `json:"eventSeq"`
	RunID           int64    `json:"runId,omitempty"`
	LoadedTools     []string `json:"loadedTools,omitempty"`
	SavedAt         string   `json:"savedAt"`
}

type continuationV2TestBase struct {
	continuationV2TestMetadata
	Messages []qgruntime.Message `json:"messages"`
}

type continuationV2TestDelta struct {
	continuationV2TestMetadata
	From     int                 `json:"from"`
	To       int                 `json:"to"`
	Messages []qgruntime.Message `json:"messages"`
}

func TestContinuationV2WriterRoundTripExact(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_exact"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	full := continuationV2ExactSnapshot(session.SessionID)
	full.Messages[0].Content = strings.Repeat("frozen system instructions ", 220)
	checkpoint := full
	checkpoint.Messages = deepCopyMessages(full.Messages[:2])
	checkpoint.EventSeq = 8
	if err := store.WriteContinuation(checkpoint); err != nil {
		t.Fatalf("checkpoint WriteContinuation: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation checkpoint: %v", err)
	}
	wantCheckpoint := checkpoint
	wantCheckpoint.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, wantCheckpoint) {
		t.Fatalf("checkpoint round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, wantCheckpoint)
	}
	withToolExchange := full
	withToolExchange.Messages = deepCopyMessages(full.Messages[:4])
	withToolExchange.EventSeq = 9
	if err := store.WriteContinuation(withToolExchange); err != nil {
		t.Fatalf("first delta WriteContinuation: %v", err)
	}
	if err := store.WriteContinuation(full); err != nil {
		t.Fatalf("second delta WriteContinuation: %v", err)
	}
	metadataOnly := full
	metadataOnly.ModelID = "model-v2-latest"
	metadataOnly.Provider = "provider-latest"
	metadataOnly.ReasoningEffort = "low"
	metadataOnly.GoalKey = "goal-latest"
	metadataOnly.EventSeq = 12
	metadataOnly.RunID = 43
	metadataOnly.LoadedTools = []string{"write_file"}
	metadataOnly.SavedAt = "2026-12-10T12:05:00Z"
	if err := store.WriteContinuation(metadataOnly); err != nil {
		t.Fatalf("metadata delta WriteContinuation: %v", err)
	}
	loaded, err = store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation final: %v", err)
	}
	want := metadataOnly
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
	generation := continuationV2ActiveGeneration(t, store, session.SessionID)
	lines := continuationV2DeltaLines(t, store, session.SessionID, generation)
	if len(lines) != 3 {
		t.Fatalf("delta line count = %d, want 3", len(lines))
	}
	wantCounts := []int{2, 1, 0}
	for index, wantCount := range wantCounts {
		var delta continuationV2TestDelta
		if err := json.Unmarshal(lines[index], &delta); err != nil {
			t.Fatalf("decode delta %d: %v", index, err)
		}
		if len(delta.Messages) != wantCount {
			t.Fatalf("delta %d message count = %d, want %d", index, len(delta.Messages), wantCount)
		}
	}
	var last continuationV2TestDelta
	if err := json.Unmarshal(lines[2], &last); err != nil {
		t.Fatalf("decode metadata delta: %v", err)
	}
	if last.From != last.To || last.From != len(full.Messages) {
		t.Fatalf("metadata delta range = [%d,%d), want [%d,%d)", last.From, last.To, len(full.Messages), len(full.Messages))
	}
	if runtime.GOOS != "windows" {
		for path, wantPerm := range map[string]os.FileMode{
			continuationV2TestRootPath(store, session.SessionID):                   0o700,
			continuationV2TestGenerationPath(store, session.SessionID, generation): 0o700,
			continuationV2TestBasePath(store, session.SessionID, generation):       0o600,
			continuationV2TestDeltasPath(store, session.SessionID, generation):     0o600,
			store.continuationPath(session.SessionID):                              0o600,
		} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("stat %s: %v", path, err)
			}
			if perm := info.Mode().Perm(); perm != wantPerm {
				t.Fatalf("%s perm = %o, want %o", path, perm, wantPerm)
			}
		}
	}
}

func TestContinuationV2WritesOnlySuffixesAndKeepsBase(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_bytes"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	baseMessages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: strings.Repeat("system instructions ", 240)},
		{Role: qgruntime.MessageRoleUser, Content: strings.Repeat("initial user context ", 120)},
	}
	additions := []qgruntime.Message{
		{Role: qgruntime.MessageRoleAssistant, Content: "first short answer"},
		{Role: qgruntime.MessageRoleUser, Content: "second short question"},
		{Role: qgruntime.MessageRoleAssistant, Content: "third short answer"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", Provider: "p", EventSeq: 1, Messages: deepCopyMessages(baseMessages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("checkpoint WriteContinuation: %v", err)
	}
	generation := continuationV2ActiveGeneration(t, store, session.SessionID)
	basePath := continuationV2TestBasePath(store, session.SessionID, generation)
	baseBefore, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatalf("read base before deltas: %v", err)
	}
	messages := deepCopyMessages(baseMessages)
	for index, addition := range additions {
		messages = append(messages, addition)
		snap.Messages = deepCopyMessages(messages)
		snap.EventSeq = index + 2
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("delta WriteContinuation %d: %v", index, err)
		}
		baseAfter, err := os.ReadFile(basePath)
		if err != nil {
			t.Fatalf("read base after delta %d: %v", index, err)
		}
		if !bytes.Equal(baseBefore, baseAfter) {
			t.Fatalf("base.json changed after delta %d", index)
		}
		lines := continuationV2DeltaLines(t, store, session.SessionID, generation)
		if len(lines) != index+1 {
			t.Fatalf("delta line count after step %d = %d, want %d", index, len(lines), index+1)
		}
		var delta continuationV2TestDelta
		if err := json.Unmarshal(lines[len(lines)-1], &delta); err != nil {
			t.Fatalf("decode delta %d: %v", index, err)
		}
		if len(delta.Messages) != 1 || delta.Messages[0].Content != addition.Content {
			t.Fatalf("delta %d messages = %#v, want only %q", index, delta.Messages, addition.Content)
		}
		if int64(len(lines[len(lines)-1])) >= int64(len(baseBefore))/2 {
			t.Fatalf("delta %d wrote %d bytes, base is %d bytes", index, len(lines[len(lines)-1]), len(baseBefore))
		}
		if bytes.Contains(lines[len(lines)-1], []byte(baseMessages[0].Content)) {
			t.Fatalf("delta %d contains the base system message", index)
		}
	}
}

func TestContinuationV2PrefixChangeAndShrinkCheckpoint(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_prefix"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	liveMessages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleUser, Content: "original middle"},
		{Role: qgruntime.MessageRoleAssistant, Content: "assistant", ToolCalls: []qgruntime.ToolCall{{ID: "call-1", ProviderCallID: "provider-1", Name: "read_file", Arguments: `{"path":"a"}`, Signature: "sig"}}},
		{Role: qgruntime.MessageRoleTool, Content: "result", ToolCallID: "call-1", ToolCallProviderID: "provider-1"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", Provider: "p", EventSeq: 1, Messages: liveMessages, SavedAt: "2026-12-10T12:00:00Z"}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("checkpoint WriteContinuation: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	liveMessages[1].Content = "changed middle"
	liveMessages[2].ToolCalls[0].Arguments = `{"path":"changed"}`
	grownMessages := deepCopyMessages(liveMessages)
	grownMessages = append(grownMessages, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: "new tail"})
	changed := snap
	changed.EventSeq = 2
	changed.Messages = grownMessages
	if err := store.WriteContinuation(changed); err != nil {
		t.Fatalf("changed prefix WriteContinuation: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("changed prefix reused the generation")
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation changed prefix: %v", err)
	}
	wantChanged := changed
	wantChanged.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, wantChanged) {
		t.Fatalf("changed prefix round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, wantChanged)
	}
	shrunk := changed
	shrunk.EventSeq = 3
	shrunk.Messages = deepCopyMessages(changed.Messages[:2])
	if err := store.WriteContinuation(shrunk); err != nil {
		t.Fatalf("shrunk WriteContinuation: %v", err)
	}
	thirdGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if thirdGeneration == secondGeneration {
		t.Fatal("shrunk messages reused the generation")
	}
	loaded, err = store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation shrunk: %v", err)
	}
	wantShrunk := shrunk
	wantShrunk.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, wantShrunk) {
		t.Fatalf("shrunk round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, wantShrunk)
	}
}

func TestContinuationV2EventSeqRegressionCheckpoints(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_eventseq_regression"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: strings.Repeat("event sequence regression base context ", 160)},
		{Role: qgruntime.MessageRoleUser, Content: "first question"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", Provider: "p", EventSeq: 10, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation seq 10: %v", err)
	}
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: "first answer"})
	snap.EventSeq = 8
	snap.Messages = deepCopyMessages(messages)
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation seq 8: %v", err)
	}
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: "follow-up"})
	snap.EventSeq = 12
	snap.Messages = deepCopyMessages(messages)
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation seq 12: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil after an EventSeq regression")
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("round trip after EventSeq regression mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2RewriteCreatesNewGenerationAndRemovesOld(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_rewrite"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleUser, Content: "before rewrite"},
		{Role: qgruntime.MessageRoleAssistant, Content: "answer"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", EventSeq: 1, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: "more"})
	snap.Messages = deepCopyMessages(messages)
	snap.EventSeq = 2
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("delta WriteContinuation: %v", err)
	}
	rewritten := snap
	rewritten.EventSeq = 3
	rewritten.Messages = deepCopyMessages(messages[:2])
	if err := store.Continuations().Rewrite(rewritten); err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("Rewrite reused the generation")
	}
	dirs := continuationV2GenerationDirs(t, store, session.SessionID)
	if len(dirs) != 1 || dirs[0] != continuationV2TestGenerationPrefix+secondGeneration {
		t.Fatalf("generation dirs = %v, want only %q", dirs, continuationV2TestGenerationPrefix+secondGeneration)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := rewritten
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("rewrite round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2CheckpointPolicy(t *testing.T) {
	t.Run("line limit", func(t *testing.T) {
		store := NewStore(StoreOptions{RootDir: t.TempDir()})
		session, err := store.Create(CreateInput{SessionID: "cont_v2_line_limit"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		snap := ContinuationSnapshot{
			SessionID: session.SessionID,
			ModelID:   "m",
			EventSeq:  1,
			SavedAt:   "2026-12-10T12:00:00Z",
			Messages: []qgruntime.Message{
				{Role: qgruntime.MessageRoleSystem, Content: strings.Repeat("system context for the line-limit base ", 4200)},
				{Role: qgruntime.MessageRoleUser, Content: "user"},
			},
		}
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("checkpoint WriteContinuation: %v", err)
		}
		firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
		for index := 0; index < continuationV2TestMaxDeltaLines; index++ {
			snap.EventSeq++
			if err := store.WriteContinuation(snap); err != nil {
				t.Fatalf("metadata WriteContinuation %d: %v", index, err)
			}
		}
		if got := continuationV2ActiveGeneration(t, store, session.SessionID); got != firstGeneration {
			t.Fatalf("generation changed before the line limit: %q != %q", got, firstGeneration)
		}
		if lines := continuationV2DeltaLines(t, store, session.SessionID, firstGeneration); len(lines) != continuationV2TestMaxDeltaLines {
			t.Fatalf("delta lines = %d, want %d", len(lines), continuationV2TestMaxDeltaLines)
		}
		snap.EventSeq++
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("limit WriteContinuation: %v", err)
		}
		if got := continuationV2ActiveGeneration(t, store, session.SessionID); got == firstGeneration {
			t.Fatal("line limit did not force a checkpoint")
		}
	})
	t.Run("accumulated bytes beyond base", func(t *testing.T) {
		store := NewStore(StoreOptions{RootDir: t.TempDir()})
		session, err := store.Create(CreateInput{SessionID: "cont_v2_byte_limit"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		messages := []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: strings.Repeat("base context ", 320)},
			{Role: qgruntime.MessageRoleUser, Content: "user"},
		}
		snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", EventSeq: 1, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("checkpoint WriteContinuation: %v", err)
		}
		firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
		baseInfo, err := os.Stat(continuationV2TestBasePath(store, session.SessionID, firstGeneration))
		if err != nil {
			t.Fatalf("stat base: %v", err)
		}
		chunkSize := int(baseInfo.Size() / 3)
		roles := []qgruntime.MessageRole{qgruntime.MessageRoleAssistant, qgruntime.MessageRoleUser, qgruntime.MessageRoleAssistant}
		for index, role := range roles {
			messages = append(messages, qgruntime.Message{Role: role, Content: strings.Repeat("x", chunkSize)})
			snap.Messages = deepCopyMessages(messages)
			snap.EventSeq++
			if err := store.WriteContinuation(snap); err != nil {
				t.Fatalf("delta WriteContinuation %d: %v", index, err)
			}
		}
		if got := continuationV2ActiveGeneration(t, store, session.SessionID); got == firstGeneration {
			t.Fatal("accumulated delta bytes did not force a checkpoint")
		}
		loaded, err := store.ReadContinuation(session.SessionID)
		if err != nil {
			t.Fatalf("ReadContinuation: %v", err)
		}
		want := snap
		want.Version = continuationVersion
		if !reflect.DeepEqual(*loaded, want) {
			t.Fatalf("byte checkpoint round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
		}
	})
}

func TestContinuationV2OrphanGenerationKeepsPreviousState(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_orphan"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	previous := continuationV2ExactSnapshot(session.SessionID)
	previous.Messages = deepCopyMessages(previous.Messages[:2])
	if err := store.WriteContinuation(previous); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}
	orphan := continuationV2ExactSnapshot(session.SessionID)
	writeContinuationV2GenerationFiles(t, store, orphan, "orphan", len(orphan.Messages), nil)
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := previous
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("orphan generation changed the snapshot\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2TornDeltaTailUsesLastCompleteDelta(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_torn"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	full := continuationV2ExactSnapshot(session.SessionID)
	checkpoint := full
	checkpoint.Messages = deepCopyMessages(full.Messages[:2])
	if err := store.WriteContinuation(checkpoint); err != nil {
		t.Fatalf("checkpoint WriteContinuation: %v", err)
	}
	middle := full
	middle.Messages = deepCopyMessages(full.Messages[:4])
	if err := store.WriteContinuation(middle); err != nil {
		t.Fatalf("first delta WriteContinuation: %v", err)
	}
	if err := store.WriteContinuation(full); err != nil {
		t.Fatalf("second delta WriteContinuation: %v", err)
	}
	generation := continuationV2ActiveGeneration(t, store, session.SessionID)
	file, err := os.OpenFile(continuationV2TestDeltasPath(store, session.SessionID, generation), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open deltas: %v", err)
	}
	if _, err := file.WriteString(`{"v":2,"sessionId":"cont_v2_torn","generation":"` + generation + `","from":5,"to":6,"messages":[{"Role":"user","Content":"incomplete"`); err != nil {
		_ = file.Close()
		t.Fatalf("append torn delta: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close torn delta: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := full
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("torn tail changed the complete snapshot\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2ForgottenTemporaryFilesAndLegacyManifestIgnored(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_temp"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2ExactSnapshot(session.SessionID)
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}
	generation := continuationV2ActiveGeneration(t, store, session.SessionID)
	generationDir := continuationV2TestGenerationPath(store, session.SessionID, generation)
	for path, content := range map[string]string{
		filepath.Join(store.sessionPath(session.SessionID), ContinuationFile+".tmp-99"):      "garbage",
		filepath.Join(generationDir, continuationV2TestBaseFile+".tmp-99"):                   "garbage",
		filepath.Join(generationDir, continuationV2TestDeltasFile+".tmp-99"):                 "garbage",
		filepath.Join(continuationV2TestRootPath(store, session.SessionID), "manifest.json"): `{"v":2,"sessionId":"cont_v2_temp","generation":"missing","baseCount":1}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write forgotten file %s: %v", path, err)
		}
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("temporary files changed the snapshot\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2AppendIOErrorForcesNextCheckpoint(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_io_error"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleUser, Content: "user"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", EventSeq: 1, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("checkpoint WriteContinuation: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	deltaPath := continuationV2TestDeltasPath(store, session.SessionID, firstGeneration)
	if err := os.Mkdir(deltaPath, 0o700); err != nil {
		t.Fatalf("mkdir delta blocker: %v", err)
	}
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: "answer"})
	snap.Messages = deepCopyMessages(messages)
	snap.EventSeq = 2
	if err := store.WriteContinuation(snap); err == nil {
		t.Fatal("append through a directory blocker must fail")
	}
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("recovery WriteContinuation: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("append I/O error did not force a checkpoint")
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("recovery round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2DowngradeAndUpgrade(t *testing.T) {
	t.Run("old qg overwrites with v1", func(t *testing.T) {
		store := NewStore(StoreOptions{RootDir: t.TempDir()})
		session, err := store.Create(CreateInput{SessionID: "cont_v2_down_v1"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		v2 := continuationV2ExactSnapshot(session.SessionID)
		if err := store.WriteContinuation(v2); err != nil {
			t.Fatalf("WriteContinuation v2: %v", err)
		}
		old := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 99)
		writeContinuationV1TestSnapshot(t, store, old)
		loaded, err := store.ReadContinuation(session.SessionID)
		if err != nil {
			t.Fatalf("ReadContinuation: %v", err)
		}
		if loaded == nil || loaded.ModelID != "model-v1" || loaded.EventSeq != 99 {
			t.Fatalf("v1 overwrite was not honored: %#v", loaded)
		}
	})
	t.Run("old qg rewind deletes only continuation json", func(t *testing.T) {
		store := NewStore(StoreOptions{RootDir: t.TempDir()})
		session, err := store.Create(CreateInput{SessionID: "cont_v2_rewind_old"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		snap := continuationV2ExactSnapshot(session.SessionID)
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("WriteContinuation: %v", err)
		}
		if err := os.Remove(store.continuationPath(session.SessionID)); err != nil {
			t.Fatalf("remove continuation.json: %v", err)
		}
		loaded, err := store.ReadContinuation(session.SessionID)
		if err != nil || loaded != nil {
			t.Fatalf("rewound continuation = (%#v, %v), want (nil, nil)", loaded, err)
		}
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("WriteContinuation after rewind: %v", err)
		}
		dirs := continuationV2GenerationDirs(t, store, session.SessionID)
		active := continuationV2ActiveGeneration(t, store, session.SessionID)
		if len(dirs) != 1 || dirs[0] != continuationV2TestGenerationPrefix+active {
			t.Fatalf("orphan generations after rewrite = %v, want only %q", dirs, continuationV2TestGenerationPrefix+active)
		}
	})
	t.Run("v2 manifest fails v1 validation as unsupported version", func(t *testing.T) {
		store := NewStore(StoreOptions{RootDir: t.TempDir()})
		session, err := store.Create(CreateInput{SessionID: "cont_v2_old_validate"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		snap := continuationV2ExactSnapshot(session.SessionID)
		if err := store.WriteContinuation(snap); err != nil {
			t.Fatalf("WriteContinuation: %v", err)
		}
		data, err := os.ReadFile(store.continuationPath(session.SessionID))
		if err != nil {
			t.Fatalf("read continuation: %v", err)
		}
		var asV1 ContinuationSnapshot
		if err := json.Unmarshal(data, &asV1); err != nil {
			t.Fatalf("decode manifest as v1 shape: %v", err)
		}
		err = ValidateContinuationSnapshot(session.SessionID, &asV1)
		if err == nil || !strings.Contains(err.Error(), "unsupported version 2") {
			t.Fatalf("v1 validation error = %v, want unsupported version 2", err)
		}
	})
}

func TestContinuationReadUnknownVersionStillErrors(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_unknown_version"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2PrecedenceSnapshot(session.SessionID, "model-future", 4)
	snap.Version = 3
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal future snapshot: %v", err)
	}
	if err := os.WriteFile(store.continuationPath(session.SessionID), append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write future snapshot: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err == nil || !strings.Contains(err.Error(), "unsupported version 3") || loaded != nil {
		t.Fatalf("future continuation = (%#v, %v), want unsupported version 3", loaded, err)
	}
}

func TestContinuationV2LazyMigrationOverwritesV1(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_migration"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	old := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 3)
	writeContinuationV1TestSnapshot(t, store, old)
	next := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 4)
	next.SavedAt = "2026-12-10T12:00:00Z"
	if err := store.WriteContinuation(next); err != nil {
		t.Fatalf("WriteContinuation migration: %v", err)
	}
	data, err := os.ReadFile(store.continuationPath(session.SessionID))
	if err != nil {
		t.Fatalf("read continuation: %v", err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("decode migrated continuation: %v", err)
	}
	if fields["v"] != float64(continuationV2TestVersion) {
		t.Fatalf("migrated continuation version = %#v, want 2", fields["v"])
	}
	if _, present := fields["messages"]; present {
		t.Fatal("v2 manifest carries a full messages snapshot")
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := next
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("migration round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2FirstWriteInAnotherProcessIsCheckpoint(t *testing.T) {
	root := t.TempDir()
	store1 := NewStore(StoreOptions{RootDir: root})
	session, err := store1.Create(CreateInput{SessionID: "cont_v2_process"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleUser, Content: "user"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", EventSeq: 1, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store1.WriteContinuation(snap); err != nil {
		t.Fatalf("store1 checkpoint: %v", err)
	}
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: "answer"})
	snap.Messages = deepCopyMessages(messages)
	snap.EventSeq = 2
	if err := store1.WriteContinuation(snap); err != nil {
		t.Fatalf("store1 delta: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store1, session.SessionID)
	store2 := NewStore(StoreOptions{RootDir: root})
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: "after restart"})
	snap.Messages = deepCopyMessages(messages)
	snap.EventSeq = 3
	if err := store2.WriteContinuation(snap); err != nil {
		t.Fatalf("store2 write: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store1, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("a process without in-memory state appended instead of checkpointing")
	}
	loaded, err := store1.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("restart round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2OtherProcessGenerationForcesCheckpoint(t *testing.T) {
	root := t.TempDir()
	store1 := NewStore(StoreOptions{RootDir: root})
	session, err := store1.Create(CreateInput{SessionID: "cont_v2_other_process"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "system"},
		{Role: qgruntime.MessageRoleUser, Content: "user"},
	}
	snap := ContinuationSnapshot{SessionID: session.SessionID, ModelID: "m", EventSeq: 1, Messages: deepCopyMessages(messages), SavedAt: "2026-12-10T12:00:00Z"}
	if err := store1.WriteContinuation(snap); err != nil {
		t.Fatalf("store1 checkpoint: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store1, session.SessionID)
	store2 := NewStore(StoreOptions{RootDir: root})
	other := snap
	other.ModelID = "other-process"
	if err := store2.WriteContinuation(other); err != nil {
		t.Fatalf("store2 checkpoint: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store1, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("test setup did not create a second generation")
	}
	messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleAssistant, Content: "answer"})
	snap.Messages = deepCopyMessages(messages)
	snap.EventSeq = 2
	if err := store1.WriteContinuation(snap); err != nil {
		t.Fatalf("store1 write after external generation change: %v", err)
	}
	thirdGeneration := continuationV2ActiveGeneration(t, store1, session.SessionID)
	if thirdGeneration == firstGeneration || thirdGeneration == secondGeneration {
		t.Fatalf("external generation change did not force a checkpoint, generation %q", thirdGeneration)
	}
	loaded, err := store1.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("external generation round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2MetadataOnlyDeltaValidation(t *testing.T) {
	cases := []struct {
		name     string
		from     int
		to       int
		messages []qgruntime.Message
		wantRead bool
	}{
		{name: "valid empty metadata delta", from: 5, to: 5, messages: []qgruntime.Message{}, wantRead: true},
		{name: "empty range with messages", from: 5, to: 5, messages: []qgruntime.Message{{Role: qgruntime.MessageRoleUser, Content: "bad"}}, wantRead: false},
		{name: "to before from", from: 5, to: 4, messages: []qgruntime.Message{}, wantRead: false},
		{name: "empty range hole", from: 4, to: 4, messages: []qgruntime.Message{}, wantRead: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			session, err := store.Create(CreateInput{SessionID: "cont_v2_meta_validate"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			snap := continuationV2ExactSnapshot(session.SessionID)
			generation := "metadelta"
			writeContinuationV2TestFixture(t, store, snap, generation, len(snap.Messages), nil)
			metadata := continuationV2TestMetadataFromSnapshot(snap, generation)
			metadata.EventSeq = snap.EventSeq + 1
			metadata.ModelID = "metadata-only"
			delta := continuationV2TestDelta{continuationV2TestMetadata: metadata, From: testCase.from, To: testCase.to, Messages: testCase.messages}
			line, err := json.Marshal(delta)
			if err != nil {
				t.Fatalf("marshal metadata delta: %v", err)
			}
			line = append(line, '\n')
			if err := os.WriteFile(continuationV2TestDeltasPath(store, session.SessionID, generation), line, 0o600); err != nil {
				t.Fatalf("write metadata delta: %v", err)
			}
			loaded, err := store.ReadContinuation(session.SessionID)
			if err != nil {
				t.Fatalf("ReadContinuation: %v", err)
			}
			if !testCase.wantRead {
				if loaded != nil {
					t.Fatalf("invalid metadata delta produced %#v, want nil", loaded)
				}
				return
			}
			if loaded == nil {
				t.Fatal("valid metadata delta was rejected")
			}
			if loaded.ModelID != "metadata-only" || loaded.EventSeq != snap.EventSeq+1 || len(loaded.Messages) != len(snap.Messages) {
				t.Fatalf("metadata delta not applied: %#v", loaded)
			}
		})
	}
}

func TestContinuationV2RejectsBrokenChains(t *testing.T) {
	cases := []struct {
		name    string
		ranges  [][2]int
		corrupt func(t *testing.T, store *Store, sessionID, generation string)
	}{
		{name: "delta out of order overlaps previous delta", ranges: [][2]int{{2, 4}, {3, 5}}},
		{name: "hole before first delta", ranges: [][2]int{{3, 5}}},
		{
			name:   "base without commit point",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				if err := os.Remove(store.continuationPath(sessionID)); err != nil {
					t.Fatalf("remove continuation commit: %v", err)
				}
			},
		},
		{
			name:   "commit point without base",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				if err := os.Remove(continuationV2TestBasePath(store, sessionID, generation)); err != nil {
					t.Fatalf("remove base: %v", err)
				}
			},
		},
		{
			name:   "wrong session id in commit point",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, store.continuationPath(sessionID), func(fields map[string]any) {
					fields["sessionId"] = "other_session"
				})
			},
		},
		{
			name:   "wrong session id in base",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, continuationV2TestBasePath(store, sessionID, generation), func(fields map[string]any) {
					fields["sessionId"] = "other_session"
				})
			},
		},
		{
			name:   "wrong generation in base",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, continuationV2TestBasePath(store, sessionID, generation), func(fields map[string]any) {
					fields["generation"] = "othergen"
				})
			},
		},
		{
			name:   "unsafe generation in commit point",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				malicious := "x/../../escape"
				mutateContinuationV2TestJSONFile(t, store.continuationPath(sessionID), func(fields map[string]any) {
					fields["generation"] = malicious
				})
				baseData, err := os.ReadFile(continuationV2TestBasePath(store, sessionID, generation))
				if err != nil {
					t.Fatalf("read base: %v", err)
				}
				fields := map[string]any{}
				if err := json.Unmarshal(baseData, &fields); err != nil {
					t.Fatalf("decode base: %v", err)
				}
				fields["generation"] = malicious
				out, err := json.Marshal(fields)
				if err != nil {
					t.Fatalf("encode escaped base: %v", err)
				}
				out = append(out, '\n')
				escapedDir := filepath.Join(store.sessionPath(sessionID), "escape")
				if err := os.MkdirAll(escapedDir, 0o700); err != nil {
					t.Fatalf("mkdir escaped base: %v", err)
				}
				if err := os.WriteFile(filepath.Join(escapedDir, continuationV2TestBaseFile), out, 0o600); err != nil {
					t.Fatalf("write escaped base: %v", err)
				}
			},
		},
		{
			name:   "commit point base count mismatch",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, store.continuationPath(sessionID), func(fields map[string]any) {
					fields["baseCount"] = 1
				})
			},
		},
		{
			name:   "wrong session id in delta",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestDeltaLine(t, continuationV2TestDeltasPath(store, sessionID, generation), 1, func(fields map[string]any) {
					fields["sessionId"] = "other_session"
				})
			},
		},
		{
			name:   "wrong generation in delta",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestDeltaLine(t, continuationV2TestDeltasPath(store, sessionID, generation), 1, func(fields map[string]any) {
					fields["generation"] = "othergen"
				})
			},
		},
		{
			name:   "delta message count mismatch",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestDeltaLine(t, continuationV2TestDeltasPath(store, sessionID, generation), 1, func(fields map[string]any) {
					fields["messages"] = []any{}
				})
			},
		},
		{
			name:   "event sequence goes backwards",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestDeltaLine(t, continuationV2TestDeltasPath(store, sessionID, generation), 1, func(fields map[string]any) {
					fields["eventSeq"] = 1
				})
			},
		},
		{name: "final snapshot fails semantic validation", ranges: [][2]int{{2, 3}}},
		{
			name:   "malformed delta line before complete line",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				path := continuationV2TestDeltasPath(store, sessionID, generation)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read deltas: %v", err)
				}
				lines := bytes.SplitAfter(data, []byte("\n"))
				if len(lines) < 2 {
					t.Fatalf("fixture has %d lines, want at least 2", len(lines))
				}
				corrupted := bytes.Join([][]byte{lines[0], []byte("not-json\n"), lines[1]}, nil)
				if err := os.WriteFile(path, corrupted, 0o600); err != nil {
					t.Fatalf("write corrupted deltas: %v", err)
				}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			session, err := store.Create(CreateInput{SessionID: "cont_v2_broken"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			snap := continuationV2ExactSnapshot(session.SessionID)
			writeContinuationV2TestFixture(t, store, snap, "genbroken", 2, testCase.ranges)
			if testCase.corrupt != nil {
				testCase.corrupt(t, store, session.SessionID, "genbroken")
			}
			loaded, err := store.ReadContinuation(session.SessionID)
			if err != nil {
				t.Fatalf("broken v2 chain must be ignored without a read error, got %v", err)
			}
			if loaded != nil {
				t.Fatalf("broken v2 chain produced %#v, want nil", loaded)
			}
		})
	}
}

func TestContinuationInvalidateRemovesV1AndV2(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_invalidate_both"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 8)
	if err := store.WriteContinuation(snap); err != nil {
		t.Fatalf("WriteContinuation: %v", err)
	}
	if err := store.InvalidateContinuation(session.SessionID); err != nil {
		t.Fatalf("InvalidateContinuation: %v", err)
	}
	if _, err := os.Stat(store.continuationPath(session.SessionID)); !os.IsNotExist(err) {
		t.Fatalf("continuation stat error = %v, want not exist", err)
	}
	if _, err := os.Stat(continuationV2TestRootPath(store, session.SessionID)); !os.IsNotExist(err) {
		t.Fatalf("v2 stat error = %v, want not exist", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil || loaded != nil {
		t.Fatalf("invalidated continuation = (%#v, %v), want (nil, nil)", loaded, err)
	}
}

func continuationV2TestMetadataFromSnapshot(snap ContinuationSnapshot, generation string) continuationV2TestMetadata {
	return continuationV2TestMetadata{
		Version:         continuationV2TestVersion,
		SessionID:       snap.SessionID,
		Generation:      generation,
		ModelID:         snap.ModelID,
		Provider:        snap.Provider,
		ReasoningEffort: snap.ReasoningEffort,
		GoalKey:         snap.GoalKey,
		EventSeq:        snap.EventSeq,
		RunID:           snap.RunID,
		LoadedTools:     append([]string(nil), snap.LoadedTools...),
		SavedAt:         snap.SavedAt,
	}
}

func continuationV2TestRootPath(store *Store, sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), continuationV2TestDirName)
}

func continuationV2TestGenerationPath(store *Store, sessionID, generation string) string {
	return filepath.Join(continuationV2TestRootPath(store, sessionID), continuationV2TestGenerationPrefix+generation)
}

func continuationV2TestBasePath(store *Store, sessionID, generation string) string {
	return filepath.Join(continuationV2TestGenerationPath(store, sessionID, generation), continuationV2TestBaseFile)
}

func continuationV2TestDeltasPath(store *Store, sessionID, generation string) string {
	return filepath.Join(continuationV2TestGenerationPath(store, sessionID, generation), continuationV2TestDeltasFile)
}

func continuationV2ExactSnapshot(sessionID string) ContinuationSnapshot {
	return ContinuationSnapshot{
		SessionID:       sessionID,
		ModelID:         "model-v2",
		Provider:        "provider-v2",
		ReasoningEffort: "high",
		GoalKey:         "goal-key-v2",
		EventSeq:        10,
		RunID:           42,
		LoadedTools:     []string{"read_file", "write_file", "mcp__srv__tool"},
		SavedAt:         "2026-12-10T12:00:00Z",
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "frozen system"},
			{Role: qgruntime.MessageRoleUser, Content: "look at this", Images: []qgruntime.ImageBlock{{MediaType: "image/png", Data: []byte{0, 1, 2, 3, 250, 251, 252, 253, 254, 255}}}},
			{
				Role:    qgruntime.MessageRoleAssistant,
				Content: "working",
				Reasoning: []qgruntime.ReasoningBlock{{
					Provider:  "anthropic",
					Type:      "thinking",
					Text:      "private reasoning with signed bytes",
					Signature: "reasoning-signature",
					Data:      "opaque-provider-data",
				}},
				ToolCalls: []qgruntime.ToolCall{{
					ID:             "call-internal-v2",
					ProviderCallID: "fc-provider-v2",
					Name:           "read_file",
					Arguments:      `{"path":"internal/sessions/continuation_v2.go"}`,
					Freeform:       true,
					Signature:      "call-signature-v2",
				}},
				ChangedFiles: []string{"internal/sessions/continuation_v2.go"},
			},
			{Role: qgruntime.MessageRoleTool, Content: "tool result", ToolCallID: "call-internal-v2", ToolCallProviderID: "fc-provider-v2", IsError: true},
			{Role: qgruntime.MessageRoleAssistant, Content: "done"},
		},
	}
}

func continuationV2PrecedenceSnapshot(sessionID, modelID string, eventSeq int) ContinuationSnapshot {
	return ContinuationSnapshot{
		SessionID: sessionID,
		ModelID:   modelID,
		Provider:  "provider",
		EventSeq:  eventSeq,
		SavedAt:   "2026-12-10T12:00:00Z",
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "system"},
			{Role: qgruntime.MessageRoleUser, Content: "hello"},
			{Role: qgruntime.MessageRoleAssistant, Content: "answer"},
		},
	}
}

func writeContinuationV1TestSnapshot(t *testing.T, store *Store, snap ContinuationSnapshot) {
	t.Helper()
	snap.Version = continuationVersion
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal v1 fixture: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(store.continuationPath(snap.SessionID), data, 0o600); err != nil {
		t.Fatalf("write v1 fixture: %v", err)
	}
}

func writeContinuationV2TestFixture(t *testing.T, store *Store, snap ContinuationSnapshot, generation string, baseCount int, ranges [][2]int) {
	t.Helper()
	writeContinuationV2GenerationFiles(t, store, snap, generation, baseCount, ranges)
	manifest := continuationV2TestManifest{Version: continuationV2TestVersion, SessionID: snap.SessionID, Generation: generation, BaseCount: baseCount, UpdatedAt: snap.SavedAt}
	writeContinuationV2TestJSON(t, store.continuationPath(snap.SessionID), manifest)
}

func writeContinuationV2GenerationFiles(t *testing.T, store *Store, snap ContinuationSnapshot, generation string, baseCount int, ranges [][2]int) {
	t.Helper()
	if baseCount <= 0 || baseCount > len(snap.Messages) {
		t.Fatalf("baseCount %d outside message count %d", baseCount, len(snap.Messages))
	}
	generationDir := continuationV2TestGenerationPath(store, snap.SessionID, generation)
	if err := os.MkdirAll(generationDir, 0o700); err != nil {
		t.Fatalf("mkdir continuation fixture: %v", err)
	}
	metadata := continuationV2TestMetadataFromSnapshot(snap, generation)
	base := continuationV2TestBase{continuationV2TestMetadata: metadata, Messages: deepCopyMessages(snap.Messages[:baseCount])}
	writeContinuationV2TestJSON(t, continuationV2TestBasePath(store, snap.SessionID, generation), base)
	if len(ranges) == 0 {
		return
	}
	var data []byte
	for _, deltaRange := range ranges {
		from, to := deltaRange[0], deltaRange[1]
		if from < 0 || to > len(snap.Messages) || from >= to {
			t.Fatalf("invalid fixture range [%d,%d) for %d messages", from, to, len(snap.Messages))
		}
		delta := continuationV2TestDelta{
			continuationV2TestMetadata: metadata,
			From:                       from,
			To:                         to,
			Messages:                   deepCopyMessages(snap.Messages[from:to]),
		}
		line, err := json.Marshal(delta)
		if err != nil {
			t.Fatalf("marshal delta fixture: %v", err)
		}
		data = append(data, line...)
		data = append(data, '\n')
	}
	if err := os.WriteFile(continuationV2TestDeltasPath(store, snap.SessionID, generation), data, 0o600); err != nil {
		t.Fatalf("write deltas fixture: %v", err)
	}
}

func writeContinuationV2TestJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal fixture %s: %v", path, err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

func mutateContinuationV2TestJSONFile(t *testing.T, path string, mutate func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read json fixture %s: %v", path, err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("decode json fixture %s: %v", path, err)
	}
	mutate(fields)
	out, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("encode json fixture %s: %v", path, err)
	}
	out = append(out, '\n')
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatalf("write json fixture %s: %v", path, err)
	}
}

func mutateContinuationV2TestDeltaLine(t *testing.T, path string, index int, mutate func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read deltas: %v", err)
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if index < 0 || index >= len(lines) {
		t.Fatalf("delta line index %d outside %d lines", index, len(lines))
	}
	fields := map[string]any{}
	if err := json.Unmarshal(lines[index], &fields); err != nil {
		t.Fatalf("decode delta line %d: %v", index, err)
	}
	mutate(fields)
	line, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("encode delta line %d: %v", index, err)
	}
	lines[index] = line
	out := bytes.Join(lines, []byte("\n"))
	out = append(out, '\n')
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatalf("write mutated deltas: %v", err)
	}
}

func continuationV2ActiveGeneration(t testing.TB, store *Store, sessionID string) string {
	t.Helper()
	data, err := os.ReadFile(store.continuationPath(sessionID))
	if err != nil {
		t.Fatalf("read continuation commit: %v", err)
	}
	var manifest continuationV2TestManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode continuation commit: %v", err)
	}
	if manifest.Version != continuationV2TestVersion || manifest.Generation == "" {
		t.Fatalf("continuation commit is not a v2 manifest: %s", data)
	}
	return manifest.Generation
}

func continuationV2GenerationDirs(t testing.TB, store *Store, sessionID string) []string {
	t.Helper()
	entries, err := os.ReadDir(continuationV2TestRootPath(store, sessionID))
	if err != nil {
		t.Fatalf("read continuation root: %v", err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), continuationV2TestGenerationPrefix) {
			dirs = append(dirs, entry.Name())
		}
	}
	return dirs
}

func continuationV2DeltaLines(t testing.TB, store *Store, sessionID, generation string) [][]byte {
	t.Helper()
	data, err := os.ReadFile(continuationV2TestDeltasPath(store, sessionID, generation))
	if err != nil {
		t.Fatalf("read deltas: %v", err)
	}
	trimmed := bytes.TrimSuffix(data, []byte("\n"))
	if len(trimmed) == 0 {
		return nil
	}
	return bytes.Split(trimmed, []byte("\n"))
}
