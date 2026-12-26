package editor

import (
	"fmt"
	"runtime"
	"time"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// editorTextInput adapts Editor to ui.TextInputClient and ui.TextInputOptions so
// touch browsing and read-only phone views can suppress the Android soft keyboard
// without blocking desktop read-only typing notices.
type editorTextInput struct{ *Editor }

var (
	_ ui.TextInputClient          = editorTextInput{}
	_ ui.TextInputSelectionSetter = editorTextInput{}
	_ ui.TextInputOptions         = editorTextInput{}
)

func (t editorTextInput) NoInputMethod() bool { return false }

func (t editorTextInput) ReadOnly() bool { return t.Editor.suppressSoftKeyboard() }

func (e *Editor) suppressSoftKeyboard() bool {
	if e.phone || e.touch.active() || e.touch.suppressIME {
		return e.ReadOnly || !e.touch.imeAllowed
	}
	return false
}

type touchPhase uint8

const (
	touchIdle touchPhase = iota
	touchPending
	touchScrollDocY
	touchScrollCodeX
	touchHandleDrag
)

const (
	// touchSlopDIP matches mygo's touch slop so the framework cancels its
	// long-press timer before the editor transitions into a scroll gesture.
	touchSlopDIP      float32 = 8
	touchHandleRadius float32 = 9
	touchHandleReach  float32 = 22
)

type touchVelSample struct {
	tSec float64
	y    float32
}

// touchMoveUndo records the single pre-move scroll/selection snapshot so a
// synthetic (0, 0) PointerMove emitted by mygo right before PointerCancel
// (mygo/ui/touch.go:732-743, ui/input.go:1100-1106) can be rolled back cleanly.
type touchMoveUndo struct {
	valid    bool
	win      ui.Point
	docY     float32
	codeID   string
	codeX    float32
	codeY    float32
	hasCodeX bool
	hasCodeY bool
	imageID  string
	imageY   float32
	hasImgY  bool
	anchor   int
	caret    int
	hasSel   bool
}

type touchState struct {
	phase              touchPhase
	replaying          bool
	imeAllowed         bool
	suppressIME        bool
	tapWantsIME        bool
	stoppedFling       bool
	suppressImageClick bool
	fromImage          bool
	lastInnerOnly      bool
	hadSelPill         bool
	imageID            string
	codeID             string
	codeStartX         float32
	downEv             canvasinput.Event
	downWin            ui.Point
	lastWin            ui.Point
	lockWin            ui.Point
	lastDownDoc        ui.Point
	handleEnd          bool

	velRing  [12]touchVelSample
	velHead  int
	velCount int
	velMono  bool
	undo     touchMoveUndo
}

func (st *touchState) active() bool { return st.phase != touchIdle }

func (st *touchState) scrolling() bool {
	return st.phase == touchScrollDocY || st.phase == touchScrollCodeX
}

func (st *touchState) resetGesture() {
	st.phase = touchIdle
	st.stoppedFling = false
	st.fromImage = false
	st.lastInnerOnly = false
	st.hadSelPill = false
	st.imageID = ""
	st.codeID = ""
	st.codeStartX = 0
	st.downEv = canvasinput.Event{}
	st.downWin = ui.Point{}
	st.lastWin = ui.Point{}
	st.lockWin = ui.Point{}
	st.handleEnd = false
	st.velHead = 0
	st.velCount = 0
	st.velMono = false
	st.undo = touchMoveUndo{}
}

func (st *touchState) recordVel(y float32, evTimeMs float64, fallback time.Time) {
	if st.velCount == 0 {
		st.velMono = evTimeMs > 0
	}
	var tSec float64
	if st.velMono {
		if evTimeMs <= 0 {
			return
		}
		tSec = evTimeMs / 1000.0
	} else {
		if fallback.IsZero() {
			return
		}
		tSec = float64(fallback.UnixNano()) / 1e9
	}
	if st.velCount > 0 {
		prevIdx := (st.velHead - 1 + len(st.velRing)) % len(st.velRing)
		if tSec <= st.velRing[prevIdx].tSec {
			st.velRing[prevIdx].y = y
			return
		}
	}
	st.velRing[st.velHead] = touchVelSample{tSec: tSec, y: y}
	st.velHead = (st.velHead + 1) % len(st.velRing)
	if st.velCount < len(st.velRing) {
		st.velCount++
	}
}

func (st *touchState) velocityY(nowMs float64, fallback time.Time) float32 {
	if st.velCount < 2 {
		return 0
	}
	newestIdx := (st.velHead - 1 + len(st.velRing)) % len(st.velRing)
	newest := st.velRing[newestIdx]
	nowSec := newest.tSec
	cutoff := 0.04
	if st.velMono {
		if nowMs > 0 {
			nowSec = nowMs / 1000.0
		}
	} else {
		cutoff = 0.10
		if !fallback.IsZero() {
			nowSec = float64(fallback.UnixNano()) / 1e9
		}
	}
	if nowSec-newest.tSec > cutoff {
		return 0
	}
	const horizon = 0.10
	prevSample := newest
	oldest := newest
	for i := 1; i < st.velCount; i++ {
		idx := (newestIdx - i + len(st.velRing)) % len(st.velRing)
		sample := st.velRing[idx]
		if newest.tSec-sample.tSec > horizon || prevSample.tSec-sample.tSec > cutoff {
			break
		}
		oldest = sample
		prevSample = sample
	}
	dt := newest.tSec - oldest.tSec
	if dt < 0.001 {
		return 0
	}
	vel := -(newest.y - oldest.y) / float32(dt)
	if vel > 6000 {
		vel = 6000
	} else if vel < -6000 {
		vel = -6000
	}
	if abs32(vel) < 80 {
		return 0
	}
	return vel
}

func (e *Editor) isTouchPointer(ptr ui.PointerType) bool {
	return ptr == ui.PointerTouch || (e.phone && runtime.GOOS != "android")
}

func (e *Editor) isTouchInput(ev canvasinput.Event) bool {
	return e.isTouchPointer(ev.Pointer)
}

func (e *Editor) touchWindowPoint(ev canvasinput.Event) ui.Point {
	if ev.HasWindow || ev.Window != (ui.Point{}) {
		return ev.Window
	}
	if e.mount != nil && e.mount.surface.Valid() {
		b := e.surfaceBounds(e.mount.surface)
		return ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y}
	}
	return ui.Point{X: ev.X, Y: ev.Y}
}

