package mindmap

import (
	"fmt"
	"html"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func svgColor(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", c.R, c.G, c.B, float64(c.A)/255.0)
}

// ExportSVG lays out the mind map using the provided context and returns a
// standalone vector SVG document supporting all 48 structures and themes.
func ExportSVG(s *State, rootItem Item, items []Item, o Options) string {
	c := ui.Current()
	exportState := &State{}
	if len(s.closed) > 0 {
		exportState.closed = make(map[string]bool, len(s.closed))
		for k, v := range s.closed {
			exportState.closed[k] = v
		}
	}
	// Measure plain text nodes cleanly without rich-canvas Draw callbacks so
	// every node has exact label dimensions for vector SVG export.
	plainRoot := rootItem
	plainRoot.Draw = nil
	plainRoot.Width, plainRoot.Height = 0, 0
	plainItems := make([]Item, len(items))
	for i, it := range items {
		it.Draw = nil
		it.Width, it.Height = 0, 0
		plainItems[i] = it
	}
	exportState.layout(plainRoot, plainItems, o)

	t := c.Theme()
	nodes, ox, oy := exportState.nodes, exportState.ox, exportState.oy
	n := len(plainItems)
	pad := float32(24)
	w := exportState.Width + 2*pad
	h := exportState.Height + 2*pad
	bg := ResolveCanvasBackground(t, o)
	bgBase := effectiveBackground(t, o)
	textBase := effectiveText(t, o)
	surfaceBase := effectiveSurface(t, o)
	borderBase := effectiveBorder(t, o)
	rootFill, rootText := effectiveRootColors(t, o)
	shape := o.NodeShape
	connStyle := o.EffectiveConnector()
	cornerR := t.Space(2.25)

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.1f" height="%.1f" viewBox="0 0 %.1f %.1f">`+"\n", w, h, w, h)
	fmt.Fprintf(&b, `  <rect width="100%%" height="100%%" fill="%s"/>`+"\n", svgColor(bg))
	fmt.Fprintf(&b, `  <g transform="translate(%.2f,%.2f)" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif">`+"\n", pad, pad)

	// 0. Timeline / Fishbone spine if active
	lwScale := o.EffectiveLineWidth()
	if exportState.hasSpine {
		spineCol := bgBase.Mix(branchInkFor(t, o, 0), .68)
		fmt.Fprintf(&b, `    <line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.2f" stroke-linecap="round"/>`+"\n",
			ox+exportState.spineX0, oy+exportState.spineY, ox+exportState.spineX1, oy+exportState.spineY, svgColor(spineCol), 2.0*lwScale)
	}

	// 1. Connectors and underlines
	var drawLines func(i int)
	drawLines = func(i int) {
		nd := nodes[i]
		if !nd.shown {
			return
		}
		item := plainRoot
		if i < n {
			item = plainItems[i]
		}
		if i < n && useUnderlineLeaf(shape, item) {
			x, y := ox+nd.x, oy+nd.y+nd.h
			fmt.Fprintf(&b, `    <line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="1"/>`+"\n",
				x, y, x+nd.w, y, svgColor(branchInkFor(t, o, nd.branch).Alpha(.42)))
		}
		if i < n && exportState.closed[item.ID] {
			return
		}
		for _, j := range nd.kids {
			kid := nodes[j]
			sw := float32(1.75) * lwScale
			if i < n {
				sw = 1.15 * lwScale
			}
			stroke := svgColor(bgBase.Mix(branchInkFor(t, o, kid.branch), .72))
			if kid.timelineMain {
				targetY := kid.y
				if kid.dir == dirUp {
					targetY = kid.y + kid.h
				}
				d := timelineStemSVGPath(ox+kid.spinePrevX, ox+kid.spineAnchorX, oy+exportState.spineY, oy+targetY, connStyle, cornerR)
				fmt.Fprintf(&b, `    <path d="%s" fill="none" stroke="%s" stroke-width="%.2f" stroke-linecap="round"/>`+"\n", d, stroke, sw)
				fmt.Fprintf(&b, `    <circle cx="%.2f" cy="%.2f" r="3" fill="%s"/>`+"\n", ox+kid.spineAnchorX, oy+exportState.spineY, stroke)
				drawLines(j)
				continue
			}
			if kid.fishboneMain {
				d := fishboneRibSVGPath(ox+kid.spineAnchorX, oy+exportState.spineY, ox+kid.x, oy+kid.y+kid.h/2, connStyle, cornerR)
				fmt.Fprintf(&b, `    <path d="%s" fill="none" stroke="%s" stroke-width="%.2f" stroke-linecap="round"/>`+"\n", d, stroke, sw)
				fmt.Fprintf(&b, `    <circle cx="%.2f" cy="%.2f" r="3" fill="%s"/>`+"\n", ox+kid.spineAnchorX, oy+exportState.spineY, stroke)
				drawLines(j)
				continue
			}
			if kid.treeChild {
				trunkX := nd.x + min(float32(14), nd.w*0.25)
				d := treeElbowSVGPath(ox+trunkX, oy+nd.y+nd.h, ox+kid.x, oy+kid.y+kid.h/2, connStyle, cornerR)
				fmt.Fprintf(&b, `    <path d="%s" fill="none" stroke="%s" stroke-width="%.2f" stroke-linecap="round"/>`+"\n", d, stroke, sw)
				drawLines(j)
				continue
			}
			vertical := kid.dir == dirDown || kid.dir == dirUp
			var x0, y0, x1, y1 float32
			if vertical {
				x0 = nd.x + nd.w/2
				x1 = kid.x + kid.w/2
				if kid.dir == dirDown {
					y0, y1 = nd.y+nd.h, kid.y
				} else {
					y0, y1 = nd.y, kid.y+kid.h
				}
			} else {
				x0, x1 = nd.x+nd.w, kid.x
				if kid.left {
					x0, x1 = nd.x, kid.x+kid.w
				}
				y0, y1 = nd.y+nd.h/2, kid.y+kid.h/2
				if i < n && useUnderlineLeaf(shape, item) {
					y0 = nd.y + nd.h
				}
				if useUnderlineLeaf(shape, plainItems[j]) {
					y1 = kid.y + kid.h
				}
			}
			d := connectorSVGPath(ox+x0, oy+y0, ox+x1, oy+y1, vertical, connStyle, cornerR)
			fmt.Fprintf(&b, `    <path d="%s" fill="none" stroke="%s" stroke-width="%.2f" stroke-linecap="round"/>`+"\n", d, stroke, sw)
			drawLines(j)
		}
	}
	drawLines(n)

	// 2. Nodes and labels
	var drawNodes func(i int)
	drawNodes = func(i int) {
		nd := nodes[i]
		if !nd.shown {
			return
		}
		item := plainRoot
		if i < n {
			item = plainItems[i]
		}
		fs, wt := labelFont(t, i, plainItems)
		x, y := ox+nd.x, oy+nd.y
		textColor := textBase
		branchCol := branchInkFor(t, o, nd.branch)
		rx := roundRadiusForShape(shape, nd.h, i == n, i < n && item.Depth == 0, item.Panel)
		switch {
		case i == n:
			fmt.Fprintf(&b, `    <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s"/>`+"\n",
				x, y, nd.w, nd.h, rx, svgColor(rootFill))
			textColor = rootText
		case item.CodeBlock:
			fill := bgBase.Mix(textBase, .045).Mix(branchCol, .025)
			fmt.Fprintf(&b, `    <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s" stroke="%s" stroke-width="1"/>`+"\n",
				x, y, nd.w, nd.h, rx, svgColor(fill), svgColor(borderBase))
		case item.Depth == 0:
			if shape == ShapeDefault {
				rx = t.Space(1.5)
			}
			fmt.Fprintf(&b, `    <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s" stroke="%s" stroke-width="1"/>`+"\n",
				x, y, nd.w, nd.h, rx, svgColor(branchCol.Alpha(.10)), svgColor(branchCol.Alpha(.30)))
		case shape == ShapeRect || shape == ShapePill:
			fill := surfaceBase.Mix(branchCol, .05)
			fmt.Fprintf(&b, `    <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s" stroke="%s" stroke-width="1"/>`+"\n",
				x, y, nd.w, nd.h, rx, svgColor(fill), svgColor(branchCol.Alpha(.22)))
		}
		text := strings.TrimSpace(strings.ReplaceAll(item.Text, "\n", " "))
		fmt.Fprintf(&b, `    <text x="%.2f" y="%.2f" fill="%s" font-size="%.1f" font-weight="%d" text-anchor="middle" dominant-baseline="central">%s</text>`+"\n",
			x+nd.w/2, y+nd.h/2, svgColor(textColor), fs, wt, html.EscapeString(text))

		if i < n && len(nd.kids) > 0 && exportState.closed[item.ID] {
			color := branchCol
			pillH := max(float32(15), t.Space(3.5))
			pillW := pillH
			if nd.descendants >= 100 {
				pillW = 26
			} else if nd.descendants >= 10 {
				pillW = 20
			}
			var cx, cy float32
			switch nd.dir {
			case dirDown:
				cx = x + nd.w/2
				cy = y + nd.h + t.Space(.5) + pillH/2
			case dirUp:
				cx = x + nd.w/2
				cy = y - t.Space(.5) - pillH/2
			case dirLeft:
				cx = x - t.Space(.5) - pillW/2
				cy = y + nd.h
				if !useUnderlineLeaf(shape, item) {
					cy = y + nd.h/2
				}
			default:
				cx = x + nd.w + t.Space(.5) + pillW/2
				cy = y + nd.h
				if !useUnderlineLeaf(shape, item) {
					cy = y + nd.h/2
				}
			}
			fmt.Fprintf(&b, `    <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="%.2f" fill="%s"/>`+"\n",
				cx-pillW/2, cy-pillH/2, pillW, pillH, pillH/2, svgColor(color))
			fmt.Fprintf(&b, `    <text x="%.2f" y="%.2f" fill="%s" font-size="%.1f" font-weight="700" text-anchor="middle" dominant-baseline="central">%d</text>`+"\n",
				cx, cy, svgColor(bgBase), max(9, t.FontSize-3.5), nd.descendants)
			return
		}
		for _, j := range nd.kids {
			drawNodes(j)
		}
	}
	drawNodes(n)

	b.WriteString("  </g>\n</svg>\n")
	return b.String()
}
