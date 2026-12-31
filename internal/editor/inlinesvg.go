package editor

import (
	"math"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/svgnative"
	"github.com/Ciao1019/ArcMD/internal/textlayout"
	"github.com/egoist/mygo/ui"
)

// inlineSVGEntry caches the repaired markup and the parsed vector tree for one
// inline SVG block. The block text remains the untouched Markdown source so a
// save writes back exactly what the author had; only the renderer sees the
// repaired copy.
type inlineSVGEntry struct {
	source     string
	prepared   svgnative.Prepared
	prepareErr error

	displays map[int]*ui.SVG
}

// isInlineSVGBlock reports whether b is a raw block whose whole content is one
// block-level inline <svg> element. Importing Markdown stores such a block as
// Kind "raw"; older files with the same markup also become visible without
// migration because the check is syntactic.
func isInlineSVGBlock(b *document.Block) bool {
	return b != nil && b.Kind == "raw" && svgnative.LooksLikeBlockSVG(b.Text())
}

// tryImportInlineSVGBlock turns a standalone inline <svg> Markdown block into a
// raw block that keeps the original markup verbatim. It only accepts markup
// that svgnative.Prepare can repair and lay out; anything else keeps the
// previous raw-text behavior.
func tryImportInlineSVGBlock(raw string, indent int, nextID func() string) (*document.Block, bool) {
	if !svgnative.LooksLikeBlockSVG(raw) {
		return nil, false
	}
	if _, err := svgnative.Prepare(raw); err != nil {
		return nil, false
	}
	b := &document.Block{
		ID:     nextID(),
		Kind:   "raw",
		Indent: indent,
		Runs:   []document.Run{{Text: raw}},
	}
	return b, true
}

func (e *Editor) inlineSVGEntryFor(b *document.Block) *inlineSVGEntry {
	if !isInlineSVGBlock(b) {
		return nil
	}
	source := b.Text()
	entry := e.inlineSVGs[b.ID]
	if entry != nil && entry.source == source {
		return entry
	}
	entry = &inlineSVGEntry{source: source}
	entry.prepared, entry.prepareErr = svgnative.Prepare(source)
	if e.inlineSVGs == nil {
		e.inlineSVGs = make(map[string]*inlineSVGEntry)
	}
	e.inlineSVGs[b.ID] = entry
	return entry
}

// inlineSVGDisplay returns the parsed vector tree for b at its design size.
func (e *Editor) inlineSVGDisplay(b *document.Block) (*ui.SVG, error) {
	return e.inlineSVGDisplayAt(b, 1)
}

// inlineSVGDisplayForWidth returns the vector tree for b with non-scaling
// strokes baked for a display width. Strokes are kept within a 5% scale bucket
// so window resizing does not reparse large SVGs for every pixel.
func (e *Editor) inlineSVGDisplayForWidth(b *document.Block, width float32) (*ui.SVG, error) {
	scale := 1.0
	if entry := e.inlineSVGEntryFor(b); entry != nil && entry.prepared.Width > 0 && width > 0 {
		scale = float64(width) / entry.prepared.Width
	}
	return e.inlineSVGDisplayAt(b, scale)
}

// inlineSVGDisplayAt returns the parsed vector tree for b. Parsing happens on
// first use (visible paint or export), while layout only needs the design size
// from Prepare.
func (e *Editor) inlineSVGDisplayAt(b *document.Block, scale float64) (*ui.SVG, error) {
	entry := e.inlineSVGEntryFor(b)
	if entry == nil {
		return nil, nil
	}
	if entry.prepareErr != nil {
		return nil, entry.prepareErr
	}
	if !(scale > 0) || math.IsNaN(scale) || math.IsInf(scale, 0) {
		scale = 1
	}
	key := int(math.Round(scale * 20))
	if key < 1 {
		key = 1
	}
	if svg := entry.displays[key]; svg != nil {
		return svg, nil
	}
	xml := entry.prepared.XML
	if key != 20 {
		var err error
		xml, err = svgnative.BakeNonScalingStrokes(entry.prepared.XML, float64(key)/20)
		if err != nil {
			return nil, err
		}
	}
	svg, err := ui.ParseSVG(svgnative.StaticReducedMotion([]byte(xml)))
	if err != nil {
		return nil, err
	}
	if entry.displays == nil {
		entry.displays = make(map[int]*ui.SVG)
	}
	if len(entry.displays) >= 8 {
		clear(entry.displays)
	}
	entry.displays[key] = svg
	return svg, nil
}

// layoutInlineSVGBlock computes the SVG block's row from its viewBox without
// shaping the (large) markup as text, and appends the row to the layout. It
// mirrors the natural, column-bounded sizing images use: small diagrams keep
// their design size, wide ones shrink to the column, and page zoom scales them.
func (e *Editor) layoutInlineSVGBlock(b *document.Block, leaf document.Leaf, x, y, w float32, entry *inlineSVGEntry) float32 {
	z := e.zoomFactor()
	iw, ih := float32(entry.prepared.Width), float32(entry.prepared.Height)
	const topPad, bottomPad = float32(16), float32(18)
	scale := min(z, w/max(1, iw))
	pw, ph := min(w, iw*scale), ih*scale
	if pw <= 0 || ph <= 0 {
		pw, ph = w, w*0.5625
	}
	row := row{
		leafRevision:  e.Revision(),
		leaf:          leaf,
		rect:          ui.Rect{X: x, Y: y, W: w, H: topPad + ph + bottomPad},
		x:             x,
		y:             y + topPad,
		inlineSVG:     true,
		inlineSVGRect: ui.Rect{X: x, Y: y + topPad, W: pw, H: ph},
	}
	e.rows = append(e.rows, row)
	return row.rect.H
}

func (e *Editor) paintInlineSVG(p *ui.Painter, bounds ui.Rect, r row, t *ui.Theme, dx, dy float32) {
	rect := r.inlineSVGRect
	rect.X += bounds.X + dx
	rect.Y += bounds.Y + dy
	svg, err := e.inlineSVGDisplayForWidth(r.leaf.Block, rect.W)
	if err != nil || svg == nil {
		if !e.printing {
			p.Fill(rect, e.page.CodeFill, 8)
			p.Border(rect, e.page.CodeBorder, 1, 8)
			msg := i18n.T("无法显示 SVG")
			l := e.cachedTextLayout(msg, textlayout.Font{Family: "system-ui", Size: 13})
			l.Draw(p, rect.X+14, rect.Y+12, e.page.Caption)
		}
		return
	}
	p.Image(svg, rect, ui.Contain)
}