func (e *Editor) captureTouchMoveUndo(win ui.Point, captureSel bool) {
	u := touchMoveUndo{
		valid:   true,
		win:     win,
		docY:    e.Scroll.Y(),
		codeID:  e.touch.codeID,
		imageID: e.touch.imageID,
		anchor:  e.Anchor,
		caret:   e.Caret,
		hasSel:  captureSel,
	}
	if u.codeID != "" {
		if x, ok := e.codeScrollX[u.codeID]; ok {
			u.codeX, u.hasCodeX = x, true
		} else {
			u.hasCodeX = true
		}
		if y, ok := e.codeScrollY[u.codeID]; ok {
			u.codeY, u.hasCodeY = y, true
		} else {
			u.hasCodeY = true
		}
	}
	if u.imageID != "" {
		if y, ok := e.imageScrollY[u.imageID]; ok {
			u.imageY, u.hasImgY = y, true
		} else {
			u.hasImgY = true
		}
	}
	e.touch.undo = u
}

func (e *Editor) rollbackSyntheticCancelMove(win ui.Point) {
	u := e.touch.undo
	if !u.valid || u.win != (ui.Point{}) || win != (ui.Point{}) {
		return
	}
	if e.Scroll.Y() != u.docY {
		e.Scroll.SetY(u.docY)
	}
	if u.hasCodeX && u.codeID != "" && e.codeScrollX != nil {
		e.codeScrollX[u.codeID] = u.codeX
	}
	if u.hasCodeY && u.codeID != "" && e.codeScrollY != nil {
		e.codeScrollY[u.codeID] = u.codeY
	}
	if u.hasImgY && u.imageID != "" && e.imageScrollY != nil {
		e.imageScrollY[u.imageID] = u.imageY
	}
	if u.hasSel && (e.Anchor != u.anchor || e.Caret != u.caret) {
		e.SetSelection(u.anchor, u.caret)
	}
}

