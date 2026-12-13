package editor

import (
	"math"
	"time"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/egoist/mygo/ui"
)

const (
	// penSlop matches touchSlop in MyGo (~1mm in DIPs) before a pen press
	// transitions from tap/long-press candidate into touch-like panning.
	penSlop = float32(8)
	// penLongPressDelay is how long the stylus must rest within penSlop before
	// entering text-selection mode in pen-scroll mode.
	penLongPressDelay = 380 * time.Millisecond
	// penFlingDecay is the per-millisecond velocity retention factor (same as
	// UIKit / MyGo touch fling deceleration).
	penFlingDecay    = 0.998
	penFlingMinStart = float32(80)
	penFlingStop     = float32(20)
	penFlingMaxVel   = float32(4000)
	// penFlingStaleMove drops fling velocity when the pen paused before lifting.
	penFlingStaleMove = 100 * time.Millisecond
	// penDoubleTapWindow / Radius allow tap-then-drag selection even when the
	// stylus nib drifts slightly beyond the OS mouse double-click box.
	penDoubleTapWindow = 380 * time.Millisecond
	penDoubleTapRadius = float32(14)
)

type penGesturePhase uint8

const (
	penIdle penGesturePhase = iota
	penPending
	penPanning
	penSelecting
)

type penPanAxis uint8

const (
	penAxisNone penPanAxis = iota
	penAxisDocY
	penAxisCodeX
)

type penScrollState struct {
	phase           penGesturePhase
	axis            penPanAxis
	gen             uint64
	downEv          canvasinput.Event
	downWinX        float32
	downWinY        float32
	lastWinX        float32
	lastWinY        float32
	lastMoveAt      time.Time
	hasVelocity     bool
	velY            float32
	stoppedFling    bool
	codeID          string
	cancelLongPress func()
	replaying       bool

	flingActive   bool
	flingVel      float32
	flingAt       time.Time
	flingLastY    float32
	flingPendingY float32

	lastTapAt   time.Time
	lastTapWinX float32
	lastTapWinY float32
}

func (e *Editor) cancelPenLongPress() {
	if e.pen.cancelLongPress != nil {
		e.pen.cancelLongPress()
		e.pen.cancelLongPress = nil
	}
}

func (e *Editor) stopPenFling() {
	e.pen.flingActive = false
	e.pen.flingVel = 0
}

func (e *Editor) resetPenState() {
	e.pen.gen++
	e.cancelPenLongPress()
	e.stopPenFling()
	e.pen.phase = penIdle
	e.pen.axis = penAxisNone
	e.pen.stoppedFling = false
	e.pen.codeID = ""
	e.pen.hasVelocity = false
	e.pen.velY = 0
}

func (e *Editor) penWindowPos(ev canvasinput.Event) (float32, float32) {
	if ev.HasWindow {
		return ev.WinX, ev.WinY
	}
	return ev.X, ev.Y - e.Scroll.Y()
}

// penHitsDirectControl reports whether a pen press landed on a dedicated
// drag handle (table column resizer or left-margin block handle) that should
// keep its native drag behavior instead of scrolling the page.
func (e *Editor) penHitsDirectControl(x, y float32) bool {
	if !e.ReadOnly {
		for ri := range e.resizers {
			r := *e.indexedResizer(ri)
			if math.Abs(float64(x-r.x)) < 5 && y >= r.y && y <= r.y+r.h {
				return true
			}
		}
		for _, h := range e.handles {
			if x >= h.rect.X && x <= h.rect.X+h.rect.W && y >= h.rect.Y && y <= h.rect.Y+h.rect.H {
				return true
			}
		}
	}
	return false
}

// penHorizontalCodeID returns the block ID of an unwrapped, horizontally
// scrollable code block under (x, y), if any.
func (e *Editor) penHorizontalCodeID(x, y float32) string {
	if len(e.codeWrapOverride)+boolToInt(e.codeNoWrap) == 0 {
		return ""
	}
	for di := range e.visibleDecorations(20) {
		d := *e.indexedDecoration(di)
		if d.kind != "code" || d.id == "" {
			continue
		}
		idx, ok := e.rowIDs[d.id]
		if !ok {
			continue
		}
		r := *e.indexedRow(idx)
		barBox, _, availW, contentW, _, noWrap := e.codeScrollFor(r)
		if !noWrap || contentW <= availW+1 {
			continue
		}
		if x >= barBox.X && x <= barBox.X+barBox.W && y >= barBox.Y && y <= barBox.Y+barBox.H {
			return d.id
		}
	}
	return ""
}

