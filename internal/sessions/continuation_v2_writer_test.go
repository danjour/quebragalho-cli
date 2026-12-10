package sessions

import (
	"reflect"
	"testing"
)

func TestContinuationInvalidateNextWriteStartsReadableGeneration(t *testing.T) {
	store := NewStore(StoreOptions{RootDir: t.TempDir()})
	session, err := store.Create(CreateInput{SessionID: "cont_v2_invalidate_rewrite"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	full := continuationV2PrecedenceSnapshot(session.SessionID, "model-v2", 8)
	first := full
	first.Messages = deepCopyMessages(full.Messages[:2])
	if err := store.WriteContinuation(first); err != nil {
		t.Fatalf("WriteContinuation before invalidate: %v", err)
	}
	firstGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if err := store.InvalidateContinuation(session.SessionID); err != nil {
		t.Fatalf("InvalidateContinuation: %v", err)
	}
	second := full
	second.EventSeq = 9
	second.Messages = deepCopyMessages(full.Messages)
	if err := store.WriteContinuation(second); err != nil {
		t.Fatalf("WriteContinuation after invalidate: %v", err)
	}
	secondGeneration := continuationV2ActiveGeneration(t, store, session.SessionID)
	if secondGeneration == firstGeneration {
		t.Fatal("write after invalidate reused the removed generation")
	}
	loaded, err := store.ReadContinuation(session.SessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if loaded == nil {
		t.Fatal("ReadContinuation returned nil after invalidate and rewrite")
	}
	want := second
	want.Version = continuationVersion
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("post-invalidate round trip mismatch\ngot:  %#v\nwant: %#v", *loaded, want)
	}
}
