package mindmap

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LayoutKind identifies the spatial arrangement of a mind map.
type LayoutKind string

const (
	LayoutLogicRight LayoutKind = "logic-right" // unidirectional right-facing logic chart
	LayoutMindMap    LayoutKind = "mindmap"     // balanced two-sided mind map
	LayoutLogicLeft  LayoutKind = "logic-left"  // unidirectional left-facing logic chart
	LayoutOrgDown    LayoutKind = "org-down"    // top-down organization chart
	LayoutOrgUp      LayoutKind = "org-up"      // bottom-up organization chart
	LayoutTimeline   LayoutKind = "timeline"    // horizontal alternating timeline
	LayoutFishbone   LayoutKind = "fishbone"    // XMind-style cause-and-effect fishbone diagram
	LayoutTree       LayoutKind = "tree"        // XMind-style indented tree chart
)

// NodeShape controls the corner geometry and framing of mind map nodes.
type NodeShape string

const (
	ShapeDefault NodeShape = ""     // built-in ArcMD look (underlined leaves)
	ShapeRect    NodeShape = "rect" // crisp rounded rectangular cards
	ShapePill    NodeShape = "pill" // soft capsule / pill nodes
)

// ConnectorStyle controls how parent-to-child branch lines are routed.
type ConnectorStyle string

const (
	ConnectorCurve   ConnectorStyle = "curve"   // smooth cubic Bezier curve
	ConnectorOrtho   ConnectorStyle = "ortho"   // sharp 90-degree orthogonal bracket
	ConnectorRounded ConnectorStyle = "rounded" // orthogonal bracket with rounded corners
)

// Theme customizes the Mind Map canvas, node surfaces, and branch palette.
type Theme struct {
	ID           string
	Name         string
	HasCanvasBg  bool
	CanvasBg     style.Color
	HasSurface   bool
	Surface      style.Color
	HasBorder    bool
	Border       style.Color
	HasText      bool
	Text         style.Color
	HasTextMuted bool
	TextMuted    style.Color
	HasAccent    bool
	Accent       style.Color
	HasRootFill  bool
	RootFill     style.Color
	HasRootText  bool
	RootText     style.Color
	BranchColors []style.Color
}

// EffectiveLayout resolves LayoutKind with backward-compatible fallback to BothSides.
func (o Options) EffectiveLayout() LayoutKind {
	switch o.Layout {
	case LayoutMindMap, LayoutLogicRight, LayoutLogicLeft, LayoutOrgDown, LayoutOrgUp, LayoutTimeline, LayoutFishbone, LayoutTree:
		return o.Layout
	}
	if o.BothSides {
		return LayoutMindMap
	}
	return LayoutLogicRight
}

// EffectiveLineWidth returns the branch stroke thickness scale clamped to [0.5, 2.2].
func (o Options) EffectiveLineWidth() float32 {
	if o.LineWidth <= 0 {
		return 1
	}
	return min(2.2, max(0.5, o.LineWidth))
}

// EffectiveConnector resolves ConnectorStyle, defaulting to smooth bezier curves.
func (o Options) EffectiveConnector() ConnectorStyle {
	switch o.Connector {
	case ConnectorOrtho, ConnectorRounded, ConnectorCurve:
		return o.Connector
	default:
		return ConnectorCurve
	}
}

// EffectiveSpacing returns horizontal and vertical spacing multipliers clamped to safe bounds.
func (o Options) EffectiveSpacing() (sx, sy float32) {
	sx, sy = o.SpacingX, o.SpacingY
	if sx <= 0 {
		sx = 1
	}
	if sy <= 0 {
		sy = 1
	}
	sx = min(2.5, max(0.4, sx))
	sy = min(2.5, max(0.4, sy))
	return sx, sy
}

// ResolveCanvasBackground returns the canvas background color for the current theme and options.
func ResolveCanvasBackground(t *ui.Theme, o Options) style.Color {
	if o.MapTheme != nil && o.MapTheme.HasCanvasBg {
		return o.MapTheme.CanvasBg
	}
	if t.Dark {
		return t.Background.Mix(t.Text, .028)
	}
	return t.Background.Mix(t.Text, .016)
}

