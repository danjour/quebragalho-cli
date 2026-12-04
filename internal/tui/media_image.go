package tui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/imageinput"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/termimage"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// media_image.go shows the generated image inline in the transcript, right
// below the generate_image result caption. It reuses the attachment display
// path (termimage renderers multiplexed by image_output.go): the tool result
// is followed by a rowMediaImage row that renders as a blank block, and a
// dedicated renderer draws the decoded thumbnail into exactly that block,
// positioned from the transcript layout every frame (so it follows scroll).
//
// Tribuna de limitações, honrada em ordem:
//   - só no alt-screen e só quando o terminal anuncia imagem (kitty/iTerm2
//     local-file/sixel, a mesma detecção dos anexos); sem isso, só a legenda;
//   - no /resume o arquivo é relido do workspace confinado pelo pathjail
//     (sem seguir symlink para fora); sumiu ou fora do workspace, só legenda;
//   - vídeo não tem miniatura nesta tarefa (sem ffmpeg garantido): legenda;
//   - nada de rede, nada além do teto de bytes do imageinput, e o bloco tem
//     no máximo mediaImageMaxRows linhas com a proporção mantida.

const (
	// mediaImageSlots bounds simultaneous inline thumbnails, like the four
	// composer preview slots.
	mediaImageSlots = 4
	// mediaImageIDBase keeps transcript draws off the attachment id range.
	mediaImageIDBase = uint32(0xC1E0)
	// mediaImageMaxRows caps the block height: ~12 terminal lines.
	mediaImageMaxRows = 12
	// mediaImageMaxCols caps the block width in cells.
	mediaImageMaxCols = 30
	// mediaImageMinWidth is the narrowest chat column that still earns a
	// thumbnail; below it, only the caption shows.
	mediaImageMinWidth = 40
	// mediaImageMaxPixelsW/H bound the stored thumbnail in device pixels
	// (cells near 18x36 px, the same ratio as the attachment preview): the
	// terminal scales the image to the slot anyway, so pixels beyond that
	// only fatten every frame's transmission.
	mediaImageMaxPixelsW = mediaImageMaxCols * 18
	mediaImageMaxPixelsH = mediaImageMaxRows * 36
	// mediaImageMaxPixels caps decoded pixels before shrinking (same order
	// as the attachment preview): a small-dimension file can still decode
	// to a huge raster.
	mediaImageMaxPixels = 16 << 20
)

// mediaPreviewImageIDs lists every placement id the transcript thumbnail
// renderers may own, so shutdown clears them exactly like attachments.
func mediaPreviewImageIDs() []uint32 {
	ids := make([]uint32, mediaImageSlots)
	for index := range ids {
		ids[index] = mediaImageIDBase + uint32(index)
	}
	return ids
}

// mediaImagesSupported reports whether this model can draw transcript
// thumbnails: renderers exist and the terminal speaks images.
func (m model) mediaImagesSupported() bool {
	for _, renderer := range m.mediaRenderers {
		if renderer != nil && renderer.Support().Supported() {
			return true
		}
	}
	return false
}

// mediaThumbnailFromBytes decodes image bytes into a display-ready thumbnail:
// pixel-count guard (overflow-safe, like attachments), full decode, shrink
// to the thumbnail box preserving aspect. It never touches the network and
// never buffers more than the imageinput byte cap (callers enforce it).
func mediaThumbnailFromBytes(data []byte) (*termimage.Animation, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("imagem vazia")
	}
	if len(data) > imageinput.MaxImageBytes {
		return nil, fmt.Errorf("imagem maior que o limite de %d bytes", imageinput.MaxImageBytes)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler a imagem: %v", err)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > mediaImageMaxPixels/config.Height {
		return nil, fmt.Errorf("imagem grande demais para a miniatura")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("não foi possível decodificar a imagem: %v", err)
	}
	return termimage.ThumbnailAnimation(termimage.ShrinkToFit(decoded, mediaImageMaxPixelsW, mediaImageMaxPixelsH))
}