func (e *Editor) handleTouchInput(ev canvasinput.Event, read func() string, write func(string), open func(string)) bool {
	if e.touch.replaying {
		return false
	}
	switch ev.Kind {
	case canvasinput.PointerDown:
		if ev.Button != 0 || !e.isTouchInput(ev) {
			return false
		}
		if !e.phone {
			e.touch.suppressIME = true
		}
		e.touch.lastDownDoc = ui.Point{X: ev.X, Y: ev.Y}
		e.outlineState.jump = outlineJump{}
		stopped := e.stopTouchFling()
		if !stopped && e.phone && e.Anchor != e.Caret && ev.Clicks <= 1 && e.suppressSoftKeyboard() {
			if endHandle, ok := e.touchHandleAt(ev.X, ev.Y); ok {
				e.touch.resetGesture()
				e.touch.phase = touchHandleDrag
				e.touch.handleEnd = endHandle
				e.touch.hadSelPill = e.phoneSelectionBarVisible()
				lo, hi := min(e.Anchor, e.Caret), max(e.Anchor, e.Caret)
				if endHandle {
					e.SetSelection(lo, hi)
				} else {
					e.SetSelection(hi, lo)
				}
				e.dragging = false
				e.reveal = false
				return true
			}
		}
		if !stopped && ev.Clicks >= 2 {
			e.touch.resetGesture()
			return false
		}
		win := e.touchWindowPoint(ev)
		e.touch.resetGesture()
		e.touch.phase = touchPending
		e.touch.stoppedFling = stopped
		e.touch.downEv = ev
		e.touch.downWin = win
		e.touch.lastWin = win
		e.touch.lockWin = win
		e.touch.codeID = e.codeCardAt(ev.X, ev.Y)
		e.touch.hadSelPill = e.phoneSelectionBarVisible()
		e.touch.recordVel(win.Y, ev.EventTime, ev.Time)
		return true

	case canvasinput.PointerMove:
		if !e.touch.active() {
			return false
		}
		if ev.Button < 0 {
			// Ignore unpressed hover moves while a touch gesture is active.
			return true
		}
		win := e.touchWindowPoint(ev)
		e.captureTouchMoveUndo(win, e.touch.phase == touchHandleDrag)
		switch e.touch.phase {
		case touchHandleDrag:
			e.updateTouchHandleDrag(ev.X, ev.Y)
			return true
		case touchPending:
			dx, dy := win.X-e.touch.downWin.X, win.Y-e.touch.downWin.Y
			if dx*dx+dy*dy < touchSlopDIP*touchSlopDIP {
				e.touch.lastWin = win
				e.touch.recordVel(win.Y, ev.EventTime, ev.Time)
				return true
			}
			e.touch.recordVel(win.Y, ev.EventTime, ev.Time)
			if abs32(dx) > abs32(dy)*1.2 && e.touch.codeID != "" {
				if idx, ok := e.rowIDs[e.touch.codeID]; ok {
					_, _, availW, contentW, scrollX, noWrap := e.codeScrollFor(*e.indexedRow(idx))
					if noWrap && contentW > availW+1 {
						lockX := win.X
						if abs32(dx) > touchSlopDIP {
							if dx > 0 {
								lockX = e.touch.downWin.X + touchSlopDIP
							} else {
								lockX = e.touch.downWin.X - touchSlopDIP
							}
						}
						e.touch.lockWin = ui.Point{X: lockX, Y: win.Y}
						e.touch.lastWin = win
						e.touch.phase = touchScrollCodeX
						e.touch.codeStartX = scrollX
						e.setCodeScrollX(e.touch.codeID, scrollX-(win.X-lockX), contentW-availW)
						if e.touch.hadSelPill {
							e.invalidate()
						}
						return true
					}
				}
			}
			anchorY := win.Y
			if abs32(dy) > touchSlopDIP {
				if dy > 0 {
					anchorY = e.touch.downWin.Y + touchSlopDIP
				} else {
					anchorY = e.touch.downWin.Y - touchSlopDIP
				}
			}
			e.touch.lockWin = ui.Point{X: win.X, Y: anchorY}
			e.touch.lastWin = win
			e.touch.phase = touchScrollDocY
			if stepY := -(win.Y - anchorY); stepY != 0 {
				e.applyTouchVerticalScroll(stepY)
			}
			if e.touch.hadSelPill {
				e.invalidate()
			}
			return true
		case touchScrollCodeX:
			e.touch.lastWin = win
			if idx, ok := e.rowIDs[e.touch.codeID]; ok {
				_, _, availW, contentW, _, noWrap := e.codeScrollFor(*e.indexedRow(idx))
				if noWrap && contentW > availW+1 {
					e.setCodeScrollX(e.touch.codeID, e.touch.codeStartX-(win.X-e.touch.lockWin.X), contentW-availW)
				}
			}
			return true
		case touchScrollDocY:
			stepY := -(win.Y - e.touch.lastWin.Y)
			e.touch.lastWin = win
			e.touch.recordVel(win.Y, ev.EventTime, ev.Time)
			e.applyTouchVerticalScroll(stepY)
			return true
		}

	case canvasinput.PointerUp:
		if !e.touch.active() {
			return false
		}
		phase := e.touch.phase
		stoppedFling := e.touch.stoppedFling
		downEv := e.touch.downEv
		hadSelPill := e.touch.hadSelPill
		fromImage := e.touch.fromImage
		if ev.Canceled {
			e.rollbackSyntheticCancelMove(e.touchWindowPoint(ev))
			e.touch.resetGesture()
			if hadSelPill || phase == touchHandleDrag {
				e.invalidate()
			}
			return true
		}
		switch phase {
		case touchHandleDrag:
			e.touch.resetGesture()
			e.invalidate()
			return true
		case touchScrollCodeX:
			e.touch.resetGesture()
			if hadSelPill {
				e.invalidate()
			}
			return true
		case touchScrollDocY:
			win := e.touchWindowPoint(ev)
			if stepY := -(win.Y - e.touch.lastWin.Y); stepY != 0 {
				e.applyTouchVerticalScroll(stepY)
				e.touch.recordVel(win.Y, ev.EventTime, ev.Time)
			}
			innerOnly := e.touch.lastInnerOnly
			velY := e.touch.velocityY(ev.EventTime, ev.Time)
			e.touch.resetGesture()
			if !innerOnly && velY != 0 {
				e.startTouchFling(velY)
			}
			if hadSelPill && !e.scrollGlide.active {
				e.invalidate()
			}
			return true
		case touchPending:
			e.touch.resetGesture()
			if stoppedFling {
				if fromImage {
					e.touch.suppressImageClick = true
				}
				if hadSelPill {
					e.invalidate()
				}
				return true
			}
			if fromImage {
				return true
			}
			e.touch.replaying = true
			e.touch.tapWantsIME = false
			defer func() {
				e.touch.replaying = false
				e.touch.tapWantsIME = false
			}()
			e.pointer = ui.Point{X: downEv.X, Y: downEv.Y}
			upEv := ev
			upEv.Kind = canvasinput.PointerUp
			upEv.X, upEv.Y = downEv.X, downEv.Y
			upEv.Canceled = false
			downEv.Time = ev.Time
			e.input(downEv, read, write, open)
			e.input(upEv, read, write, open)
			if e.touch.tapWantsIME && !e.ReadOnly {
				e.touch.imeAllowed = true
				e.touch.suppressIME = false
			}
			return true
		}
	}
	return false
}

