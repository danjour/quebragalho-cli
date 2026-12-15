package tui

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	konamiFrameInterval = 100 * time.Millisecond
	konamiKeyTimeout    = 1500 * time.Millisecond
)

//go:embed konami.gif
var konamiGIF []byte

var konamiKeys = [...]rune{tea.KeyUp, tea.KeyUp, tea.KeyDown, tea.KeyDown, tea.KeyLeft, tea.KeyRight, tea.KeyLeft, tea.KeyRight}

type konamiState struct {
	step       int
	last       time.Time
	started    time.Time
	clip       *gif.GIF
	frame      int
	generation uint64
}

type konamiTickMsg uint64

func konamiTick(generation uint64, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return konamiTickMsg(generation) })
}

func (m model) konamiBlocked(now time.Time) bool {
	return !m.noBlockingModal() || m.setup.visible || m.helpOverlay || m.leaderHelpOverlay || m.leaderPending ||
		m.runDetailsOpen || m.transcriptDetailed || m.subchat.active || m.fileView.active || m.pending ||
		m.hasQueuedMessage() || len(m.subagents.visibleRows(now)) > 0 || m.dictation.active() || m.dictation.voiceModeEnabled ||
		m.statuslinePending != nil || !m.terminalFocused || m.btw.active
}

func (m model) konamiReady(now time.Time) bool {
	return !m.konamiBlocked(now) && m.composerValue() == "" && m.historyIdx == len(m.inputHistory)
}

func (m *model) konamiReset() {
	m.konami.step = 0
	m.konami.last = time.Time{}
}

func (m *model) konamiStop() {
	m.konamiReset()
	m.konami.generation++
	m.konami.started = time.Time{}
	m.konami.clip = nil
	m.konami.frame = 0
}

func (m *model) konamiStart(now time.Time) tea.Cmd {
	clip, err := gif.DecodeAll(bytes.NewReader(konamiGIF))
	if err != nil || len(clip.Image) == 0 {
		m.konamiReset()
		return nil
	}
	m.konamiReset()
	m.konami.generation++
	m.konami.started = now
	m.konami.clip = clip
	m.konami.frame = 0
	return konamiTick(m.konami.generation, konamiFrameInterval)
}

func (m model) advanceKonami(now time.Time) (model, tea.Cmd) {
	if m.konamiBlocked(now) {
		m.konamiStop()
		return m, nil
	}
	elapsed := now.Sub(m.konami.started)
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= time.Duration(len(m.konami.clip.Image))*konamiFrameInterval {
		m.konamiStop()
		return m, nil
	}
	m.konami.frame = int(elapsed / konamiFrameInterval)
	next := m.konami.started.Add(time.Duration(m.konami.frame+1) * konamiFrameInterval).Sub(now)
	if next <= 0 {
		next = time.Millisecond
	}
	return m, konamiTick(m.konami.generation, next)
}

func konamiRune(msg tea.KeyPressMsg) (rune, bool) {
	if keyHasMod(msg, tea.ModCtrl|tea.ModAlt|tea.ModSuper) {
		return 0, false
	}
	if code := keyCode(msg); code == tea.KeyUp || code == tea.KeyDown || code == tea.KeyLeft || code == tea.KeyRight {
		return code, true
	}
	switch strings.ToLower(keyText(msg)) {
	case "a":
		return 'a', true
	case "b":
		return 'b', true
	}
	return 0, false
}