// mediaThumbnailFileBytes reads a workspace-relative image through pathjail:
// the path must stay inside the workspace (no absolute path, no ".."
// escape) and os.Root refuses anything that resolves outside — including a
// symlink pointing out. Reads are capped at the imageinput byte limit, so no
// giant file is ever fully buffered.
func mediaThumbnailFileBytes(workspaceRoot, relPath string) ([]byte, error) {
	cleaned := filepath.Clean(strings.TrimSpace(relPath))
	if cleaned == "" || cleaned == "." || filepath.IsAbs(cleaned) {
		return nil, fmt.Errorf("caminho de mídia fora do workspace: %q", relPath)
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, `..\`) {
		return nil, fmt.Errorf("caminho de mídia fora do workspace: %q", relPath)
	}
	root, err := os.OpenRoot(strings.TrimSpace(workspaceRoot))
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir a pasta de trabalho: %v", err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(cleaned)
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir a imagem salva: %v", err)
	}
	defer func() { _ = file.Close() }()
	if info, err := file.Stat(); err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("a imagem salva não é um arquivo regular: %q", cleaned)
		}
		if info.Size() > imageinput.MaxImageBytes {
			return nil, fmt.Errorf("imagem maior que o limite de %d bytes", imageinput.MaxImageBytes)
		}
	}
	// Bounded read: the Stat above is only a fast-path hint (the file can
	// grow between Stat and read), so at most one byte past the cap is ever
	// buffered — the same shape as imageinput.LoadFile.
	data, err := io.ReadAll(io.LimitReader(file, imageinput.MaxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler a imagem salva: %v", err)
	}
	if len(data) > imageinput.MaxImageBytes {
		return nil, fmt.Errorf("imagem maior que o limite de %d bytes", imageinput.MaxImageBytes)
	}
	return data, nil
}

// mediaImageRow builds the thumbnail row for a generate_image result: the
// image bytes the tool handed the model when present, else the saved file
// re-read from the workspace (the /resume path, where result Images are
// gone). Only successful generations with a captioned path qualify; video
// results never do. The second return reports false for caption-only.
func mediaImageRow(mediaID string, runID int, toolName string, status tools.Status, meta map[string]string, images []qgruntime.ImageBlock, workspaceRoot string) (transcriptRow, bool) {
	if toolName != tools.GenerateImageToolName || status != tools.StatusOK {
		return transcriptRow{}, false
	}
	if _, ok := mediaCaptionFromMeta(meta); !ok {
		return transcriptRow{}, false
	}
	var data []byte
	if len(images) > 0 && len(images[0].Data) > 0 {
		data = images[0].Data
	} else {
		loaded, err := mediaThumbnailFileBytes(workspaceRoot, meta[tools.MediaPathMetaKey])
		if err != nil {
			return transcriptRow{}, false
		}
		data = loaded
	}
	anim, err := mediaThumbnailFromBytes(data)
	if err != nil {
		return transcriptRow{}, false
	}
	return transcriptRow{
		kind:       rowMediaImage,
		id:         mediaID,
		tool:       toolName,
		runID:      runID,
		mediaImage: anim,
	}, true
}

// mediaImageBlock resolves a thumbnail row to its on-screen block: columns
// and rows preserving the decoded aspect ratio inside the row budget, or
// false when this frame should stay caption-only (no image support, narrow
// terminal, undecodable frame). The rendered blank block always uses rows,
// so the layout math matches the draw exactly.
func (m model) mediaImageBlock(anim *termimage.Animation, width int) (cols, rows int, ok bool) {
	if anim == nil || !m.altScreen || !m.mediaImagesSupported() {
		return 0, 0, false
	}
	if width < mediaImageMinWidth {
		return 0, 0, false
	}
	frame := anim.Frame(termimage.Idle, 0)
	if frame == nil {
		return 0, 0, false
	}
	bounds := frame.Bounds()
	imgW, imgH := bounds.Dx(), bounds.Dy()
	if imgW < 1 || imgH < 1 {
		return 0, 0, false
	}
	// Cells are roughly twice as tall as wide: a pixel box of w×h fills
	// w/18 columns and h/36 rows. Shrink-to-fit into the row/column budget
	// instead of stretching into it.
	const cellW, cellH = 18.0, 36.0
	colsF := float64(imgW) / cellW
	rowsF := float64(imgH) / cellH
	scale := 1.0
	if colsF > mediaImageMaxCols {
		scale = math.Min(scale, mediaImageMaxCols/colsF)
	}
	if rowsF > mediaImageMaxRows {
		scale = math.Min(scale, mediaImageMaxRows/rowsF)
	}
	cols = maxInt(1, int(math.Round(colsF*scale)))
	rows = maxInt(1, int(math.Round(rowsF*scale)))
	if avail := width - 4; cols > avail {
		if avail < 8 {
			return 0, 0, false
		}
		shrink := float64(avail) / float64(cols)
		cols = avail
		rows = maxInt(1, int(math.Round(float64(rows)*shrink)))
	}
	return cols, rows, true
}

// renderMediaImageRow renders the blank block a thumbnail draws into. Blank
// lines are structural (never selectable, never copied) and width-independent,
// so the height cache stays valid across widths.
func (m model) renderMediaImageRow(row transcriptRow, width int) string {
	cols, rows, ok := m.mediaImageBlock(row.mediaImage, width)
	if !ok {
		return ""
	}
	// Spaces, not "": an empty string renders zero lines in this pipeline,
	// while a space run reserves the block (same as the attachment preview
	// slots). Blank lines are structural: excluded from selection and copy.
	blank := strings.Repeat(" ", cols)
	lines := make([]string, rows)
	for index := range lines {
		lines[index] = blank
	}
	return strings.Join(lines, "\n")
}

// placeMediaDraws positions thumbnail draws onto fully-visible media rows,
// in view order, clearing every slot first so scrolled-away images vanish
// instead of painting over the footer. It runs inside the shared scrollable
// viewport path, so both transcript views share the geometry.
func (m model) placeMediaDraws(width int, frame transcriptFrameLayout, items []transcriptBodyItem, metrics transcriptBodyLayout, window transcriptViewportWindow, overlay string) {
	for _, renderer := range m.mediaRenderers {
		if renderer != nil {
			renderer.Set(nil)
		}
	}
	if m.subchat.active || m.fileView.active || !m.altScreen || !m.mediaImagesSupported() {
		return
	}
	if strings.TrimSpace(overlay) != "" {
		return
	}
	slot := 0
	for _, draw := range m.mediaImageDraws(width, frame, items, metrics, window) {
		if slot >= len(m.mediaRenderers) {
			break
		}
		if renderer := m.mediaRenderers[slot]; renderer != nil {
			draw.ID = mediaImageIDBase + uint32(slot)
			renderer.Set(draw)
		}
		slot++
	}
}

// mediaImageDraws computes one draw per fully-visible media row, top to
// bottom, capped by the renderer pool. Pure layout math (no renderer state),
// so tests pin the geometry without a terminal.
func (m model) mediaImageDraws(width int, frame transcriptFrameLayout, items []transcriptBodyItem, metrics transcriptBodyLayout, window transcriptViewportWindow) []*termimage.ImageDraw {
	var draws []*termimage.ImageDraw
	count := minInt(len(items), metrics.spanCount())
	for index := 0; index < count && len(draws) < mediaImageSlots; index++ {
		span := metrics.spanAt(index)
		if span.startY < window.start || span.startY+span.height > window.end {
			continue
		}
		item := items[index]
		if item.kind != transcriptBodyItemRow || item.rowIndex < 0 || item.rowIndex >= len(m.transcript) {
			continue
		}
		row := m.transcript[item.rowIndex]
		if row.kind != rowMediaImage || row.mediaImage == nil {
			continue
		}
		cols, rows, ok := m.mediaImageBlock(row.mediaImage, width)
		if !ok {
			continue
		}
		draws = append(draws, &termimage.ImageDraw{
			Animation:    row.mediaImage,
			State:        termimage.Idle,
			X:            2,
			Y:            len(frame.headerLines) + (span.startY - window.start),
			Columns:      cols,
			Rows:         rows,
			HeightPixels: rows * 16,
		})
	}
	return draws
}

// withMediaImageRows appends a thumbnail row after every successful
// generate_image result row whose saved file still resolves from the
// workspace (the /resume path, where result Images are gone). Video results
// never gain one. The live path calls mediaImageRow directly with the
// result's image bytes instead.
func withMediaImageRows(rows []transcriptRow, cwd string) []transcriptRow {
	out := make([]transcriptRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
		if row.kind != rowToolResult || row.tool != tools.GenerateImageToolName || row.status != tools.StatusOK {
			continue
		}
		mediaRow, ok := mediaImageRow(row.id+"/img", row.runID, row.tool, row.status, row.meta, nil, cwd)
		if !ok {
			continue
		}
		out = append(out, mediaRow)
	}
	return out
}
