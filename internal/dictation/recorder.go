package dictation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Recorder interface {
	Start() error
	Stop() ([]byte, error)
	StartStreaming() (chunks <-chan []byte, stop func() error, err error)
}

type Platform string

const (
	PlatformLinux       Platform = "linux"
	PlatformDarwin      Platform = "darwin"
	PlatformWindows     Platform = "windows"
	PlatformTermux      Platform = "termux"
	PlatformUnsupported Platform = ""
)

func DetectPlatform() Platform {
	if os.Getenv("TERMUX_VERSION") != "" || strings.Contains(os.Getenv("PREFIX"), "com.termux") {
		return PlatformTermux
	}
	switch runtime.GOOS {
	case "linux":
		return PlatformLinux
	case "darwin":
		return PlatformDarwin
	case "windows":
		return PlatformWindows
	}
	return PlatformUnsupported
}

func (p Platform) StreamingSupported() bool {
	switch p {
	case PlatformLinux, PlatformDarwin, PlatformWindows:
		return true
	}
	return false
}

const (
	DefaultSampleRate  = 16000
	DefaultMaxDuration = 5 * time.Minute

	silenceThresholdPct = 3
	silenceHold         = 2 * time.Second

	chunkInterval = 50 * time.Millisecond
	stopGrace     = 3 * time.Second
)

type RecorderOptions struct {
	Platform           Platform
	SampleRate         int
	MaxDuration        time.Duration
	SilenceAutoStop    bool
	WindowsAudioDevice string

	starter      processStarter
	runOutput    commandOutputRunner
	tempDir      func() (string, error)
	now          func() time.Time
	openMic      func(sampleRate int) (micStream, error)
	forceProgram bool
	lookPath     func(string) (string, error)
}

func (o RecorderOptions) withDefaults() RecorderOptions {
	if o.Platform == PlatformUnsupported {
		o.Platform = DetectPlatform()
	}
	if o.SampleRate <= 0 {
		o.SampleRate = DefaultSampleRate
	}
	if o.MaxDuration <= 0 {
		o.MaxDuration = DefaultMaxDuration
	}
	if o.starter == nil {
		o.starter = startProcess
	}
	if o.runOutput == nil {
		o.runOutput = runCommandOutput
	}
	if o.tempDir == nil {
		o.tempDir = audioSpillDir
	}
	if o.now == nil {
		o.now = time.Now
	}
	if o.openMic == nil {
		o.openMic = openMicPreferWarm
	}
	if o.lookPath == nil {
		o.lookPath = exec.LookPath
	}
	if nativeCaptureEnv() {
		o.forceProgram = true
	}
	return o
}

func NewRecorder(opts RecorderOptions) Recorder {
	o := opts.withDefaults()
	return &recorder{opts: o}
}

type recorder struct {
	opts RecorderOptions

	mu        sync.Mutex
	proc      processHandle
	filePath  string
	recording bool
	native    *nativeBatch
}

type nativeBatch struct {
	stream micStream
	done   chan struct{}
	pcm    []byte
}

var errAlreadyRecording = errors.New("a recording is already in progress")

func (r *recorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.recording {
		return errAlreadyRecording
	}
	if r.opts.Platform == PlatformUnsupported {
		return fmt.Errorf("dictation is not supported on %s", runtime.GOOS)
	}

	if r.opts.useNativeMic() {
		if stream, err := r.opts.openMic(r.opts.SampleRate); err == nil {
			nb := &nativeBatch{stream: stream, done: make(chan struct{})}
			r.native = nb
			r.recording = true
			go accumulateNativeBatch(r.opts, stream, nb)
			return nil
		} else if _, lookErr := r.opts.lookPath(captureTool(r.opts.Platform)); lookErr != nil {
			return nativeMicSetupError(err)
		}
	}

	dir, err := r.opts.tempDir()
	if err != nil {
		return fmt.Errorf("preparing dictation temp dir: %w", err)
	}
	ext := ".wav"
	if r.opts.Platform == PlatformTermux {
		ext = ".m4a"
	}
	tmp, err := os.CreateTemp(dir, "rec-*"+ext)
	if err != nil {
		return fmt.Errorf("creating dictation temp file: %w", err)
	}
	path := tmp.Name()
	_ = tmp.Close()

	if r.opts.Platform == PlatformTermux {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, err := r.opts.runOutput(ctx, captureTool(r.opts.Platform),
			"-l", strconv.Itoa(maxSeconds(r.opts.MaxDuration)), "-f", path)
		if err != nil {
			_ = os.Remove(path)
			return startError("termux-microphone-record", r.opts.Platform, err, out)
		}
		r.filePath = path
		r.recording = true
		return nil
	}

	spec, err := batchCommand(r.opts, path)
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	proc, _, err := r.opts.starter(spec)
	if err != nil {
		_ = os.Remove(path)
		return startError(spec.name, r.opts.Platform, err, nil)
	}
	r.proc = proc
	r.filePath = path
	r.recording = true
	return nil
}

