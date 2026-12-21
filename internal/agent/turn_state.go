package agent

import (
	"sort"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type turnState struct {
	messages     []qgruntime.Message
	suffixFused  bool
	loaded       map[string]bool
	toolDefCache schemaRenderMemo
}

func newTurnState(messages []qgruntime.Message, loaded map[string]bool, toolDefCache schemaRenderMemo) *turnState {
	return &turnState{
		messages:     messages,
		loaded:       loaded,
		toolDefCache: toolDefCache,
	}
}

// storedAssistantText is the text of an assistant response as it may be
// kept in the turn history. When the run asked for a next-message
// suggestion, the strict block is stripped so result.Messages,
// OnStepMessages snapshots and later continuations never carry it (the
// model would imitate its own old blocks); Result.FinalAnswer keeps the
// raw text, which the caller splits to recover the suggestion.
func storedAssistantText(content string, suggestNextMessage bool) string {
	if !suggestNextMessage {
		return content
	}
	clean, _ := SplitNextMessage(content)
	return clean
}

// appendAssistant stores an assistant response in the turn history.
func (s *turnState) appendAssistant(message qgruntime.Message, suggestNextMessage bool) {
	message.Content = storedAssistantText(message.Content, suggestNextMessage)
	s.messages = append(s.messages, message)
}

func (s *turnState) appendSuffixNote(content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	if s.suffixFused && len(s.messages) > 0 && s.messages[len(s.messages)-1].Role == qgruntime.MessageRoleUser {
		s.messages[len(s.messages)-1].Content += "\n\n" + content
		return
	}
	s.messages = append(s.messages, qgruntime.Message{
		Role:    qgruntime.MessageRoleUser,
		Content: content,
	})
	s.suffixFused = true
}

func (s *turnState) loadedNames() []string {
	names := make([]string, 0, len(s.loaded))
	for name := range s.loaded {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *turnState) emitStep(options Options) {
	if options.OnStepMessages == nil {
		return
	}
	options.OnStepMessages(copyMessages(s.messages), s.loadedNames())
}

func (s *turnState) snapshot() []qgruntime.Message {
	return copyMessages(s.messages)
}

func (s *turnState) seedLoaded(names []string) {
	for _, name := range names {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			s.loaded[trimmed] = true
		}
	}
}

func (s *turnState) deferredTools() []string {
	if len(s.loaded) == 0 {
		return nil
	}
	return s.loadedNames()
}
