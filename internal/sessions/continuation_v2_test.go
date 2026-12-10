package sessions

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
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

func TestContinuationV2RoundTripExact(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_exact"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2ExactSnapshot(session.SessionID)
	writeContinuationV2TestFixture(t, store, snap, "genexact", 2, [][2]int{{2, 4}, {4, 5}})
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil")
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2BaseOnlyRoundTrip(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_base_only"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2ExactSnapshot(session.SessionID)
	writeContinuationV2TestFixture(t, store, snap, "genbaseonly", len(snap.Messages), nil)
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil")
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("base-only round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2UsesLastDeltaMetadata(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_metadata"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2ExactSnapshot(session.SessionID)
	writeContinuationV2TestFixture(t, store, snap, "genmetadata", 2, [][2]int{{2, 4}, {4, 5}})
	mutateContinuationV2TestDeltaLine(t, continuationV2TestDeltasPath(store, session.SessionID, "genmetadata"), 1, func(fields map[string]any) {
		fields["modelId"] = "model-v2-latest"
		fields["provider"] = "provider-latest"
		fields["reasoningEffort"] = "low"
		fields["goalKey"] = "goal-latest"
		fields["eventSeq"] = 12
		fields["runId"] = 43
		fields["loadedTools"] = []string{"write_file"}
		fields["savedAt"] = "2026-12-10T12:05:00Z"
	})
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil")
	}
	want := snap
	want.Version = continuationVersion
	want.ModelID = "model-v2-latest"
	want.Provider = "provider-latest"
	want.ReasoningEffort = "low"
	want.GoalKey = "goal-latest"
	want.EventSeq = 12
	want.RunID = 43
	want.LoadedTools = []string{"write_file"}
	want.SavedAt = "2026-12-10T12:05:00Z"
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("last delta metadata mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2TornDeltaTailUsesLastCompleteDelta(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_torn"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap := continuationV2ExactSnapshot(session.SessionID)
	writeContinuationV2TestFixture(t, store, snap, "gentorn", 2, [][2]int{{2, 4}, {4, 5}})
	deltaPath := continuationV2TestDeltasPath(store, session.SessionID, "gentorn")
	file, err := os.OpenFile(deltaPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open deltas: %v", err)
	}
	if _, err := file.WriteString(`{"v":2,"sessionId":"cont_v2_torn","generation":"gentorn","from":5,"to":6,"modelId":"model-v2","eventSeq":11,"messages":[{"Role":"user","Content":"incomplete"`); err != nil {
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
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil")
	}
	want := snap
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("torn tail changed the complete snapshot\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}

func TestContinuationV2RejectsBrokenChains(t *testing.T) {
	cases := []struct {
		name    string
		ranges  [][2]int
		corrupt func(t *testing.T, store *Store, sessionID, generation string)
	}{
		{
			name:   "delta out of order overlaps previous delta",
			ranges: [][2]int{{2, 4}, {3, 5}},
		},
		{
			name:   "hole before first delta",
			ranges: [][2]int{{3, 5}},
		},
		{
			name:   "base without manifest",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				if err := os.Remove(continuationV2TestManifestPath(store, sessionID)); err != nil {
					t.Fatalf("remove manifest: %v", err)
				}
			},
		},
		{
			name:   "manifest without base",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				if err := os.Remove(continuationV2TestBasePath(store, sessionID, generation)); err != nil {
					t.Fatalf("remove base: %v", err)
				}
			},
		},
		{
			name:   "wrong session id in manifest",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, continuationV2TestManifestPath(store, sessionID), func(fields map[string]any) {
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
			name:   "unsafe generation in manifest",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				malicious := "x/../../escape"
				mutateContinuationV2TestJSONFile(t, continuationV2TestManifestPath(store, sessionID), func(fields map[string]any) {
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
				if err := os.WriteFile(filepath.Join(escapedDir, "base.json"), out, 0o600); err != nil {
					t.Fatalf("write escaped base: %v", err)
				}
			},
		},
		{
			name:   "manifest base count mismatch",
			ranges: [][2]int{{2, 4}, {4, 5}},
			corrupt: func(t *testing.T, store *Store, sessionID, generation string) {
				t.Helper()
				mutateContinuationV2TestJSONFile(t, continuationV2TestManifestPath(store, sessionID), func(fields map[string]any) {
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
		{
			name:   "final snapshot fails semantic validation",
			ranges: [][2]int{{2, 3}},
		},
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

func TestContinuationV1V2Precedence(t *testing.T) {
	cases := []struct {
		name      string
		writeV1   bool
		writeV2   bool
		v1Seq     int
		v2Seq     int
		wantModel string
	}{
		{name: "only v1", writeV1: true, v1Seq: 7, wantModel: "model-v1"},
		{name: "only v2", writeV2: true, v2Seq: 7, wantModel: "model-v2"},
		{name: "v1 newer", writeV1: true, writeV2: true, v1Seq: 9, v2Seq: 7, wantModel: "model-v1"},
		{name: "v2 newer", writeV1: true, writeV2: true, v1Seq: 7, v2Seq: 9, wantModel: "model-v2"},
		{name: "tie uses v2", writeV1: true, writeV2: true, v1Seq: 8, v2Seq: 8, wantModel: "model-v2"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			session, err := store.Create(CreateInput{SessionID: "cont_precedence"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			if testCase.writeV1 {
				snap := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", testCase.v1Seq)
				if err := store.WriteContinuation(snap); err != nil {
					t.Fatalf("WriteContinuation v1: %v", err)
				}
			}
			if testCase.writeV2 {
				snap := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", testCase.v2Seq)
				writeContinuationV2TestFixture(t, store, snap, "genprecedence", 2, [][2]int{{2, 3}})
			}
			loaded, err := store.ReadContinuation(session.SessionID)
			if err != nil {
				t.Fatalf("ReadContinuation: %v", err)
			}
			if loaded == nil {
				t.Fatal("ReadContinuation returned nil")
			}
			if loaded.ModelID != testCase.wantModel {
				t.Fatalf("selected model %q, want %q", loaded.ModelID, testCase.wantModel)
			}
		})
	}
}

func TestContinuationV2BrokenChainShadowsV1(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_broken_precedence"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	v1 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 9)
	if err := store.WriteContinuation(v1); err != nil {
		t.Fatalf("WriteContinuation v1: %v", err)
	}
	v2 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 8)
	writeContinuationV2TestFixture(t, store, v2, "genshadow", 1, [][2]int{{2, 3}})
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("broken v2 chain must be ignored without a read error, got %v", err)
	}
	if loaded != nil {
		t.Fatalf("broken v2 chain selected %#v, want nil", loaded)
	}
}

func TestContinuationV2OrphanBaseDoesNotShadowV1(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_orphan_precedence"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	v1 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 9)
	if err := store.WriteContinuation(v1); err != nil {
		t.Fatalf("WriteContinuation v1: %v", err)
	}
	v2 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 8)
	writeContinuationV2TestFixture(t, store, v2, "genorphan", 2, [][2]int{{2, 3}})
	if err := os.Remove(continuationV2TestManifestPath(store, session.SessionID)); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("orphan v2 base must not hide a valid v1 snapshot")
	}
	if loaded.ModelID != "model-v1" {
		t.Fatalf("selected model %q, want model-v1", loaded.ModelID)
	}
}

func TestContinuationInvalidateRemovesV1AndV2(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_invalidate_both"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	v1 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 8)
	if err := store.WriteContinuation(v1); err != nil {
		t.Fatalf("WriteContinuation v1: %v", err)
	}
	v2 := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 8)
	writeContinuationV2TestFixture(t, store, v2, "geninvalidate", 2, [][2]int{{2, 3}})
	if err := store.InvalidateContinuation(session.SessionID); err != nil {
		t.Fatalf("InvalidateContinuation: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.sessionPath(session.SessionID), ContinuationFile)); !os.IsNotExist(err) {
		t.Fatalf("v1 stat error = %v, want not exist", err)
	}
	if _, err := os.Stat(filepath.Join(store.sessionPath(session.SessionID), "continuation")); !os.IsNotExist(err) {
		t.Fatalf("v2 stat error = %v, want not exist", err)
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil || loaded != nil {
		t.Fatalf("invalidated continuation = (%#v, %v), want (nil, nil)", loaded, err)
	}
}

func TestContinuationProductionWriteRemainsV1(t *testing.T) {
	cases := []struct {
		name  string
		write func(*Store, ContinuationSnapshot) error
	}{
		{name: "write", write: func(store *Store, snap ContinuationSnapshot) error { return store.WriteContinuation(snap) }},
		{name: "rewrite", write: func(store *Store, snap ContinuationSnapshot) error { return store.Continuations().Rewrite(snap) }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := NewStore(StoreOptions{RootDir: t.TempDir()})
			session, err := store.Create(CreateInput{SessionID: "cont_write_v1"})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			snap := continuationV2PrecedenceSnapshot(session.SessionID, "model-v1", 4)
			if err := testCase.write(store, snap); err != nil {
				t.Fatalf("production write: %v", err)
			}
			if _, err := os.Stat(filepath.Join(store.sessionPath(session.SessionID), ContinuationFile)); err != nil {
				t.Fatalf("v1 continuation missing: %v", err)
			}
			if _, err := os.Stat(filepath.Join(store.sessionPath(session.SessionID), "continuation")); !os.IsNotExist(err) {
				t.Fatalf("production write created v2 continuation tree, stat error = %v", err)
			}
		})
	}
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

func writeContinuationV2TestFixture(t *testing.T, store *Store, snap ContinuationSnapshot, generation string, baseCount int, ranges [][2]int) {
	t.Helper()
	if baseCount <= 0 || baseCount > len(snap.Messages) {
		t.Fatalf("baseCount %d outside message count %d", baseCount, len(snap.Messages))
	}
	generationDir := filepath.Join(store.sessionPath(snap.SessionID), "continuation", "gen-"+generation)
	if err := os.MkdirAll(generationDir, 0o700); err != nil {
		t.Fatalf("mkdir continuation fixture: %v", err)
	}
	metadata := continuationV2TestMetadata{
		Version:         2,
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
	base := continuationV2TestBase{continuationV2TestMetadata: metadata, Messages: append([]qgruntime.Message(nil), snap.Messages[:baseCount]...)}
	writeContinuationV2TestJSON(t, continuationV2TestBasePath(store, snap.SessionID, generation), base)
	manifest := continuationV2TestManifest{Version: 2, SessionID: snap.SessionID, Generation: generation, BaseCount: baseCount, UpdatedAt: snap.SavedAt}
	writeContinuationV2TestJSON(t, continuationV2TestManifestPath(store, snap.SessionID), manifest)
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
			Messages:                   append([]qgruntime.Message(nil), snap.Messages[from:to]...),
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

func continuationV2TestManifestPath(store *Store, sessionID string) string {
	return filepath.Join(store.sessionPath(sessionID), "continuation", "manifest.json")
}

func continuationV2TestBasePath(store *Store, sessionID, generation string) string {
	return filepath.Join(store.sessionPath(sessionID), "continuation", "gen-"+generation, "base.json")
}

func continuationV2TestDeltasPath(store *Store, sessionID, generation string) string {
	return filepath.Join(store.sessionPath(sessionID), "continuation", "gen-"+generation, "deltas.jsonl")
}