func effectivePalette(o Options) []style.Color {
	if o.MapTheme != nil && len(o.MapTheme.BranchColors) > 0 {
		return o.MapTheme.BranchColors
	}
	return o.Colors
}

func effectiveText(t *ui.Theme, o Options) style.Color {
	if o.MapTheme != nil && o.MapTheme.HasText {
		return o.MapTheme.Text
	}
	return t.Text
}

func effectiveBackground(t *ui.Theme, o Options) style.Color {
	if o.MapTheme != nil && o.MapTheme.HasCanvasBg {
		return o.MapTheme.CanvasBg
	}
	return t.Background
}

func effectiveSurface(t *ui.Theme, o Options) style.Color {
	if o.MapTheme != nil && o.MapTheme.HasSurface {
		return o.MapTheme.Surface
	}
	return t.Surface
}

func effectiveBorder(t *ui.Theme, o Options) style.Color {
	if o.MapTheme != nil && o.MapTheme.HasBorder {
		return o.MapTheme.Border
	}
	return t.Border
}

func effectiveRootColors(t *ui.Theme, o Options) (fill, fg style.Color) {
	if o.MapTheme != nil && o.MapTheme.HasRootFill {
		fill = o.MapTheme.RootFill
	} else {
		fill = effectiveText(t, o).Mix(branchInkFor(t, o, 0), .50)
	}
	if o.MapTheme != nil && o.MapTheme.HasRootText {
		fg = o.MapTheme.RootText
	} else {
		fg = effectiveBackground(t, o)
	}
	return fill, fg
}

func branchInkFor(t *ui.Theme, o Options, k int) style.Color {
	colors := effectivePalette(o)
	base := t.Accent
	if o.MapTheme != nil && o.MapTheme.HasAccent {
		base = o.MapTheme.Accent
	}
	if o.Monochrome {
		if len(colors) > 0 {
			base = colors[0]
		}
		return effectiveText(t, o).MixOklab(base, .76)
	}
	if len(colors) > 0 {
		idx := k % len(colors)
		if idx < 0 {
			idx += len(colors)
		}
		base = colors[idx]
	}
	return effectiveText(t, o).MixOklab(base, .76)
}

type nodeDir uint8

const (
	dirRight nodeDir = iota
	dirLeft
	dirDown
	dirUp
)

// connectorPolyline generates screen-space polyline vertices connecting (x0,y0) to (x1,y1).
func connectorPolyline(x0, y0, x1, y1 float32, vertical bool, cs ConnectorStyle, cornerR float32) [][2]float32 {
	if vertical {
		dx := x1 - x0
		dy := y1 - y0
		if abs32(dx) < 1.2 {
			return [][2]float32{{x0, y0}, {x1, y1}}
		}
		midY := y0 + dy*0.48
		switch cs {
		case ConnectorOrtho:
			return [][2]float32{
				{x0, y0},
				{x0, midY},
				{x1, midY},
				{x1, y1},
			}
		case ConnectorRounded:
			r := min(cornerR, min(abs32(dx)*0.45, min(abs32(midY-y0)*0.85, abs32(y1-midY)*0.85)))
			if r < 1.2 {
				return [][2]float32{{x0, y0}, {x0, midY}, {x1, midY}, {x1, y1}}
			}
			sx := sign32(dx)
			sy := sign32(dy)
			pts := make([][2]float32, 0, 14)
			pts = append(pts, [2]float32{x0, y0})
			pts = appendQuadArc(pts, x0, midY-sy*r, x0, midY, x0+sx*r, midY, 4)
			pts = appendQuadArc(pts, x1-sx*r, midY, x1, midY, x1, midY+sy*r, 4)
			pts = append(pts, [2]float32{x1, y1})
			return pts
		default: // ConnectorCurve
			pts := make([][2]float32, 17)
			for k := range pts {
				u := float32(k) / float32(len(pts)-1)
				pts[k] = cubicPoint(x0, y0, x0, midY, x1, midY, x1, y1, u)
			}
			return pts
		}
	}

	// Horizontal axis.
	dx := x1 - x0
	dy := y1 - y0
	if abs32(dy) < 1.2 {
		return [][2]float32{{x0, y0}, {x1, y1}}
	}
	midX := x0 + dx*0.44
	switch cs {
	case ConnectorOrtho:
		return [][2]float32{
			{x0, y0},
			{midX, y0},
			{midX, y1},
			{x1, y1},
		}
	case ConnectorRounded:
		r := min(cornerR, min(abs32(dy)*0.45, min(abs32(midX-x0)*0.85, abs32(x1-midX)*0.85)))
		if r < 1.2 {
			return [][2]float32{{x0, y0}, {midX, y0}, {midX, y1}, {x1, y1}}
		}
		sx := sign32(dx)
		sy := sign32(dy)
		pts := make([][2]float32, 0, 14)
		pts = append(pts, [2]float32{x0, y0})
		pts = appendQuadArc(pts, midX-sx*r, y0, midX, y0, midX, y0+sy*r, 4)
		pts = appendQuadArc(pts, midX, y1-sy*r, midX, y1, midX+sx*r, y1, 4)
		pts = append(pts, [2]float32{x1, y1})
		return pts
	default: // ConnectorCurve
		pts := make([][2]float32, 17)
		cx := dx * 0.56
		for k := range pts {
			u := float32(k) / float32(len(pts)-1)
			pts[k] = cubicPoint(x0, y0, x0+cx, y0, x1-cx, y1, x1, y1, u)
		}
		return pts
	}
}

