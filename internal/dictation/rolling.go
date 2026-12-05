package dictation

import (
	"context"
	"strings"
	"time"
)

type RollingOptions struct {
	SampleRate int
	Interval   time.Duration
	MinAudio   time.Duration
}

func (o RollingOptions) withDefaults() RollingOptions {
	if o.SampleRate <= 0 {
		o.SampleRate = DefaultSampleRate
	}
	if o.Interval <= 0 {
		o.Interval = time.Second
	}
	if o.MinAudio <= 0 {
		o.MinAudio = 2 * time.Second
	}
	return o
}

type rollingTranscriber struct {
	inner      Transcriber
	sampleRate int
	interval   time.Duration
	minAudio   time.Duration
	now        func() time.Time
}

func NewRollingTranscriber(inner Transcriber, opts RollingOptions) Transcriber {
	opts = opts.withDefaults()
	return &rollingTranscriber{
		inner:      inner,
		sampleRate: opts.SampleRate,
		interval:   opts.Interval,
		minAudio:   opts.MinAudio,
		now:        time.Now,
	}
}

func (r *rollingTranscriber) Transcribe(ctx context.Context, audio []byte) (string, error) {
	return r.inner.Transcribe(ctx, audio)
}

func (r *rollingTranscriber) SampleRate() int {
	return r.sampleRate
}

func (r *rollingTranscriber) minAudioBytes() int {
	return int(int64(r.minAudio) * int64(r.sampleRate) * 2 / int64(time.Second))
}

type rollingResult struct {
	text string
	err  error
}

func (r *rollingTranscriber) StreamTranscribe(ctx context.Context, chunks <-chan []byte, onPartial func(string, bool)) (string, error) {
	if onPartial == nil {
		onPartial = func(string, bool) {}
	}
	minBytes := r.minAudioBytes()
	var buf []byte
	lastReported := ""
	var lastStart time.Time
	var lastEnd time.Time
	var lastDur time.Duration
	var seen int
	var haveRun bool
	var runCh chan rollingResult
	var runCancel context.CancelFunc

	shouldStart := func(now time.Time) bool {
		if runCh != nil {
			return false
		}
		if len(buf) < minBytes {
			return false
		}
		if len(buf) <= seen {
			return false
		}
		if !haveRun {
			return true
		}
		return !now.Before(lastStart.Add(r.interval)) && !now.Before(lastEnd.Add(lastDur))
	}

	startRun := func(snapshot []byte, started time.Time) {
		runCtx, cancel := context.WithCancel(ctx)
		runCancel = cancel
		ch := make(chan rollingResult, 1)
		runCh = ch
		lastStart = started
		seen = len(snapshot)
		haveRun = true
		go func() {
			text, err := r.inner.Transcribe(runCtx, wavFromPCM16(snapshot, r.sampleRate))
			ch <- rollingResult{text: text, err: err}
		}()
	}

	drainPending := func() {
		for {
			select {
			case chunk, ok := <-chunks:
				if !ok {
					return
				}
				buf = append(buf, chunk...)
			default:
				return
			}
		}
	}

	finishRun := func(res rollingResult, now time.Time) {
		runCh = nil
		if runCancel != nil {
			runCancel()
			runCancel = nil
		}
		lastDur = now.Sub(lastStart)
		lastEnd = now
		if res.err != nil {
			return
		}
		if res.text == "" || res.text == lastReported {
			return
		}
		lastReported = res.text
		onPartial(res.text, false)
	}

	for {
		select {
		case <-ctx.Done():
			if runCancel != nil {
				runCancel()
				<-runCh
				runCh = nil
				runCancel = nil
			}
			return lastReported, ctx.Err()
		case res := <-runCh:
			if ctx.Err() != nil {
				if runCancel != nil {
					runCancel()
					runCancel = nil
				}
				runCh = nil
				return lastReported, ctx.Err()
			}
			now := r.now()
			finishRun(res, now)
			drainPending()
			if now = r.now(); shouldStart(now) {
				startRun(append([]byte(nil), buf...), now)
			}
		case chunk, ok := <-chunks:
			if !ok {
				if runCancel != nil {
					runCancel()
					<-runCh
					runCh = nil
					runCancel = nil
				}
				if len(buf) == 0 {
					return "", nil
				}
				text, err := r.inner.Transcribe(ctx, wavFromPCM16(buf, r.sampleRate))
				if err != nil {
					return lastReported, err
				}
				return text, nil
			}
			buf = append(buf, chunk...)
			drainPending()
			if now := r.now(); shouldStart(now) {
				startRun(append([]byte(nil), buf...), now)
			}
		}
	}
}

func wavFromPCM16(pcm []byte, sampleRate int) []byte {
	return encodeWAV(pcm, sampleRate)
}

func StreamingModelDir(path string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(path), `/\`)
	base := trimmed
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	for _, prefix := range []string{"model-", "sherpa-onnx-"} {
		if id, ok := strings.CutPrefix(base, prefix); ok {
			return strings.Contains(id, "streaming")
		}
	}
	return true
}
