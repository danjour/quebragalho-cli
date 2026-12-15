package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/termimage"
)

func konamiTestKeys(upper bool) []tea.KeyPressMsg {
	keys := []tea.KeyPressMsg{
		testKey(tea.KeyUp), testKey(tea.KeyUp), testKey(tea.KeyDown), testKey(tea.KeyDown),
		testKey(tea.KeyLeft), testKey(tea.KeyRight), testKey(tea.KeyLeft), testKey(tea.KeyRight),
	}
	if upper {
		keys = append(keys,
			tea.KeyPressMsg(tea.Key{Code: 'B', Text: "B", Mod: tea.ModShift}),
			tea.KeyPressMsg(tea.Key{Code: 'A', Text: "A", Mod: tea.ModShift}))
	} else {
		keys = append(keys, testKeyText("b"), testKeyText("a"))
	}
	return keys
}

func konamiTestPress(t *testing.T, m model, key tea.KeyPressMsg) (model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(key)
	next, ok := updated.(model)
	if !ok {
		t.Fatalf("key %v returned %T", key, updated)
	}
	return next, cmd
}

func konamiTestEnter(t *testing.T, m model, now *time.Time, upper bool) model {
	t.Helper()
	keys := konamiTestKeys(upper)
	for i, key := range keys {
		*now = now.Add(50 * time.Millisecond)
		var cmd tea.Cmd
		m, cmd = konamiTestPress(t, m, key)
		if i < len(keys)-1 && m.konami.clip != nil {
			t.Fatalf("clip started after key %d", i)
		}
		if i == len(keys)-1 && cmd == nil {
			t.Fatalf("complete code did not schedule the first tick: state=%#v composer=%q", m.konami, m.composerValue())
		}
	}
	if m.konami.clip == nil || m.konami.frame != 0 {
		t.Fatalf("complete code did not show frame zero: %#v", m.konami)
	}
	if got := m.composerValue(); got != "" {
		t.Fatalf("complete code left composer %q", got)
	}
	if !m.View().AltScreen {
		t.Fatal("clip should use the alternate screen")
	}
	return m
}

func TestKonamiLiteralSequencePlays(t *testing.T) {
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	if !strings.Contains(m.View().Content, "▀") {
		t.Fatal("literal sequence did not render a frame")
	}
}

func TestKonamiPartialSequenceKeepsMultilineHistory(t *testing.T) {
	long := strings.Repeat("linha longa que quebra ", 8)
	arrows := []tea.KeyPressMsg{
		testKey(tea.KeyUp), testKey(tea.KeyUp), testKey(tea.KeyDown), testKey(tea.KeyDown),
	}
	oracle := sizedTestModel(40)
	oracle.inputHistory = []string{long}
	oracle.historyIdx = len(oracle.inputHistory)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	oracle.now = func() time.Time { return now }
	for _, key := range arrows {
		now = now.Add(50 * time.Millisecond)
		// Undo the observer by clearing its step before each key so only
		// the normal handler acts.
		oracle.konamiReset()
		oracle, _ = konamiTestPress(t, oracle, key)
	}
	oracleValue, oracleIdx := oracle.composerValue(), oracle.historyIdx

	m := sizedTestModel(40)
	m.inputHistory = []string{long}
	m.historyIdx = len(m.inputHistory)
	now = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	for i, key := range arrows {
		now = now.Add(50 * time.Millisecond)
		m, _ = konamiTestPress(t, m, key)
		if m.composerValue() == "" {
			t.Fatalf("partial sequence emptied the composer after key %d", i+1)
		}
	}
	if m.composerValue() != oracleValue || m.historyIdx != oracleIdx {
		t.Fatalf("partial sequence diverges from plain navigation: composer %q (plain %q), historyIdx %d (plain %d)",
			m.composerValue(), oracleValue, m.historyIdx, oracleIdx)
	}
	if m.konami.clip != nil {
		t.Fatal("partial sequence started playback")
	}
}

