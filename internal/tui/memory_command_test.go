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
	if !strings.Contains(out, "User memory") || !strings.Contains(out, "Project memory") || !strings.Contains(out, "(empty)") {
		t.Fatalf("empty list output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory add Run go test -race")
	if !strings.Contains(out, "Added to project memory: Run go test -race") {
		t.Fatalf("add project output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/mem add --user Prefer concise responses")
	if !strings.Contains(out, "Added to user memory: Prefer concise responses") {
		t.Fatalf("add user output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory")
	for _, want := range []string{
		"User memory",
		"1. Prefer concise responses",
		"Project memory",
		"1. Run go test -race",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}

	m, out = dispatchMemoryTest(t, m, "/memory list --user")
	if !strings.Contains(out, "User memory") || strings.Contains(out, "Project memory") {
		t.Fatalf("list --user output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory path")
	wantUserPath := filepath.Join(cfgDir, "qg", "memory", "user.md")
	if !strings.Contains(out, "user: "+wantUserPath) || !strings.Contains(out, "project: ") {
		t.Fatalf("path output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory rm 1")
	if !strings.Contains(out, "Removed #1 from project memory: Run go test -race") {
		t.Fatalf("rm project output = %q", out)
	}

	m, out = dispatchMemoryTest(t, m, "/memory clear --user")
	if !strings.Contains(out, "Cleared user memory.") {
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
		{"/memory add", "usage: /memory add"},
		{"/memory add --user --project note", "cannot specify both"},
		{"/memory rm", "usage: /memory rm"},
		{"/memory rm abc", "invalid entry number"},
		{"/memory rm 0", "invalid entry number"},
		{"/memory rm 99", "out of range"},
		{"/memory bogus", "unknown subcommand"},
		{"/memory clear --bogus", "unknown argument"},
	}
	for _, tc := range cases {
		var out string
		m, out = dispatchMemoryTest(t, m, tc.input)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%q -> %q, want substring %q", tc.input, out, tc.want)
		}
	}
}
