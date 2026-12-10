package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func redirectStatuslineDefaultTestEnv(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "APPDATA", "LOCALAPPDATA"} {
		dir := filepath.Join(root, key)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(key, dir)
	}
}

func writeStatuslineDefaultTestConfig(t *testing.T, path string) {
	t.Helper()
	seed := `{"activeProvider": "p", "providers": [{"name": "p", "provider_kind": "openai-compatible", "model": "m", "baseURL": "https://a.example.com/v1"}]}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func statuslineResetProposalFixture(t *testing.T) (model, string) {
	t.Helper()
	redirectStatuslineDefaultTestEnv(t)
	dir := t.TempDir()
	userPath := filepath.Join(dir, "config.json")
	writeStatuslineDefaultTestConfig(t, userPath)
	custom := config.StatusLineConfig{Lines: []config.StatusLineLine{{Left: []string{"model"}, Right: []string{"time"}}}}
	if _, err := config.SetStatusLine(userPath, custom); err != nil {
		t.Fatalf("seed statusline: %v", err)
	}
	staging := filepath.Join(dir, "staging")
	if err := os.MkdirAll(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "proposal.json"), []byte(`{"reset": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := limeTestModel()
	m.width = 100
	m.cwd = filepath.Join(dir, "work")
	m.gitBranch = "main"
	m.userConfigPath = userPath
	m.statuslineCfg = custom
	m.statuslineSetup = &statuslineSetupState{runID: 11, startedAt: time.Now().Add(-time.Minute), stagingDir: staging}
	return m, userPath
}

func TestStatuslineSetupPromptDescribesDefaultLayout(t *testing.T) {
	redirectStatuslineDefaultTestEnv(t)
	m := batchThreeLiveModel(t)
	m.statuslineCfg = config.StatusLineConfig{}
	prompt := m.statuslineSetupPrompt(filepath.Join(t.TempDir(), "staging"))
	for _, want := range []string{
		"layout padrão",
		"left: mode, effort, voice, background, goal, loop, branch, cwd",
		"right: context, cache",
		"update aparece como aviso",
		"mantenha o resto",
		`{"reset": true}`,
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("setup prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestStatuslineResetProposalPreviewAndApply(t *testing.T) {
	m, userPath := statuslineResetProposalFixture(t)
	updated, cmd := m.maybeFinalizeStatuslineSetup(agentResponseMsg{runID: 11})
	if cmd != nil {
		t.Fatal("reset proposal must preview synchronously")
	}
	nm := updated
	if nm.statuslinePending == nil {
		t.Fatal("reset proposal produced no preview")
	}
	if nm.statuslinePending.cfg.IsCustom() {
		t.Fatalf("reset proposal cfg is custom: %+v", nm.statuslinePending.cfg)
	}
	preview := plainRender(t, nm.statuslinePending.preview)
	for _, want := range []string{"automático", "main", "ação: voltar ao layout padrão"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("preview missing %q in the default layout with real data:\n%s", want, preview)
		}
	}
	if strings.Contains(preview, "test-model") {
		t.Fatalf("preview still renders the custom layout:\n%s", preview)
	}
	applied, _ := nm.Update(testKey(tea.KeyEnter))
	am := applied.(model)
	if am.statuslinePending != nil {
		t.Fatal("pending not cleared after Enter")
	}
	if am.statuslineCfg.IsCustom() {
		t.Fatalf("in-memory config not cleared: %+v", am.statuslineCfg)
	}
	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: userPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.StatusLine.IsCustom() {
		t.Fatalf("file config not cleared: %+v", resolved.StatusLine)
	}
	last := am.transcript[len(am.transcript)-1].text
	if !strings.Contains(last, "voltou ao padrão") {
		t.Fatalf("apply notice = %q, want the reset confirmation", last)
	}
}

func TestStatuslineResetProposalCancelKeepsCustomConfig(t *testing.T) {
	m, userPath := statuslineResetProposalFixture(t)
	updated, cmd := m.maybeFinalizeStatuslineSetup(agentResponseMsg{runID: 11})
	if cmd != nil {
		t.Fatal("reset proposal must preview synchronously")
	}
	nm := updated
	if nm.statuslinePending == nil {
		t.Fatal("reset proposal produced no preview")
	}
	cancelled, _ := nm.Update(testKey(tea.KeyEsc))
	cm := cancelled.(model)
	if cm.statuslinePending != nil {
		t.Fatal("pending not cleared after Esc")
	}
	if !cm.statuslineCfg.IsCustom() {
		t.Fatal("Esc cleared the in-memory config")
	}
	resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: userPath, Env: map[string]string{}})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !resolved.StatusLine.IsCustom() {
		t.Fatal("Esc cleared the file config")
	}
}

func TestStatuslineResetAliasesStayLocal(t *testing.T) {
	for _, arg := range []string{"reset", "padrão", "padrao", "default"} {
		t.Run(arg, func(t *testing.T) {
			redirectStatuslineDefaultTestEnv(t)
			dir := t.TempDir()
			userPath := filepath.Join(dir, "config.json")
			writeStatuslineDefaultTestConfig(t, userPath)
			if _, err := config.SetStatusLine(userPath, config.StatusLineConfig{Lines: []config.StatusLineLine{{Left: []string{"mode"}}}}); err != nil {
				t.Fatalf("seed statusline: %v", err)
			}
			m := limeTestModel()
			m.userConfigPath = userPath
			m.statuslineCfg = config.StatusLineConfig{Lines: []config.StatusLineLine{{Left: []string{"mode"}}}}
			updated, cmd := m.dispatchCommand(parseCommand("/statusline " + arg))
			if cmd != nil {
				t.Fatalf("/statusline %s launched the model instead of resetting locally", arg)
			}
			nm := updated.(model)
			if nm.statuslineSetup != nil {
				t.Fatalf("/statusline %s armed a model setup instead of resetting locally", arg)
			}
			if nm.statuslineCfg.IsCustom() {
				t.Fatalf("in-memory config not cleared: %+v", nm.statuslineCfg)
			}
			resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: userPath, Env: map[string]string{}})
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if resolved.StatusLine.IsCustom() {
				t.Fatalf("file config not cleared: %+v", resolved.StatusLine)
			}
		})
	}
}

func TestStatuslineApplyMessageExplainsHowToRestoreDefault(t *testing.T) {
	redirectStatuslineDefaultTestEnv(t)
	dir := t.TempDir()
	userPath := filepath.Join(dir, "config.json")
	writeStatuslineDefaultTestConfig(t, userPath)
	m := limeTestModel()
	m.userConfigPath = userPath
	proposal := statuslineProposal{Lines: []config.StatusLineLine{{Left: []string{"mode"}}}}
	cfg, _ := proposal.validatedConfig(config.StatusLineConfig{})
	m.statuslinePending = &statuslinePendingApply{proposal: proposal, cfg: cfg, preview: "preview", stagingDir: dir}
	applied, _ := m.Update(testKey(tea.KeyEnter))
	am := applied.(model)
	last := am.transcript[len(am.transcript)-1].text
	for _, want := range []string{"/statusline reset", "voltar ao padrão"} {
		if !strings.Contains(last, want) {
			t.Fatalf("apply notice missing %q: %q", want, last)
		}
	}
}