// timelineStemPolyline connects a point on the horizontal timeline spine at
// (anchorX, spineY) up or down to a milestone's edge at (anchorX, targetY).
func timelineStemPolyline(prevX, anchorX, spineY, targetY float32, cs ConnectorStyle, cornerR float32) [][2]float32 {
	dy := targetY - spineY
	lead := min(float32(20), max(float32(8), (anchorX-prevX)*0.32))
	startX := anchorX - lead
	if startX < prevX {
		startX = prevX
	}
	switch cs {
	case ConnectorOrtho:
		return [][2]float32{
			{anchorX, spineY},
			{anchorX, targetY},
		}
	case ConnectorRounded:
		r := min(cornerR, min(abs32(anchorX-startX)*0.85, abs32(dy)*0.65))
		if r < 1.2 {
			return [][2]float32{{anchorX, spineY}, {anchorX, targetY}}
		}
		sy := sign32(dy)
		pts := make([][2]float32, 0, 8)
		pts = append(pts, [2]float32{startX, spineY})
		pts = appendQuadArc(pts, anchorX-r, spineY, anchorX, spineY, anchorX, spineY+sy*r, 5)
		pts = append(pts, [2]float32{anchorX, targetY})
		return pts
	default: // ConnectorCurve
		pts := make([][2]float32, 13)
		for k := range pts {
			u := float32(k) / float32(len(pts)-1)
			pts[k] = cubicPoint(startX, spineY, anchorX, spineY, anchorX, spineY+dy*0.35, anchorX, targetY, u)
		}
		return pts
	}
}

// treeElbowPolyline connects a vertical parent trunk at (x0, y0) down and
// horizontally right to a child node at (x1, y1).
func treeElbowPolyline(x0, y0, x1, y1 float32, cs ConnectorStyle, cornerR float32) [][2]float32 {
	dx := x1 - x0
	dy := y1 - y0
	switch cs {
	case ConnectorOrtho:
		return [][2]float32{{x0, y0}, {x0, y1}, {x1, y1}}
	case ConnectorRounded:
		r := min(cornerR, min(abs32(dx)*0.75, abs32(dy)*0.75))
		if r < 1.2 {
			return [][2]float32{{x0, y0}, {x0, y1}, {x1, y1}}
		}
		sx, sy := sign32(dx), sign32(dy)
		pts := make([][2]float32, 0, 9)
		pts = append(pts, [2]float32{x0, y0})
		pts = appendQuadArc(pts, x0, y1-sy*r, x0, y1, x0+sx*r, y1, 5)
		pts = append(pts, [2]float32{x1, y1})
		return pts
	default: // ConnectorCurve
		pts := make([][2]float32, 13)
		for k := range pts {
			u := float32(k) / float32(len(pts)-1)
			pts[k] = cubicPoint(x0, y0, x0, y0+dy*0.82, x0+dx*0.25, y1, x1, y1, u)
		}
		return pts
	}
}

