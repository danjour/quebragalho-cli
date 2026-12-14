package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func pasteLines(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("linha %d", i+1)
	}
	return strings.Join(lines, "\n")
}

func assertComposerPastePreviews(t *testing.T, m model, wantContents, wantLabels []string) {
	t.Helper()
	previews := validComposerPastePreviews(m.currentComposerState(), m.composerPastePreviews)
	if len(previews) != len(wantContents) {
		t.Fatalf("paste preview count = %d, want %d: %#v", len(previews), len(wantContents), previews)
	}
	text := []rune(m.composerValue())
	for i, preview := range previews {
		if got := string(text[preview.start:preview.end]); got != wantContents[i] {
			t.Errorf("paste preview %d content = %q, want %q", i+1, got, wantContents[i])
		}
		if preview.label != wantLabels[i] {
			t.Errorf("paste preview %d label = %q, want %q", i+1, preview.label, wantLabels[i])
		}
	}
}

func TestLargePasteCollapsesAndSendsFullContent(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	releaseSessionLocksUnder(t, sessions.DefaultRoot(nil))
	provider := &fakeProvider{events: []qgruntime.StreamEvent{{Type: qgruntime.StreamEventDone}}}
	m := newModel(context.Background(), Options{
		Cwd:          t.TempDir(),
		ProviderName: "qg",
		ModelName:    "muse-spark-1.3-contributor",
		Provider:     provider,
		Registry:     tools.NewRegistry(),
	})
	paste := pasteLines(1200)

	updated, _ := m.Update(testPaste(paste))
	next := updated.(model)
	view := plainRender(t, next.composerBox(96))
	if !strings.Contains(view, "[texto colado: 1.200 linhas]") {
		t.Fatalf("large paste should collapse into a compact item:\n%s", view)
	}
	if strings.Contains(view, "linha 2") {
		t.Fatalf("collapsed paste leaked its content into the composer:\n%s", view)
	}

	updated, cmd := next.Update(testKey(tea.KeyEnter))
	next = updated.(model)
	if cmd == nil {
		t.Fatal("submit should start a run")
	}
	updated, _ = next.Update(execCmd(cmd))
	_ = updated.(model)
	if len(provider.requests) == 0 {
		t.Fatal("submit sent no provider request")
	}
	messages := provider.requests[0].Messages
	var user string
	for _, message := range messages {
		if message.Role == qgruntime.MessageRoleUser {
			user = message.Content
		}
	}
	if !strings.Contains(user, paste) {
		t.Fatalf("sent prompt lost pasted content: got %d bytes, want the full %d-byte paste", len(user), len(paste))
	}
	if strings.Contains(user, "[texto colado") {
		t.Fatal("sent prompt carries the compact label instead of the content")
	}
}

func TestSmallPasteStaysInline(t *testing.T) {
	m := newModel(context.Background(), Options{})
	paste := "primeira linha\nsegunda linha"

	updated, _ := m.Update(testPaste(paste))
	next := updated.(model)

	if got := next.composerValue(); got != paste {
		t.Fatalf("composer value = %q, want %q", got, paste)
	}
	view := plainRender(t, next.composerBox(96))
	if strings.Contains(view, "[texto colado") || !strings.Contains(view, "segunda linha") {
		t.Fatalf("small paste should stay inline:\n%s", view)
	}
}

func TestPasteCollapseLimitsComeFromOptions(t *testing.T) {
	tests := []struct {
		name      string
		limits    config.PasteCollapse
		paste     string
		wantLabel string
	}{
		{name: "below custom line limit", limits: config.PasteCollapse{Lines: 50}, paste: pasteLines(20)},
		{name: "at custom line limit", limits: config.PasteCollapse{Lines: 50}, paste: pasteLines(50), wantLabel: "[texto colado: 50 linhas]"},
		{name: "at custom char limit", limits: config.PasteCollapse{Chars: 100}, paste: strings.Repeat("x", 150), wantLabel: "[texto colado: 150 caracteres]"},
		{name: "below default line limit", paste: pasteLines(9)},
		{name: "at default line limit", paste: pasteLines(10), wantLabel: "[texto colado: 10 linhas]"},
		{name: "at default char limit", paste: strings.Repeat("y", 1000), wantLabel: "[texto colado: 1.000 caracteres]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newModel(context.Background(), Options{PasteCollapse: tt.limits})
			updated, _ := m.Update(testPaste(tt.paste))
			next := updated.(model)
			if got := next.composerValue(); got != tt.paste {
				t.Fatalf("composer value changed by paste")
			}
			view := plainRender(t, next.composerBox(200))
			if tt.wantLabel == "" {
				if strings.Contains(view, "[texto colado") {
					t.Fatalf("paste below the limit collapsed:\n%s", view)
				}
				return
			}
			if !strings.Contains(view, tt.wantLabel) {
				t.Fatalf("view missing %q:\n%s", tt.wantLabel, view)
			}
		})
	}
}