func (e *Editor) applyPenDocScroll(deltaY float32) bool {
	if deltaY == 0 {
		return false
	}
	e.scrollGlide.active = false
	e.scrollGlide.wheel = false
	e.outlineState.jump = outlineJump{}

	cur := e.Scroll.Y()
	maxY := e.Scroll.MaxY()
	next := min(max(0, cur+deltaY), maxY)
	if math.Abs(float64(next-cur)) < 0.01 {
		return false
	}
	e.Scroll.SetY(next)
	return true
}

func (e *Editor) applyPenCodeScroll(deltaX float32) bool {
	if deltaX == 0 || e.pen.codeID == "" {
		return false
	}
	idx, ok := e.rowIDs[e.pen.codeID]
	if !ok {
		return false
	}
	r := *e.indexedRow(idx)
	_, _, availW, contentW, scrollX, noWrap := e.codeScrollFor(r)
	if !noWrap || contentW <= availW+1 {
		return false
	}
	maxX := contentW - availW
	next := min(max(0, scrollX+deltaX), maxX)
	if math.Abs(float64(next-scrollX)) < 0.01 {
		return false
	}
	e.setCodeScrollX(e.pen.codeID, next, maxX)
	return true
}

func (e *Editor) replayPenEvent(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	e.pen.replaying = true
	defer func() { e.pen.replaying = false }()
	return e.input(ev, read, write, open)
}

func (e *Editor) activatePenLongPress(read func() string, write func(string), open func(string)) {
	if e.pen.phase != penPending {
		return
	}
	e.cancelPenLongPress()
	down := e.pen.downEv
	e.pen.phase = penSelecting
	e.pen.stoppedFling = false
	e.replayPenEvent(down, read, write, open)
	e.invalidate()
}

// handlePenActive handles ongoing pen-scroll gestures (pending/panning/selecting)
// and stops fling inertia on competing user inputs.
func (e *Editor) handlePenActive(ev canvasinput.Event, read func() string, write func(string), open func(string)) (handled, stop bool) {
	if e.pen.replaying {
		return false, false
	}
	switch ev.Kind {
	case canvasinput.Scroll, canvasinput.KeyDown, canvasinput.Zoom:
		e.stopPenFling()
		return false, false
	case canvasinput.PointerDown:
		if ev.Pointer != ui.PointerPen || ev.Button != 0 || ev.Mods != 0 || ev.Clicks >= 2 {
			e.resetPenState()
			return false, false
		}
		if e.pen.flingActive {
			// Tapping while a pen fling is coasting stops inertia cleanly
			// without accidentally activating links or editing controls.
			e.beginPenPending(ev, true, read, write, open)
			return true, true
		}
		return false, false
	case canvasinput.PointerMove:
		if ev.Button == -1 {
			return false, false
		}
		switch e.pen.phase {
		case penPending:
			return e.handlePenPendingMove(ev, read, write, open), true
		case penPanning:
			return e.handlePenPanMove(ev), true
		}
		return false, false
	case canvasinput.PointerUp:
		switch e.pen.phase {
		case penPending:
			return e.handlePenPendingUp(ev, read, write, open), true
		case penPanning:
			return e.handlePenPanUp(ev), true
		case penSelecting:
			e.pen.phase = penIdle
			return false, false
		}
		return false, false
	}
	return false, false
}

