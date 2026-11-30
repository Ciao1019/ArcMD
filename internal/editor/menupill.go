package editor

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	menuPillDuration       = 90 * time.Millisecond
	menuPillFadeDuration   = 75 * time.Millisecond
	menuPillMaxGlideDist   = float32(76)
	menuPillClampOffset    = float32(20)
	menuPillStripOffset    = float32(14)
	menuPillClampAlpha     = float32(0.35)
	menuPillReanchorThresh = float32(24)
)

type glassMenuPillKey struct{}

// glassMenuPillTarget describes the highlighted item inside a single glass menu
// panel for the current frame, in panel-local DIP coordinates.
type glassMenuPillTarget struct {
	active bool
	rowID  int
	rect   ui.Rect
	color  ui.Color
	radius float32
}

// glassMenuPillState tracks the animated sliding highlight capsule for one
// open menu panel (stored via ui.Local on the panel element).
type glassMenuPillState struct {
	seenFrame bool
	panelPos  ui.Point

	hasTarget  bool
	targetRow  int
	targetRect ui.Rect
	targetCol  ui.Color
	targetRad  float32

	moving   bool
	start    time.Time
	dur      time.Duration
	fromRect ui.Rect
	fromCol  ui.Color
	fromA    float32
	toA      float32

	curRect ui.Rect
	curCol  ui.Color
	curA    float32
}

// glassMenuPanelFrame bridges Panel and Item callbacks (and parent/child
// submenu levels) during a single frame's menu build so Panel.Draw can paint
// the sliding highlight capsule behind menu row contents.
type glassMenuPanelFrame struct {
	level      int
	rowCount   int
	hasHi      bool
	hiItem     ui.Element
	hiRow      int
	hiDanger   bool
	hiColor    ui.Color
	hiRadius   float32
	hiResolved bool
	hiRect     ui.Rect
}

func (f *glassMenuPanelFrame) resolveTarget(panelRect ui.Rect, childHighlighted bool, accent, danger, parentHover ui.Color) glassMenuPillTarget {
	if f == nil || !f.hasHi {
		return glassMenuPillTarget{}
	}
	if !f.hiResolved {
		f.hiRect = f.hiItem.LayoutBounds()
		f.hiResolved = true
	}
	if f.hiRect.W <= 0 || f.hiRect.H <= 0 {
		return glassMenuPillTarget{}
	}
	col := f.hiColor
	if col.A == 0 {
		switch {
		case childHighlighted:
			col = parentHover
		case f.hiDanger:
			col = danger
		default:
			col = accent
		}
	}
	rad := f.hiRadius
	if rad <= 0 {
		rad = contextRowRadius
	}
	return glassMenuPillTarget{
		active: true,
		rowID:  f.hiRow,
		rect: ui.Rect{
			X: f.hiRect.X - panelRect.X,
			Y: f.hiRect.Y - panelRect.Y,
			W: f.hiRect.W,
			H: f.hiRect.H,
		},
		color:  col,
		radius: rad,
	}
}

func (st *glassMenuPillState) advance(now time.Time) {
	if !st.moving {
		return
	}
	elapsed := now.Sub(st.start)
	if st.dur <= 0 || elapsed >= st.dur {
		st.curRect = st.targetRect
		st.curCol = st.targetCol
		st.curA = st.toA
		st.moving = false
		return
	}
	if elapsed <= 0 {
		return
	}
	u := float32(elapsed) / float32(st.dur)
	inv := 1 - u
	k := 1 - inv*inv*inv // cubic ease-out
	st.curRect = menuPillLerpRect(st.fromRect, st.targetRect, k)
	st.curCol = menuPillMixColor(st.fromCol, st.targetCol, k)
	st.curA = st.fromA + (st.toA-st.fromA)*k
}

