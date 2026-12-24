package agent

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/lsp"
)

var asyncDiagnosticsDrainTimeout = 3 * time.Second

var asyncDiagnosticsFinalDrainTimeout = 10 * time.Second

var asyncDiagnosticsSilentGrace = 1 * time.Second

var asyncDiagnosticsFinalSilentGrace = 3 * time.Second

const asyncDiagnosticsNudge = "Diagnostics after your recent edits (fix any errors you introduced):\n"

const asyncDiagnosticsMaxFilesPerEnqueue = 20

type asyncDiagnosticsCheck struct {
	path string
	seq  uint64
}

type asyncDiagnostics struct {
	check         func(context.Context, string) string
	knownClean    func(path string) bool
	workspaceRoot string

	mu            sync.Mutex
	queue         []asyncDiagnosticsCheck
	queued        map[string]bool
	results       map[string]string
	latest        map[string]uint64
	seq           uint64
	working       chan struct{}
	silentPending int
	silentDone    chan struct{}
	silentAt      time.Time
}

func newAsyncDiagnostics(check func(context.Context, string) string, workspaceRoot string, knownClean func(path string) bool) *asyncDiagnostics {
	if check == nil {
		return nil
	}
	return &asyncDiagnostics{
		check:         check,
		knownClean:    knownClean,
		workspaceRoot: workspaceRoot,
		queued:        map[string]bool{},
		results:       map[string]string{},
		latest:        map[string]uint64{},
	}
}

func (diagnostics *asyncDiagnostics) enqueue(ctx context.Context, files []string) {
	if diagnostics == nil || len(files) == 0 {
		return
	}
	diagnostics.mu.Lock()
	defer diagnostics.mu.Unlock()
	accepted := 0
	for _, file := range files {
		path := diagnostics.absPath(file)
		if _, ok := lsp.ServerFor(path); !ok {
			continue
		}
		if diagnostics.queued[path] {
			continue
		}
		if accepted >= asyncDiagnosticsMaxFilesPerEnqueue {
			break
		}
		accepted++
		diagnostics.seq++
		diagnostics.latest[path] = diagnostics.seq
		diagnostics.queued[path] = true
		delete(diagnostics.results, path)
		diagnostics.queue = append(diagnostics.queue, asyncDiagnosticsCheck{path: path, seq: diagnostics.seq})
	}
	if diagnostics.working == nil && len(diagnostics.queue) > 0 {
		done := make(chan struct{})
		diagnostics.working = done
		go diagnostics.work(ctx, done)
	}
}

func (diagnostics *asyncDiagnostics) work(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		diagnostics.mu.Lock()
		if len(diagnostics.queue) == 0 || ctx.Err() != nil {
			diagnostics.working = nil
			diagnostics.mu.Unlock()
			return
		}
		item := diagnostics.queue[0]
		diagnostics.queue = diagnostics.queue[1:]
		delete(diagnostics.queued, item.path)
		diagnostics.mu.Unlock()

		// A known-clean file may get no publish at all, so its check
		// runs detached instead of blocking the queue. Drains wait
		// briefly for silent checks between steps and a bit longer at
		// the end; a result that arrives later lands in the next drain.
		if diagnostics.knownClean != nil && diagnostics.knownClean(item.path) {
			diagnostics.mu.Lock()
			if diagnostics.silentPending == 0 {
				diagnostics.silentDone = make(chan struct{})
			}
			diagnostics.silentPending++
			diagnostics.silentAt = time.Now()
			diagnostics.mu.Unlock()
			go func() {
				diagnostics.storeResult(item.path, item.seq, diagnostics.check(ctx, item.path))
				diagnostics.mu.Lock()
				diagnostics.silentPending--
				if diagnostics.silentPending == 0 {
					close(diagnostics.silentDone)
				}
				diagnostics.mu.Unlock()
			}()
			continue
		}

		diagnostics.storeResult(item.path, item.seq, diagnostics.check(ctx, item.path))
	}
}

func (diagnostics *asyncDiagnostics) waitSilent(ctx context.Context, tolerance time.Duration) {
	diagnostics.mu.Lock()
	done := diagnostics.silentDone
	remaining := tolerance - time.Since(diagnostics.silentAt)
	diagnostics.mu.Unlock()
	if done == nil || remaining <= 0 {
		return
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (diagnostics *asyncDiagnostics) storeResult(path string, seq uint64, block string) {
	diagnostics.mu.Lock()
	defer diagnostics.mu.Unlock()
	if diagnostics.latest[path] != seq {
		return
	}
	if block != "" {
		diagnostics.results[path] = block
	} else {
		delete(diagnostics.results, path)
	}
}

func (diagnostics *asyncDiagnostics) drain(ctx context.Context) string {
	return diagnostics.drainWithin(ctx, asyncDiagnosticsDrainTimeout, asyncDiagnosticsSilentGrace)
}

func (diagnostics *asyncDiagnostics) drainFinal(ctx context.Context) string {
	return diagnostics.drainWithin(ctx, asyncDiagnosticsFinalDrainTimeout, asyncDiagnosticsFinalSilentGrace)
}

func (diagnostics *asyncDiagnostics) drainWithin(ctx context.Context, timeout, silentTolerance time.Duration) string {
	if diagnostics == nil {
		return ""
	}
	diagnostics.mu.Lock()
	busy := diagnostics.working
	diagnostics.mu.Unlock()
	if busy != nil {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case <-busy:
		case <-timer.C:
			return ""
		case <-ctx.Done():
			return ""
		}
	}
	diagnostics.waitSilent(ctx, silentTolerance)
	diagnostics.mu.Lock()
	defer diagnostics.mu.Unlock()
	if len(diagnostics.results) == 0 {
		return ""
	}
	paths := make([]string, 0, len(diagnostics.results))
	for path := range diagnostics.results {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	blocks := make([]string, 0, len(paths))
	for _, path := range paths {
		blocks = append(blocks, diagnostics.results[path])
	}
	diagnostics.results = map[string]string{}
	return asyncDiagnosticsNudge + strings.Join(blocks, "\n")
}

func (diagnostics *asyncDiagnostics) absPath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(diagnostics.workspaceRoot, path)
}
