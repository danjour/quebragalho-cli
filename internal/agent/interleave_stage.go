package agent

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type interleaveStage struct {
	options *Options
	turn    *turnState
}

func (s *interleaveStage) drain() {
	if s.options.InterleaveMessages != nil {
		for _, message := range s.options.InterleaveMessages() {
			if message.Role != qgruntime.MessageRoleUser {
				continue
			}
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			s.turn.messages = append(s.turn.messages, message)
			s.options.HumanPrompt = appendHumanPrompt(s.options.HumanPrompt, message.Content)
		}
		s.turn.suffixFused = false
	}
	if s.options.SystemInterleave != nil {
		for _, message := range s.options.SystemInterleave() {
			if message.Role != qgruntime.MessageRoleUser {
				continue
			}
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			s.turn.messages = append(s.turn.messages, message)
		}
		s.turn.suffixFused = false
	}
}
