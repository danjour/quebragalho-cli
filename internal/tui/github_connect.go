package tui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type githubReport struct {
	gitVersion  string
	gitOK       bool
	isRepo      bool
	ownerRepo   string
	remoteKind  string
	ghVersion   string
	ghOK        bool
	ghLogin     string
	ghLoggedIn  bool
	setupGit    bool
	push        *bool
	pushChecked bool
}

func githubCleanEnv() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(key)
		switch upper {
		case "GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST", "GH_CONFIG_DIR":
			env = append(env, kv)
			continue
		}
		if strings.HasPrefix(upper, "QG_") || strings.HasPrefix(upper, "QUEBRAGALHO_") {
			continue
		}
		if strings.Contains(upper, "TOKEN") || strings.Contains(upper, "SECRET") || strings.Contains(upper, "PASSWORD") || strings.Contains(upper, "API_KEY") || strings.Contains(upper, "APIKEY") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func runGitHubCmdBoth(ctx context.Context, cwd string, path string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	if strings.TrimSpace(cwd) != "" {
		cmd.Dir = cwd
	}
	cmd.Env = githubCleanEnv()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func runGitHubCmd(ctx context.Context, cwd string, path string, args ...string) (string, error) {
	stdout, _, err := runGitHubCmdBoth(ctx, cwd, path, args...)
	if err != nil {
		return "", err
	}
	return stdout, nil
}

func githubCmdOutput(ctx context.Context, cwd string, path string, timeout time.Duration, args ...string) (string, bool) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := runGitHubCmd(cctx, cwd, path, args...)
	return out, err == nil
}

func parseGitHubRemote(raw string) (string, string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	lower := strings.ToLower(raw)
	kind := ""
	rest := ""
	switch {
	case strings.HasPrefix(lower, "https://"):
		kind = "https"
		rest = raw[len("https://"):]
	case strings.HasPrefix(lower, "ssh://"):
		kind = "ssh"
		rest = raw[len("ssh://"):]
	default:
		idx := strings.Index(raw, ":")
		if idx <= 0 {
			return "", "", false
		}
		host := raw[:idx]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		if !strings.EqualFold(host, "github.com") {
			return "", "", false
		}
		kind = "ssh"
		rest = "github.com/" + raw[idx+1:]
	}
	if at := strings.Index(rest, "@"); at >= 0 {
		if slash := strings.Index(rest, "/"); slash < 0 || at < slash {
			rest = rest[at+1:]
		}
	}
	slash := strings.Index(rest, "/")
	if slash < 0 {
		return "", "", false
	}
	host := rest[:slash]
	if colon := strings.Index(host, ":"); colon >= 0 {
		host = host[:colon]
	}
	if !strings.EqualFold(host, "github.com") {
		return "", "", false
	}
	path := strings.TrimSuffix(strings.Trim(rest[slash+1:], "/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return "", "", false
	}
	owner := strings.TrimSpace(parts[0])
	repo := strings.TrimSpace(parts[1])
	if len(repo) > 4 && strings.EqualFold(repo[len(repo)-4:], ".git") {
		repo = repo[:len(repo)-4]
	}
	if !validGitHubSegment(owner) || !validGitHubSegment(repo) {
		return "", "", false
	}
	return owner + "/" + repo, kind, true
}

func validGitHubSegment(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func parseGitHubLogin(status string) string {
	for _, line := range strings.Split(status, "\n") {
		if !strings.Contains(line, "Logged in to github.com") {
			continue
		}
		fields := strings.Fields(line)
		for i, field := range fields {
			if (field == "account" || field == "as") && i+1 < len(fields) {
				login := strings.Trim(fields[i+1], "()")
				if validGitHubLogin(login) {
					return login
				}
			}
		}
	}
	return ""
}

func validGitHubLogin(value string) bool {
	if value == "" || len(value) > 39 {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			continue
		}
		return false
	}
	return !strings.HasPrefix(value, "-") && !strings.HasSuffix(value, "-") && !strings.Contains(value, "--")
}

func checkGitHub(ctx context.Context, cwd string) githubReport {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(cwd) == "" {
		if current, err := os.Getwd(); err == nil {
			cwd = current
		}
	}
	report := githubReport{}
	gitPath, gitErr := exec.LookPath("git")
	if gitErr == nil {
		if out, ok := githubCmdOutput(ctx, cwd, gitPath, 5*time.Second, "--version"); ok {
			first := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
			if strings.HasPrefix(first, "git version ") {
				report.gitOK = true
				report.gitVersion = strings.TrimSpace(strings.TrimPrefix(first, "git version "))
			}
		}
	}
	if report.gitOK {
		if _, ok := githubCmdOutput(ctx, cwd, gitPath, 5*time.Second, "rev-parse", "--is-inside-work-tree"); ok {
			report.isRepo = true
			report.ownerRepo, report.remoteKind = githubRepoRemote(ctx, cwd, gitPath)
		}
	}
	ghPath, ghErr := exec.LookPath("gh")
	if ghErr == nil {
		if out, ok := githubCmdOutput(ctx, cwd, ghPath, 5*time.Second, "--version"); ok {
			first := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
			if strings.HasPrefix(first, "gh version ") {
				report.ghOK = true
				report.ghVersion = strings.TrimSpace(strings.TrimPrefix(first, "gh version "))
			}
		}
	}
	if report.ghOK {
		actx, cancel := context.WithTimeout(ctx, 10*time.Second)
		stdout, stderr, _ := runGitHubCmdBoth(actx, cwd, ghPath, "auth", "status")
		cancel()
		if login := parseGitHubLogin(stdout + "\n" + stderr); validGitHubLogin(login) {
			report.ghLoggedIn = true
			report.ghLogin = login
		}
	}
	if report.gitOK && report.isRepo && report.remoteKind == "https" {
		for _, key := range []string{"credential.https://github.com.helper", "credential.helper"} {
			if out, ok := githubCmdOutput(ctx, cwd, gitPath, 5*time.Second, "config", "--get-all", key); ok && strings.Contains(out, "gh auth git-credential") {
				report.setupGit = true
			}
		}
	}
	if report.ghOK && report.ghLoggedIn && report.ownerRepo != "" {
		report.pushChecked = true
		if out, ok := githubCmdOutput(ctx, cwd, ghPath, 15*time.Second, "api", "repos/"+report.ownerRepo, "--jq", ".permissions.push"); ok {
			v := strings.TrimSpace(out)
			if v == "true" {
				t := true
				report.push = &t
			} else if v == "false" {
				f := false
				report.push = &f
			}
		}
	}
	return report
}

func githubRepoRemote(ctx context.Context, cwd string, gitPath string) (string, string) {
	out, ok := githubCmdOutput(ctx, cwd, gitPath, 5*time.Second, "remote")
	if !ok {
		return "", ""
	}
	names := []string{}
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	ordered := append([]string{}, names...)
	for i, name := range ordered {
		if name == "origin" && i != 0 {
			ordered = append([]string{"origin"}, append(ordered[:i], ordered[i+1:]...)...)
			break
		}
	}
	for _, name := range ordered {
		raw, ok := githubCmdOutput(ctx, cwd, gitPath, 5*time.Second, "remote", "get-url", name)
		if !ok {
			continue
		}
		if ownerRepo, kind, parsed := parseGitHubRemote(raw); parsed {
			return ownerRepo, kind
		}
	}
	return "", ""
}

func githubInstallHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "instale com `brew install gh` (ou baixe em https://cli.github.com)"
	case "windows":
		return "instale com `winget install --id GitHub.cli` (ou baixe em https://cli.github.com)"
	default:
		return "instale com `sudo apt install gh`, `sudo dnf install gh` ou baixe em https://cli.github.com"
	}
}

