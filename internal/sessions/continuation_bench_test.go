package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func BenchmarkContinuationWriteSteps(b *testing.B) {
	for _, messageCount := range []int{100, 500, 2000} {
		for _, format := range []string{"v1", "v2"} {
			b.Run(fmt.Sprintf("%s/messages_%d", format, messageCount), func(b *testing.B) {
				root := realDiskBenchDir(b)
				home := filepath.Join(root, "home")
				b.Setenv("HOME", home)
				b.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
				b.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
				b.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
				messages := continuationBenchMessages(messageCount)
				var totalBytes int64
				var totalSteps int64
				var totalWriteTime time.Duration
				var finalBytes int64
				var finalWriteTime time.Duration
				for iteration := 0; iteration < b.N; iteration++ {
					result := runContinuationWriteStepsBenchmark(b, root, format, iteration, messages)
					totalBytes += result.totalBytes
					totalSteps += int64(result.steps)
					totalWriteTime += result.writeTime
					finalBytes = result.finalBytes
					finalWriteTime = result.finalWriteTime
				}
				if totalSteps == 0 {
					b.Fatal("benchmark ran no steps")
				}
				b.ReportMetric(float64(totalWriteTime.Nanoseconds())/float64(totalSteps), "ns/step")
				b.ReportMetric(float64(totalBytes)/float64(totalSteps), "bytes/step")
				b.ReportMetric(float64(finalBytes), "final-step-bytes")
				b.ReportMetric(float64(finalWriteTime.Nanoseconds()), "final-step-ns")
				b.ReportMetric(float64(totalBytes), "cumulative-bytes")
				b.ReportMetric(float64(totalSteps), "steps")
			})
		}
	}
}

type continuationWriteStepsResult struct {
	totalBytes     int64
	steps          int
	writeTime      time.Duration
	finalBytes     int64
	finalWriteTime time.Duration
}

func runContinuationWriteStepsBenchmark(b *testing.B, root, format string, iteration int, messages []qgruntime.Message) continuationWriteStepsResult {
	b.Helper()
	store := NewStore(StoreOptions{RootDir: filepath.Join(root, fmt.Sprintf("%s-%d", format, iteration))})
	sessionID := fmt.Sprintf("qg_continuation_bench_%s_%d", format, iteration)
	if _, err := store.Create(CreateInput{SessionID: sessionID, Title: "continuation benchmark", Cwd: "/home/user/workspace/project", ModelID: "bench-model", Provider: "bench"}); err != nil {
		b.Fatalf("create benchmark session: %v", err)
	}
	v1 := &continuationV1Backend{store: store}
	backend, _ := store.Continuations().(*continuationStoreBackend)
	var result continuationWriteStepsResult
	for end := 5; ; end += 4 {
		if end >= len(messages) {
			end = len(messages)
		}
		snap := ContinuationSnapshot{SessionID: sessionID, ModelID: "bench-model", Provider: "bench", ReasoningEffort: "medium", EventSeq: end, Messages: messages[:end], LoadedTools: []string{"read_file", "write_file"}}
		beforeGeneration, beforeDeltaBytes, beforeState := continuationV2BenchState(backend, sessionID)
		started := time.Now()
		var err error
		if format == "v1" {
			err = v1.Write(snap)
		} else {
			err = store.WriteContinuation(snap)
		}
		elapsed := time.Since(started)
		if err != nil {
			b.Fatalf("write continuation %s: %v", format, err)
		}
		result.writeTime += elapsed
		result.finalWriteTime = elapsed
		if format == "v1" {
			info, err := os.Stat(store.continuationPath(sessionID))
			if err != nil {
				b.Fatalf("stat v1 continuation: %v", err)
			}
			result.totalBytes += info.Size()
			result.finalBytes = info.Size()
		} else {
			afterGeneration, afterDeltaBytes, afterState := continuationV2BenchState(backend, sessionID)
			if !afterState {
				b.Fatal("v2 writer state missing after a successful write")
			}
			if !beforeState || beforeGeneration != afterGeneration {
				baseInfo, err := os.Stat(store.continuationV2BasePath(sessionID, afterGeneration))
				if err != nil {
					b.Fatalf("stat v2 base: %v", err)
				}
				manifestInfo, err := os.Stat(store.continuationPath(sessionID))
				if err != nil {
					b.Fatalf("stat v2 manifest: %v", err)
				}
				written := baseInfo.Size() + manifestInfo.Size()
				result.totalBytes += written
				result.finalBytes = written
			} else {
				written := afterDeltaBytes - beforeDeltaBytes
				result.totalBytes += written
				result.finalBytes = written
			}
		}
		result.steps++
		if end == len(messages) {
			break
		}
	}
	return result
}

func continuationV2BenchState(backend *continuationStoreBackend, sessionID string) (string, int64, bool) {
	if backend == nil {
		return "", 0, false
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	state := backend.states[sessionID]
	if state == nil {
		return "", 0, false
	}
	return state.generation, state.deltaBytes, true
}

var continuationV2PrefixProofSink bool

func BenchmarkContinuationV2PrefixProof(b *testing.B) {
	for _, messageCount := range []int{100, 500, 2000} {
		b.Run(fmt.Sprintf("messages_%d", messageCount), func(b *testing.B) {
			messages := continuationBenchMessages(messageCount)
			persisted := copyContinuationV2Messages(messages)
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				continuationV2PrefixProofSink = continuationV2MessagesEqual(persisted, messages)
			}
		})
	}
}

