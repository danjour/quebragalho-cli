package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestCloudKeyPromptOpensWhenNoKey(t *testing.T) {
	m := model{}
	m.dictation.keyAvailable = func(string) bool { return false }
	m.dictation.saveKey = func(string, string) error { return nil }

	next, text := m.handleSTTModelSelection("groq:whisper-large-v3-turbo")
	if next.sttKeyPrompt == nil {
		t.Fatal("selecting a keyless cloud provider should open the API-key prompt")
	}
	if next.sttKeyPrompt.provider != "groq" || next.sttKeyPrompt.label != "Groq" {
		t.Errorf("prompt = %+v", next.sttKeyPrompt)
	}
	if text != "" {
		t.Errorf("no notice should be appended when the prompt opens, got %q", text)
	}
}

func TestCloudKeyPromptCancelKeepsPreviousProvider(t *testing.T) {
	m := model{}
	m.dictation.cfg = config.STTConfig{Provider: config.STTProviderGroq, Model: "whisper-large-v3-turbo"}
	m.dictation.keyAvailable = func(string) bool { return false }
	m.dictation.saveKey = func(string, string) error { return nil }

	next, _ := m.handleSTTModelSelection("openai:whisper-1")
	if next.sttKeyPrompt == nil {
		t.Fatal("selecting a keyless cloud provider should open the key prompt")
	}
	if next.dictation.cfg.Provider != config.STTProviderGroq || next.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Fatalf("active provider/model changed before commit: %q/%q",
			next.dictation.cfg.Provider, next.dictation.cfg.Model)
	}

	esc, _ := next.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	got := esc.(model)
	if got.sttKeyPrompt != nil {
		t.Error("Esc should close the prompt")
	}
	if got.dictation.cfg.Provider != config.STTProviderGroq || got.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Errorf("after cancel, provider/model = %q/%q; want the working Groq selection preserved",
			got.dictation.cfg.Provider, got.dictation.cfg.Model)
	}
}

func TestCloudKeyPromptOptionalWhenAuthenticated(t *testing.T) {
	dir := t.TempDir()
	m := model{userConfigPath: dir + "/config.json"}
	m.dictation.keyAvailable = func(string) bool { return true }
	m.dictation.saveKey = func(string, string) error { return nil }

	next, _ := m.handleSTTModelSelection("groq:whisper-large-v3-turbo")
	if next.sttKeyPrompt == nil || !next.sttKeyPrompt.optional {
		t.Fatalf("expected an optional key prompt, got %+v", next.sttKeyPrompt)
	}

	esc, _ := next.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	got := esc.(model)
	if got.sttKeyPrompt != nil {
		t.Error("Esc should close the optional prompt")
	}
	if got.dictation.cfg.Provider != config.STTProviderGroq || got.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Errorf("model not applied on keep: %q/%q", got.dictation.cfg.Provider, got.dictation.cfg.Model)
	}
	if !strings.Contains(got.transientNotice.text, "Chave de API de Groq mantida") {
		t.Error("expected a kept-key notice")
	}
}

func TestCloudKeyPromptOptionalReplaceSavesNewKey(t *testing.T) {
	dir := t.TempDir()
	var savedKey string
	m := model{userConfigPath: dir + "/config.json"}
	m.dictation.keyAvailable = func(string) bool { return true }
	m.dictation.saveKey = func(_, k string) error { savedKey = k; return nil }

	next, _ := m.handleSTTModelSelection("groq:whisper-large-v3-turbo")
	m2 := next
	for _, r := range []string{"g", "s", "k", "-", "n", "e", "w"} {
		u, _ := m2.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Text: r}))
		m2 = u.(model)
	}
	done, _ := m2.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	got := done.(model)
	if savedKey != "gsk-new" {
		t.Errorf("replacement key = %q, want gsk-new", savedKey)
	}
	if got.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Errorf("model not applied after replace: %q", got.dictation.cfg.Model)
	}
	if !strings.Contains(got.transientNotice.text, "Chave de API de Groq salva") {
		t.Error("expected a saved-key notice")
	}
}

func TestCloudKeySavedAndModelApplied(t *testing.T) {
	dir := t.TempDir()
	var savedProvider, savedKey string
	m := model{userConfigPath: dir + "/config.json"}
	m.dictation.saveKey = func(p, k string) error { savedProvider, savedKey = p, k; return nil }
	m.sttKeyPrompt = &sttKeyPromptState{provider: "groq", label: "Groq", modelValue: "groq:whisper-large-v3-turbo", input: "gsk-secret"}

	next, _ := m.submitSTTKey()
	got := next.(model)
	if savedProvider != "groq" || savedKey != "gsk-secret" {
		t.Errorf("saved key = %q/%q", savedProvider, savedKey)
	}
	if got.sttKeyPrompt != nil {
		t.Error("prompt should close after submit")
	}
	if got.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Errorf("model not applied: %q", got.dictation.cfg.Model)
	}
	if !strings.Contains(got.transientNotice.text, "Chave de API de Groq salva") {
		t.Error("expected a saved-key notice")
	}
}

