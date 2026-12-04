package mediajobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/pathjail"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// mediajobs tracks asynchronous video generations for the TUI. The flow:
//
//  1. the generate_video tool (another PR) approves price and balance, creates
//     the gateway job, and registers it here with TrackVideo, then returns at
//     once — the agent turn ends;
//  2. one goroutine per job polls VideoStatus every few seconds and reports
//     through Notify, so the TUI footer shows progress without blocking;
//  3. on completion the tracker downloads the MP4 into qg-media/ and reports
//     the saved path; failures, expiries and cancellations report a
//     Portuguese message instead.
//
// The package never touches the real gateway: it talks only to the Gateway
// interface (the mediagen.Client adapter is wired by whoever constructs the
// tracker). No TUI or agent dependency — events cross to the TUI through
// Notify, which the TUI forwards to program.Send.

// Gateway is the slice of the media client the tracker needs. Status names
// follow the gateway job lifecycle ("queued", "running", "completed",
// "failed", "expired", "cancelled"); progress is 0-100.
//
// Error contract for VideoStatus (implemented by the mediagen.Client
// adapter, owned by the generate_video PR):
//   - a definitive refusal (unknown job id/404, other 4xx) comes wrapped in
//     PermanentError: the tracker stops polling at once instead of waiting
//     out the give-up window;
//   - a gateway expiry reported as an error must surface as status
//     "expired" with a nil error, so the job lands on the expired event
//     (reservation returned) instead of the give-up path;
//   - anything else is transient: the tracker keeps polling until
//     giveUpAfter without a good answer.
type Gateway interface {
	VideoStatus(ctx context.Context, id string) (status string, progress int, err error)
	DownloadVideo(ctx context.Context, id string, w io.Writer) (int64, error)
	CancelVideo(ctx context.Context, id string) error
}

// PermanentError marks a definitive gateway refusal: the job id is unknown
// (404) or the request is invalid (other 4xx). The tracker ends the job at
// once — no give-up window, no DELETE (there is nothing to cancel). The
// mediagen adapter wraps final client errors in it.
type PermanentError struct {
	Err error
}

func (e *PermanentError) Error() string {
	if e == nil || e.Err == nil {
		return "mediajobs: erro definitivo do gateway"
	}
	return e.Err.Error()
}

