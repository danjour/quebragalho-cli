package sessions

import (
	"fmt"
	"path/filepath"
	"testing"
)

func BenchmarkReadRehydratedEventsCompaction(b *testing.B) {
	for _, compactions := range []int{1, 5, 20} {
		b.Run(fmt.Sprintf("compactions_%d", compactions), func(b *testing.B) {
			root := realDiskBenchDir(b)
			home := filepath.Join(root, "home")
			b.Setenv("HOME", home)
			b.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			b.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
			b.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
			store := NewStore(StoreOptions{RootDir: filepath.Join(root, "sessions")})
			session, err := store.Create(CreateInput{SessionID: fmt.Sprintf("qg_rehydrate_bench_%d", compactions), Title: "rehydrate benchmark", Cwd: "/home/user/workspace/project", ModelID: "claude-sonnet-4-6", Provider: "anthropic"})
			if err != nil {
				b.Fatalf("Create session: %v", err)
			}
			seedRehydratedBenchSession(b, store, session.SessionID, compactions)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				events, err := store.ReadRehydratedEvents(session.SessionID)
				if err != nil {
					b.Fatalf("ReadRehydratedEvents: %v", err)
				}
				if len(events) != 7 {
					b.Fatalf("ReadRehydratedEvents returned %d events, want 7", len(events))
				}
			}
		})
	}
}

func seedRehydratedBenchSession(b *testing.B, store *Store, sessionID string, compactions int) {
	b.Helper()
	cycle := realisticTurnEventsForBench()
	seed := make([]AppendEventInput, 2000)
	for i := range seed {
		seed[i] = cycle[i%len(cycle)]
	}
	if _, err := store.AppendEvents(sessionID, seed); err != nil {
		b.Fatalf("seed events: %v", err)
	}
	for i := 0; i < compactions; i++ {
		plan, err := store.PlanCompaction(sessionID, CompactionOptions{PreserveLast: 6, SkipPrompt: true})
		if err != nil {
			b.Fatalf("plan compaction: %v", err)
		}
		if _, err := store.RecordCompaction(sessionID, RecordCompactionInput{Plan: plan, Summary: fmt.Sprintf("Bench summary after 2000 events compaction %d.", i+1)}); err != nil {
			b.Fatalf("record compaction: %v", err)
		}
		if i+1 < compactions {
			tail := make([]AppendEventInput, 100)
			for j := range tail {
				tail[j] = cycle[j%len(cycle)]
			}
			if _, err := store.AppendEvents(sessionID, tail); err != nil {
				b.Fatalf("seed tail events: %v", err)
			}
		}
	}
}
