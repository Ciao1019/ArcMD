package editor

import (
	"math"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/Ciao1019/ArcMD/internal/uistate"
	"github.com/egoist/mygo/ui"
)

const (
	// penSlop matches uistate.PenScrollSlop (5 DIPs) for finer stylus control.
	penSlop      = uistate.PenScrollSlop
	penBrakeSlop = uistate.PenScrollBrakeSlop
	// penLongPressDelay is how long the stylus must rest within penSlop before
	// entering text-selection mode in pen-scroll mode. Kept well below Windows'
	// ~750ms press-and-hold right-click threshold so users see immediate
	// selection feedback and can drag smoothly without triggering a context menu.
	penLongPressDelay = 260 * time.Millisecond
	penFlingDecay     = uistate.PenFlingDecay
	penFlingMinStart  = uistate.PenFlingMinStart
	penFlingStop      = uistate.PenFlingStop
	penFlingMaxVel    = uistate.PenFlingMaxVel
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
	owner           *editorMount
	phase           penGesturePhase
	axis            penPanAxis
	gen             uint64
	downEv          canvasinput.Event
	downWinX        float32
	downWinY        float32
	lastWinX        float32
	lastWinY        float32
	vel             uistate.PenVelocityTracker
	stoppedFling    bool
	selectOnDrag    bool
	hasAnchorSpan   bool
	anchorStart     int
	anchorEnd       int
	insideCompact   bool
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
	e.cancelPenLongPress()
	if e.pen.phase == penSelecting {
		e.dragging = false
		e.pendingLink = linkSpan{}
		e.pendingToggleID = ""
	}
	if e.pen.phase != penIdle {
		e.pressedCodeID = ""
	}
	e.pen = penScrollState{gen: e.pen.gen + 1}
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
		start, end := e.visibleHandleRange(y-64, y+64)
		for i := start; i < end; i++ {
			h := e.indexedHandle(i)
			if x >= h.rect.X && x <= h.rect.X+h.rect.W && y >= h.rect.Y && y <= h.rect.Y+h.rect.H {
				return true
			}
		}
		for i := range e.decorationSpace.between(y-28, y+28) {
			d := *e.indexedDecoration(i)
			if d.kind != "table" || !e.barsShown(d) {
				continue
			}
			p := ui.Point{X: x, Y: y}
			for j := 0; j+1 < len(d.cols); j++ {
				if columnBar(d, j).Contains(p) {
					return true
				}
			}
			for j := 0; j+1 < len(d.rows); j++ {
				if rowBar(d, j).Contains(p) {
					return true
				}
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

func (e *Editor) scrollPenCompact(deltaY float32) bool {
	down := e.pen.downEv
	if !e.handleCompactScrollInput(canvasinput.Event{Kind: canvasinput.Scroll, X: down.X, Y: down.Y, DY: deltaY}) {
		return false
	}
	e.invalidate()
	return true
}

func (e *Editor) applyPenDocScroll(deltaY float32) bool {
	if deltaY == 0 {
		return false
	}
	// Give the compact block under the initial press first refusal, just
	// like the wheel. Once it reaches an edge, stay with the outer page.
	if e.pen.insideCompact {
		if e.scrollPenCompact(deltaY) {
			return true
		}
		e.pen.insideCompact = false
	}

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

func isPenWordRune(r rune) bool {
	return r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
}

// penInitialSelectionRange chooses a touch-friendly initial highlight around
// at when a stylus long-press activates selection mode: ASCII words expand to
// the full word, while CJK / non-ASCII text selects the single character under
// the nib so a paragraph without spaces is not selected whole.
func (e *Editor) penInitialSelectionRange(at int) (int, int) {
	at = e.clamp(at)
	a, z := e.lineRange(at)
	if a >= z {
		return at, at
	}
	text := e.slice(a, z)
	off := ui.UTF16ByteOffset(text, min(at, z)-a)
	r, n := utf8.DecodeRuneInString(text[off:])
	if n == 0 {
		return at, at
	}
	if unicode.IsSpace(r) {
		return at, at
	}
	start, end := off, off+n
	if isPenWordRune(r) {
		for start > 0 {
			pr, pn := utf8.DecodeLastRuneInString(text[:start])
			if !isPenWordRune(pr) {
				break
			}
			start -= pn
		}
		for end < len(text) {
			nr, nn := utf8.DecodeRuneInString(text[end:])
			if !isPenWordRune(nr) {
				break
			}
			end += nn
		}
	}
	return a + ui.UTF16Len(text[:start]), a + ui.UTF16Len(text[:end])
}

// IndexForPoint snaps to the nearest caret, including in the blank space
// beyond a line. Check both adjacent clusters against the actual nib position.
func (e *Editor) penHighlightAt(at int, p ui.Point) (int, int) {
	row := e.ensureRow(e.rowSpace.nearest(p))
	if row.layout == nil {
		return at, at
	}
	p.X -= row.x
	p.Y -= row.y
	if _, _, _, _, x, nowrap := e.codeScrollFor(*row); nowrap {
		p.X += x
	}
	if _, _, _, _, y, compact := e.codeVScrollFor(*row); compact {
		p.Y += y
	}
	i := at - row.leaf.Start
	for _, start := range []int{i, row.layout.PreviousBoundary(i)} {
		end := row.layout.NextBoundary(start)
		for _, rect := range row.layout.SelectionRects(ui.TextInputRange{Start: start, End: end}) {
			if rect.Contains(p) {
				a, z := e.penInitialSelectionRange(row.leaf.Start + start)
				if z > a {
					return a, max(z, row.leaf.Start+end)
				}
				return at, at
			}
		}
	}
	return at, at
}

func (e *Editor) activatePenSelection(highlightInitial bool) {
	if e.pen.phase != penPending {
		return
	}
	e.cancelPenLongPress()
	down := e.pen.downEv
	e.pen.phase = penSelecting
	e.pen.hasAnchorSpan = false
	// A hold is a selection gesture. Replaying a click here could toggle
	// a task, insert a paragraph, or arm a link before release/cancel.
	if !e.inSideMargin(down.X, down.Y) {
		if at, ok := e.IndexForPoint(ui.Point{X: down.X, Y: down.Y}); ok {
			e.Focus()
			e.UnmarkText()
			e.clearBlocks()
			e.pendingLink = linkSpan{}
			e.pendingToggleID = ""
			e.markPop = markPopover{}
			e.startTextSelection(down, at)
			if highlightInitial {
				start, end := e.penHighlightAt(at, ui.Point{X: down.X, Y: down.Y})
				if end > start {
					e.SetSelection(start, end)
					e.pen.hasAnchorSpan = true
					e.pen.anchorStart = start
					e.pen.anchorEnd = end
				}
			}
		}
	}
	e.repaintSurfaces()
	e.invalidate()
}

func (e *Editor) extendPenAnchoredSelection(ev canvasinput.Event) bool {
	if !e.dragging {
		return false
	}
	if !e.selectionDrag.moved {
		e.selectionDrag.at = ev.Time
	}
	e.selectionDrag.moved = true
	y := min(max(ev.Y, e.Scroll.Y()), e.Scroll.Y()+e.viewport)
	e.extendSelection(ev.X, y)
	return true
}

// handlePenActive handles ongoing pen-scroll gestures (pending/panning/selecting)
// and stops fling inertia on competing user inputs.
func (e *Editor) handlePenActive(ev canvasinput.Event, read func() string, write func(string), open func(string)) (handled, stop bool) {
	if !e.penScroll || e.pen.replaying {
		return false, false
	}
	switch ev.Kind {
	case canvasinput.Scroll, canvasinput.KeyDown, canvasinput.Zoom, canvasinput.Command:
		if e.pen.phase != penSelecting {
			e.resetPenState()
		}
		return false, false
	case canvasinput.PointerDown:
		if ev.Pointer != ui.PointerPen || ev.Button != 0 || ev.Mods != 0 {
			e.resetPenState()
			return false, false
		}
		if e.pen.flingActive {
			// Tapping while a pen fling is coasting stops inertia cleanly
			// without accidentally activating links or editing controls.
			e.beginPenPending(ev, true, false)
			return true, true
		}
		if ev.Clicks >= 2 || e.pen.phase != penIdle {
			e.resetPenState()
		}
		return false, false
	case canvasinput.PointerMove:
		if ev.Button != 0 {
			return false, false
		}
		if e.pen.phase == penIdle {
			return false, false
		}
		switch e.pen.phase {
		case penPending:
			return e.handlePenPendingMove(ev, read, write, open), true
		case penPanning:
			return e.handlePenPanMove(ev), true
		case penSelecting:
			if e.pen.hasAnchorSpan {
				return e.extendPenAnchoredSelection(ev), true
			}
			return false, false
		}
		return false, false
	case canvasinput.PointerUp:
		if e.pen.phase != penIdle && (ev.Canceled || ev.Button != 0) {
			e.resetPenState()
			return true, true
		}
		if e.pen.phase != penIdle {
			e.pressedCodeID = ""
		}
		switch e.pen.phase {
		case penPending:
			return e.handlePenPendingUp(ev, read, write, open), true
		case penPanning:
			return e.handlePenPanUp(ev), true
		case penSelecting:
			e.pen.phase = penIdle
			e.pen.hasAnchorSpan = false
			return false, false
		}
		return false, false
	}
	return false, false
}

// handlePenPress intercepts primary single-tap stylus presses in pen-scroll
// mode after dedicated overlays and scrollbars have had first refusal.
func (e *Editor) handlePenPress(ev canvasinput.Event) bool {
	if e.pen.replaying || !e.penScroll {
		return false
	}
	if ev.Kind != canvasinput.PointerDown || ev.Pointer != ui.PointerPen || ev.Button != 0 || ev.Mods != 0 || ev.Clicks >= 2 {
		return false
	}
	if e.penHitsDirectControl(ev.X, ev.Y) {
		e.pen.lastTapAt = time.Time{}
		return false
	}
	wx, wy := e.penWindowPos(ev)
	double := false
	if dt := ev.Time.Sub(e.pen.lastTapAt); !e.pen.lastTapAt.IsZero() && dt >= 0 && dt <= penDoubleTapWindow {
		dx, dy := wx-e.pen.lastTapWinX, wy-e.pen.lastTapWinY
		double = dx*dx+dy*dy <= penDoubleTapRadius*penDoubleTapRadius
	}
	e.beginPenPending(ev, false, false)
	e.pen.selectOnDrag = double
	return true
}

func (e *Editor) beginPenPending(ev canvasinput.Event, stoppedFling, picture bool) {
	e.resetPenState()
	e.scrollGlide.active, e.scrollGlide.wheel = false, false
	e.outlineState.jump = outlineJump{}
	wx, wy := e.penWindowPos(ev)
	e.pen.phase = penPending
	e.pen.axis = penAxisNone
	e.pen.downEv = ev
	e.pen.downWinX, e.pen.downWinY = wx, wy
	e.pen.lastWinX, e.pen.lastWinY = wx, wy
	e.pen.vel.Reset()
	e.pen.vel.Add(ev.Time, 0, 0)
	e.pen.stoppedFling = stoppedFling
	e.pen.insideCompact = e.codeMaxHeight > 0 || e.imageMaxHeight > 0
	if picture {
		return
	}
	e.pen.codeID = e.penHorizontalCodeID(ev.X, ev.Y)

	if e.services != nil && !stoppedFling {
		gen := e.pen.gen
		e.pen.cancelLongPress = e.services.After(penLongPressDelay, func() {
			if e.pen.gen != gen || e.pen.phase != penPending {
				return
			}
			e.activatePenSelection(true)
		})
	}
}

func (e *Editor) handlePenPendingMove(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	wx, wy := e.penWindowPos(ev)
	dx := wx - e.pen.downWinX
	dy := wy - e.pen.downWinY
	slop := penSlop
	if e.pen.stoppedFling {
		// When braking active inertia to fine-tune reading position, start
		// panning immediately without waiting through the full tap slop.
		slop = penBrakeSlop
	}
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist <= slop {
		if !e.pen.stoppedFling && !ev.Time.IsZero() && !e.pen.downEv.Time.IsZero() && ev.Time.Sub(e.pen.downEv.Time) >= penLongPressDelay {
			e.activatePenSelection(true)
			return true
		}
		return true
	}
	if e.pen.selectOnDrag {
		e.activatePenSelection(false)
		return e.replayPenEvent(ev, read, write, open)
	}
	e.cancelPenLongPress()
	e.pen.phase = penPanning
	scale := (dist - slop) / dist
	stepDX, stepDY := -dx*scale, -dy*scale
	if e.pen.codeID != "" && abs32(dx) > abs32(dy)*1.2 {
		e.pen.axis = penAxisCodeX
		e.applyPenCodeScroll(stepDX)
	} else {
		e.pen.axis = penAxisDocY
		e.applyPenDocScroll(stepDY)
		e.pen.vel.Add(ev.Time, 0, stepDY)
	}
	e.pen.lastWinX, e.pen.lastWinY = wx, wy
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
		e.pen.vel.Add(ev.Time, 0, -dy)
	}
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
	e.replayPenEvent(down, read, write, open)
	if e.dragging && e.pendingLink.url == "" && e.pendingToggleID == "" && !e.pen.selectOnDrag {
		e.pen.lastTapAt = ev.Time
		e.pen.lastTapWinX, e.pen.lastTapWinY = wx, wy
	}
	e.replayPenEvent(ev, read, write, open)
	return true
}

func (e *Editor) handlePenPanUp(ev canvasinput.Event) bool {
	e.cancelPenLongPress()
	axis := e.pen.axis
	_, velY, hasVel := e.pen.vel.Velocity(ev.Time)
	e.pen.phase = penIdle
	e.pen.axis = penAxisNone
	e.pen.stoppedFling = false
	e.pen.codeID = ""
	e.pen.vel.Reset()

	if ev.Canceled || axis != penAxisDocY || !hasVel {
		return true
	}
	if y := e.Scroll.Y(); !e.pen.insideCompact && ((velY < 0 && y <= 0) || (velY > 0 && y >= e.Scroll.MaxY())) {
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
	e.pen.flingVel = uistate.ClampPenVel(velY)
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
	if c.Preferences().ReduceMotion || e.dragging || e.scrollGlide.active || e.outlineState.jump.id != "" {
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

	// A direct drag can hand off at an edge. Inertia stays in the block
	// where it started so it never unexpectedly moves the surrounding page.
	if e.pen.insideCompact {
		if !e.scrollPenCompact(dist) || abs32(e.pen.flingVel) < penFlingStop {
			e.stopPenFling()
		}
		return
	}

	baseY := curY
	if math.Abs(float64(curY-e.pen.flingLastY)) <= 1 && math.Abs(float64(e.pen.flingPendingY-curY)) > 1 {
		baseY = e.pen.flingPendingY
	}
	maxY := e.Scroll.MaxY()
	nextY := min(max(0, baseY+dist), maxY)
	if nextY == 0 || nextY == maxY || math.Abs(float64(nextY-baseY)) < 0.05 || abs32(e.pen.flingVel) < penFlingStop {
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

func (e *Editor) attachPenScroll(el ui.Element, state *ui.ScrollState, axis ...uistate.PenScrollAxis) *uistate.PenScroller {
	ax := uistate.PenScrollY
	if len(axis) > 0 {
		ax = axis[0]
	}
	return uistate.AttachPenScroll(el, state, uistate.PenScrollOptions{
		Enabled: func() bool { return e != nil && e.penScroll },
		Axis:    ax,
	})
}