func (e *PermanentError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// EventKind tells what happened to a job.
type EventKind string

const (
	// EventCreated fires when TrackVideo registers the job.
	EventCreated EventKind = "created"
	// EventProgress fires when the gateway progress changes.
	EventProgress EventKind = "progress"
	// EventCompleted fires after the MP4 is saved; Path is workspace-relative.
	EventCompleted EventKind = "completed"
	// EventFailed fires on gateway failure, expiry, polling collapse, or a
	// download that could not be saved. Message is Portuguese.
	EventFailed EventKind = "failed"
	// EventCancelled fires when Cancel/CancelAll takes the job out; the
	// gateway reservation is returned by the DELETE behind it.
	EventCancelled EventKind = "cancelled"
)

// Event is one tracker report. Path is the workspace-relative MP4 for
// completed jobs; Message carries the Portuguese failure/cancel note.
type Event struct {
	JobID    string
	Kind     EventKind
	Progress int
	Path     string
	AbsPath  string
	Model    string
	Display  string
	CostBRL  string
	Message  string
}

// Snapshot is the read-only view of one active job for the footer and /video.
type Snapshot struct {
	JobID    string
	Model    string
	Display  string
	Progress int
	Status   string
}

type job struct {
	id          string
	model       string
	display     string
	prompt      string
	seconds     int
	resolution  string
	costBRL     string
	status      string
	progress    int
	lastProgEv  int
	lastGood    time.Time
	downloading bool
	done        bool
	cancel      context.CancelFunc
}

// Tracker polls gateway video jobs and saves finished MP4s inside the
// workspace. One goroutine per tracked job; Close stops them all. Methods are
// safe for concurrent use; Notify is invoked synchronously from the polling
// goroutines, so it must return quickly (the TUI forwards to program.Send).
type Tracker struct {
	gateway Gateway
	root    string
	// interval is the status cadence; giveUpAfter bounds transient polling
	// without a good answer before the tracker declares the job lost.
	interval    time.Duration
	giveUpAfter time.Duration

	mu     sync.Mutex
	jobs   map[string]*job
	notify func(Event)
	closed bool
	cancel context.CancelFunc
	ctx    context.Context
}

const (
	// defaultPollInterval is the design's "a cada poucos segundos".
	defaultPollInterval = 5 * time.Second
	// defaultGiveUpAfter bounds transient polling: the job keeps existing
	// on the gateway (and may still be charged), so the tracker refuses to
	// poll it forever, but a flapping gateway must not kill a generation on
	// the first hiccup either.
	defaultGiveUpAfter = 5 * time.Minute
	// saveAttempts caps the qg-media name search, mirroring generate_image.
	saveAttempts = 100
)

// New builds a tracker. The workspace root is opened per save through
// pathjail, never kept open; downloads never overwrite (numeric suffix).
func New(gateway Gateway, workspaceRoot string) *Tracker {
	ctx, cancel := context.WithCancel(context.Background())
	return &Tracker{
		gateway:     gateway,
		root:        strings.TrimSpace(workspaceRoot),
		interval:    defaultPollInterval,
		giveUpAfter: defaultGiveUpAfter,
		jobs:        map[string]*job{},
		ctx:         ctx,
		cancel:      cancel,
	}
}

// SetNotify installs the event sink (the TUI forwards to program.Send).
func (t *Tracker) SetNotify(notify func(Event)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.notify = notify
}

// SetGiveUpAfter bounds transient polling without a good answer (tests
// use milliseconds; production waits minutes). Non-positive keeps current.
func (t *Tracker) SetGiveUpAfter(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if d > 0 {
		t.giveUpAfter = d
	}
}

// Downloading reports whether any job is past completed and mid-save: the
// bytes are already charged, so quitting now loses them. The TUI uses this
// for the quit warning.
func (t *Tracker) Downloading() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, entry := range t.jobs {
		if !entry.done && entry.downloading {
			return true
		}
	}
	return false
}

// SetPollInterval overrides the status cadence (tests use milliseconds).
func (t *Tracker) SetPollInterval(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if d > 0 {
		t.interval = d
	}
}

func (t *Tracker) emit(event Event) {
	t.mu.Lock()
	notify := t.notify
	t.mu.Unlock()
	if notify != nil {
		notify(event)
	}
}

func (t *Tracker) eventFor(entry *job, kind EventKind, message string) Event {
	return Event{
		JobID:    entry.id,
		Kind:     kind,
		Progress: entry.progress,
		Model:    entry.model,
		Display:  entry.display,
		CostBRL:  entry.costBRL,
		Message:  message,
	}
}

// TrackVideo registers a gateway job created by the generate_video tool and
// starts polling it. model is the catalog id, display its name for humans,
// costBRL the approved decimal price. It returns an error for an empty job id
// or a closed tracker; anything else reports through events, never by return.
func (t *Tracker) TrackVideo(jobID, model, display, prompt string, seconds int, resolution, costBRL string) error {
	if strings.TrimSpace(jobID) == "" {
		return errors.New("mediajobs: job id vazio")
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return errors.New("mediajobs: rastreador encerrado")
	}
	if _, dup := t.jobs[jobID]; dup {
		t.mu.Unlock()
		return fmt.Errorf("mediajobs: job %q já acompanhado", jobID)
	}
	ctx, cancel := context.WithCancel(t.ctx)
	entry := &job{
		id:         jobID,
		model:      strings.TrimSpace(model),
		display:    strings.TrimSpace(display),
		prompt:     prompt,
		seconds:    seconds,
		resolution: strings.TrimSpace(resolution),
		costBRL:    strings.TrimSpace(costBRL),
		status:     "queued",
		lastProgEv: -1,
		lastGood:   time.Now(),
		cancel:     cancel,
	}
	t.jobs[jobID] = entry
	t.mu.Unlock()

	t.emit(t.eventFor(entry, EventCreated, ""))
	go t.poll(ctx, jobID)
	return nil
}