// step advances the pill animation to now against tgt and returns the
// panel-local rectangle, color, radius, whether anything should be painted,
// and whether another animation frame is needed.
func (st *glassMenuPillState) step(now time.Time, panelPos ui.Point, tgt glassMenuPillTarget, reduceMotion bool) (rect ui.Rect, col ui.Color, rad float32, visible bool, animating bool) {
	if tgt.active && (tgt.rect.W <= 0 || tgt.rect.H <= 0) {
		tgt.active = false
	}
	reanchored := st.seenFrame && (menuPillAbs(panelPos.X-st.panelPos.X) > menuPillReanchorThresh || menuPillAbs(panelPos.Y-st.panelPos.Y) > menuPillReanchorThresh)

	if reduceMotion || !st.seenFrame || reanchored {
		st.seenFrame = true
		st.panelPos = panelPos
		st.moving = false
		if tgt.active {
			st.hasTarget = true
			st.targetRow = tgt.rowID
			st.targetRect = tgt.rect
			st.targetCol = tgt.color
			st.targetRad = tgt.radius
			st.curRect = tgt.rect
			st.curCol = tgt.color
			st.curA = 1
			st.toA = 1
			return st.curRect, st.curCol, st.targetRad, true, false
		}
		st.hasTarget = false
		st.curA = 0
		st.toA = 0
		return ui.Rect{}, ui.Color{}, 0, false, false
	}

	st.panelPos = panelPos
	st.advance(now)

	switch {
	case !tgt.active:
		if st.hasTarget {
			st.hasTarget = false
			if st.curA > 0.005 {
				st.moving = true
				st.start = now
				st.dur = menuPillFadeDuration
				st.fromRect = st.curRect
				st.targetRect = st.curRect
				st.fromCol = st.curCol
				st.targetCol = st.curCol
				st.fromA = st.curA
				st.toA = 0
			} else {
				st.curA = 0
				st.toA = 0
				st.moving = false
			}
		}

	case !st.hasTarget:
		st.hasTarget = true
		st.targetRow = tgt.rowID
		st.targetRect = tgt.rect
		st.targetCol = tgt.color
		st.targetRad = tgt.radius
		st.toA = 1
		if st.curA <= 0.05 {
			st.fromRect = tgt.rect
			st.curRect = tgt.rect
			st.fromCol = tgt.color
			st.curCol = tgt.color
			st.fromA = menuPillClampAlpha
			st.curA = menuPillClampAlpha
			st.start = now
			st.dur = menuPillFadeDuration
			st.moving = true
		} else {
			st.beginMove(now, tgt)
		}

	case tgt.rowID == st.targetRow:
		// Track scroll or layout adjustments immediately while staying on the
		// same highlighted row so the capsule never lags behind scrolling.
		dx := tgt.rect.X - st.targetRect.X
		dy := tgt.rect.Y - st.targetRect.Y
		if dx != 0 || dy != 0 || tgt.rect.W != st.targetRect.W || tgt.rect.H != st.targetRect.H {
			st.targetRect = tgt.rect
			if st.moving {
				st.fromRect.X += dx
				st.fromRect.Y += dy
				st.curRect.X += dx
				st.curRect.Y += dy
			} else {
				st.curRect = tgt.rect
			}
		}
		st.targetRad = tgt.radius
		if tgt.color != st.targetCol {
			st.fromRect = st.curRect
			st.fromCol = st.curCol
			st.fromA = st.curA
			st.targetCol = tgt.color
			st.toA = 1
			st.start = now
			st.dur = menuPillDuration
			st.moving = true
		}

	default:
		st.targetRow = tgt.rowID
		st.targetRect = tgt.rect
		st.targetCol = tgt.color
		st.targetRad = tgt.radius
		st.toA = 1
		st.beginMove(now, tgt)
	}

	if st.curA <= 0.005 || st.curRect.W <= 0 || st.curRect.H <= 0 {
		return ui.Rect{}, ui.Color{}, 0, false, st.moving
	}
	return st.curRect, menuPillScaleAlpha(st.curCol, st.curA), st.targetRad, true, st.moving
}