func TestKonamiPasteDuringVideoInterruptsAndKeepsText(t *testing.T) {
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	if m.konami.clip == nil {
		t.Fatal("setup: video not playing")
	}
	updated, _ := m.Update(tea.PasteMsg{Content: "texto colado"})
	m = updated.(model)
	if m.konami.clip != nil {
		t.Fatal("paste did not interrupt the video")
	}
	if got := m.composerValue(); got != "texto colado" {
		t.Fatalf("paste during video gave composer %q", got)
	}
	// The normal welcome art also uses half-blocks. Check that playback
	// released the alternate screen and the composer is visible again.
	view := m.View()
	if view.AltScreen || !strings.Contains(plainFrame(view.Content), "texto colado") {
		t.Fatalf("expected the chat with pasted text, altScreen=%v content=%q", view.AltScreen, view.Content)
	}
}

func TestGatosCommandHiddenAndPlays(t *testing.T) {
	if strings.Contains(formatGroupedCommandHelp(), "/gatos") {
		t.Fatal("/gatos must not appear in /help")
	}
	for _, suggestion := range matchCommandSuggestions("/ga") {
		if suggestion.Name == "/gatos" {
			t.Fatal("/gatos must not appear in autocomplete")
		}
	}
	if got := parseCommand("/gatos"); got.kind != commandGatos {
		t.Fatalf("/gatos parsed as kind %v", got.kind)
	}
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	for _, r := range "/gatos" {
		m, _ = konamiTestPress(t, m, testKeyText(string(r)))
	}
	if m.suggestionsActive() {
		t.Fatal("palette intercepted /gatos")
	}
	m, cmd := konamiTestPress(t, m, testKey(tea.KeyEnter))
	if m.konami.clip == nil {
		t.Fatal("/gatos did not start playback")
	}
	if cmd == nil {
		t.Fatal("/gatos did not schedule the first tick")
	}
	updated, _ := m.Update(tea.PasteMsg{Content: "oi"})
	m = updated.(model)
	if m.konami.clip != nil || m.composerValue() != "oi" {
		t.Fatalf("/gatos video should stop on paste: clip=%v composer=%q", m.konami.clip != nil, m.composerValue())
	}
}

func TestKonamiPixelAveragesDownsampledBlocks(t *testing.T) {
	palette := color.Palette{
		color.RGBA{A: 255},
		color.RGBA{R: 255, A: 255},
		color.RGBA{G: 255, A: 255},
		color.RGBA{R: 255, G: 255, B: 255, A: 255},
	}
	frame := image.NewPaletted(image.Rect(0, 0, 2, 2), palette)
	frame.SetColorIndex(1, 0, 1)
	frame.SetColorIndex(0, 1, 2)
	frame.SetColorIndex(1, 1, 3)
	want := color.RGBA{R: 127, G: 127, B: 63, A: 255}
	if got := konamiPixel(frame, 0, 0, 2, 2); got != want {
		t.Fatalf("averaged pixel = %#v, want %#v", got, want)
	}
	if got := konamiPixel(frame, 1, 0, 2, 1); got != palette[1] {
		t.Fatalf("full-resolution pixel = %#v, want %#v", got, palette[1])
	}
}

func TestKonamiEmbeddedGIF(t *testing.T) {
	clip, err := gif.DecodeAll(bytes.NewReader(konamiGIF))
	if err != nil {
		t.Fatal(err)
	}
	if len(clip.Image) != 85 {
		t.Fatalf("embedded GIF has %d frames, want 85", len(clip.Image))
	}
	for index, frame := range clip.Image {
		if frame.Bounds() != clip.Image[0].Bounds() || frame.Bounds().Dx() != 152 || frame.Bounds().Dy() != 136 {
			t.Fatalf("frame %d has bounds %v", index, frame.Bounds())
		}
		if clip.Delay[index] != 10 {
			t.Fatalf("frame %d delay = %d, want 10", index, clip.Delay[index])
		}
		if len(frame.Palette) != 256 {
			t.Fatalf("frame %d palette has %d colors, want 256", index, len(frame.Palette))
		}
	}
}