// Active snapshots every job that has not reached a terminal state, oldest
// first. The footer and /video read this; no network involved.
func (t *Tracker) Active() []Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Snapshot, 0, len(t.jobs))
	for _, entry := range t.jobs {
		if entry.done {
			continue
		}
		out = append(out, Snapshot{
			JobID:    entry.id,
			Model:    entry.model,
			Display:  entry.display,
			Progress: entry.progress,
			Status:   entry.status,
		})
	}
	return out
}

// Cancel stops one job: DELETEs the gateway reservation, drops it from the
// actives, and reports EventCancelled. Unknown ids are an error; terminal
// jobs are already gone (nil). A job already downloading is REFUSED: the
// MP4 is charged and seconds from landing — cancelling would DELETE paid
// content for nothing.
func (t *Tracker) Cancel(ctx context.Context, id string) error {
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok || entry.done {
		t.mu.Unlock()
		if !ok {
			return fmt.Errorf("mediajobs: job %q desconhecido", id)
		}
		return nil
	}
	if entry.downloading {
		t.mu.Unlock()
		return fmt.Errorf("mediajobs: o vídeo (job %s) já está pronto e sendo baixado; aguarde concluir", id)
	}
	entry.done = true
	cancel := entry.cancel
	t.mu.Unlock()

	cancel()
	err := t.gateway.CancelVideo(ctx, id)
	t.mu.Lock()
	delete(t.jobs, id)
	t.mu.Unlock()
	if err != nil {
		t.emit(t.eventFor(entry, EventFailed, fmt.Sprintf("Não foi possível cancelar o vídeo (job %s): %v.", id, err)))
		return err
	}
	t.emit(t.eventFor(entry, EventCancelled, fmt.Sprintf("Geração do vídeo cancelada (job %s); a reserva foi devolvida.", id)))
	return nil
}

// CancelAll cancels every active job and reports how many it took out.
// Jobs already downloading are skipped (charged bytes landing) and not
// counted. A short caller timeout (the TUI uses 5 s on quit) bounds the
// DELETEs.
func (t *Tracker) CancelAll(ctx context.Context) int {
	t.mu.Lock()
	ids := make([]string, 0, len(t.jobs))
	for id, entry := range t.jobs {
		if !entry.done && !entry.downloading {
			ids = append(ids, id)
		}
	}
	t.mu.Unlock()
	cancelled := 0
	for _, id := range ids {
		if err := t.Cancel(ctx, id); err == nil {
			cancelled++
		}
	}
	return cancelled
}

// Close stops every polling goroutine without touching the gateway.
// In-flight downloads abort on the closed root context.
func (t *Tracker) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	t.cancel()
}

func (t *Tracker) intervalOf() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.interval
}

// poll queries one job until it terminates, is cancelled, or the tracker
// closes. A good answer resets the give-up clock; a definitive gateway
// refusal ends the job at once; transient errors keep polling until
// giveUpAfter without a good answer, then give up with a best-effort DELETE.
func (t *Tracker) poll(ctx context.Context, id string) {
	ticker := time.NewTicker(t.intervalOf())
	defer ticker.Stop()
	if !t.pollOnce(ctx, id) {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.ctx.Done():
			return
		case <-ticker.C:
			if !t.pollOnce(ctx, id) {
				return
			}
		}
	}
}

// pollOnce runs one status round. It reports false when the job needs no
// further polling.
func (t *Tracker) pollOnce(ctx context.Context, id string) bool {
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok || entry.done {
		t.mu.Unlock()
		return false
	}
	t.mu.Unlock()

	status, progress, err := t.gateway.VideoStatus(ctx, id)
	if err != nil {
		return t.noteFailure(ctx, id, err)
	}
	return t.applyStatus(id, status, progress)
}