func githubCheckLine(ok bool) string {
	if ok {
		return "✓ ok — "
	}
	return "✗ falta — "
}

func renderGitHubReport(report githubReport) string {
	lines := []string{"GitHub"}
	if report.gitOK {
		version := report.gitVersion
		if version != "" {
			version = " " + version
		}
		lines = append(lines, githubCheckLine(true)+"git instalado"+version)
	} else {
		lines = append(lines, githubCheckLine(false)+"git não encontrado — instale o Git e abra o qg de novo")
	}
	if !report.gitOK {
		lines = append(lines, githubCheckLine(false)+"repositório e remoto — não deu para conferir sem git")
	} else if !report.isRepo {
		lines = append(lines, githubCheckLine(false)+"esta pasta não é um repositório git — abra o qg dentro do projeto")
	} else if report.ownerRepo == "" {
		lines = append(lines, githubCheckLine(false)+"nenhum remoto do GitHub nesta pasta — conecte um repositório do GitHub")
	} else {
		lines = append(lines, githubCheckLine(true)+"repositório "+report.ownerRepo+" ("+report.remoteKind+")")
	}
	if report.ghOK {
		version := report.ghVersion
		if version != "" {
			version = " " + version
		}
		lines = append(lines, githubCheckLine(true)+"gh instalado"+version)
	} else {
		lines = append(lines, githubCheckLine(false)+"gh não encontrado — "+githubInstallHint())
	}
	if !report.ghOK {
		lines = append(lines, githubCheckLine(false)+"login no gh — não deu para conferir sem o gh")
	} else if report.ghLoggedIn {
		lines = append(lines, githubCheckLine(true)+"gh logado em github.com como "+report.ghLogin)
	} else {
		lines = append(lines, githubCheckLine(false)+"gh sem login em github.com — rode /github login para entrar pelo gh")
	}
	if report.remoteKind == "https" {
		if report.setupGit {
			lines = append(lines, githubCheckLine(true)+"o git usa o gh como credencial (setup-git feito)")
		} else if report.ghOK && report.ghLoggedIn {
			lines = append(lines, githubCheckLine(false)+"o git ainda não usa o gh como credencial — rode /github setup-git")
		} else {
			lines = append(lines, githubCheckLine(false)+"o git ainda não usa o gh como credencial — depois do login, rode /github setup-git")
		}
	} else if report.remoteKind == "ssh" {
		lines = append(lines, githubCheckLine(true)+"remoto ssh usa sua chave — para testar, rode `ssh -T git@github.com` no terminal")
	} else if !report.gitOK || !report.isRepo || report.ownerRepo == "" {
		lines = append(lines, githubCheckLine(false)+"credencial do git — depende do remoto do item acima")
	}
	if report.push != nil && *report.push {
		lines = append(lines, githubCheckLine(true)+"sua conta pode escrever neste repositório")
	} else if report.push != nil {
		lines = append(lines, githubCheckLine(false)+"sua conta só lê neste repositório — peça acesso de escrita ou troque de conta")
	} else if report.pushChecked {
		lines = append(lines, githubCheckLine(false)+"não consegui conferir a permissão de escrita — confira sua conexão e rode /github de novo")
	} else {
		lines = append(lines, githubCheckLine(false)+"permissão de escrita — depende do login e do remoto acima")
	}
	if report.ghOK && !report.ghLoggedIn {
		lines = append(lines, "Para conectar: /github login (o login é feito pelo gh; o qg não guarda token)")
	}
	if report.ghOK && report.ghLoggedIn && report.remoteKind == "https" && !report.setupGit {
		lines = append(lines, "Para conectar: /github setup-git")
	}
	lines = append(lines, "O qg nunca lê nem guarda token do GitHub; quem guarda sua sessão é o gh.")
	return redaction.RedactString(strings.Join(lines, "\n"), redaction.Options{})
}