func (st *glassMenuPillState) beginMove(now time.Time, tgt glassMenuPillTarget) {
	dy := tgt.rect.Y - st.curRect.Y
	dx := tgt.rect.X - st.curRect.X
	dw := menuPillAbs(tgt.rect.W - st.curRect.W)

	switch {
	case menuPillAbs(dy) > menuPillMaxGlideDist && menuPillAbs(dx) < 20:
		// Jumping across multiple disabled rows or wrapping Home/End: clamp the
		// slide distance and fade in so light-mode white text never sits over
		// an uncovered light glass row while a capsule travels 200+ DIPs.
		startRect := tgt.rect
		if dy > 0 {
			startRect.Y -= menuPillClampOffset
		} else {
			startRect.Y += menuPillClampOffset
		}
		st.fromRect = startRect
		st.fromCol = tgt.color
		st.fromA = menuPillClampAlpha
	case dw > 80:
		// Transitioning between compact quick-format icon strip and full-width
		// rows: short vertical glide-in at target width keeps labels legible.
		startRect := tgt.rect
		if dy > 0 {
			startRect.Y -= menuPillStripOffset
		} else if dy < 0 {
			startRect.Y += menuPillStripOffset
		}
		st.fromRect = startRect
		st.fromCol = tgt.color
		st.fromA = menuPillClampAlpha
	default:
		st.fromRect = st.curRect
		st.fromCol = st.curCol
		st.fromA = st.curA
	}
	st.curRect = st.fromRect
	st.curCol = st.fromCol
	st.curA = st.fromA
	st.start = now
	st.dur = menuPillDuration
	st.moving = true
}

func paintGlassMenuPill(pt *ui.Painter, panelRect ui.Rect, panelRadius float32, st *glassMenuPillState, tgt glassMenuPillTarget) {
	if st == nil {
		return
	}
	rel, col, rad, visible, animating := st.step(pt.Now(), ui.Point{X: panelRect.X, Y: panelRect.Y}, tgt, pt.Preferences().ReduceMotion)
	if visible {
		clipRect := ui.Rect{
			X: panelRect.X + 1,
			Y: panelRect.Y + 1,
			W: max(panelRect.W-2, 0),
			H: max(panelRect.H-2, 0),
		}
		drawRect := ui.Rect{
			X: panelRect.X + rel.X,
			Y: panelRect.Y + rel.Y,
			W: rel.W,
			H: rel.H,
		}
		pt.Clip(clipRect, max(panelRadius-1, 0), func() {
			pt.Fill(drawRect, col, rad)
		})
	}
	if animating {
		pt.AnimationFrame()
	}
}

func menuPillAbs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func menuPillLerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{
		X: a.X + (b.X-a.X)*k,
		Y: a.Y + (b.Y-a.Y)*k,
		W: a.W + (b.W-a.W)*k,
		H: a.H + (b.H-a.H)*k,
	}
}

func menuPillMixColor(a, b ui.Color, k float32) ui.Color {
	if k <= 0 {
		return a
	}
	if k >= 1 {
		return b
	}
	aa := float32(a.A) / 255
	ba := float32(b.A) / 255
	oa := aa + (ba-aa)*k
	if oa <= 0.0001 {
		return ui.Color{}
	}
	r := (float32(a.R)*aa + (float32(b.R)*ba-float32(a.R)*aa)*k) / oa
	g := (float32(a.G)*aa + (float32(b.G)*ba-float32(a.G)*aa)*k) / oa
	bl := (float32(a.B)*aa + (float32(b.B)*ba-float32(a.B)*aa)*k) / oa
	return ui.Color{
		R: menuPillClampByte(r),
		G: menuPillClampByte(g),
		B: menuPillClampByte(bl),
		A: menuPillClampByte(oa * 255),
	}
}

func menuPillScaleAlpha(c ui.Color, scale float32) ui.Color {
	if scale >= 1 {
		return c
	}
	if scale <= 0 {
		c.A = 0
		return c
	}
	c.A = menuPillClampByte(float32(c.A) * scale)
	return c
}

func menuPillClampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(float64(v)))
}
