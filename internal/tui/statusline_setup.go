package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type statuslineProposal struct {
	Lines     []config.StatusLineLine `json:"lines"`
	Separator string                  `json:"separator"`
	Command   json.RawMessage         `json:"command,omitempty"`
	Script    string                  `json:"script"`
	TimeoutMs int                     `json:"timeoutMs"`
	RefreshMs int                     `json:"refreshMs"`
	Reset     bool                    `json:"reset,omitempty"`
}

func (p statuslineProposal) validatedConfig(current config.StatusLineConfig) (config.StatusLineConfig, []string) {
	if p.Reset {
		return config.StatusLineConfig{}, nil
	}
	cfg := config.StatusLineConfig{Separator: p.Separator, TimeoutMs: p.TimeoutMs, RefreshMs: p.RefreshMs}
	var warnings []string
	for _, line := range p.Lines {
		kept := config.StatusLineLine{}
		for _, id := range line.Left {
			if statuslineFieldKnown(id) {
				kept.Left = append(kept.Left, id)
			} else if strings.TrimSpace(id) != "" {
				warnings = append(warnings, i18n.T(i18n.KeyTUIStatuslineUnknownFieldIgnored, id))
			}
		}
		for _, id := range line.Right {
			if statuslineFieldKnown(id) {
				kept.Right = append(kept.Right, id)
			} else if strings.TrimSpace(id) != "" {
				warnings = append(warnings, i18n.T(i18n.KeyTUIStatuslineUnknownFieldIgnored, id))
			}
		}
		cfg.Lines = append(cfg.Lines, kept)
	}
	switch {
	case p.Script != "":
	case p.Command == nil:
		cfg.Command = current.Command
		if cfg.TimeoutMs == 0 {
			cfg.TimeoutMs = current.TimeoutMs
		}
		if cfg.RefreshMs == 0 {
			cfg.RefreshMs = current.RefreshMs
		}
	default:
		if trimmed := strings.TrimSpace(string(p.Command)); trimmed == "null" {
			warnings = append(warnings, i18n.T(i18n.KeyTUIStatuslineCommandRemoved))
		} else {
			warnings = append(warnings, i18n.T(i18n.KeyTUIStatuslineLiteralCmdIgnored))
			cfg.Command = current.Command
		}
	}
	adjusted, adjustWarnings := cfg.Adjusted()
	return adjusted, append(warnings, adjustWarnings...)
}

type statuslineSetupState struct {
	runID       int
	startedAt   time.Time
	stagingDir  string
	stagingInfo os.FileInfo
}

type statuslinePendingApply struct {
	proposal     statuslineProposal
	cfg          config.StatusLineConfig
	preview      string
	stagingDir   string
	stagingGuard os.FileInfo
	scriptStaged string
	scriptBody   []byte
	scriptCopy   string
	warnings     []string
	validating   bool
}

type statuslineSetupValidatedMsg struct {
	lines []string
	err   string
}

func statuslineStagingDir(userConfigPath string) (string, error) {
	trimmed := strings.TrimSpace(userConfigPath)
	if trimmed == "" {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingNoConfig))
	}
	return filepath.Join(filepath.Dir(trimmed), "statusline", "staging"), nil
}

func statuslineFinalDir(userConfigPath string) (string, error) {
	staging, err := statuslineStagingDir(userConfigPath)
	if err != nil {
		return "", err
	}
	return filepath.Dir(staging), nil
}

