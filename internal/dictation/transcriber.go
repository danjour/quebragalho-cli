package dictation

import "context"

type Transcriber interface {
	Transcribe(ctx context.Context, audio []byte) (string, error)

	StreamTranscribe(ctx context.Context, chunks <-chan []byte, onPartial func(text string, final bool)) (string, error)
}

type SampleRate interface {
	SampleRate() int
}

func RequiredSampleRate(t Transcriber) int {
	if sr, ok := t.(SampleRate); ok {
		if rate := sr.SampleRate(); rate > 0 {
			return rate
		}
	}
	return DefaultSampleRate
}