// handleImageTouchPointer routes touch gestures originating on an image overlay
// into the editor's unified vertical scroll and fling state machine.
func (e *Editor) handleImageTouchPointer(id string, ev ui.PointerEvent) {
	now := time.Time{}
	if e.services != nil {
		now = e.services.Now()
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks >= 2 {
			e.touch.resetGesture()
			e.touch.suppressImageClick = false
			return
		}
		if !e.phone {
			e.touch.suppressIME = true
		}
		e.outlineState.jump = outlineJump{}
		stopped := e.stopTouchFling()
		e.touch.resetGesture()
		e.touch.phase = touchPending
		e.touch.fromImage = true
		e.touch.imageID = id
		e.touch.stoppedFling = stopped
		e.touch.suppressImageClick = stopped
		e.touch.downWin = ev.Window
		e.touch.lastWin = ev.Window
		e.touch.lockWin = ev.Window
		e.touch.hadSelPill = e.phoneSelectionBarVisible()
		e.touch.recordVel(ev.Window.Y, ev.Time, now)
	case ui.PointerMove:
		if !e.touch.active() || !e.touch.fromImage {
			return
		}
		e.captureTouchMoveUndo(ev.Window, false)
		switch e.touch.phase {
		case touchPending:
			dx, dy := ev.Window.X-e.touch.downWin.X, ev.Window.Y-e.touch.downWin.Y
			if dx*dx+dy*dy < touchSlopDIP*touchSlopDIP {
				e.touch.lastWin = ev.Window
				e.touch.recordVel(ev.Window.Y, ev.Time, now)
				return
			}
			anchorY := ev.Window.Y
			if abs32(dy) > touchSlopDIP {
				if dy > 0 {
					anchorY = e.touch.downWin.Y + touchSlopDIP
				} else {
					anchorY = e.touch.downWin.Y - touchSlopDIP
				}
			}
			e.touch.phase = touchScrollDocY
			e.touch.suppressImageClick = true
			e.touch.lockWin = ui.Point{X: ev.Window.X, Y: anchorY}
			e.touch.lastWin = ev.Window
			e.touch.recordVel(ev.Window.Y, ev.Time, now)
			if stepY := -(ev.Window.Y - anchorY); stepY != 0 {
				e.applyTouchVerticalScroll(stepY)
			}
			if e.touch.hadSelPill {
				e.invalidate()
			}
		case touchScrollDocY:
			stepY := -(ev.Window.Y - e.touch.lastWin.Y)
			e.touch.lastWin = ev.Window
			e.touch.recordVel(ev.Window.Y, ev.Time, now)
			e.applyTouchVerticalScroll(stepY)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !e.touch.active() || !e.touch.fromImage {
			return
		}
		phase := e.touch.phase
		hadSelPill := e.touch.hadSelPill
		if ev.Kind == ui.PointerCancel {
			e.rollbackSyntheticCancelMove(ev.Window)
			e.touch.suppressImageClick = false
			e.touch.resetGesture()
			if hadSelPill {
				e.invalidate()
			}
			return
		}
		if phase == touchScrollDocY {
			if stepY := -(ev.Window.Y - e.touch.lastWin.Y); stepY != 0 {
				e.applyTouchVerticalScroll(stepY)
				e.touch.recordVel(ev.Window.Y, ev.Time, now)
			}
			innerOnly := e.touch.lastInnerOnly
			velY := e.touch.velocityY(ev.Time, now)
			e.touch.resetGesture()
			if !innerOnly && velY != 0 {
				e.startTouchFling(velY)
			}
			if hadSelPill && !e.scrollGlide.active {
				e.invalidate()
			}
			return
		}
		e.touch.resetGesture()
		if hadSelPill {
			e.invalidate()
		}
	}
}

func (e *Editor) applyTouchVerticalScroll(stepY float32) {
	if stepY == 0 {
		return
	}
	rem := stepY
	innerScrolled := false
	if e.touch.codeID != "" {
		if idx, ok := e.rowIDs[e.touch.codeID]; ok {
			_, _, viewH, contentH, scrollY, compact := e.codeVScrollFor(*e.indexedRow(idx))
			if compact {
				maxInner := max(0, contentH-viewH)
				nextInner := min(max(0, scrollY+rem), maxInner)
				consumed := nextInner - scrollY
				if consumed != 0 {
					setScrollY(&e.codeScrollY, e.touch.codeID, nextInner, maxInner)
					rem -= consumed
					innerScrolled = true
				}
			}
		}
	} else if e.touch.imageID != "" {
		if idx, ok := e.rowIDs[e.touch.imageID]; ok {
			_, viewH, contentH, scrollY, compact := e.imageVScrollFor(*e.indexedRow(idx))
			if compact {
				maxInner := max(0, contentH-viewH)
				nextInner := min(max(0, scrollY+rem), maxInner)
				consumed := nextInner - scrollY
				if consumed != 0 {
					setScrollY(&e.imageScrollY, e.touch.imageID, nextInner, maxInner)
					rem -= consumed
					innerScrolled = true
				}
			}
		}
	}
	e.touch.lastInnerOnly = innerScrolled && abs32(rem) < 0.01
	if innerScrolled && e.touch.lastInnerOnly {
		e.repaintSurfaces()
		return
	}
	if rem == 0 {
		return
	}
	curY := e.Scroll.Y()
	maxY := e.Scroll.MaxY()
	if maxY <= 0 && e.outlineState.scrollMax > 0 {
		maxY = e.outlineState.scrollMax
	}
	nextY := min(max(0, curY+rem), maxY)
	if nextY != curY {
		e.Scroll.SetY(nextY)
		e.notifyScrollbars(0, nextY-curY)
	}
	if innerScrolled {
		e.repaintSurfaces()
	}
}

func (e *Editor) handleTouchLongPress() {
	if e.touch.scrolling() || e.touch.phase == touchHandleDrag {
		return
	}
	pt := e.touch.lastDownDoc
	e.touch.resetGesture()
	e.sync()
	if e.inSideMargin(pt.X, pt.Y) {
		return
	}
	at, ok := e.IndexForPoint(pt)
	if !ok {
		return
	}
	e.UnmarkText()
	e.clearBlocks()
	e.tableSel = tableSelection{}
	e.clearTableCellSel()
	e.dragging = false
	e.reveal = false
	e.selectWord(at)
	if e.Anchor == e.Caret && at > 0 {
		e.selectWord(at - 1)
	}
	if e.Anchor == e.Caret && at < e.Len() {
		e.selectWord(at + 1)
	}
	e.invalidate()
}

func (e *Editor) touchHandleRects() (startRect, endRect ui.Rect, ok bool) {
	if len(e.blocks.ids) > 0 || e.tableSel.ok {
		return ui.Rect{}, ui.Rect{}, false
	}
	sel := e.Selection().Range
	if sel.Start == sel.End {
		return ui.Rect{}, ui.Rect{}, false
	}
	var okA, okB bool
	startRect, _, okA = e.BoundsForRange(ui.TextInputRange{Start: sel.Start, End: sel.Start})
	endRect, _, okB = e.BoundsForRange(ui.TextInputRange{Start: sel.End, End: sel.End})
	if !okA || !okB {
		return ui.Rect{}, ui.Rect{}, false
	}
	return startRect, endRect, true
}

func (e *Editor) touchHandleAt(x, y float32) (endHandle bool, ok bool) {
	startR, endR, valid := e.touchHandleRects()
	if !valid {
		return false, false
	}
	distSq := func(px, py float32) float32 {
		dx, dy := x-px, y-py
		return dx*dx + dy*dy
	}
	reachSq := touchHandleReach * touchHandleReach
	endBaseY := endR.Y + endR.H
	startBaseY := startR.Y + startR.H
	endHit := y >= endBaseY-2
	startHit := y >= startBaseY-2
	endDist := reachSq + 1
	if endHit {
		endDist = distSq(endR.X+touchHandleRadius, endBaseY+touchHandleRadius+2)
	}
	startDist := reachSq + 1
	if startHit {
		startDist = distSq(startR.X-touchHandleRadius, startBaseY+touchHandleRadius+2)
	}
	if endDist > reachSq && startDist > reachSq {
		return false, false
	}
	if endDist <= startDist {
		return true, true
	}
	return false, true
}

func (e *Editor) updateTouchHandleDrag(x, y float32) {
	clampedY := min(max(y-12, e.Scroll.Y()), e.Scroll.Y()+e.viewport)
	at, ok := e.IndexForPoint(ui.Point{X: x, Y: clampedY})
	if !ok {
		return
	}
	if e.touch.handleEnd {
		lo := min(e.Anchor, e.Caret)
		if e.Anchor <= e.Caret {
			lo = e.Anchor
		}
		e.SetSelection(lo, max(lo+1, min(e.Len(), at)))
		return
	}
	hi := max(e.Anchor, e.Caret)
	if e.Anchor >= e.Caret {
		hi = e.Anchor
	}
	e.SetSelection(hi, min(hi-1, max(0, at)))
}

func (e *Editor) paintTouchSelectionHandles(p *ui.Painter, bounds ui.Rect, t *ui.Theme) {
	if !e.phone || e.printing || e.Anchor == e.Caret || !e.suppressSoftKeyboard() {
		return
	}
	startR, endR, ok := e.touchHandleRects()
	if !ok {
		return
	}
	color := e.page.Marker
	if color.A == 0 {
		color = t.Accent
	}
	visTop := e.Scroll.Y() - 24
	visBot := e.Scroll.Y() + e.viewport + 24
	if startR.Y+startR.H >= visTop && startR.Y <= visBot {
		paintTouchTeardrop(p, bounds.X+startR.X, bounds.Y+startR.Y+startR.H, color, -1)
	}
	if endR.Y+endR.H >= visTop && endR.Y <= visBot {
		paintTouchTeardrop(p, bounds.X+endR.X, bounds.Y+endR.Y+endR.H, color, 1)
	}
}

// paintTouchTeardrop draws an Android-style selection teardrop handle with its
// tip at (x, y), leaning left (lean = -1) or right (lean = 1).
func paintTouchTeardrop(p *ui.Painter, x, y float32, c s.Color, lean float32) {
	const r = touchHandleRadius
	cx, cy := x+lean*r, y+r
	p.Fill(ui.Rect{X: cx - r, Y: cy - r + 2, W: 2 * r, H: 2 * r}, c, r)
	var path ui.Path
	path.MoveTo(x, y).LineTo(x+lean*r*1.6, y+2).LineTo(x, y+r*1.4).Close()
	p.FillPath(&path, c)
}

func (e *Editor) phoneSelectionBarVisible() bool {
	if !e.phone || e.printing || !e.focused || len(e.blocks.ids) > 0 || e.tableSel.ok || e.Anchor == e.Caret || e.dragging || e.touch.scrolling() || e.touch.phase == touchHandleDrag || (e.scrollGlide.active && e.scrollGlide.fling) {
		return false
	}
	if e.slashOpen || e.menuOpen || e.linkOpen || e.ctxMenuOpen || e.inlineEditing != "" || e.mark != nil {
		return false
	}
	return true
}

func (e *Editor) phoneSelectionBar(surface ui.Element) {
	c := ui.Current()
	if !e.phoneSelectionBarVisible() {
		return
	}
	sel := e.Selection().Range
	first, _, ok := e.BoundsForRange(ui.TextInputRange{Start: sel.Start, End: sel.Start})
	if !ok {
		return
	}
	last, _, _ := e.BoundsForRange(ui.TextInputRange{Start: sel.End, End: sel.End})
	type action struct {
		key   string
		label string
		cmd   string
	}
	actions := make([]action, 0, 4)
	if !e.ReadOnly {
		actions = append(actions, action{"phone-sel:cut", i18n.T("剪切"), "cut"})
	}
	actions = append(actions, action{"phone-sel:copy", i18n.T("复制"), "copy"})
	if !e.ReadOnly {
		actions = append(actions, action{"phone-sel:paste", i18n.T("粘贴"), "paste"})
	}
	actions = append(actions, action{"phone-sel:all", i18n.T("全选"), "selectAll"})

	const pillH float32 = 38
	estW := float32(14)
	for i, act := range actions {
		if i > 0 {
			estW += 5
		}
		if act.cmd == "selectAll" {
			estW += 88
		} else {
			estW += 56
		}
	}
	windowW := c.Size().Peek().Width
	if windowW <= 0 {
		windowW = max(estW+16, e.width)
	}
	estW = min(estW, max(120, windowW-16))
	sb := e.surfaceBounds(surface)
	centerX := sb.X + first.X
	if first.Y == last.Y {
		centerX = sb.X + (first.X+last.X)/2
	}
	x := max(8, min(centerX-estW/2, windowW-estW-8))
	barTop := func() float32 {
		cur := e.surfaceBounds(surface)
		sy := min(max(0, e.Scroll.Y()), e.outlineState.scrollMax)
		top, bottom := cur.Y+sy, cur.Y+sy+e.viewport
		y := cur.Y + first.Y - pillH - 8
		if y < top+6 {
			y = cur.Y + last.Y + last.H + 24
			if y+pillH > bottom-6 {
				y = top + 8
			}
		}
		return y
	}
	themedOverlay(func() {
		bar := ui.Row().Key("phone-selection-bar").KeepFocus().Style(
			s.Position(s.Absolute),
			s.Left(x),
			s.Top(barTop),
			s.Height(pillH),
			s.MaxWidth(max(120, windowW-16)),
			s.Padding(0, 6),
			s.Gap(2),
			s.Align(s.Center),
		)
		panel, pal := e.glassPopover(bar)
		panel.Children(func() {
			for i, act := range actions {
				if i > 0 {
					ui.Box().Key(fmt.Sprintf("phone-sel-sep:%d", i)).Style(s.Width(1), s.Height(16), s.Background(pal.sep), s.NoShrink(true))
				}
				cmd := act.cmd
				btn := ui.ButtonBase().Key(act.key).Label(act.label).KeepFocus().Style(
					s.Height(30),
					s.Padding(0, 10),
					s.Radius(contextRowRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(pal.hoverBg)),
				)
				btn.OnClick(func() {
					e.Command(cmd, true)
				})
				btn.Children(func() {
					ui.Text(act.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(pal.text), s.SingleLine(true))
				})
			}
		})
	})
}