func (m model) githubCtx() context.Context {
	if m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}

func (m model) githubCheckCmd() (model, tea.Cmd) {
	m.githubCheckSeq++
	seq := m.githubCheckSeq
	ctx := m.githubCtx()
	cwd := m.cwd
	return m, func() tea.Msg {
		return githubCheckMsg{seq: seq, text: renderGitHubReport(checkGitHub(ctx, cwd))}
	}
}

func (m model) dispatchGitHubCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	arg := strings.ToLower(strings.TrimSpace(command.text))
	switch arg {
	case "", "status", "check", "conferir":
		next, cmd := m.githubCheckCmd()
		return next, cmd
	case "login", "entrar", "conectar":
		return m.startGitHubAction("login")
	case "setup-git", "setupgit", "credencial":
		return m.startGitHubAction("setup-git")
	default:
		return m.appendSystemNotice("GitHub\nUso: /github | /github login | /github setup-git"), nil
	}
}

func (m model) startGitHubAction(action string) (tea.Model, tea.Cmd) {
	if m.pending {
		return m.appendSystemNotice("GitHub\nEspere a resposta atual terminar para rodar esta ação."), nil
	}
	m.githubCheckSeq++
	seq := m.githubCheckSeq
	ctx := m.githubCtx()
	cwd := m.cwd
	return m, func() tea.Msg {
		return githubActionCheckMsg{seq: seq, action: action, report: checkGitHub(ctx, cwd)}
	}
}

func (m model) applyGitHubActionCheckMsg(msg githubActionCheckMsg) (tea.Model, tea.Cmd) {
	if msg.seq != 0 && msg.seq != m.githubCheckSeq {
		return m, nil
	}
	report := msg.report
	if m.pending || !report.ghOK {
		return m.appendSystemNotice(renderGitHubReport(report)), nil
	}
	if msg.action == "login" && report.ghLoggedIn {
		return m.appendSystemNotice(renderGitHubReport(report)), nil
	}
	if msg.action == "setup-git" && !(report.ghLoggedIn && report.remoteKind == "https" && !report.setupGit) {
		return m.appendSystemNotice(renderGitHubReport(report)), nil
	}
	action := msg.action
	ghPath, err := exec.LookPath("gh")
	if err != nil {
		return m.appendSystemNotice(renderGitHubReport(report)), nil
	}
	args := []string{"auth", "login"}
	if msg.action == "setup-git" {
		args = []string{"auth", "setup-git"}
	}
	cmd := exec.Command(ghPath, args...)
	cmd.Env = githubCleanEnv()
	if strings.TrimSpace(m.cwd) != "" {
		cmd.Dir = m.cwd
	}
	m.githubCheckSeq++
	seq := m.githubCheckSeq
	return m, tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		return githubActionDoneMsg{seq: seq, action: action, err: execErr}
	})
}

func (m model) applyGitHubCheckMsg(msg githubCheckMsg) (tea.Model, tea.Cmd) {
	if msg.seq != 0 && msg.seq != m.githubCheckSeq {
		return m, nil
	}
	return m.appendSystemNotice(msg.text), nil
}

func (m model) applyGitHubActionDone(msg githubActionDoneMsg) (tea.Model, tea.Cmd) {
	if msg.seq != 0 && msg.seq != m.githubCheckSeq {
		return m, nil
	}
	if msg.err != nil {
		label := "gh auth login"
		if msg.action == "setup-git" {
			label = "gh auth setup-git"
		}
		m = m.appendSystemNotice(fmt.Sprintf("GitHub\n%s não concluído: %s", label, redaction.RedactString(msg.err.Error(), redaction.Options{})))
	}
	next, cmd := m.githubCheckCmd()
	return next, cmd
}