func confinedStagingPath(stagingDir, name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed != filepath.Base(trimmed) {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptNameFileOnly, name))
	}
	if strings.ContainsAny(trimmed, `/\`) || trimmed == "." || trimmed == ".." {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptNameNoSlash, name))
	}
	candidate := filepath.Join(stagingDir, trimmed)
	if !strings.HasSuffix(filepath.Clean(candidate), string(filepath.Separator)+trimmed) {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptNameInvalid, name))
	}
	return candidate, nil
}

func (m model) statuslineSetupPrompt(stagingDir string) string {
	current, _ := json.Marshal(m.statuslineCfg)
	example := string(m.statuslineStdin(maxInt(m.width, 80)))
	var b strings.Builder
	b.WriteString("Você vai montar a statusline do QG (a linha de rodapé do TUI). REGRAS DURAS:\n")
	b.WriteString("1. NUNCA escreva na config viva. Proposta vai em " + filepath.Join(stagingDir, "proposal.json") + " e script SÓ dentro de " + stagingDir + ".\n")
	b.WriteString("2. Campos válidos (stable, inglês): " + strings.Join(statuslineFieldIDs, ", ") + ". Qualquer outro id é ignorado com aviso.\n")
	b.WriteString("3. proposal.json espelha a config: {\"lines\": [{\"left\": [...], \"right\": [...]}], \"separator\": \" | \", \"script\": \"nome.sh\", \"command\": null, \"timeoutMs\": 2000, \"refreshMs\": 5000}. Campos e saída do script dividem o total de 3 linhas: com script ativo, a última linha de campos cede o lugar. Sem script e sem \"command\", a proposta MANTÉM o comando e os tempos atuais; com \"command\": null explícito o comando sai.\n")
	b.WriteString("4. Script: saída até 3 linhas, rápido (< 2s), sem rede, sem segredos. Recebe no stdin o JSON abaixo.")
	b.WriteString(" Escreva na sintaxe do SO de destino — sh (linux/macOS) ou cmd (windows); o QG executa via `sh -c` no linux/macOS e via `cmd /C` no windows.")
	b.WriteString(" SO desta sessão: " + runtime.GOOS + ".\n")
	b.WriteString("5. Não mostre a proposta no chat; o QG valida, renderiza a prévia com dados reais e pergunta ao usuário (Enter aplica, Esc cancela).\n\n")
	b.WriteString("Config atual: " + string(current) + "\n")
	if !m.statuslineCfg.IsCustom() {
		b.WriteString("A config atual não é custom. O layout padrão equivale, em ids, a uma linha com left: mode, effort, voice, background, goal, loop, branch, cwd; right: context, cache. update aparece como aviso quando há atualização; os campos condicionais só aparecem quando existem e cabem na largura.\n")
	} else {
		b.WriteString("A config atual é custom; trate lines/command dela como o layout atual.\n")
	}
	b.WriteString("Para pedidos de adicionar, tirar ou trocar algo, parta do layout atual (ou do layout padrão quando a config não é custom) e mantenha o resto; monte do zero só quando o usuário pedir explicitamente uma statusline nova.\n")
	b.WriteString(`Se o usuário pedir para voltar ao padrão (padrão, original, default, resetar, desfazer tudo), escreva só {"reset": true}.` + "\n")
	b.WriteString("O stdin do comando tem SEMPRE estas chaves (null quando desconhecido): session_id, cwd, model, provider, effort, context{used, window, pct}, cache{hit_pct}, cost_brl, branch, version, width.\n")
	b.WriteString("Exemplo real do stdin (desta sessão): " + example + "\n")
	b.WriteString("Largura do terminal: " + strconv.Itoa(maxInt(m.width, 80)) + ". SO: " + runtime.GOOS + ".\n\n")
	b.WriteString("Pedido do usuário: ")
	return b.String()
}

func (m model) handleStatuslineCommand(arg string) (model, tea.Cmd) {
	switch normalized := strings.ToLower(strings.TrimSpace(arg)); normalized {
	case "", "list", "status":
		return m.appendStatuslineNotice(m.statuslineStatusText()), nil
	case "reset", "padrão", "padrao", "default":
		return m.resetStatusline(), nil
	default:
		if m.exiting {
			return m, nil
		}
		if m.pending || m.compactInFlight {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineFinishCurrentFirst)), nil
		}
		if m.statuslineSetup != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineAlreadyBuilding)), nil
		}
		staging, err := statuslineStagingDir(m.userConfigPath)
		if err != nil {
			return m.appendStatuslineNotice("Statusline\n" + err.Error()), nil
		}
		if err := os.MkdirAll(staging, 0o700); err != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineStagingPrepFailed, err.Error())), nil
		}
		stagingInfo, err := os.Lstat(staging)
		if err != nil || !stagingInfo.IsDir() || stagingInfo.Mode()&os.ModeSymlink != 0 {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineStagingNotDir)), nil
		}
		m.statuslineSetup = &statuslineSetupState{startedAt: m.now(), stagingDir: staging, stagingInfo: stagingInfo}
		prompt := m.statuslineSetupPrompt(staging) + arg
		next, cmd := m.launchSystemPrompt(prompt)
		next.statuslineSetup = &statuslineSetupState{runID: next.activeRunID, startedAt: m.statuslineSetup.startedAt, stagingDir: staging, stagingInfo: stagingInfo}
		return next, cmd
	}
}

func abbreviateStatuslinePath(text string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		text = strings.ReplaceAll(text, home+string(os.PathSeparator), "~"+string(os.PathSeparator))
		if text == home {
			return "~"
		}
	}
	return text
}

func fitMiddleStatusline(line string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(line) <= max {
		return line
	}
	tailLen := max / 3
	if minTail := 20; tailLen < minTail {
		tailLen = minTail
	}
	if tailLen > max-2 {
		tailLen = max - 2
	}
	headLen := max - tailLen - 1
	if headLen < 1 {
		return "…" + tailCells(line, max-1)
	}
	return truncateDisplayWidth(line, headLen) + "…" + tailCells(line, tailLen)
}

func tailCells(s string, max int) string {
	if max <= 0 {
		return ""
	}
	width, cut := 0, len(s)
	for cut > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:cut])
		if size == 0 {
			break
		}
		if width += lipgloss.Width(string(r)); width > max {
			break
		}
		cut -= size
	}
	return s[cut:]
}

func (m model) statuslineStatusText() string {
	cfg := m.statuslineCfg
	var lines []string
	if !cfg.IsCustom() {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslineLayoutDefault))
	} else {
		for i, line := range cfg.Lines {
			lines = append(lines, i18n.T(i18n.KeyTUIStatuslineLineN, i+1,
				strings.Join(line.Left, ", "), strings.Join(line.Right, ", ")))
		}
		if cfg.Separator != "" {
			lines = append(lines, i18n.T(i18n.KeyTUIStatuslineSeparatorLine, cfg.Separator))
		}
	}
	if cfg.Command != nil {
		budget := maxInt(m.width, 80) - len("  comando: ") - 4
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslineCommandLine, fitMiddleStatusline(abbreviateStatuslinePath(cfg.Command.Command), budget)))
		lines = append(lines, fmt.Sprintf("timeout: %dms · refresh: %dms",
			cfg.EffectiveTimeoutMs(), cfg.EffectiveRefreshMs()))
	}
	for _, unknown := range unknownStatusLineFields(cfg) {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslineUnknownField, unknown))
	}
	return renderCommandOutput(commandOutput{
		Title:  "Statusline",
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T(i18n.KeyTUISessionState),
			Lines: lines,
		}},
		Hints: []string{
			i18n.T(i18n.KeyTUIStatuslineHintNew),
			i18n.T(i18n.KeyTUIStatuslineHintReset),
			i18n.T(i18n.KeyTUIStatuslineHintFields, strings.Join(statuslineFieldIDs, ", ")),
		},
	})
}

func (m model) resetStatusline() model {
	if m.statuslineSetup != nil {
		discardStatuslineStaging(m.statuslineSetup.stagingDir, m.statuslineSetup.stagingInfo, "", "")
		m.statuslineSetup = nil
	}
	if m.statuslinePending != nil {
		discardStatuslineStaging(m.statuslinePending.stagingDir, m.statuslinePending.stagingGuard, m.statuslinePending.scriptStaged, m.statuslinePending.scriptCopy)
		m.statuslinePending = nil
	}
	if strings.TrimSpace(m.userConfigPath) != "" {
		if _, err := config.SetStatusLine(m.userConfigPath, config.StatusLineConfig{}); err != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineClearConfigFailed, err.Error()))
		}
	}
	m.statuslineCfg = config.StatusLineConfig{}
	m.statuslineCmdOutput = ""
	m.statuslineCmdErr = ""
	_, _ = m.statusTransition(StatusEvReconfig, statusArgs{})
	return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineResetDone))
}

func (m model) appendStatuslineNotice(text string) model {
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: text})
	return m
}

func (m model) maybeFinalizeStatuslineSetup(msg tea.Msg) (model, tea.Cmd) {
	if m.statuslineSetup == nil {
		return m, nil
	}
	response, ok := msg.(agentResponseMsg)
	if !ok || response.runID != m.statuslineSetup.runID {
		return m, nil
	}
	setup := m.statuslineSetup
	m.statuslineSetup = nil
	root, err := openVerifiedStagingRoot(setup.stagingDir, setup.stagingInfo)
	if err != nil {
		return m.appendStatuslineNotice("Statusline\n" + err.Error()), nil
	}
	defer root.Close()
	proposal, err := readStatuslineProposal(root, setup.startedAt)
	if err != nil {
		discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
		return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineNoProposal, err.Error())), nil
	}
	cfg, warnings := proposal.validatedConfig(m.statuslineCfg)
	if proposal.Script != "" && !proposal.Reset {
		scriptPath, err := confinedStagingPath(setup.stagingDir, proposal.Script)
		if err != nil {
			discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptRejected, err.Error())), nil
		}
		scriptFile, info, err := openRootFileChecked(root, filepath.Base(scriptPath))
		if err != nil {
			discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptRejected, err.Error())), nil
		}
		body, err := io.ReadAll(scriptFile)
		scriptFile.Close()
		if err != nil {
			discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptUnreadable)), nil
		}
		if info.ModTime().Before(setup.startedAt) {
			discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptNotInStaging)), nil
		}
		copyPath, err := writeStatuslineDryRunCopy(m.userConfigPath, body)
		if err != nil {
			discardStatuslineStaging(setup.stagingDir, setup.stagingInfo, "", "")
			return m.appendStatuslineNotice("Statusline\n" + err.Error()), nil
		}
		timeout := time.Duration(maxInt(cfg.EffectiveTimeoutMs(), 1)) * time.Millisecond
		stdin := string(m.statuslineStdin(maxInt(m.width, 80)))
		env := statuslineChildEnv(maxInt(m.width, 80), m.height)
		pending := &statuslinePendingApply{proposal: proposal, cfg: cfg, stagingDir: setup.stagingDir, stagingGuard: setup.stagingInfo, scriptStaged: scriptPath, scriptBody: body, scriptCopy: copyPath, warnings: warnings, validating: true}
		m.statuslinePending = pending
		return m, func() tea.Msg {
			valid := execStatuslineRun(context.Background(), statuslineInvokeScript(copyPath), stdin, env, timeout)
			if valid.errNote != "" {
				return statuslineSetupValidatedMsg{err: valid.errNote}
			}
			if len(valid.lines) == 0 {
				return statuslineSetupValidatedMsg{err: i18n.T(i18n.KeyTUIStatuslineScriptNoOutput)}
			}
			return statuslineSetupValidatedMsg{lines: valid.lines}
		}
	}
	pending := &statuslinePendingApply{proposal: proposal, cfg: cfg, stagingDir: setup.stagingDir, stagingGuard: setup.stagingInfo, warnings: warnings}
	pending.preview = m.previewStatuslineProposal(pending, nil)
	m.statuslinePending = pending
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: pending.preview})
	return m, nil
}

func readStatuslineProposal(root *os.Root, since time.Time) (statuslineProposal, error) {
	file, _, err := openRootFileChecked(root, "proposal.json")
	if err != nil {
		if os.IsNotExist(err) {
			return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineNoProposalFile))
		}
		return statuslineProposal{}, err
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineProposalUnreadable, err))
	}
	var proposal statuslineProposal
	if err := json.Unmarshal(raw, &proposal); err != nil {
		return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineProposalInvalid, err))
	}
	info, err := file.Stat()
	if err != nil {
		return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineProposalUnreadable, err))
	}
	if info.ModTime().Before(since) {
		return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineProposalStale))
	}
	cfg, _ := proposal.validatedConfig(config.StatusLineConfig{})
	if !proposal.Reset && !cfg.IsCustom() && strings.TrimSpace(proposal.Script) == "" {
		return statuslineProposal{}, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineProposalEmpty))
	}
	return proposal, nil
}

func openRootFileChecked(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	if info, err := root.Lstat(name); err != nil {
		return nil, nil, err
	} else if info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, statuslineRefusalError(name, true)
	} else if !info.Mode().IsRegular() {
		return nil, nil, statuslineRefusalError(name, false)
	}
	file, err := root.Open(name)
	if err != nil {
		if isSymlinkRefusal(err) {
			return nil, nil, statuslineRefusalError(name, true)
		}
		return nil, nil, err
	}
	if info, err := file.Stat(); err != nil {
		file.Close()
		return nil, nil, err
	} else if !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, statuslineRefusalError(name, false)
	} else {
		return file, info, nil
	}
}

func installStatuslineScript(path string, body []byte) error {
	out, err := openStatuslineFileNoFollow(path, true)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := out.Write(body); err != nil {
		return err
	}
	return out.Chmod(0o700)
}

func statuslineRefusalError(name string, symlink bool) error {
	if symlink {
		return fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineSymlinkRefused, filepath.Base(name)))
	}
	return fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineNotRegularFile, filepath.Base(name)))
}

func openVerifiedStagingRoot(stagingDir string, guard os.FileInfo) (*os.Root, error) {
	if info, err := os.Lstat(stagingDir); err != nil {
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingUnreadable, err))
	} else if info.Mode()&os.ModeSymlink != 0 {
		os.Remove(stagingDir)
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingSwappedLink))
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingNotDirErr))
	}
	root, err := os.OpenRoot(stagingDir)
	if err != nil {
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingUnreadable, err))
	}
	dot, err := root.Stat(".")
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingUnreadable, err))
	}
	if guard != nil && !os.SameFile(guard, dot) {
		root.Close()
		return nil, fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineStagingSwappedMid))
	}
	return root, nil
}

func removeRootStagingFile(root *os.Root, name string) {
	if strings.ContainsAny(name, `/\`) || name == "" || name == "." || name == ".." {
		return
	}
	if info, err := root.Lstat(name); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return
	}
	root.Remove(name)
}

func discardStatuslineStaging(stagingDir string, guard os.FileInfo, scriptStaged, scriptCopy string) {
	removeStatuslineDryRunCopy(scriptCopy)
	root, err := openVerifiedStagingRoot(stagingDir, guard)
	if err != nil {
		return
	}
	defer root.Close()
	removeRootStagingFile(root, "proposal.json")
	if scriptStaged != "" {
		if clean, err := confinedStagingPath(stagingDir, filepath.Base(scriptStaged)); err == nil && clean == scriptStaged {
			removeRootStagingFile(root, filepath.Base(scriptStaged))
		}
	}
}

const statuslineDryRunDirName = ".dryrun"

func removeStatuslineDryRunCopy(scriptCopy string) {
	if scriptCopy == "" || filepath.Base(filepath.Dir(scriptCopy)) != statuslineDryRunDirName ||
		!strings.HasPrefix(filepath.Base(scriptCopy), "dryrun-") {
		return
	}
	if info, err := os.Lstat(scriptCopy); err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		os.Remove(scriptCopy)
	}
	os.Remove(filepath.Dir(scriptCopy))
}

func writeStatuslineDryRunCopy(userConfigPath string, body []byte) (string, error) {
	finalDir, err := statuslineFinalDir(userConfigPath)
	if err != nil {
		return "", err
	}
	dryDir := filepath.Join(finalDir, statuslineDryRunDirName)
	if info, err := os.Lstat(dryDir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			os.Remove(dryDir)
		} else if !info.IsDir() {
			return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineDryRunDirInvalid))
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptsDirFailed, err))
	}
	if err := os.MkdirAll(dryDir, 0o700); err != nil {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptsDirFailed, err))
	}
	info, err := os.Lstat(dryDir)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineDryRunDirInvalid))
	}
	root, err := os.OpenRoot(dryDir)
	if err != nil {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptsDirFailed, err))
	}
	defer root.Close()
	if dot, err := root.Stat("."); err != nil || !os.SameFile(info, dot) {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineDryRunDirSwapped))
	}
	if dir, err := root.Open("."); err == nil {
		if entries, err := dir.ReadDir(-1); err == nil {
			for _, entry := range entries {
				name := entry.Name()
				if !strings.HasPrefix(name, "dryrun-") {
					continue
				}
				if fi, err := root.Lstat(name); err == nil && fi.Mode().IsRegular() && fi.Mode()&os.ModeSymlink == 0 {
					root.Remove(name)
				}
			}
		}
		dir.Close()
	}
	var copyFile *os.File
	var copyName string
	for i := 0; i < 10; i++ {
		copyName = fmt.Sprintf("dryrun-%d-%d.sh", os.Getpid(), time.Now().UnixNano()+int64(i))
		if f, err := root.OpenFile(copyName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
			copyFile = f
			break
		}
	}
	if copyFile == nil {
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptPrepReserved))
	}
	copyPath := filepath.Join(dryDir, copyName)
	if _, err := copyFile.Write(body); err != nil {
		copyFile.Close()
		root.Remove(copyName)
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptPrepFailed, err))
	}
	if err := copyFile.Chmod(0o700); err != nil {
		copyFile.Close()
		root.Remove(copyName)
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptPrepFailed, err))
	}
	if err := copyFile.Close(); err != nil {
		root.Remove(copyName)
		return "", fmt.Errorf("%s", i18n.T(i18n.KeyTUIStatuslineScriptPrepFailed, err))
	}
	return copyPath, nil
}

func statuslineInvokeScript(path string) string {
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(path, `"`, `""`) + `"`
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func (m model) applyStatuslineSetupValidated(msg statuslineSetupValidatedMsg) model {
	pending := m.statuslinePending
	if pending == nil || !pending.validating {
		return m
	}
	pending.validating = false
	if msg.err != "" {
		discardStatuslineStaging(pending.stagingDir, pending.stagingGuard, pending.scriptStaged, pending.scriptCopy)
		m.statuslinePending = nil
		return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptRejected, msg.err))
	}
	pending.cfg.Command = &config.StatusLineCommand{Command: statuslineInvokeScript(pending.scriptStaged)}
	pending.preview = m.previewStatuslineProposal(pending, msg.lines)
	m.transcript = reduceTranscript(m.transcript, transcriptAction{kind: actionAppendSystem, text: pending.preview})
	return m
}

func (m model) previewStatuslineProposal(pending *statuslinePendingApply, scriptLines []string) string {
	render := m
	render.statuslineCfg = pending.cfg
	render.statuslineCmdOutput = ""
	render.statuslineCmdErr = ""
	if len(scriptLines) > 0 {
		render.statuslineCmdOutput = strings.Join(scriptLines, "\n")
	} else if pending.cfg.Command != nil {
		render.statuslineCmdOutput = m.statuslineCmdOutput
		render.statuslineCmdErr = m.statuslineCmdErr
	}
	width := maxInt(m.width, 80)
	var lines []string
	lines = append(lines, i18n.T(i18n.KeyTUIStatuslinePreviewTitle))
	lines = append(lines, render.statusLine(width))
	lines = append(lines, "")
	if pending.proposal.Reset {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslinePreviewReset))
	}
	if pending.cfg.Command == nil && m.statuslineCfg.Command != nil {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslinePreviewCmdRemoved))
	}
	if len(scriptLines) == 0 && pending.cfg.Command != nil &&
		strings.TrimSpace(m.statuslineCmdOutput) == "" && strings.TrimSpace(m.statuslineCmdErr) == "" &&
		len(pending.cfg.Lines) >= maxStatusLineRenderLines {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslinePreviewFieldWarning))
	}
	for _, warning := range pending.warnings {
		lines = append(lines, i18n.T(i18n.KeyTUIStatuslineWarningPrefix, warning))
	}
	return renderCommandOutput(commandOutput{
		Title:  "Statusline",
		Status: commandStatusOK,
		Sections: []commandSection{{
			Title: i18n.T(i18n.KeyTUIStatuslineProposalSection),
			Lines: lines,
		}},
		Hints: []string{i18n.T(i18n.KeyTUIStatuslinePreviewHint)},
	})
}

func (m model) handleStatuslinePendingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	pending := m.statuslinePending
	if pending == nil {
		return m, nil
	}
	switch {
	case keyIs(msg, tea.KeyEnter):
		if pending.validating {
			return m.showTransientNoticeInline(i18n.T(i18n.KeyTUIStatuslineValidating), transientNoticeInfo), nil
		}
		return m.applyStatuslinePending()
	case keyIs(msg, tea.KeyEsc) || keyCtrl(msg, 'c'):
		discardStatuslineStaging(pending.stagingDir, pending.stagingGuard, pending.scriptStaged, pending.scriptCopy)
		m.statuslinePending = nil
		if keyCtrl(msg, 'c') {
			m = m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineDiscarded))
			return m.handleCtrlC()
		}
		return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineDiscarded)), nil
	default:
		return m, nil
	}
}

func (m model) applyStatuslinePending() (model, tea.Cmd) {
	pending := m.statuslinePending
	if pending == nil {
		return m, nil
	}
	if pending.proposal.Reset {
		return m.resetStatusline(), nil
	}
	cfg := pending.cfg
	if pending.scriptStaged != "" {
		if len(pending.scriptBody) == 0 {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptNoBytes)), nil
		}
		finalDir, err := statuslineFinalDir(m.userConfigPath)
		if err != nil {
			return m.appendStatuslineNotice("Statusline\n" + err.Error()), nil
		}
		if err := os.MkdirAll(finalDir, 0o700); err != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineScriptsDirNotice, err.Error())), nil
		}
		finalPath := filepath.Join(finalDir, filepath.Base(pending.scriptStaged))
		if info, err := os.Lstat(finalPath); err == nil && !info.Mode().IsRegular() {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineInstallNotRegular)), nil
		}
		if err := installStatuslineScript(finalPath, pending.scriptBody); err != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineInstallFailed, err.Error())), nil
		}
		cfg.Command = &config.StatusLineCommand{Command: statuslineInvokeScript(finalPath)}
	}
	if strings.TrimSpace(m.userConfigPath) != "" {
		if _, err := config.SetStatusLine(m.userConfigPath, cfg); err != nil {
			return m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineSaveFailed, err.Error())), nil
		}
	}
	discardStatuslineStaging(pending.stagingDir, pending.stagingGuard, pending.scriptStaged, pending.scriptCopy)
	m.statuslinePending = nil
	m.statuslineCfg = cfg
	m.statuslineCmdOutput = ""
	m.statuslineCmdErr = ""
	_, _ = m.statusTransition(StatusEvReconfig, statusArgs{})
	m = m.appendStatuslineNotice(i18n.T(i18n.KeyTUIStatuslineUpdated))
	if m.statuslineCommandActive() {
		return m, statuslineInitCmd(m.statuslineTickGen)
	}
	return m, nil
}
