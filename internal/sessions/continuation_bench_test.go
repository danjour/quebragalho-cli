package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func BenchmarkWriteContinuation(b *testing.B) {
	for _, messageCount := range []int{50, 500, 2000} {
		b.Run(fmt.Sprintf("messages_%d", messageCount), func(b *testing.B) {
			root := realDiskBenchDir(b)
			home := filepath.Join(root, "home")
			b.Setenv("HOME", home)
			b.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			b.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
			b.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
			store := NewStore(StoreOptions{RootDir: filepath.Join(root, "sessions")})
			session, err := store.Create(CreateInput{SessionID: fmt.Sprintf("qg_continuation_bench_%d", messageCount), Title: "continuation benchmark", Cwd: "/home/user/workspace/project", ModelID: "claude-sonnet-4-6", Provider: "anthropic"})
			if err != nil {
				b.Fatalf("Create session: %v", err)
			}
			messages := continuationBenchMessages(messageCount)
			cumulativeBytes, writeCount := writeContinuationBenchConversation(b, root, session.SessionID, messages)
			snap := ContinuationSnapshot{
				SessionID:       session.SessionID,
				ModelID:         "bench-model",
				Provider:        "bench",
				ReasoningEffort: "medium",
				EventSeq:        messageCount,
				Messages:        messages,
				LoadedTools:     []string{"read_file", "write_file"},
			}
			if err := store.WriteContinuation(snap); err != nil {
				b.Fatalf("warm WriteContinuation: %v", err)
			}
			info, err := os.Stat(store.continuationPath(session.SessionID))
			if err != nil {
				b.Fatalf("stat continuation: %v", err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := store.WriteContinuation(snap); err != nil {
					b.Fatalf("WriteContinuation: %v", err)
				}
			}
			b.ReportMetric(float64(info.Size()), "write-bytes")
			b.ReportMetric(float64(cumulativeBytes), "cumulative-bytes")
			b.ReportMetric(float64(writeCount), "steps")
		})
	}
}

func writeContinuationBenchConversation(b *testing.B, root, sessionID string, messages []qgruntime.Message) (int64, int) {
	b.Helper()
	store := NewStore(StoreOptions{RootDir: filepath.Join(root, "cumulative")})
	cumulativeID := sessionID + "_cum"
	if _, err := store.Create(CreateInput{SessionID: cumulativeID, Title: "bench cumulative", Cwd: "/home/user/workspace/project", ModelID: "bench-model", Provider: "bench"}); err != nil {
		b.Fatalf("create cumulative session: %v", err)
	}
	var total int64
	writes := 0
	for end := 5; ; end += 4 {
		if end >= len(messages) {
			end = len(messages)
		}
		snap := ContinuationSnapshot{SessionID: cumulativeID, ModelID: "bench-model", Provider: "bench", EventSeq: end, Messages: messages[:end]}
		if err := store.WriteContinuation(snap); err != nil {
			b.Fatalf("write progressive continuation: %v", err)
		}
		info, err := os.Stat(store.continuationPath(cumulativeID))
		if err != nil {
			b.Fatalf("stat progressive continuation: %v", err)
		}
		total += info.Size()
		writes++
		if end == len(messages) {
			break
		}
	}
	return total, writes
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
