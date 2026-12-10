package tui

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
)

func withAsyncWriter(t *testing.T, fn func()) {
	t.Helper()
	prev := syncSnapshotWrites
	syncSnapshotWrites = false
	t.Cleanup(func() { syncSnapshotWrites = prev })
	fn()
}

func writerTestMessages(tag string) []qgruntime.Message {
	return []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "sys"},
		{Role: qgruntime.MessageRoleUser, Content: tag},
	}
}

func readWriterSnapshot(t *testing.T, store *sessions.Store, sessionID string) sessions.ContinuationSnapshot {
	t.Helper()
	snap, err := store.ReadContinuation(sessionID)
	if err != nil {
		t.Fatalf("ReadContinuation: %v", err)
	}
	if snap == nil {
		t.Fatal("expected a snapshot on disk")
	}
	return *snap
}

type continuationBackendSpy struct {
	writes   int
	rewrites int
}

func (spy *continuationBackendSpy) Write(sessions.ContinuationSnapshot) error {
	spy.writes++
	return nil
}

func (spy *continuationBackendSpy) Rewrite(sessions.ContinuationSnapshot) error {
	spy.rewrites++
	return nil
}

func (spy *continuationBackendSpy) Read(string) (*sessions.ContinuationSnapshot, error) {
	return nil, nil
}

func (spy *continuationBackendSpy) Invalidate(string) error {
	return nil
}

func TestContinuationWriterUsesBackendWriteModes(t *testing.T) {
	backend := &continuationBackendSpy{}
	w := newContinuationWriter(backend)
	snap := buildContinuationSnapshot("sess_modes", "m", "p", "", "", 1, writerTestMessages("x"), nil)
	if !w.Queue(snap, 1) {
		t.Fatal("normal write must queue")
	}
	if !w.QueueRewrite(snap) {
		t.Fatal("rewrite must queue")
	}
	if backend.writes != 1 || backend.rewrites != 1 {
		t.Fatalf("backend writes = %d rewrites = %d, want 1 and 1", backend.writes, backend.rewrites)
	}
}

type continuationBlockingBackend struct {
	started  chan struct{}
	release  chan struct{}
	once     sync.Once
	mu       sync.Mutex
	writes   int
	rewrites int
}

func newContinuationBlockingBackend() *continuationBlockingBackend {
	return &continuationBlockingBackend{started: make(chan struct{}), release: make(chan struct{})}
}

func (backend *continuationBlockingBackend) Write(sessions.ContinuationSnapshot) error {
	backend.once.Do(func() { close(backend.started) })
	<-backend.release
	backend.mu.Lock()
	backend.writes++
	backend.mu.Unlock()
	return nil
}

func (backend *continuationBlockingBackend) Rewrite(sessions.ContinuationSnapshot) error {
	backend.once.Do(func() { close(backend.started) })
	<-backend.release
	backend.mu.Lock()
	backend.rewrites++
	backend.mu.Unlock()
	return nil
}

func (backend *continuationBlockingBackend) Read(string) (*sessions.ContinuationSnapshot, error) {
	return nil, nil
}

func (backend *continuationBlockingBackend) Invalidate(string) error {
	return nil
}

func (backend *continuationBlockingBackend) counts() (int, int) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	return backend.writes, backend.rewrites
}

func TestContinuationWriterRewriteStaysStickyWhenQueueReplacesPending(t *testing.T) {
	withAsyncWriter(t, func() {
		backend := newContinuationBlockingBackend()
		w := newContinuationWriter(backend)
		first := buildContinuationSnapshot("sess_sticky", "m", "p", "", "", 1, writerTestMessages("first"), nil)
		if !w.Queue(first, 1) {
			t.Fatal("first write must queue")
		}
		select {
		case <-backend.started:
		case <-time.After(10 * time.Second):
			t.Fatal("writer did not consume the first write")
		}
		rewrite := buildContinuationSnapshot("sess_sticky", "m", "p", "", "", 2, writerTestMessages("rewrite"), nil)
		if !w.QueueRewrite(rewrite) {
			t.Fatal("rewrite must queue")
		}
		newer := buildContinuationSnapshot("sess_sticky", "m", "p", "", "", 3, writerTestMessages("newer"), nil)
		if !w.Queue(newer, 1) {
			t.Fatal("newer queue write must replace the pending rewrite")
		}
		close(backend.release)
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		writes, rewrites := backend.counts()
		if writes != 1 || rewrites != 1 {
			t.Fatalf("backend writes = %d rewrites = %d, want 1 and 1", writes, rewrites)
		}
	})
}

func TestContinuationWriterDropsStaleRun(t *testing.T) {
	withAsyncWriter(t, func() {
		store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
		w := newContinuationWriter(store.Continuations())
		newer := buildContinuationSnapshot("sess_b1", "m", "p", "", "", 10, writerTestMessages("new"), nil)
		if !w.Queue(newer, 2) {
			t.Fatal("newer run must queue")
		}
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		stale := buildContinuationSnapshot("sess_b1", "m", "p", "", "", 11, writerTestMessages("stale"), nil)
		if w.Queue(stale, 1) {
			t.Fatal("older run must be refused even with a newer EventSeq")
		}
		sameRunOlder := buildContinuationSnapshot("sess_b1", "m", "p", "", "", 9, writerTestMessages("older"), nil)
		if w.Queue(sameRunOlder, 2) {
			t.Fatal("same run with older seq must be refused")
		}
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		got := readWriterSnapshot(t, store, "sess_b1")
		if got.Messages[1].Content != "new" || got.EventSeq != 10 {
			t.Fatalf("stale write overwrote the snapshot: %#v", got)
		}
	})
}