func (r *recorder) Stop() ([]byte, error) {
	r.mu.Lock()
	if !r.recording {
		r.mu.Unlock()
		return nil, errors.New("no recording in progress")
	}
	if nb := r.native; nb != nil {
		r.native = nil
		r.proc, r.filePath, r.recording = nil, "", false
		rate := r.opts.SampleRate
		r.mu.Unlock()
		_ = nb.stream.Close()
		<-nb.done
		if len(nb.pcm) == 0 {
			return nil, errors.New("no audio was captured (is the microphone available?)")
		}
		return encodeWAV(nb.pcm, rate), nil
	}
	proc, path := r.proc, r.filePath
	if proc == nil && r.opts.Platform != PlatformTermux {
		r.mu.Unlock()
		return nil, errors.New("recording was started with StartStreaming; call the stop closure returned from StartStreaming instead of Stop()")
	}
	r.proc, r.filePath, r.recording = nil, "", false
	r.mu.Unlock()
	defer os.Remove(path)

	if r.opts.Platform == PlatformTermux {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if out, err := r.opts.runOutput(ctx, captureTool(r.opts.Platform), "-q"); err != nil {
			return nil, fmt.Errorf("stopping termux recording: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return readRecordingWithRetry(path, r.opts.now)
	}

	if err := proc.StopGracefully(); err != nil {
		_ = proc.Kill()
	}
	_ = waitWithTimeout(proc, stopGrace)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading recorded audio: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("no audio was captured (is the microphone available?)")
	}
	return data, nil
}

func accumulateNativeBatch(opts RecorderOptions, stream micStream, nb *nativeBatch) {
	defer close(nb.done)
	chunkBytes := chunkSizeBytes(opts.SampleRate)
	maxBytes := opts.SampleRate * 2 * maxSeconds(opts.MaxDuration)
	threshold := int16(32767 * silenceThresholdPct / 100)
	silentChunks, speechSeen := 0, false
	silenceLimit := int(silenceHold / chunkInterval)
	var pcm []byte
	for len(pcm) < maxBytes {
		size := chunkBytes
		if size > maxBytes-len(pcm) {
			size = maxBytes - len(pcm)
		}
		buf := make([]byte, size)
		n, err := readFullOrEOF(stream, buf)
		if n > 0 {
			chunk := buf[:n]
			pcm = append(pcm, chunk...)
			if opts.SilenceAutoStop {
				if chunkPeak(chunk) >= threshold {
					speechSeen = true
					silentChunks = 0
				} else if speechSeen {
					silentChunks++
					if silentChunks >= silenceLimit {
						break
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	nb.pcm = pcm
}

func pumpPCMToChunks(opts RecorderOptions, src io.Reader, chunkBytes int, chunks chan<- []byte, done <-chan struct{}, requestStop func()) {
	threshold := int16(32767 * silenceThresholdPct / 100)
	silentChunks, speechSeen := 0, false
	silenceLimit := int(silenceHold / chunkInterval)
	for {
		buf := make([]byte, chunkBytes)
		n, err := readFullOrEOF(src, buf)
		if n > 0 {
			chunk := buf[:n]
			if opts.SilenceAutoStop {
				if chunkPeak(chunk) >= threshold {
					speechSeen = true
					silentChunks = 0
				} else if speechSeen {
					silentChunks++
					if silentChunks >= silenceLimit {
						go requestStop()
					}
				}
			}
			select {
			case chunks <- chunk:
			case <-done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *recorder) serveStream(src io.Reader, closeSrc func()) (<-chan []byte, func() error, error) {
	r.recording = true

	chunkBytes := chunkSizeBytes(r.opts.SampleRate)
	chunks := make(chan []byte, 8)
	done := make(chan struct{})
	var stopOnce sync.Once
	stop := func() error {
		stopOnce.Do(func() {
			close(done)
			closeSrc()
			r.mu.Lock()
			r.recording = false
			r.mu.Unlock()
		})
		return nil
	}

	capTimer := time.AfterFunc(r.opts.MaxDuration, func() { _ = stop() })

	go func() {
		defer close(chunks)
		defer capTimer.Stop()
		defer func() { _ = stop() }()
		pumpPCMToChunks(r.opts, src, chunkBytes, chunks, done, func() { _ = stop() })
	}()
	return chunks, stop, nil
}

func readRecordingWithRetry(path string, now func() time.Time) ([]byte, error) {
	deadline := now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && len(data) > 0 {
			return data, nil
		}
		if now().After(deadline) {
			if err != nil {
				return nil, fmt.Errorf("reading recorded audio: %w", err)
			}
			return nil, errors.New("no audio was captured (check Termux:API app and microphone permission)")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func batchCommand(opts RecorderOptions, path string) (commandSpec, error) {
	rate := strconv.Itoa(opts.SampleRate)
	maxSec := strconv.Itoa(maxSeconds(opts.MaxDuration))
	switch opts.Platform {
	case PlatformLinux:
		return commandSpec{
			name: captureTool(opts.Platform),
			args: []string{"-q", "-f", "S16_LE", "-r", rate, "-c", "1", "-t", "wav", "-d", maxSec, path},
		}, nil
	case PlatformDarwin:
		args := []string{"-q", "-d", "-r", rate, "-c", "1", "-b", "16", "-e", "signed-integer", path, "trim", "0", maxSec}
		if opts.SilenceAutoStop {
			args = append(args, "silence", "1", "0.1", "3%", "1", "2.0", "3%")
		}
		return commandSpec{name: captureTool(opts.Platform), args: args}, nil
	case PlatformWindows:
		device := opts.WindowsAudioDevice
		if device == "" {
			detected, err := detectWindowsAudioDevice(opts.runOutput)
			if err != nil {
				return commandSpec{}, err
			}
			device = detected
		}
		return commandSpec{
			name: captureTool(opts.Platform),
			args: []string{"-hide_banner", "-loglevel", "error", "-f", "dshow", "-i", "audio=" + device,
				"-ac", "1", "-ar", rate, "-c:a", "pcm_s16le", "-t", maxSec, "-y", path},
			stopViaStdin: "q",
		}, nil
	}
	return commandSpec{}, fmt.Errorf("no batch capture tool for platform %q", opts.Platform)
}

func streamCommand(opts RecorderOptions) (commandSpec, error) {
	rate := strconv.Itoa(opts.SampleRate)
	switch opts.Platform {
	case PlatformLinux:
		return commandSpec{
			name:       captureTool(opts.Platform),
			args:       []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", rate, "-c", "1", "-"},
			wantStdout: true,
		}, nil
	case PlatformDarwin:
		return commandSpec{
			name:       captureTool(opts.Platform),
			args:       []string{"-q", "-d", "-t", "raw", "-r", rate, "-e", "signed", "-b", "16", "-c", "1", "-"},
			wantStdout: true,
		}, nil
	case PlatformWindows:
		device := opts.WindowsAudioDevice
		if device == "" {
			detected, err := detectWindowsAudioDevice(opts.runOutput)
			if err != nil {
				return commandSpec{}, err
			}
			device = detected
		}
		return commandSpec{
			name: captureTool(opts.Platform),
			args: []string{"-hide_banner", "-loglevel", "error", "-f", "dshow", "-i", "audio=" + device,
				"-ac", "1", "-ar", rate, "-f", "s16le", "-"},
			wantStdout:   true,
			stopViaStdin: "q",
		}, nil
	}
	return commandSpec{}, fmt.Errorf("streaming capture is not supported on platform %q", opts.Platform)
}

func (r *recorder) StartStreaming() (<-chan []byte, func() error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.recording {
		return nil, nil, errAlreadyRecording
	}
	if r.opts.useNativeMic() {
		if stream, err := r.opts.openMic(r.opts.SampleRate); err == nil {
			return r.serveStream(stream, func() { _ = stream.Close() })
		} else if _, lookErr := r.opts.lookPath(captureTool(r.opts.Platform)); lookErr != nil {
			return nil, nil, nativeMicSetupError(err)
		}
	}
	spec, err := streamCommand(r.opts)
	if err != nil {
		return nil, nil, err
	}
	proc, stdout, err := r.opts.starter(spec)
	if err != nil {
		return nil, nil, startError(spec.name, r.opts.Platform, err, nil)
	}
	if stdout == nil {
		_ = proc.Kill()
		return nil, nil, errors.New("capture process has no stdout pipe")
	}
	return r.serveStream(stdout, func() {
		if err := proc.StopGracefully(); err != nil {
			_ = proc.Kill()
		}
		_ = waitWithTimeout(proc, stopGrace)
		_ = stdout.Close()
	})
}

func chunkSizeBytes(sampleRate int) int {
	return sampleRate * 2 / int(time.Second/chunkInterval)
}

func readFullOrEOF(r interface{ Read([]byte) (int, error) }, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func chunkPeak(chunk []byte) int16 {
	var peak int16
	for i := 0; i+1 < len(chunk); i += 2 {
		s := int16(uint16(chunk[i]) | uint16(chunk[i+1])<<8)
		if s == -32768 {
			return 32767
		}
		if s < 0 {
			s = -s
		}
		if s > peak {
			peak = s
		}
	}
	return peak
}

const (
	levelFloorDB = -50.0
	levelCeilDB  = -15.0
)

func ChunkLevel(chunk []byte) float64 {
	var sumSq float64
	n := 0
	for i := 0; i+1 < len(chunk); i += 2 {
		s := int16(uint16(chunk[i]) | uint16(chunk[i+1])<<8)
		f := float64(s) / 32768.0
		sumSq += f * f
		n++
	}
	if n == 0 {
		return 0
	}
	rms := math.Sqrt(sumSq / float64(n))
	if rms <= 0 {
		return 0
	}
	db := 20 * math.Log10(rms)
	level := (db - levelFloorDB) / (levelCeilDB - levelFloorDB)
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}
	return level
}

func maxSeconds(d time.Duration) int {
	sec := int(d / time.Second)
	if sec < 1 {
		sec = 1
	}
	return sec
}

func detectWindowsAudioDevice(runOutput commandOutputRunner) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, _ := runOutput(ctx, "ffmpeg", "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy")
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "(audio)") {
			continue
		}
		start := strings.Index(line, `"`)
		if start < 0 {
			continue
		}
		rest := line[start+1:]
		end := strings.Index(rest, `"`)
		if end <= 0 {
			continue
		}
		return rest[:end], nil
	}
	return "", &SetupError{
		Tool: "ffmpeg",
		Hint: "nenhum dispositivo de captura dshow — defina stt.windowsAudioDevice com o nome do seu microfone (liste com: ffmpeg -list_devices true -f dshow -i dummy)",
	}
}

func startError(tool string, platform Platform, err error, output []byte) error {
	if errors.Is(err, exec.ErrNotFound) {
		return &SetupError{Tool: tool, Hint: installHint(platform)}
	}
	if len(output) > 0 {
		return fmt.Errorf("starting %s: %w (%s)", tool, err, strings.TrimSpace(string(output)))
	}
	return fmt.Errorf("starting %s: %w", tool, err)
}

func installHint(platform Platform) string {
	switch platform {
	case PlatformLinux:
		return "instale o alsa-utils para gravar pelo microfone: sudo apt install alsa-utils (ou sudo dnf install alsa-utils)"
	case PlatformDarwin:
		return "instale o SoX para gravar pelo microfone: brew install sox"
	case PlatformWindows:
		return "instale o FFmpeg para gravar pelo microfone: winget install Gyan.FFmpeg (depois feche e abra o terminal)"
	case PlatformTermux:
		return "instale o Termux:API para gravar pelo microfone: pkg install termux-api (e instale o app Termux:API)"
	}
	return "ditado não é suportado nesta plataforma"
}

func captureTool(platform Platform) string {
	switch platform {
	case PlatformLinux:
		return "arecord"
	case PlatformDarwin:
		return "sox"
	case PlatformWindows:
		return "ffmpeg"
	case PlatformTermux:
		return "termux-microphone-record"
	}
	return ""
}

func CheckCaptureTool(platform Platform, lookPath func(string) (string, error)) error {
	if os.Getenv("QG_STT_CAPTURE") != "program" &&
		(platform == PlatformDarwin || platform == PlatformWindows) {
		return nil
	}
	tool := captureTool(platform)
	if tool == "" {
		return fmt.Errorf("ditado não é suportado nesta plataforma")
	}
	if _, err := lookPath(tool); err != nil {
		return &SetupError{Tool: tool, Hint: installHint(platform)}
	}
	return nil
}
