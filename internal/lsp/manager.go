package lsp

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/workspacetrust"
)

const (
	diagnosticsDebounce = 300 * time.Millisecond
	sessionIdleTimeout  = 10 * time.Minute
)

var (
	sharedMu sync.Mutex
	shared   = map[string]*Manager{}
)

func Shared(root string) *Manager {
	key := normalizeRoot(root)
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if m, ok := shared[key]; ok {
		return m
	}
	m := NewManager(key)
	shared[key] = m
	return m
}

func normalizeRoot(root string) string {
	if norm, err := workspacetrust.NormalizedPath(root); err == nil {
		return norm
	}
	return filepath.Clean(root)
}

type serverStarter func(ctx context.Context, command []string, root string) (lspServer, error)

func defaultStarter(ctx context.Context, command []string, root string) (lspServer, error) {
	return StartServer(ctx, command, root)
}

var ErrWorkspaceUntrusted = errors.New("language servers are disabled until this workspace is trusted (run `qg trust`)")

var isWorkspaceTrusted = workspacetrust.IsTrusted

func trustGatedStarter(next serverStarter) serverStarter {
	return func(ctx context.Context, command []string, root string) (lspServer, error) {
		trusted, err := isWorkspaceTrusted(root)
		if err != nil || !trusted {
			return nil, ErrWorkspaceUntrusted
		}
		return next(ctx, command, root)
	}
}

type Manager struct {
	workspaceRoot string
	debounce      time.Duration
	starter       serverStarter

	mu       sync.Mutex
	sessions map[string]*session
	starting map[string]chan struct{}
}

func NewManager(workspaceRoot string) *Manager {
	return newManagerWithStarter(workspaceRoot, trustGatedStarter(defaultStarter))
}

func newManagerWithStarter(workspaceRoot string, starter serverStarter) *Manager {
	return &Manager{
		workspaceRoot: workspaceRoot,
		debounce:      diagnosticsDebounce,
		starter:       starter,
		sessions:      map[string]*session{},
		starting:      map[string]chan struct{}{},
	}
}

func (m *Manager) Check(ctx context.Context, path, text string) ([]Diagnostic, error) {
	command, ok := ServerFor(path)
	if !ok {
		return nil, nil
	}
	languageID, _ := LanguageID(path)
	abs := m.absPath(path)
	uri := PathToURI(abs)

	sess, err := m.sessionFor(ctx, command)
	if err != nil {
		if isServerUnavailable(err) || errors.Is(err, ErrWorkspaceUntrusted) {
			return nil, nil
		}
		return nil, err
	}
	defer sess.hold(uri)()
	baseline := sess.publishBaseline()
	if err := sess.sync(ctx, abs, languageID, text); err != nil {
		return nil, err
	}
	if !sess.waitForDiagnostics(ctx, uri, m.debounce, baseline) {
		return nil, nil
	}
	return sess.diagnosticsFor(uri), nil
}

func (m *Manager) DiagnosticsFor(path string) []Diagnostic {
	command, ok := ServerFor(path)
	if !ok {
		return nil
	}
	m.mu.Lock()
	sess := m.sessions[command[0]]
	m.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.diagnosticsFor(PathToURI(m.absPath(path)))
}

func (m *Manager) HasErrors(path string) bool {
	return hasErrors(m.DiagnosticsFor(path))
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	sessions := m.sessions
	m.sessions = map[string]*session{}
	m.mu.Unlock()
	var (
		wg     sync.WaitGroup
		errsMu sync.Mutex
		errs   []error
	)
	for _, sess := range sessions {
		wg.Add(1)
		go func(sess *session) {
			defer wg.Done()
			if err := sess.server.Shutdown(ctx); err != nil {
				errsMu.Lock()
				errs = append(errs, err)
				errsMu.Unlock()
			}
		}(sess)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (m *Manager) sessionFor(ctx context.Context, command []string) (*session, error) {
	key := command[0]
	var dead *session
	var wait chan struct{}
	for {
		m.mu.Lock()
		if sess, ok := m.sessions[key]; ok && !sess.client.IsClosed() {
			sess.usedAt = time.Now()
			m.mu.Unlock()
			return sess, nil
		}
		if ch, ok := m.starting[key]; ok {
			m.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if sess, ok := m.sessions[key]; ok {
			dead = sess
			delete(m.sessions, key)
		}
		wait = make(chan struct{})
		m.starting[key] = wait
		m.mu.Unlock()
		break
	}

	if dead != nil {
		_ = dead.server.Shutdown(context.Background())
	}

	server, err := m.starter(ctx, command, m.workspaceRoot)
	var sess *session
	if err == nil {
		sess = newSession(server)
		sess.usedAt = time.Now()
	}

	m.mu.Lock()
	delete(m.starting, key)
	close(wait)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.sessions[key] = sess
	time.AfterFunc(sessionIdleTimeout, func() { m.expireIdle(key, sess) })
	m.mu.Unlock()
	return sess, nil
}

func (m *Manager) expireIdle(key string, sess *session) {
	m.mu.Lock()
	if m.sessions[key] != sess {
		m.mu.Unlock()
		return
	}
	if remaining := sessionIdleTimeout - time.Since(sess.usedAt); remaining > 0 {
		time.AfterFunc(remaining, func() { m.expireIdle(key, sess) })
		m.mu.Unlock()
		return
	}
	delete(m.sessions, key)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = sess.server.Shutdown(ctx)
}

func isServerUnavailable(err error) bool {
	return errors.Is(err, exec.ErrNotFound)
}

// Resolve symlinks so lsp_navigate (which resolves them) and edit checks
// (which may not) address the same file with a single URI.
func (m *Manager) absPath(path string) string {
	var abs string
	if filepath.IsAbs(path) {
		abs = filepath.Clean(path)
	} else {
		abs = filepath.Join(m.workspaceRoot, path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// KnownClean reports whether the server already published an empty
// diagnostics list for a file it has open, so a re-check may stay silent.
func (m *Manager) KnownClean(path string) bool {
	command, ok := ServerFor(path)
	if !ok {
		return false
	}
	m.mu.Lock()
	sess := m.sessions[command[0]]
	m.mu.Unlock()
	if sess == nil || sess.client.IsClosed() {
		return false
	}
	uri := PathToURI(m.absPath(path))
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if !sess.open[uri] {
		return false
	}
	if _, published := sess.lastPublish[uri]; !published {
		return false
	}
	return len(sess.diagnostics[uri]) == 0
}