func treeElbowSVGPath(x0, y0, x1, y1 float32, cs ConnectorStyle, cornerR float32) string {
	dx, dy := x1-x0, y1-y0
	switch cs {
	case ConnectorOrtho:
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, x0, y1, x1, y1)
	case ConnectorRounded:
		r := min(cornerR, min(abs32(dx)*0.75, abs32(dy)*0.75))
		if r < 1.2 {
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, x0, y1, x1, y1)
		}
		sx, sy := sign32(dx), sign32(dy)
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f",
			x0, y0, x0, y1-sy*r, x0, y1, x0+sx*r, y1, x1, y1)
	default:
		return fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			x0, y0, x0, y0+dy*0.82, x0+dx*0.25, y1, x1, y1)
	}
}

// fishboneRibPolyline connects a point on the horizontal spine (anchorX, spineY)
// diagonally to a main bone node at (targetX, targetY).
func fishboneRibPolyline(anchorX, spineY, targetX, targetY float32, cs ConnectorStyle, cornerR float32) [][2]float32 {
	dx, dy := targetX-anchorX, targetY-spineY
	switch cs {
	case ConnectorOrtho:
		return [][2]float32{{anchorX, spineY}, {targetX, targetY}}
	case ConnectorRounded:
		// Short angled elbow with rounded join into the node's left edge.
		elbowX := targetX - min(float32(12), abs32(dx)*0.35)
		r := min(cornerR, min(abs32(targetX-elbowX)*0.85, abs32(dy)*0.45))
		if r < 1.2 {
			return [][2]float32{{anchorX, spineY}, {elbowX, targetY}, {targetX, targetY}}
		}
		pts := make([][2]float32, 0, 9)
		pts = append(pts, [2]float32{anchorX, spineY})
		pts = appendQuadArc(pts, elbowX-r*0.5, targetY-sign32(dy)*r, elbowX, targetY, elbowX+r, targetY, 5)
		pts = append(pts, [2]float32{targetX, targetY})
		return pts
	default: // ConnectorCurve
		pts := make([][2]float32, 13)
		for k := range pts {
			u := float32(k) / float32(len(pts)-1)
			pts[k] = cubicPoint(anchorX, spineY, anchorX+dx*0.22, spineY+dy*0.72, targetX-dx*0.35, targetY, targetX, targetY, u)
		}
		return pts
	}
}

func fishboneRibSVGPath(anchorX, spineY, targetX, targetY float32, cs ConnectorStyle, cornerR float32) string {
	dx, dy := targetX-anchorX, targetY-spineY
	switch cs {
	case ConnectorOrtho:
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", anchorX, spineY, targetX, targetY)
	case ConnectorRounded:
		elbowX := targetX - min(float32(12), abs32(dx)*0.35)
		r := min(cornerR, min(abs32(targetX-elbowX)*0.85, abs32(dy)*0.45))
		if r < 1.2 {
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", anchorX, spineY, elbowX, targetY, targetX, targetY)
		}
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f",
			anchorX, spineY, elbowX-r*0.5, targetY-sign32(dy)*r, elbowX, targetY, elbowX+r, targetY, targetX, targetY)
	default:
		return fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			anchorX, spineY, anchorX+dx*0.22, spineY+dy*0.72, targetX-dx*0.35, targetY, targetX, targetY)
	}
}