func TestContinuationWriterCoalescesPerSession(t *testing.T) {
	withAsyncWriter(t, func() {
		store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
		w := newContinuationWriter(store.Continuations())
		for seq := 1; seq <= 5; seq++ {
			snap := buildContinuationSnapshot("sess_c", "m", "p", "", "", seq, writerTestMessages(fmt.Sprintf("v%d", seq)), nil)
			if !w.Queue(snap, 7) {
				t.Fatalf("seq %d must queue", seq)
			}
		}
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		got := readWriterSnapshot(t, store, "sess_c")
		if got.EventSeq != 5 || got.Messages[1].Content != "v5" {
			t.Fatalf("expected only the latest snapshot, got seq=%d content=%q", got.EventSeq, got.Messages[1].Content)
		}
	})
}

func TestContinuationWriterRewriteCoalescesLastWins(t *testing.T) {
	withAsyncWriter(t, func() {
		store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
		w := newContinuationWriter(store.Continuations())
		runSnap := buildContinuationSnapshot("sess_rw", "m", "p", "", "", 10, writerTestMessages("run-wire"), nil)
		if !w.Queue(runSnap, 3) {
			t.Fatal("run write must queue")
		}
		rewrite1 := buildContinuationSnapshot("sess_rw", "m", "p", "", "", 8, writerTestMessages("rewrite-old"), nil)
		if !w.QueueRewrite(rewrite1) {
			t.Fatal("first rewrite must queue")
		}
		rewrite2 := buildContinuationSnapshot("sess_rw", "m", "p", "", "", 9, writerTestMessages("rewrite-new"), nil)
		if !w.QueueRewrite(rewrite2) {
			t.Fatal("second rewrite must queue")
		}
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		got := readWriterSnapshot(t, store, "sess_rw")
		if got.Messages[1].Content != "rewrite-new" || got.EventSeq != 9 {
			t.Fatalf("last rewrite must win the slot, got seq=%d content=%q", got.EventSeq, got.Messages[1].Content)
		}
	})
}

func TestContinuationWriterConcurrentQueue(t *testing.T) {
	withAsyncWriter(t, func() {
		store := sessions.NewStore(sessions.StoreOptions{RootDir: t.TempDir()})
		w := newContinuationWriter(store.Continuations())
		var wg sync.WaitGroup
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				for i := 0; i < 25; i++ {
					snap := buildContinuationSnapshot("sess_r", "m", "p", "", "", g*25+i, writerTestMessages("x"), nil)
					w.Queue(snap, int64(g))
				}
			}(g)
		}
		wg.Wait()
		if !w.Flush(10 * time.Second) {
			t.Fatal("flush timed out")
		}
		got := readWriterSnapshot(t, store, "sess_r")
		if len(got.Messages) != 2 {
			t.Fatalf("torn snapshot: %#v", got.Messages)
		}
	})
}

func BenchmarkContinuationWriterQueueLarge(b *testing.B) {
	prev := syncSnapshotWrites
	syncSnapshotWrites = false
	defer func() { syncSnapshotWrites = prev }()
	store := sessions.NewStore(sessions.StoreOptions{RootDir: b.TempDir()})
	w := newContinuationWriter(store.Continuations())
	big := make([]byte, 1024*1024)
	for i := range big {
		big[i] = byte(i)
	}
	images := make([]qgruntime.ImageBlock, 6)
	for i := range images {
		images[i] = qgruntime.ImageBlock{MediaType: "image/png", Data: append([]byte(nil), big...)}
	}
	base := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: "sys"},
		{Role: qgruntime.MessageRoleUser, Content: "look", Images: images},
		{Role: qgruntime.MessageRoleAssistant, Content: "done"},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap := buildContinuationSnapshot("sess_big", "m", "p", "", "", i, base, nil)
		w.Queue(snap, int64(i))
	}
	start := time.Now()
	if !w.Flush(60 * time.Second) {
		b.Fatal("flush timed out")
	}
	elapsed := time.Since(start)
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/flush-op")
	info, err := os.Stat(store.RootDir + "/sess_big/" + sessions.ContinuationFile)
	if err != nil {
		b.Fatalf("snapshot file missing: %v", err)
	}
	b.ReportMetric(float64(info.Size()), "snapshot-bytes")
}

func TestContinuationWriterReportsRepeatedFailure(t *testing.T) {
	withAsyncWriter(t, func() {
		blocker := t.TempDir() + "/blocker"
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		store := sessions.NewStore(sessions.StoreOptions{RootDir: blocker})
		w := newContinuationWriter(store.Continuations())
		var calls []string
		w.onRepeatedFailure = func(sessionID string) { calls = append(calls, sessionID) }
		for i := 0; i < 4; i++ {
			snap := buildContinuationSnapshot("sess_f", "m", "p", "", "", i, writerTestMessages("x"), nil)
			if !w.Queue(snap, int64(i)) {
				t.Fatalf("run %d must queue", i)
			}
			if !w.Flush(10 * time.Second) {
				t.Fatal("flush timed out")
			}
		}
		if len(calls) != 1 || calls[0] != "sess_f" {
			t.Fatalf("warning must fire once on the third failure, got %v", calls)
		}
	})
}