// konamiKey observes keys without reserving them. Only the final A is consumed,
// after the B has already passed through the normal composer input path.
func (m *model) konamiKey(msg tea.KeyPressMsg, now time.Time) (tea.Cmd, bool) {
	key, ok := konamiRune(msg)
	if !ok {
		m.konamiReset()
		return nil, false
	}
	if m.konami.step > 0 && now.Sub(m.konami.last) > konamiKeyTimeout {
		m.konamiReset()
	}
	expected := rune(0)
	if m.konami.step < len(konamiKeys) {
		expected = konamiKeys[m.konami.step]
	} else if m.konami.step == len(konamiKeys) {
		expected = 'b'
	} else if m.konami.step == len(konamiKeys)+1 {
		expected = 'a'
	}
	if key != expected || (m.konami.step == 0 && !m.konamiReady(now)) {
		m.konamiReset()
		if key == tea.KeyUp && m.konamiReady(now) {
			m.konami.step = 1
			m.konami.last = now
		}
		return nil, false
	}
	// A recalled history entry is not typed input: arrows keep navigating it
	// normally, and the cleanup happens only when the code completes below.
	if m.konami.step >= 4 && m.historyIdx == len(m.inputHistory) && m.composerValue() != "" &&
		(m.konami.step != len(konamiKeys)+1 || !strings.EqualFold(m.composerValue(), "b")) {
		m.konamiReset()
		return nil, false
	}
	m.konami.step++
	m.konami.last = now
	if m.konami.step != len(konamiKeys)+2 {
		return nil, false
	}
	// Only the completed code clears the composer and returns from history;
	// a partial sequence stays indistinguishable from normal input.
	if m.historyIdx < len(m.inputHistory) {
		*m = m.recallHistory(len(m.inputHistory))
	}
	m.input.SetValue("")
	m.resetComposerFromInput()
	m.recomputeSuggestions()
	return m.konamiStart(now), true
}

func konamiPixel(frame *image.Paletted, x0, y0, x1, y1 int) color.Color {
	if x1 == x0+1 && y1 == y0+1 {
		return frame.Palette[frame.ColorIndexAt(x0, y0)]
	}
	var red, green, blue, alpha uint64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b, a := frame.Palette[frame.ColorIndexAt(x, y)].RGBA()
			red += uint64(r)
			green += uint64(g)
			blue += uint64(b)
			alpha += uint64(a)
		}
	}
	pixels := uint64((x1 - x0) * (y1 - y0))
	return color.RGBA{
		R: uint8(red / pixels >> 8),
		G: uint8(green / pixels >> 8),
		B: uint8(blue / pixels >> 8),
		A: uint8(alpha / pixels >> 8),
	}
}

func (m model) konamiView() string {
	if m.konami.clip == nil || m.konami.frame >= len(m.konami.clip.Image) {
		return ""
	}
	width, height := m.width-1, m.height-1
	if width < 1 || height < 1 {
		return ""
	}
	frame := m.konami.clip.Image[m.konami.frame]
	bounds := frame.Bounds()
	maxCols, maxRows := bounds.Dx(), bounds.Dy()/2
	cols, rows := maxCols, maxRows
	if width < cols {
		cols = width
		rows = cols * maxRows / maxCols
	}
	if height < rows {
		rows = height
		cols = rows * maxCols / maxRows
	}
	if cols < 1 || rows < 1 {
		return ""
	}
	// Keep downsampled colors only for this frame, never across terminal resizes.
	cells := make(map[[2]color.Color]string)
	var content strings.Builder
	for y := 0; y < rows*2; y += 2 {
		for x := 0; x < cols; x++ {
			x0 := bounds.Min.X + x*bounds.Dx()/cols
			x1 := bounds.Min.X + (x+1)*bounds.Dx()/cols
			y0 := bounds.Min.Y + y*bounds.Dy()/(rows*2)
			y1 := bounds.Min.Y + (y+1)*bounds.Dy()/(rows*2)
			y2 := bounds.Min.Y + (y+2)*bounds.Dy()/(rows*2)
			upper := konamiPixel(frame, x0, y0, x1, y1)
			lower := konamiPixel(frame, x0, y1, x1, y2)
			pair := [2]color.Color{upper, lower}
			cell, ok := cells[pair]
			if !ok {
				cell = lipgloss.NewStyle().Foreground(upper).Background(lower).Render("▀")
				cells[pair] = cell
			}
			content.WriteString(cell)
		}
		if y+2 < rows*2 {
			content.WriteByte('\n')
		}
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content.String())
}
