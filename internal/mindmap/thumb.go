package mindmap

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DrawStructureThumb draws a crisp, resolution-independent vector diagram of
// one of the 48 mind-map structure variants inside r.
func DrawStructureThumb(p *ui.Painter, r ui.Rect, layout LayoutKind, shape NodeShape, cs ConnectorStyle, rootCol, leafCol, lineCol style.Color) {
	if r.W <= 4 || r.H <= 4 {
		return
	}
	// Work inside a centered aspect-preserved box so thumbnails stay balanced.
	bw := min(r.W-10, 56)
	bh := min(r.H-8, 30)
	ox := r.X + (r.W-bw)/2
	oy := r.Y + (r.H-bh)/2
	strokeW := float32(1.35)
	cornerR := float32(3.5)

	drawNode := func(x, y, w, h float32, fill style.Color) {
		rad := float32(1.6)
		if shape == ShapePill {
			rad = h / 2
		}
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, fill, rad)
	}

	drawConn := func(x0, y0, x1, y1 float32, vertical bool) {
		pts := connectorPolyline(x0, y0, x1, y1, vertical, cs, cornerR)
		p.StrokePolyline(pts, strokeW, lineCol)
	}

	switch layout {
	case LayoutMindMap:
		rw, rh := bw*0.24, bh*0.28
		rx, ry := ox+(bw-rw)/2, oy+(bh-rh)/2
		lw, lh := bw*0.18, bh*0.17
		ys := [3]float32{oy + bh*0.12, oy + (bh-lh)/2, oy + bh*0.88 - lh}
		leftX := ox
		rightX := ox + bw - lw
		for _, ly := range ys {
			drawConn(rx, ry+rh/2, leftX+lw, ly+lh/2, false)
			drawConn(rx+rw, ry+rh/2, rightX, ly+lh/2, false)
			drawNode(leftX, ly, lw, lh, leafCol)
			drawNode(rightX, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutLogicRight:
		rw, rh := bw*0.30, bh*0.30
		rx, ry := ox+bw*0.06, oy+(bh-rh)/2
		lw, lh := bw*0.24, bh*0.19
		lx := ox + bw*0.70
		ys := [3]float32{oy + bh*0.09, oy + (bh-lh)/2, oy + bh*0.91 - lh}
		for _, ly := range ys {
			drawConn(rx+rw, ry+rh/2, lx, ly+lh/2, false)
			drawNode(lx, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutLogicLeft:
		rw, rh := bw*0.30, bh*0.30
		rx, ry := ox+bw*0.64, oy+(bh-rh)/2
		lw, lh := bw*0.24, bh*0.19
		lx := ox + bw*0.06
		ys := [3]float32{oy + bh*0.09, oy + (bh-lh)/2, oy + bh*0.91 - lh}
		for _, ly := range ys {
			drawConn(rx, ry+rh/2, lx+lw, ly+lh/2, false)
			drawNode(lx, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutOrgDown:
		rw, rh := bw*0.30, bh*0.30
		rx, ry := ox+(bw-rw)/2, oy+bh*0.06
		lw, lh := bw*0.22, bh*0.21
		ly := oy + bh*0.73
		xs := [3]float32{ox + bw*0.06, ox + (bw-lw)/2, ox + bw*0.94 - lw}
		for _, lx := range xs {
			drawConn(rx+rw/2, ry+rh, lx+lw/2, ly, true)
			drawNode(lx, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutOrgUp:
		rw, rh := bw*0.30, bh*0.30
		rx, ry := ox+(bw-rw)/2, oy+bh*0.64
		lw, lh := bw*0.22, bh*0.21
		ly := oy + bh*0.06
		xs := [3]float32{ox + bw*0.06, ox + (bw-lw)/2, ox + bw*0.94 - lw}
		for _, lx := range xs {
			drawConn(rx+rw/2, ry, lx+lw/2, ly+lh, true)
			drawNode(lx, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutTimeline:
		rw, rh := bw*0.24, bh*0.28
		rx, ry := ox+bw*0.02, oy+(bh-rh)/2
		spineY := ry + rh/2
		lw, lh := bw*0.20, bh*0.20
		// Three alternating milestones along the horizontal spine.
		m1x := ox + bw*0.36
		m2x := ox + bw*0.56
		m3x := ox + bw*0.78
		spineEnd := m3x + lw/2
		p.Line(rx+rw, spineY, spineEnd, spineY, strokeW, lineCol)

		// Top 1
		topY := oy + bh*0.08
		botY := oy + bh*0.92 - lh
		drawStem := func(prevX, cx, targetY float32) {
			pts := timelineStemPolyline(prevX, cx, spineY, targetY, cs, cornerR)
			p.StrokePolyline(pts, strokeW, lineCol)
		}
		drawStem(rx+rw, m1x+lw/2, topY+lh)
		drawStem(m1x+lw/2, m2x+lw/2, botY)
		drawStem(m2x+lw/2, m3x+lw/2, topY+lh)

		drawNode(m1x, topY, lw, lh, leafCol)
		drawNode(m2x, botY, lw, lh, leafCol)
		drawNode(m3x, topY, lw, lh, leafCol)
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutFishbone:
		rw, rh := bw*0.24, bh*0.30
		rx, ry := ox+bw*0.02, oy+(bh-rh)/2
		spineY := ry + rh/2
		lw, lh := bw*0.21, bh*0.19
		spineEnd := ox + bw*0.92
		p.Line(rx+rw, spineY, spineEnd, spineY, strokeW, lineCol)
		topY := oy + bh*0.08
		botY := oy + bh*0.92 - lh
		ribs := []struct {
			ax, tx, ty float32
		}{
			{ox + bw*0.34, ox + bw*0.44, topY},
			{ox + bw*0.50, ox + bw*0.60, botY},
			{ox + bw*0.68, ox + bw*0.77, topY},
		}
		for _, rb := range ribs {
			pts := fishboneRibPolyline(rb.ax, spineY, rb.tx, rb.ty+lh/2, cs, cornerR)
			p.StrokePolyline(pts, strokeW, lineCol)
			drawNode(rb.tx, rb.ty, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)

	case LayoutTree:
		rw, rh := bw*0.34, bh*0.25
		rx, ry := ox+bw*0.08, oy+bh*0.04
		lw, lh := bw*0.34, bh*0.18
		trunkX := rx + rw*0.28
		childX := ox + bw*0.42
		ys := [3]float32{oy + bh*0.38, oy + bh*0.60, oy + bh*0.82}
		for _, ly := range ys {
			pts := treeElbowPolyline(trunkX, ry+rh, childX, ly+lh/2, cs, cornerR)
			p.StrokePolyline(pts, strokeW, lineCol)
			drawNode(childX, ly, lw, lh, leafCol)
		}
		drawNode(rx, ry, rw, rh, rootCol)
	}
}
