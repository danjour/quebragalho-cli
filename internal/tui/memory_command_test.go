package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func lastSystemTranscriptText(m model) string {
	for i := len(m.transcript) - 1; i >= 0; i-- {
		if m.transcript[i].kind == rowSystem {
			return m.transcript[i].text
		}
	}
	return ""
}

func dispatchMemoryTest(t *testing.T, m model, input string) (model, string) {
	t.Helper()
	updated, cmd := m.dispatchCommand(parseCommand(input))
	if cmd != nil {
		t.Fatalf("%q unexpectedly returned async cmd", input)
	}
	next, ok := updated.(model)
	if !ok {
		t.Fatalf("unexpected model type %T", updated)
	}
	return next, lastSystemTranscriptText(next)
}

func TestMemoryCommandMetadataAndAlias(t *testing.T) {
	cmd, ok := resolveCommand("/memory")
	if !ok || cmd.kind != commandMemory {
		t.Fatalf("resolveCommand(/memory) = ok:%v kind:%v", ok, cmd.kind)
	}
	if cmd.group != commandGroupSession {
		t.Fatalf("group = %q, want %q", cmd.group, commandGroupSession)
	}
	if commandSelectionRequiresInput("/memory") {
		t.Fatal("/memory should not require input")
	}
	alias, ok := resolveCommand("/mem")
	if !ok || alias.kind != commandMemory {
		t.Fatalf("resolveCommand(/mem) = ok:%v kind:%v", ok, alias.kind)
	}
}

func TestMemoryCommandLifecycle(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	m := newModel(context.Background(), Options{
		Cwd:             workspace,
		MemoryConfigDir: cfgDir,
	})

	var out string
	m, out = dispatchMemoryTest(t, m, "/memory list")
	if !strings.Contains(out, "Memória do usuário") || !strings.Contains(out, "Memória do projeto") || !strings.Contains(out, "(vazia)") {
		t.Fatalf("empty list output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory add Run go test -race")
	if !strings.Contains(out, "Adicionado à memória do projeto: Run go test -race") {
		t.Fatalf("add project output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/mem add --user Prefer concise responses")
	if !strings.Contains(out, "Adicionado à memória do usuário: Prefer concise responses") {
		t.Fatalf("add user output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory")
	for _, want := range []string{
		"Memória do usuário",
		"1. Prefer concise responses",
		"Memória do projeto",
		"1. Run go test -race",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}

	m, out = dispatchMemoryTest(t, m, "/memory list --user")
	if !strings.Contains(out, "Memória do usuário") || strings.Contains(out, "Memória do projeto") {
		t.Fatalf("list --user output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory path")
	wantUserPath := filepath.Join(cfgDir, "qg", "memory", "user.md")
	if !strings.Contains(out, "usuário: "+wantUserPath) || !strings.Contains(out, "projeto: ") {
		t.Fatalf("path output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory rm 1")
	if !strings.Contains(out, "Removido #1 da memória do projeto: Run go test -race") {
		t.Fatalf("rm project output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory clear --user")
	if !strings.Contains(out, "Memória do usuário limpa.") {
		t.Fatalf("clear user output = %q", out)
	}

	_, out = dispatchMemoryTest(t, m, "/memory list")
	if strings.Contains(out, "Prefer concise responses") || strings.Contains(out, "Run go test -race") {
		t.Fatalf("entries remained after rm/clear:\n%s", out)
	}
}

func TestMemoryCommandErrorsAndValidation(t *testing.T) {
	cfgDir := t.TempDir()
	workspace := t.TempDir()
	m := newModel(context.Background(), Options{
		Cwd:             workspace,
		MemoryConfigDir: cfgDir,
	})

	cases := []struct {
		input string
		want  string
	}{
		{"/memory add", "uso: /memory add"},
		{"/memory add --user --project note", "ao mesmo tempo"},
		{"/memory rm", "uso: /memory rm"},
		{"/memory rm abc", "número de item inválido"},
		{"/memory rm 0", "número de item inválido"},
		{"/memory rm 99", "out of range"},
		{"/memory bogus", "subcomando desconhecido"},
		{"/memory clear --bogus", "argumento desconhecido"},
	}
	for _, tc := range cases {
		var out string
		m, out = dispatchMemoryTest(t, m, tc.input)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%q -> %q, want substring %q", tc.input, out, tc.want)
		}
	}
}