// handlePenPress intercepts primary single-tap stylus presses in pen-scroll
// mode after dedicated overlays and scrollbars have had first refusal.
func (e *Editor) handlePenPress(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	if e.pen.replaying || !e.penScroll {
		return false
	}
	if ev.Kind != canvasinput.PointerDown || ev.Pointer != ui.PointerPen || ev.Button != 0 || ev.Mods != 0 || ev.Clicks != 1 {
		return false
	}
	if e.penHitsDirectControl(ev.X, ev.Y) {
		return false
	}
	wx, wy := e.penWindowPos(ev)
	if !e.pen.lastTapAt.IsZero() && !ev.Time.IsZero() && ev.Time.Sub(e.pen.lastTapAt) <= penDoubleTapWindow {
		dx, dy := wx-e.pen.lastTapWinX, wy-e.pen.lastTapWinY
		if dx*dx+dy*dy <= penDoubleTapRadius*penDoubleTapRadius {
			e.pen.lastTapAt = time.Time{}
			return false
		}
	}
	e.beginPenPending(ev, false, read, write, open)
	return true
}

func (e *Editor) beginPenPending(ev canvasinput.Event, stoppedFling bool, read func() string, write func(string), open func(string)) {
	e.resetPenState()
	wx, wy := e.penWindowPos(ev)
	e.pen.phase = penPending
	e.pen.axis = penAxisNone
	e.pen.downEv = ev
	e.pen.downWinX, e.pen.downWinY = wx, wy
	e.pen.lastWinX, e.pen.lastWinY = wx, wy
	e.pen.lastMoveAt = ev.Time
	e.pen.stoppedFling = stoppedFling
	e.pen.codeID = e.penHorizontalCodeID(ev.X, ev.Y)

	if e.services != nil {
		gen := e.pen.gen
		e.pen.cancelLongPress = e.services.After(penLongPressDelay, func() {
			if e.pen.gen != gen || e.pen.phase != penPending {
				return
			}
			e.activatePenLongPress(read, write, open)
		})
	}
}

func (e *Editor) handlePenPendingMove(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	wx, wy := e.penWindowPos(ev)
	dx := wx - e.pen.downWinX
	dy := wy - e.pen.downWinY
	if dx*dx+dy*dy <= penSlop*penSlop {
		if !ev.Time.IsZero() && !e.pen.downEv.Time.IsZero() && ev.Time.Sub(e.pen.downEv.Time) >= penLongPressDelay {
			e.activatePenLongPress(read, write, open)
			return e.replayPenEvent(ev, read, write, open)
		}
		return true
	}
	e.cancelPenLongPress()
	e.pen.phase = penPanning
	if e.pen.codeID != "" && abs32(dx) > abs32(dy)*1.2 {
		e.pen.axis = penAxisCodeX
		e.applyPenCodeScroll(-dx)
	} else {
		e.pen.axis = penAxisDocY
		e.applyPenDocScroll(-dy)
		if !ev.Time.IsZero() && !e.pen.downEv.Time.IsZero() {
			if dt := ev.Time.Sub(e.pen.downEv.Time).Seconds(); dt > 0 && dt <= 0.2 {
				e.pen.velY = clampPenVel(-dy / float32(dt))
				e.pen.hasVelocity = true
			}
		}
	}
	e.pen.lastWinX, e.pen.lastWinY = wx, wy
	e.pen.lastMoveAt = ev.Time
	return true
}

func (e *Editor) handlePenPanMove(ev canvasinput.Event) bool {
	wx, wy := e.penWindowPos(ev)
	dx := wx - e.pen.lastWinX
	dy := wy - e.pen.lastWinY
	e.pen.lastWinX, e.pen.lastWinY = wx, wy

	switch e.pen.axis {
	case penAxisCodeX:
		e.applyPenCodeScroll(-dx)
	default:
		e.applyPenDocScroll(-dy)
		if !ev.Time.IsZero() && !e.pen.lastMoveAt.IsZero() {
			dt := ev.Time.Sub(e.pen.lastMoveAt)
			if dt > 0 {
				if dt > penFlingStaleMove {
					e.pen.velY = 0
					e.pen.hasVelocity = false
				} else {
					inst := clampPenVel(-dy / float32(dt.Seconds()))
					if !e.pen.hasVelocity {
						e.pen.velY = inst
						e.pen.hasVelocity = true
					} else {
						e.pen.velY = 0.65*inst + 0.35*e.pen.velY
					}
				}
			}
		}
	}
	e.pen.lastMoveAt = ev.Time
	return true
}

