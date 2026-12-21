package dictation

import (
	"bytes"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

const (
	ProviderLocal  = "local"
	ProviderGroq   = "groq"
	ProviderOpenAI = "openai"
)

const (
	StreamProviderLocal    = "local"
	StreamProviderDeepgram = "deepgram"
	StreamProviderOpenAI   = "openai"
)

type AudioFormat string

const (
	FormatWAV     AudioFormat = "wav"
	FormatM4A     AudioFormat = "m4a"
	FormatUnknown AudioFormat = ""
)

func SniffFormat(data []byte) AudioFormat {
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")) {
		return FormatWAV
	}
	if len(data) >= 8 && bytes.Equal(data[4:8], []byte("ftyp")) {
		return FormatM4A
	}
	return FormatUnknown
}

func (f AudioFormat) FileName() string {
	switch f {
	case FormatM4A:
		return "audio.m4a"
	default:
		return "audio.wav"
	}
}

type SetupError struct {
	Tool     string
	Hint     string
	toolKey  i18n.Key
	toolArgs []any
	hintKey  i18n.Key
	hintArgs []any
}

func newKeyedSetupError(toolKey i18n.Key, hintKey i18n.Key, toolArgs []any, hintArgs []any) *SetupError {
	return &SetupError{
		Tool:     i18n.T(toolKey, toolArgs...),
		Hint:     i18n.T(hintKey, hintArgs...),
		toolKey:  toolKey,
		toolArgs: toolArgs,
		hintKey:  hintKey,
		hintArgs: hintArgs,
	}
}

func newLiteralSetupError(tool string, hintKey i18n.Key, hintArgs []any) *SetupError {
	return &SetupError{
		Tool:     tool,
		Hint:     i18n.T(hintKey, hintArgs...),
		hintKey:  hintKey,
		hintArgs: hintArgs,
	}
}

func (e *SetupError) Error() string {
	tool, hint := e.Tool, e.Hint
	if e.toolKey != "" {
		tool = i18n.T(e.toolKey, e.toolArgs...)
	}
	if e.hintKey != "" {
		hint = i18n.T(e.hintKey, e.hintArgs...)
	}
	return i18n.T(i18n.DictationSetupNotFound, tool, hint)
}

type AuthError struct {
	Provider string
	Message  string
}

func (e *AuthError) Error() string { return e.Message }