func TestKonamiCodePlaysAndReturnsWithoutLosingHistory(t *testing.T) {
	for _, upper := range []bool{false, true} {
		t.Run(map[bool]string{false: "lower", true: "upper"}[upper], func(t *testing.T) {
			m := sizedTestModel(100)
			m.inputHistory = []string{"first input", "second input"}
			m.historyIdx = len(m.inputHistory)
			now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
			m.now = func() time.Time { return now }
			initialRows := len(m.transcript)
			m = konamiTestEnter(t, m, &now, upper)
			if got := strings.Join(m.inputHistory, ","); got != "first input,second input" {
				t.Fatalf("history changed to %q", got)
			}
			if !strings.Contains(m.View().Content, "▀") {
				t.Fatal("first frame has no half-block pixels")
			}
			generation := m.konami.generation
			now = now.Add(400 * time.Millisecond)
			updated, _ := m.Update(konamiTickMsg(generation))
			m = updated.(model)
			if m.konami.frame != 4 {
				t.Fatalf("elapsed 400ms selected frame %d", m.konami.frame)
			}
			now = m.konami.started.Add(8500 * time.Millisecond)
			updated, _ = m.Update(konamiTickMsg(generation))
			m = updated.(model)
			if m.konami.clip != nil || m.View().AltScreen {
				t.Fatal("clip did not return to the chat")
			}
			if len(m.transcript) != initialRows {
				t.Fatalf("code added transcript rows: %#v", m.transcript[initialRows:])
			}
		})
	}
}

func TestKonamiEscapeInvalidatesOldTicks(t *testing.T) {
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	oldGeneration := m.konami.generation
	m, _ = konamiTestPress(t, m, testKey(tea.KeyEsc))
	if m.konami.clip != nil || m.composerValue() != "" {
		t.Fatal("Esc did not stop only the clip")
	}
	updated, _ := m.Update(konamiTickMsg(oldGeneration))
	m = updated.(model)
	if m.konami.clip != nil {
		t.Fatal("old tick restarted the clip")
	}
	m = konamiTestEnter(t, m, &now, true)
	updated, _ = m.Update(konamiTickMsg(oldGeneration))
	m = updated.(model)
	if m.konami.clip == nil || m.konami.frame != 0 {
		t.Fatal("old tick changed the new playback")
	}
}

func TestKonamiFailureAndBlockedContextsPreserveInput(t *testing.T) {
	newTestModel := func() (model, *time.Time) {
		m := sizedTestModel(100)
		now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
		m.now = func() time.Time { return now }
		return m, &now
	}
	t.Run("failure after B", func(t *testing.T) {
		m, now := newTestModel()
		keys := konamiTestKeys(false)
		for _, key := range keys[:len(keys)-1] {
			*now = now.Add(50 * time.Millisecond)
			m, _ = konamiTestPress(t, m, key)
		}
		if m.composerValue() != "b" {
			t.Fatalf("B was not inserted normally: %q", m.composerValue())
		}
		m, _ = konamiTestPress(t, m, testKey(tea.KeyLeft))
		if m.composerValue() != "b" || m.konami.clip != nil {
			t.Fatal("failed code consumed B or started playback")
		}
	})
	t.Run("key timeout", func(t *testing.T) {
		m, now := newTestModel()
		keys := konamiTestKeys(false)
		for _, key := range keys[:len(keys)-1] {
			*now = now.Add(50 * time.Millisecond)
			m, _ = konamiTestPress(t, m, key)
		}
		*now = now.Add(2 * time.Second)
		m, _ = konamiTestPress(t, m, keys[len(keys)-1])
		if m.konami.clip != nil {
			t.Fatal("slow code started playback")
		}
	})
	t.Run("draft", func(t *testing.T) {
		m, _ := newTestModel()
		m.input.SetValue("rascunho")
		m.resetComposerFromInput()
		m, _ = konamiTestPress(t, m, testKey(tea.KeyUp))
		if m.konami.step != 0 || m.composerValue() != "rascunho" {
			t.Fatal("draft was consumed by the observer")
		}
	})
	t.Run("modal", func(t *testing.T) {
		m, _ := newTestModel()
		m.picker = &commandPicker{}
		m, _ = konamiTestPress(t, m, testKey(tea.KeyUp))
		if m.konami.step != 0 {
			t.Fatal("modal started the code")
		}
	})
	t.Run("paste", func(t *testing.T) {
		m, _ := newTestModel()
		m, _ = konamiTestPress(t, m, testKey(tea.KeyUp))
		updated, _ := m.Update(tea.PasteMsg{Content: "texto"})
		m = updated.(model)
		if m.konami.step != 0 {
			t.Fatal("paste did not reset the code")
		}
	})
	t.Run("queue", func(t *testing.T) {
		m, _ := newTestModel()
		m.queuedMessages = []string{"pendente"}
		m, _ = konamiTestPress(t, m, testKey(tea.KeyUp))
		if m.konami.step != 0 {
			t.Fatal("queue started the code")
		}
	})
	t.Run("single up recalls immediately", func(t *testing.T) {
		m, _ := newTestModel()
		m.inputHistory = []string{"anterior"}
		m.historyIdx = 1
		m, _ = konamiTestPress(t, m, testKey(tea.KeyUp))
		if m.composerValue() != "anterior" {
			t.Fatalf("history was delayed: %q", m.composerValue())
		}
	})
}