func TestCloudKeyPromptTypingBackspaceAndCancel(t *testing.T) {
	m := model{sttKeyPrompt: &sttKeyPromptState{provider: "groq", label: "Groq"}}
	for _, r := range []string{"a", "b", "c"} {
		next, _ := m.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Text: r}))
		m = next.(model)
	}
	if m.sttKeyPrompt.input != "abc" {
		t.Fatalf("input = %q, want abc", m.sttKeyPrompt.input)
	}
	back, _ := m.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Code: tea.KeyBackspace}))
	m = back.(model)
	if m.sttKeyPrompt.input != "ab" {
		t.Errorf("after backspace: %q", m.sttKeyPrompt.input)
	}
	esc, _ := m.handleSTTKeyPromptKey(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	if esc.(model).sttKeyPrompt != nil {
		t.Error("Esc should cancel the prompt")
	}
}

func pasteKeyModel(saved map[string]string, existing bool) model {
	m := newModel(context.Background(), Options{})
	m.dictation.cfg = config.STTConfig{Provider: config.STTProviderGroq, Model: "whisper-large-v3-turbo"}
	m.dictation.saveKey = func(p, k string) error { saved[p] = k; return nil }
	m.dictation.keyAvailable = func(string) bool { return existing }
	return m
}

func pasteInto(m model, content string) model {
	next, _ := m.Update(tea.PasteMsg{Content: content})
	return next.(model)
}

func TestPastedProviderKeySkipsComposerAndSaves(t *testing.T) {
	saved := map[string]string{}
	key := "sk-proj-" + strings.Repeat("a1B2", 8)
	m := pasteInto(pasteKeyModel(saved, false), "  "+key+"\n")
	if m.input.Value() != "" {
		t.Fatalf("composer = %q, want the key kept out", m.input.Value())
	}
	if m.sttKeyPrompt == nil || m.sttKeyPrompt.provider != "openai" || m.sttKeyPrompt.optional || m.sttKeyPrompt.replacing {
		t.Fatalf("prompt = %+v, want a fresh openai paste prompt", m.sttKeyPrompt)
	}
	if strings.Contains(m.sttKeyPromptOverlay(80), key) {
		t.Fatal("key prompt must mask the pasted key")
	}
	m = pasteInto(m, key)
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = next.(model)
	if m.sttKeyPrompt != nil || saved["openai"] != key || len(saved) != 1 {
		t.Fatalf("saved = %v, want only the openai key once", saved)
	}
	if m.input.Value() != "" {
		t.Fatalf("composer = %q after save", m.input.Value())
	}
	if m.dictation.cfg.Provider != config.STTProviderGroq || m.dictation.cfg.Model != "whisper-large-v3-turbo" {
		t.Fatalf("dictation config changed to %+v", m.dictation.cfg)
	}
}

func TestPastedProviderKeyEscPastesTextAndWarnsOnReplace(t *testing.T) {
	saved := map[string]string{}
	key := "sk-ant-api03-" + strings.Repeat("x", 24)
	m := pasteInto(pasteKeyModel(saved, true), key)
	if m.sttKeyPrompt == nil || !m.sttKeyPrompt.replacing {
		t.Fatalf("prompt = %+v, want a replace warning for an existing key", m.sttKeyPrompt)
	}
	if !strings.Contains(m.sttKeyPromptOverlay(80), "substitui") {
		t.Fatal("overlay should warn that Enter replaces the saved key")
	}
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	m = next.(model)
	if m.sttKeyPrompt != nil || m.input.Value() != key || len(saved) != 0 {
		t.Fatalf("Esc: composer=%q saved=%v, want the text pasted and nothing saved", m.input.Value(), saved)
	}
}

func TestPastedAmbiguousOrEmbeddedKeyStaysText(t *testing.T) {
	for _, content := range []string{
		"sk-" + strings.Repeat("0123456789abcdef", 2),
		"sk-or-v1-" + strings.Repeat("ab12", 8),
		"veja sk-proj-" + strings.Repeat("a1B2", 8),
	} {
		m := pasteInto(pasteKeyModel(map[string]string{}, false), content)
		if m.sttKeyPrompt != nil || m.input.Value() != content {
			t.Errorf("paste %q: prompt=%v composer=%q, want plain text", content, m.sttKeyPrompt != nil, m.input.Value())
		}
	}
}
