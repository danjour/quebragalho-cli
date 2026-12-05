package dictation

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

type micStream interface {
	Read(p []byte) (int, error)
	Close() error
}

func (o RecorderOptions) useNativeMic() bool {
	if o.forceProgram {
		return false
	}
	switch o.Platform {
	case PlatformDarwin:
		return true
	case PlatformWindows:
		return o.WindowsAudioDevice == ""
	}
	return false
}

func nativeMicSetupError(err error) *SetupError {
	return &SetupError{
		Tool: "microfone",
		Hint: fmt.Sprintf("não foi possível abrir o microfone: %v. Confira se há um microfone ligado e se o terminal tem permissão para usá-lo.", err),
	}
}

const micBufferCapHold = 2 * time.Second

func micBufferCapBytes(sampleRate int, hold time.Duration) int {
	return sampleRate * 2 * int(hold) / int(time.Second)
}

type micBuffer struct {
	mu       sync.Mutex
	cond     *sync.Cond
	pending  []byte
	capBytes int
	closed   bool
}

func newMicBuffer(capBytes int) *micBuffer {
	b := &micBuffer{capBytes: capBytes}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *micBuffer) push(data []byte) {
	if len(data) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.pending = append(b.pending, data...)
	if len(b.pending) > b.capBytes {
		drop := len(b.pending) - b.capBytes
		b.pending = append([]byte(nil), b.pending[drop:]...)
	}
	b.cond.Broadcast()
}

func (b *micBuffer) read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.pending) == 0 {
		if b.closed {
			return 0, io.EOF
		}
		b.cond.Wait()
	}
	n := copy(p, b.pending)
	if rest := len(b.pending) - n; rest == 0 {
		b.pending = b.pending[:0]
	} else {
		copy(b.pending, b.pending[n:])
		b.pending = b.pending[:rest]
	}
	return n, nil
}

func (b *micBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	b.cond.Broadcast()
}

func encodeWAV(pcm []byte, sampleRate int) []byte {
	out := make([]byte, 0, 44+len(pcm))
	out = append(out, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(36+len(pcm)))
	out = append(out, "WAVE"...)
	out = append(out, "fmt "...)
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint32(out, uint32(sampleRate))
	out = binary.LittleEndian.AppendUint32(out, uint32(sampleRate*2))
	out = binary.LittleEndian.AppendUint16(out, 2)
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(pcm)))
	out = append(out, pcm...)
	return out
}

func decodeWAVHeader(wav []byte) (sampleRate int, data []byte, err error) {
	if len(wav) < 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, nil, errors.New("not a WAV file")
	}
	return int(binary.LittleEndian.Uint32(wav[24:28])), wav[44:], nil
}

type MicCheck struct {
	Peak   float64
	Silent bool
}

func CheckMicrophone(ctx context.Context, opts RecorderOptions, d time.Duration) (MicCheck, error) {
	r := NewRecorder(opts)
	chunks, stop, err := r.StartStreaming()
	if err != nil {
		return MicCheck{}, err
	}
	defer func() { _ = stop() }()

	var (
		peakAbs int32
		silent  = true
	)
	observe := func(chunk []byte) {
		for i := 0; i+1 < len(chunk); i += 2 {
			s := int16(uint16(chunk[i]) | uint16(chunk[i+1])<<8)
			if s != 0 {
				silent = false
			}
			a := int32(s)
			if a < 0 {
				a = -a
			}
			if a > peakAbs {
				peakAbs = a
			}
		}
	}
	result := func() (MicCheck, error) {
		m := MicCheck{Peak: float64(peakAbs) / 32768.0, Silent: silent}
		if m.Peak > 1 {
			m.Peak = 1
		}
		return m, nil
	}

	if d <= 0 {
		return result()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return MicCheck{}, ctx.Err()
		case <-timer.C:
			return result()
		case chunk, ok := <-chunks:
			if !ok {
				return result()
			}
			observe(chunk)
		}
	}
}

func nativeCaptureEnv() bool {
	return os.Getenv("QG_STT_CAPTURE") == "program"
}