// connectorSVGPath builds a crisp SVG path d attribute matching connectorPolyline.
func connectorSVGPath(x0, y0, x1, y1 float32, vertical bool, cs ConnectorStyle, cornerR float32) string {
	if vertical {
		dx := x1 - x0
		dy := y1 - y0
		if abs32(dx) < 1.2 {
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", x0, y0, x1, y1)
		}
		midY := y0 + dy*0.48
		switch cs {
		case ConnectorOrtho:
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, x0, midY, x1, midY, x1, y1)
		case ConnectorRounded:
			r := min(cornerR, min(abs32(dx)*0.45, min(abs32(midY-y0)*0.85, abs32(y1-midY)*0.85)))
			if r < 1.2 {
				return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, x0, midY, x1, midY, x1, y1)
			}
			sx, sy := sign32(dx), sign32(dy)
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f",
				x0, y0,
				x0, midY-sy*r, x0, midY, x0+sx*r, midY,
				x1-sx*r, midY, x1, midY, x1, midY+sy*r,
				x1, y1)
		default:
			return fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f", x0, y0, x0, midY, x1, midY, x1, y1)
		}
	}

	dx := x1 - x0
	dy := y1 - y0
	if abs32(dy) < 1.2 {
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", x0, y0, x1, y1)
	}
	midX := x0 + dx*0.44
	switch cs {
	case ConnectorOrtho:
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, midX, y0, midX, y1, x1, y1)
	case ConnectorRounded:
		r := min(cornerR, min(abs32(dy)*0.45, min(abs32(midX-x0)*0.85, abs32(x1-midX)*0.85)))
		if r < 1.2 {
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f", x0, y0, midX, y0, midX, y1, x1, y1)
		}
		sx, sy := sign32(dx), sign32(dy)
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f",
			x0, y0,
			midX-sx*r, y0, midX, y0, midX, y0+sy*r,
			midX, y1-sy*r, midX, y1, midX+sx*r, y1,
			x1, y1)
	default:
		cx := dx * 0.56
		return fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f", x0, y0, x0+cx, y0, x1-cx, y1, x1, y1)
	}
}

func timelineStemSVGPath(prevX, anchorX, spineY, targetY float32, cs ConnectorStyle, cornerR float32) string {
	dy := targetY - spineY
	lead := min(float32(20), max(float32(8), (anchorX-prevX)*0.32))
	startX := anchorX - lead
	if startX < prevX {
		startX = prevX
	}
	switch cs {
	case ConnectorOrtho:
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", anchorX, spineY, anchorX, targetY)
	case ConnectorRounded:
		r := min(cornerR, min(abs32(anchorX-startX)*0.85, abs32(dy)*0.65))
		if r < 1.2 {
			return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", anchorX, spineY, anchorX, targetY)
		}
		sy := sign32(dy)
		return fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f L%.2f,%.2f",
			startX, spineY, anchorX-r, spineY, anchorX, spineY, anchorX, spineY+sy*r, anchorX, targetY)
	default:
		return fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			startX, spineY, anchorX, spineY, anchorX, spineY+dy*0.35, anchorX, targetY)
	}
}

func appendQuadArc(dst [][2]float32, x0, y0, cx, cy, x1, y1 float32, steps int) [][2]float32 {
	for i := 0; i <= steps; i++ {
		u := float32(i) / float32(steps)
		v := 1 - u
		px := v*v*x0 + 2*u*v*cx + u*u*x1
		py := v*v*y0 + 2*u*v*cy + u*u*y1
		dst = append(dst, [2]float32{px, py})
	}
	return dst
}

func cubicPoint(x0, y0, cx0, cy0, cx1, cy1, x1, y1, u float32) [2]float32 {
	v := 1 - u
	v2, u2 := v*v, u*u
	v3, u3 := v2*v, u2*u
	return [2]float32{
		v3*x0 + 3*v2*u*cx0 + 3*v*u2*cx1 + u3*x1,
		v3*y0 + 3*v2*u*cy0 + 3*v*u2*cy1 + u3*y1,
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func sign32(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

// ParseHexColor converts a "#RRGGBB" string to style.Color.
func ParseHexColor(hex string) (style.Color, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(hex, "#"))
	if len(s) != 6 {
		return style.Color{}, false
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return style.Color{}, false
	}
	return style.RGB(r, g, b), true
}

func roundRadiusForShape(shape NodeShape, h float32, isRoot, isMain, isPanel bool) float32 {
	switch shape {
	case ShapeRect:
		if isRoot {
			return min(7, h/2)
		}
		if isMain {
			return min(6, h/2)
		}
		if isPanel {
			return 6
		}
		return min(5, h/2)
	case ShapePill:
		if isPanel {
			return 10
		}
		if isRoot || isMain {
			return h / 2
		}
		return min(h/2, 12)
	default:
		if isRoot {
			return min(18, h/2)
		}
		if isPanel {
			return 6
		}
		return float32(math.Min(float64(h/2), 6))
	}
}
