package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/testutil"
)

func TestPoolQueueDepthCountsWaitersNotBusy(t *testing.T) {
	block := make(chan struct{})
	first := &fakeWorker{pid: 1, waitCh: block}
	second := &fakeWorker{pid: 2, exitCode: 0}
	launcher, _ := seqLauncher(first, second)
	pool, err := NewPool(PoolOptions{Size: 1, Launcher: launcher})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}

	firstDone := make(chan struct{})
	go func() {
		_, _ = pool.Run(context.Background(), WorkerSpec{Session: "a"}, &collectSink{})
		close(firstDone)
	}()
	testutil.WaitFor(t, "busy 1", func() bool { return pool.Busy() == 1 })
	if got := pool.QueueDepth(); got != 0 {
		t.Fatalf("QueueDepth = %d with one holder and no waiters, want 0", got)
	}

	secondDone := make(chan error, 1)
	go func() {
		_, err := pool.Run(context.Background(), WorkerSpec{Session: "b"}, &collectSink{})
		secondDone <- err
	}()
	testutil.WaitFor(t, "queue depth 1", func() bool { return pool.QueueDepth() == 1 })
	if got := pool.Busy(); got != 1 {
		t.Fatalf("Busy = %d with one holder, want 1", got)
	}

	select {
	case <-secondDone:
		t.Fatal("queued run finished while the only slot was still busy")
	case <-time.After(100 * time.Millisecond):
	}

	close(block)

	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("queued run err = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued run did not proceed after the slot was freed")
	}

	testutil.WaitFor(t, "queue depth 0", func() bool { return pool.QueueDepth() == 0 })
	if got := pool.Busy(); got != 0 {
		t.Fatalf("Busy = %d after all runs finished, want 0", got)
	}
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("first run did not finish")
	}
}
