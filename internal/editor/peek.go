package editor

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

// PeekTarget identifies a plain click. Exactly one of Wiki, URL and Footnote
// is set. The host resolves paths relative to the originating document.
type PeekTarget struct {
	Wiki, Heading, URL string
	Footnote           string
	Reference          int
	Point              ui.Point
	Image, Embed       bool
	Edit, OpenImage    func()
}

type peekPress struct {
	down   canvasinput.Event
	at     int
	target PeekTarget
}

func (e *Editor) peekAt(x, y float32) (PeekTarget, bool) {
	if at, back, ok := e.footnoteAtPoint(x, y); ok && !back {
		l := e.LeafAt(at)
		s := l.Block.Text()
		for _, tok := range inlineTokensInBlock(l.Block, s) {
			if tok.note != "" && l.Start+document.Len(s[:tok.start]) == at {
				if note, ok := e.notes[tok.note]; ok && note.id != "" {
					return PeekTarget{Footnote: note.id, Reference: at, Point: e.pointerWindow}, true
				}
			}
		}
	}
	if span, ok := e.linkAtPoint(x, y, false); ok && safeLinkURL(span.url) {
		u := strings.TrimSpace(span.url)
		if !strings.Contains(u, ":") && !strings.HasPrefix(u, "#") && !strings.HasPrefix(u, "//") {
			target := PeekTarget{URL: u}
			if !e.ReadOnly {
				rev := e.Revision()
				target.Edit = func() {
					if rev == e.Revision() {
						e.openLinkSpan(span)
						e.invalidate()
					}
				}
			}
			return target, true
		}
	}
	if o, r, ok := e.inlineImageAtPoint(x, y); ok && o.imageLink == "" {
		at, src := r.leaf.Start+o.start, o.image.URL
		return PeekTarget{URL: src, Image: true, OpenImage: func() {
			if e.mount != nil {
				e.openInlineImageLightbox(at, imageName(src), o.imageRes, ui.Rect{}, src, e.mount.options)
				e.invalidate()
			}
		}}, true
	}
	if name, heading := e.wikiDestination(x, y); name != "" {
		return PeekTarget{Wiki: name, Heading: heading}, true
	}
	return PeekTarget{}, false
}

// Delay caret placement until the gesture is known. A drag still selects
// from the original press, while a preview never scrolls the caret into view.
func (e *Editor) finishPeekPress(ev canvasinput.Event) bool {
	p := e.peekPress
	if p == nil {
		return false
	}
	switch ev.Kind {
	case canvasinput.PointerMove, canvasinput.PointerUp:
		dx, dy := ev.X-p.down.X, ev.Y-p.down.Y
		click := dx*dx+dy*dy <= 9
		if click && ev.Kind == canvasinput.PointerMove {
			return true
		}
		e.peekPress = nil
		if ev.Canceled {
			return true
		}
		if click && e.peek != nil {
			e.wikiHover = wikiHoverState{scroll: e.Scroll.Y()}
			e.pointerInside = false
			if e.peek(p.target) {
				e.invalidate()
				return true
			}
			if span, ok := e.linkAtPoint(ev.X, ev.Y, false); ok && !e.ReadOnly {
				e.openLinkSpan(span)
				return true
			}
		}
		e.startTextSelection(p.down, p.at)
	case canvasinput.PointerDown, canvasinput.Scroll, canvasinput.KeyDown:
		e.peekPress = nil
	}
	return false
}