// noteFailure folds one bad round. A definitive refusal (PermanentError:
// unknown job id, other 4xx) ends the job at once. Anything else is
// transient: it keeps polling until giveUpAfter without a good answer, then
// declares the job lost with a best-effort DELETE — the video may still be
// generated and charged if the cancel does not go through.
func (t *Tracker) noteFailure(ctx context.Context, id string, err error) bool {
	var permanent *PermanentError
	if errors.As(err, &permanent) {
		t.finishWith(id, EventFailed, fmt.Sprintf("O gateway recusou o vídeo (job %s): %v. Nada foi cobrado; a reserva voltou ao saldo.", id, err))
		return false
	}
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok || entry.done {
		t.mu.Unlock()
		return false
	}
	patient := time.Since(entry.lastGood) < t.giveUpAfter
	t.mu.Unlock()
	if patient {
		return true
	}
	cancelErr := t.gateway.CancelVideo(ctx, id)
	t.mu.Lock()
	if current, ok := t.jobs[id]; ok && !current.done {
		current.done = true
		entry = current
	} else {
		t.mu.Unlock()
		return false
	}
	delete(t.jobs, id)
	t.mu.Unlock()
	if cancelErr != nil {
		t.emit(t.eventFor(entry, EventFailed, fmt.Sprintf("Não foi possível acompanhar o vídeo (job %s): sem resposta do gateway. O cancelamento de melhor esforço falhou (%v); o vídeo pode ainda ser gerado e cobrado.", id, cancelErr)))
	} else {
		t.emit(t.eventFor(entry, EventFailed, fmt.Sprintf("Não foi possível acompanhar o vídeo (job %s): sem resposta do gateway. Enviei um cancelamento de melhor esforço; se ele não passou, o vídeo pode ainda ser gerado e cobrado.", id)))
	}
	return false
}

// applyStatus folds one good answer: progress events on change, terminal
// states finish the job.
func (t *Tracker) applyStatus(id, status string, progress int) bool {
	normalized := strings.ToLower(strings.TrimSpace(status))
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok || entry.done {
		t.mu.Unlock()
		return false
	}
	entry.lastGood = time.Now()
	entry.status = normalized
	if clamped := clampProgress(progress); clamped != entry.progress {
		entry.progress = clamped
	}
	changed := entry.progress != entry.lastProgEv
	if changed {
		entry.lastProgEv = entry.progress
	}
	t.mu.Unlock()

	switch normalized {
	case "completed":
		t.finishCompleted(id)
		return false
	case "failed":
		t.finishWith(id, EventFailed, fmt.Sprintf("O gateway não conseguiu gerar o vídeo (job %s). Nada foi cobrado; a reserva voltou ao saldo.", id))
		return false
	case "expired":
		t.finishWith(id, EventFailed, fmt.Sprintf("O vídeo expirou no gateway antes do download (job %s). Nada foi cobrado; a reserva voltou ao saldo.", id))
		return false
	case "cancelled":
		t.finishWith(id, EventCancelled, fmt.Sprintf("Geração do vídeo cancelada (job %s); a reserva foi devolvida.", id))
		return false
	default:
		// Estado intermediário ("processing", …): segue consultando.
	}
	if changed {
		t.mu.Lock()
		snapshot := *entry
		t.mu.Unlock()
		t.emit(t.eventFor(&snapshot, EventProgress, ""))
	}
	return true
}

func clampProgress(progress int) int {
	if progress < 0 {
		return 0
	}
	if progress > 100 {
		return 100
	}
	return progress
}

// finishWith drops a terminal job and emits its event.
func (t *Tracker) finishWith(id string, kind EventKind, message string) {
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok {
		t.mu.Unlock()
		return
	}
	entry.done = true
	delete(t.jobs, id)
	t.mu.Unlock()
	t.emit(t.eventFor(entry, kind, message))
}