func BenchmarkContinuationV2ReadAtDeltaLimit(b *testing.B) {
	root := realDiskBenchDir(b)
	store := NewStore(StoreOptions{RootDir: filepath.Join(root, "read-limit")})
	sessionID := "qg_continuation_read_limit"
	if _, err := store.Create(CreateInput{SessionID: sessionID, Title: "continuation read benchmark", Cwd: "/home/user/workspace/project", ModelID: "bench-model", Provider: "bench"}); err != nil {
		b.Fatalf("create benchmark session: %v", err)
	}
	messages := []qgruntime.Message{
		{Role: qgruntime.MessageRoleSystem, Content: strings.Repeat("base context for delta limit ", 9000)},
		{Role: qgruntime.MessageRoleUser, Content: "initial user request"},
	}
	snap := ContinuationSnapshot{SessionID: sessionID, ModelID: "bench-model", Provider: "bench", EventSeq: 1, Messages: copyContinuationV2Messages(messages)}
	if err := store.WriteContinuation(snap); err != nil {
		b.Fatalf("write base continuation: %v", err)
	}
	for index := 0; index < continuationV2MaxDeltaLines; index++ {
		role := qgruntime.MessageRoleAssistant
		if len(messages)%2 == 0 {
			role = qgruntime.MessageRoleUser
		}
		messages = append(messages, qgruntime.Message{Role: role, Content: fmt.Sprintf("small incremental message %04d", index)})
		snap.Messages = copyContinuationV2Messages(messages)
		snap.EventSeq++
		if err := store.WriteContinuation(snap); err != nil {
			b.Fatalf("write delta %d: %v", index, err)
		}
	}
	generation := continuationV2ActiveGeneration(b, store, sessionID)
	baseInfo, err := os.Stat(store.continuationV2BasePath(sessionID, generation))
	if err != nil {
		b.Fatalf("stat base: %v", err)
	}
	deltaInfo, err := os.Stat(store.continuationV2DeltasPath(sessionID, generation))
	if err != nil {
		b.Fatalf("stat deltas: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		loaded, err := store.ReadContinuation(sessionID)
		if err != nil {
			b.Fatalf("ReadContinuation: %v", err)
		}
		if loaded == nil || len(loaded.Messages) != len(messages) {
			b.Fatalf("unexpected continuation read: %#v", loaded)
		}
	}
	b.ReportMetric(float64(baseInfo.Size()+deltaInfo.Size()), "input-bytes")
	b.ReportMetric(float64(len(messages)), "messages")
}

func continuationBenchMessages(count int) []qgruntime.Message {
	messages := []qgruntime.Message{{Role: qgruntime.MessageRoleSystem, Content: continuationBenchText("system prompt com instruções do projeto e regras de segurança", 512)}}
	callIndex := 0
	for len(messages) < count {
		if len(messages) < count {
			messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: continuationBenchText(fmt.Sprintf("pedido do usuário %d: investigue uma falha de persistência e explique o plano", len(messages)), 180)})
		}
		if len(messages) < count {
			callIndex++
			messages = append(messages, qgruntime.Message{
				Role:    qgruntime.MessageRoleAssistant,
				Content: continuationBenchText(fmt.Sprintf("resposta assistant %d: vou inspecionar os arquivos relevantes antes de alterar", len(messages)), 260),
				ToolCalls: []qgruntime.ToolCall{{
					ID:             fmt.Sprintf("call_%06d", callIndex),
					ProviderCallID: fmt.Sprintf("provider_%06d", callIndex),
					Name:           "read_file",
					Arguments:      fmt.Sprintf(`{"path":"internal/sessions/store.go","start_line":%d,"end_line":%d}`, 100+callIndex, 175+callIndex),
				}},
				Reasoning: []qgruntime.ReasoningBlock{{Provider: "bench", Type: "reasoning", Text: continuationBenchText("raciocínio resumido sobre a causa raiz e o próximo passo", 500)}},
			})
		}
		if len(messages) < count {
			messages = append(messages, qgruntime.Message{
				Role:               qgruntime.MessageRoleTool,
				Content:            realisticToolOutput2KB(),
				ToolCallID:         fmt.Sprintf("call_%06d", callIndex),
				ToolCallProviderID: fmt.Sprintf("provider_%06d", callIndex),
				ChangedFiles:       []string{"internal/sessions/store.go"},
			})
		}
		if len(messages) < count {
			messages = append(messages, qgruntime.Message{
				Role:      qgruntime.MessageRoleAssistant,
				Content:   continuationBenchText("resposta final parcial com achados, arquivos e próximos passos", 260),
				Reasoning: []qgruntime.ReasoningBlock{{Provider: "bench", Type: "reasoning", Text: continuationBenchText("raciocínio final sobre o resultado da ferramenta", 500)}},
			})
		}
	}
	return messages[:count]
}

func continuationBenchText(seed string, target int) string {
	if target <= len(seed) {
		return seed[:target]
	}
	var builder strings.Builder
	builder.Grow(target + 32)
	builder.WriteString(seed)
	for builder.Len() < target {
		fmt.Fprintf(&builder, " | detalhe determinístico %04d sobre leitura, escrita, validação e recuperação", builder.Len()%997)
	}
	return builder.String()[:target]
}
