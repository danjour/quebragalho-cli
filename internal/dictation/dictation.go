package dictation

import (
	"bytes"
	"fmt"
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
	Tool string
	Hint string
}

func (e *SetupError) Error() string {
	return fmt.Sprintf("%s não encontrado — %s", e.Tool, e.Hint)
}

type AuthError struct {
	Provider string
	Message  string
}

func (e *AuthError) Error() string { return e.Message }