// finishCompleted downloads a ready job and saves the MP4. The job is
// marked downloading first: Cancel refuses and CancelAll skips it, so a
// paid video seconds from landing is never DELETEd. A partial file is
// always removed on failure, and the name never overwrites.
func (t *Tracker) finishCompleted(id string) {
	t.mu.Lock()
	entry, ok := t.jobs[id]
	if !ok || entry.done {
		t.mu.Unlock()
		return
	}
	entry.downloading = true
	entry.status = "downloading"
	entry.progress = 100
	t.mu.Unlock()

	file, err := t.downloadIntoTemp(id)
	if err != nil {
		t.finishWith(id, EventFailed, fmt.Sprintf("O vídeo foi gerado e cobrado, mas o download falhou (job %s): %v. Tente de novo mais tarde.", id, err))
		return
	}
	rel, abs, err := t.saveMP4(id, file)
	_ = os.Remove(file)
	if err != nil {
		t.finishWith(id, EventFailed, fmt.Sprintf("O vídeo foi gerado e cobrado, mas não foi salvo (job %s): %v.", id, err))
		return
	}
	t.mu.Lock()
	if current, ok := t.jobs[id]; ok && !current.done {
		current.done = true
		current.progress = 100
		entry = current
	}
	delete(t.jobs, id)
	t.mu.Unlock()
	completed := t.eventFor(entry, EventCompleted, "")
	completed.Path = rel
	completed.AbsPath = abs
	completed.Progress = 100
	t.emit(completed)
}

// downloadIntoTemp streams the MP4 to a private temp file; callers remove it.
func (t *Tracker) downloadIntoTemp(id string) (string, error) {
	if strings.TrimSpace(t.root) == "" {
		return "", errors.New("pasta de trabalho indisponível")
	}
	staging, err := os.CreateTemp("", "qg-video-*.mp4")
	if err != nil {
		return "", fmt.Errorf("não foi possível preparar o download: %v", err)
	}
	path := staging.Name()
	_, downloadErr := t.gateway.DownloadVideo(t.ctx, id, staging)
	closeErr := staging.Close()
	if downloadErr != nil {
		_ = os.Remove(path)
		return "", downloadErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("não foi possível fechar o download: %v", closeErr)
	}
	return path, nil
}

// saveMP4 streams the staged download under qg-media/<data>-<slug>.mp4
// through pathjail: never outside the root, never through a link, never
// overwriting (numeric suffix, like generate_image). The bytes are copied,
// never fully read into memory. It returns the workspace-relative path
// (events, transcript links) and the absolute path (ChangedFiles).
func (t *Tracker) saveMP4(id, staged string) (string, string, error) {
	src, err := os.Open(staged)
	if err != nil {
		return "", "", fmt.Errorf("não foi possível ler o download: %v", err)
	}
	defer func() { _ = src.Close() }()
	if info, err := src.Stat(); err != nil {
		return "", "", fmt.Errorf("não foi possível ler o download: %v", err)
	} else if info.Size() == 0 {
		return "", "", errors.New("o gateway devolveu o vídeo vazio")
	}
	root, err := os.OpenRoot(t.root)
	if err != nil {
		return "", "", fmt.Errorf("não foi possível abrir a pasta de trabalho: %v", err)
	}
	defer func() { _ = root.Close() }()
	stem := time.Now().Format("2006-01-02") + "-" + tools.MediaFileSlug(t.promptOf(id))
	for attempt := 0; attempt < saveAttempts; attempt++ {
		name := stem + ".mp4"
		if attempt > 0 {
			name = stem + "-" + itoa(attempt+1) + ".mp4"
		}
		rel := filepath.Join("qg-media", name)
		file, cleaned, err := pathjail.CreateFileExclusive(root, rel)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return "", "", fmt.Errorf("não foi possível reservar o arquivo: %v", err)
		}
		// A limpeza roda dentro do jail (root.Remove), nunca por caminho
		// absoluto remontado: o arquivo parcial some sem sair da raiz.
		if _, err := io.Copy(file, src); err != nil {
			_ = file.Close()
			_ = root.Remove(cleaned)
			return "", "", fmt.Errorf("falha ao salvar o arquivo: %v", err)
		}
		if err := file.Close(); err != nil {
			_ = root.Remove(cleaned)
			return "", "", fmt.Errorf("falha ao salvar o arquivo: %v", err)
		}
		return cleaned, filepath.Join(t.root, cleaned), nil
	}
	return "", "", errors.New("não há nome livre em qg-media para salvar")
}

func (t *Tracker) promptOf(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if entry, ok := t.jobs[id]; ok {
		return entry.prompt
	}
	return ""
}

func itoa(number int) string {
	return strconv.Itoa(number)
}