func TestKonamiStopsOnBlurButNotFocus(t *testing.T) {
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	updated, _ := m.Update(tea.FocusMsg{})
	m = updated.(model)
	if m.konami.clip == nil {
		t.Fatal("redundant focus event stopped playback")
	}
	updated, _ = m.Update(tea.BlurMsg{})
	m = updated.(model)
	if m.konami.clip != nil {
		t.Fatal("focus loss did not stop playback")
	}
}

func TestKonamiClearsAndRestoresAttachmentImage(t *testing.T) {
	m := sizedTestModel(100)
	m.altScreen = true
	m.attachmentRenderers = []*termimage.ImageRenderer{termimage.NewImageRenderer(termimage.ImageSupport{Protocol: termimage.ImageProtocolKitty})}
	m.pendingImages = append(m.pendingImages, previewImageBlock(t))
	m.pendingImageLabels = []string{"diagram.png"}
	cmd := m.refreshPendingImageThumbnail()
	m = settleThumbnails(t, m, cmd)
	_ = m.View()
	var initial bytes.Buffer
	if err := m.attachmentRenderers[0].Render(&initial); err != nil {
		t.Fatal(err)
	}
	if initial.Len() == 0 {
		t.Fatal("test setup did not draw the attachment")
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	var cleared bytes.Buffer
	if err := m.attachmentRenderers[0].Render(&cleared); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cleared.String(), "a=d,d=I,i=49376") {
		t.Fatalf("playback did not clear the attachment: %q", cleared.String())
	}

	now = m.konami.started.Add(8500 * time.Millisecond)
	updated, _ := m.Update(konamiTickMsg(m.konami.generation))
	m = updated.(model)
	_ = m.View()
	var restored bytes.Buffer
	if err := m.attachmentRenderers[0].Render(&restored); err != nil {
		t.Fatal(err)
	}
	if restored.Len() == 0 {
		t.Fatal("returning to chat did not restore the attachment")
	}
}

func TestKonamiUsesLargeTerminal(t *testing.T) {
	m := sizedTestModel(160)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 80})
	m = updated.(model)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	lines := strings.Split(m.View().Content, "\n")
	videoLines := 0
	for _, line := range lines {
		if !strings.Contains(line, "▀") {
			continue
		}
		videoLines++
		if got := lipgloss.Width(strings.TrimSpace(line)); got != 152 {
			t.Fatalf("large terminal video width = %d, want 152", got)
		}
	}
	if videoLines != 68 {
		t.Fatalf("large terminal video height = %d, want 68", videoLines)
	}
}

func TestKonamiFitsSmallTerminal(t *testing.T) {
	m := sizedTestModel(100)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m = konamiTestEnter(t, m, &now, false)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 24, Height: 10})
	m = updated.(model)
	view := m.View()
	if got := lipgloss.Width(view.Content); got > 23 {
		t.Fatalf("clip width %d exceeds terminal", got)
	}
	if got := lipgloss.Height(view.Content); got > 9 {
		t.Fatalf("clip height %d exceeds terminal", got)
	}
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	m = updated.(model)
	if got := m.View().Content; got != "" {
		t.Fatalf("one-cell terminal should not render a frame: %q", got)
	}
}