func TestHistoryRecallKeepsPasteCollapsed(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		paste  string
	}{
		{name: "plain", prefix: "resuma: ", paste: pasteLines(30)},
		{name: "trailing LF", prefix: "resuma: ", paste: pasteLines(30) + "\n"},
		{name: "trailing CRLF", prefix: "resuma: ", paste: pasteLines(30) + "\r\n"},
		{name: "surrounding whitespace", paste: " \t" + pasteLines(30) + "\n "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			releaseSessionLocksUnder(t, sessions.DefaultRoot(nil))
			provider := &fakeProvider{events: []qgruntime.StreamEvent{{Type: qgruntime.StreamEventDone}}}
			m := newModel(context.Background(), Options{
				Cwd:          t.TempDir(),
				ProviderName: "qg",
				ModelName:    "muse-spark-1.3-contributor",
				Provider:     provider,
				Registry:     tools.NewRegistry(),
			})
			m.input.SetValue(tt.prefix)
			m.input.CursorEnd()
			updated, _ := m.Update(testPaste(tt.paste))
			m = updated.(model)
			sent := m.composerValue()

			updated, cmd := m.Update(testKey(tea.KeyEnter))
			m = updated.(model)
			if cmd == nil {
				t.Fatal("submit should start a run")
			}
			updated, _ = m.Update(execCmd(cmd))
			m = updated.(model)
			m = m.recallHistory(-1)

			want := strings.TrimSpace(sent)
			if got := m.composerValue(); got != want {
				t.Fatalf("recalled value = %q, want %q", got, want)
			}
			assertComposerPastePreviews(t, m,
				[]string{strings.TrimPrefix(want, tt.prefix)},
				[]string{"[texto colado: 30 linhas]"},
			)
			view := plainRender(t, m.composerBox(96))
			if !strings.Contains(view, tt.prefix) || !strings.Contains(view, "[texto colado: 30 linhas]") {
				t.Fatalf("history recall should restore the compact item:\n%s", view)
			}
			if strings.Contains(view, "linha 2") {
				t.Fatalf("history recall expanded the paste:\n%s", view)
			}

			m = m.recallHistory(1)
			if got := m.composerValue(); got != "" {
				t.Fatalf("returning past the newest entry = %q, want the empty draft", got)
			}
		})
	}
}

func TestQueuedMessageEditKeepsPasteCollapsed(t *testing.T) {
	m := newModel(context.Background(), Options{})
	paste := pasteLines(40)
	updated, _ := m.Update(testPaste(paste))
	m = updated.(model)
	m = m.queueMessage(m.composerValue())

	m.input.SetValue("rascunho")
	m.input.CursorEnd()
	m = m.popQueuedMessageForEdit()

	if got, want := m.composerValue(), paste+"\nrascunho"; got != want {
		t.Fatalf("edited queue value = %q, want %q", got, want)
	}
	view := plainRender(t, m.composerBox(96))
	if !strings.Contains(view, "[texto colado: 40 linhas]") || !strings.Contains(view, "rascunho") {
		t.Fatalf("queue edit should restore the compact item next to the draft:\n%s", view)
	}
	if strings.Contains(view, "linha 2") {
		t.Fatalf("queue edit expanded the paste:\n%s", view)
	}
}

func TestReturnQueuedMessagesRestoresAllPastePreviews(t *testing.T) {
	m := newModel(context.Background(), Options{})

	updated, _ := m.Update(testPaste(pasteLines(20) + "\n"))
	m = updated.(model)
	first := strings.TrimSpace(m.composerValue())
	m.rememberInput(m.composerValue())
	m.pendingSendNow = []string{first}
	m.clearComposer()

	updated, _ = m.Update(testPaste(pasteLines(30) + "\r\n"))
	m = updated.(model)
	second := strings.TrimSpace(m.composerValue())
	m = m.queueMessage(m.composerValue())

	third := pasteLines(40)
	updated, _ = m.Update(testPaste(third))
	m = updated.(model)
	m = m.returnQueuedMessagesToComposer()

	if got, want := m.composerValue(), first+"\n"+second+"\n"+third; got != want {
		t.Fatalf("returned queue value = %q, want %q", got, want)
	}
	assertComposerPastePreviews(t, m,
		[]string{first, second, third},
		[]string{"[texto colado: 20 linhas]", "[texto colado #2: 30 linhas]", "[texto colado #3: 40 linhas]"},
	)
	view := plainRender(t, m.composerBox(96))
	if strings.Contains(view, "linha 2") {
		t.Fatalf("returned queue expanded a paste:\n%s", view)
	}
}

func TestPastePreviewNumbersFollowCurrentOrder(t *testing.T) {
	m := newModel(context.Background(), Options{})
	for _, lines := range []int{10, 11} {
		updated, _ := m.Update(testPaste(pasteLines(lines)))
		m = updated.(model)
	}

	first := validComposerPastePreviews(m.currentComposerState(), m.composerPastePreviews)[0]
	state := m.currentComposerState()
	state.cursor = first.end
	m.setComposerState(state)
	updated, _ := m.Update(testKey(tea.KeyBackspace))
	m = updated.(model)
	updated, _ = m.Update(testPaste(pasteLines(12)))
	m = updated.(model)

	assertComposerPastePreviews(t, m,
		[]string{pasteLines(12), pasteLines(11)},
		[]string{"[texto colado: 12 linhas]", "[texto colado #2: 11 linhas]"},
	)
}

func TestFormatThousandsPTBR(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1.000", 1200: "1.200", 1234567: "1.234.567"} {
		if got := formatThousandsPTBR(n); got != want {
			t.Fatalf("formatThousandsPTBR(%d) = %q, want %q", n, got, want)
		}
	}
}