func (e *Editor) handlePenPendingUp(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	e.cancelPenLongPress()
	down := e.pen.downEv
	stoppedFling := e.pen.stoppedFling
	e.pen.phase = penIdle
	e.pen.axis = penAxisNone
	e.pen.stoppedFling = false
	e.pen.codeID = ""

	if ev.Canceled || stoppedFling {
		e.pen.lastTapAt = time.Time{}
		return true
	}
	wx, wy := e.penWindowPos(ev)
	e.pen.lastTapAt = ev.Time
	e.pen.lastTapWinX, e.pen.lastTapWinY = wx, wy
	e.replayPenEvent(down, read, write, open)
	e.replayPenEvent(ev, read, write, open)
	return true
}

func (e *Editor) handlePenPanUp(ev canvasinput.Event) bool {
	e.cancelPenLongPress()
	axis := e.pen.axis
	velY := e.pen.velY
	hasVel := e.pen.hasVelocity
	lastMoveAt := e.pen.lastMoveAt
	e.pen.phase = penIdle
	e.pen.axis = penAxisNone
	e.pen.stoppedFling = false
	e.pen.codeID = ""
	e.pen.hasVelocity = false
	e.pen.velY = 0

	if ev.Canceled || axis != penAxisDocY || !hasVel {
		return true
	}
	if !ev.Time.IsZero() && !lastMoveAt.IsZero() && ev.Time.Sub(lastMoveAt) > penFlingStaleMove {
		return true
	}
	if abs32(velY) < penFlingMinStart {
		return true
	}
	if c := e.services; c != nil && c.Preferences().ReduceMotion {
		return true
	}
	now := ev.Time
	if now.IsZero() && e.services != nil {
		now = e.services.Now()
	}
	e.pen.flingActive = true
	e.pen.flingVel = clampPenVel(velY)
	e.pen.flingAt = now
	e.pen.flingLastY = e.Scroll.Y()
	e.pen.flingPendingY = e.pen.flingLastY
	e.startScrollLoop()
	return true
}

func (e *Editor) stepPenFling() {
	if !e.pen.flingActive {
		return
	}
	c := ui.Current()
	if c.Preferences().ReduceMotion || e.dragging {
		e.stopPenFling()
		return
	}
	curY := e.Scroll.Y()
	if math.Abs(float64(curY-e.pen.flingLastY)) > 1 && math.Abs(float64(curY-e.pen.flingPendingY)) > 1 {
		e.stopPenFling()
		return
	}
	now := c.Now()
	dt := now.Sub(e.pen.flingAt)
	if dt <= 0 {
		return
	}
	if dt > 100*time.Millisecond {
		dt = 100 * time.Millisecond
	}
	e.pen.flingAt = now

	dtMs := float64(dt) / float64(time.Millisecond)
	decay := math.Pow(penFlingDecay, dtMs)
	k := math.Log(penFlingDecay) * 1000.0
	dist := float32(float64(e.pen.flingVel) * (decay - 1.0) / k)
	e.pen.flingVel = float32(float64(e.pen.flingVel) * decay)

	baseY := curY
	if math.Abs(float64(curY-e.pen.flingLastY)) <= 1 && math.Abs(float64(e.pen.flingPendingY-curY)) > 1 {
		baseY = e.pen.flingPendingY
	}
	maxY := e.Scroll.MaxY()
	nextY := min(max(0, baseY+dist), maxY)
	if math.Abs(float64(nextY-baseY)) < 0.05 || abs32(e.pen.flingVel) < penFlingStop {
		if math.Abs(float64(nextY-baseY)) >= 0.05 {
			e.Scroll.SetY(nextY)
		}
		e.stopPenFling()
		return
	}
	e.Scroll.SetY(nextY)
	e.pen.flingPendingY = nextY
	e.pen.flingLastY = e.Scroll.Y()
}

func clampPenVel(v float32) float32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	if v > penFlingMaxVel {
		return penFlingMaxVel
	}
	if v < -penFlingMaxVel {
		return -penFlingMaxVel
	}
	return v
}
