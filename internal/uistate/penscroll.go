package uistate

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// PenScrollSlop is the stylus movement threshold (DIPs) before a fresh
	// press transitions into panning. Smaller than touchSlop (8 DIP) because a
	// stylus tip is finer than a fingertip.
	PenScrollSlop = float32(5)
	// PenScrollBrakeSlop lets a stylus press that just braked active inertia
	// immediately resume fine-grained position adjustment with near-zero lag.
	PenScrollBrakeSlop = float32(1)
	// PenFlingDecay is the per-millisecond velocity retention factor. Tuned
	// shorter than mobile touch (0.998) so desktop/tablet reading stops crisply
	// without overshooting paragraphs.
	PenFlingDecay     = 0.9935
	PenFlingMinStart  = float32(180)
	PenFlingStop      = float32(25)
	PenFlingMaxVel    = float32(2200)
	PenFlingStaleMove = 75 * time.Millisecond
	penVelWindow      = 80 * time.Millisecond
	penVelMinSpan     = 12 * time.Millisecond
)

type penVelSample struct {
	from   time.Time
	at     time.Time
	dx, dy float32
}

// PenVelocityTracker estimates release velocity over a short sliding time
// window rather than a single inter-event delta, preventing tiny Windows
// pressure/pointer intervals from spiking fling speed.
type PenVelocityTracker struct {
	samples [16]penVelSample
	count   int
	head    int
	lastAt  time.Time
}

func (t *PenVelocityTracker) Reset() {
	t.count = 0
	t.head = 0
	t.lastAt = time.Time{}
}

func (t *PenVelocityTracker) Add(at time.Time, dx, dy float32) {
	if at.IsZero() {
		return
	}
	from := t.lastAt
	if from.IsZero() || at.Before(from) || at.Sub(from) > PenFlingStaleMove {
		t.Reset()
		// A delta following a pause has no reliable start inside the window.
		from, dx, dy = at, 0, 0
	}
	t.lastAt = at
	idx := (t.head + t.count) % len(t.samples)
	if t.count == len(t.samples) {
		t.head = (t.head + 1) % len(t.samples)
	} else {
		t.count++
	}
	t.samples[idx] = penVelSample{from: from, at: at, dx: dx, dy: dy}
}

func (t *PenVelocityTracker) Velocity(releaseAt time.Time) (vx, vy float32, ok bool) {
	if t.count == 0 || t.lastAt.IsZero() {
		return 0, 0, false
	}
	if !releaseAt.IsZero() && (releaseAt.Before(t.lastAt) || releaseAt.Sub(t.lastAt) > PenFlingStaleMove) {
		return 0, 0, false
	}
	ref := releaseAt
	if ref.IsZero() {
		ref = t.lastAt
	}
	cutoff := ref.Add(-penVelWindow)
	var sumX, sumY float32
	var earliest time.Time
	used := 0
	for i := range t.count {
		s := t.samples[(t.head+i)%len(t.samples)]
		if s.at.Before(cutoff) {
			continue
		}
		// Only the part of the first interval inside the window contributes.
		if s.from.Before(cutoff) {
			f := float32(s.at.Sub(cutoff)) / float32(s.at.Sub(s.from))
			s.dx, s.dy = s.dx*f, s.dy*f
			s.from = cutoff
		}
		if earliest.IsZero() {
			earliest = s.from
		}
		sumX += s.dx
		sumY += s.dy
		used++
	}
	if used == 0 {
		return 0, 0, false
	}
	span := ref.Sub(earliest)
	if span < penVelMinSpan {
		span = penVelMinSpan
	}
	sec := float32(span.Seconds())
	return ClampPenVel(sumX / sec), ClampPenVel(sumY / sec), true
}

func ClampPenVel(v float32) float32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	if v > PenFlingMaxVel {
		return PenFlingMaxVel
	}
	if v < -PenFlingMaxVel {
		return -PenFlingMaxVel
	}
	return v
}

// PenScrollAxis selects which axes a PenScroller pans.
type PenScrollAxis uint8

const (
	PenScrollY PenScrollAxis = iota
	PenScrollX
	PenScrollBoth
)

// PenScrollOptions configures touch-like stylus panning and inertia on a scroll
// container (ui.ScrollView or ui.List).
type PenScrollOptions struct {
	// Enabled reports whether stylus touch-like scrolling is active.
	// When nil, stylus scrolling is always active on the attached container.
	Enabled func() bool
	// Axis selects scrollable axes (defaults to PenScrollY).
	Axis PenScrollAxis
	// OnPanStart runs once when a stylus drag crosses slop and starts panning.
	// dx and dy follow scroll offset direction (positive scrolls right/down).
	OnPanStart func(dx, dy float32)
	// OnPanStep runs on each pan or inertia step before applying scroll deltas.
	OnPanStep func(dx, dy float32)
	// SkipPointerHook skips attaching OnPointer on the container itself when the
	// caller already owns OnPointer and calls HandlePointer(ev) explicitly.
	SkipPointerHook bool
	// SkipScrollHook skips attaching OnScroll on a ScrollView when the caller
	// already owns OnScroll and calls StopFling() explicitly. For ui.List,
	// OnScroll is never attached automatically so native list wheel handling is
	// never overridden.
	SkipScrollHook bool
}

type penScrollPhase uint8

const (
	penScrollIdle penScrollPhase = iota
	penScrollPending
	penScrollPanning
)

type penScrollList interface {
	ScrollBy(float32) bool
	AtEnd() bool
}

// PenScroller adds touch-like stylus panning and inertial coasting to a
// ui.ScrollView or ui.List without affecting mouse clicks/selection or touch.
type PenScroller struct {
	c     *ui.Context
	el    ui.Element
	state *ui.ScrollState
	list  penScrollList
	opts  PenScrollOptions
	loop  *ui.FrameLoop
	cross *PenScroller

	phase         penScrollPhase
	downWin       ui.Point
	lastWin       ui.Point
	vel           PenVelocityTracker
	stoppedFling  bool
	suppressClick bool

	// Pending offset tracking bridges MyGo's post-paint ScrollState publication
	// across back-to-back moves or fling frames.
	hasLocal       bool
	localX, localY float32
	fromX, fromY   float32
	flingActive    bool
	flingVelX      float32
	flingVelY      float32
	flingAt        time.Time
	flingLastX     float32
	flingLastY     float32
	flingPendingX  float32
	flingPendingY  float32
}

// AttachPenScroll binds stylus touch-like panning and inertia to a ScrollView.
// If state is nil, a fresh ui.ScrollState is created and tracked on el.
func AttachPenScroll(el ui.Element, state *ui.ScrollState, opts PenScrollOptions) *PenScroller {
	if state == nil {
		state = ui.NewScrollState()
		el.TrackScroll(state)
	}
	ps := newPenScroller(state, nil, opts)
	ps.bindElement(el)
	return ps
}

// AttachPenScrollList binds stylus touch-like panning and inertia to a virtual
// ui.List using relative ScrollBy steps (preserving smooth streaming behavior).
func AttachPenScrollList[T any, K comparable](list *ui.ListElement[T, K], state *ui.ScrollState, opts PenScrollOptions) *PenScroller {
	if list == nil {
		return nil
	}
	opts.Axis = PenScrollY
	ps := newPenScroller(state, list, opts)
	ps.bindElement(list.Element)
	return ps
}

func newPenScroller(state *ui.ScrollState, list penScrollList, opts PenScrollOptions) *PenScroller {
	c := ui.Current()
	ps := &PenScroller{
		c:     c,
		state: state,
		list:  list,
		opts:  opts,
	}
	ps.loop = ui.OnFrame(func(ui.Frame) bool {
		return ps.stepFling()
	})
	ps.loop.Stop()

	winActive := c.WindowActive()
	winHidden := c.WindowHidden()
	ui.Effect(func() {
		if !winActive.Get() || winHidden.Get() {
			ps.Reset()
		}
	})
	ui.OnCleanup(func() {
		ps.Reset()
		ps.loop.Stop()
	})
	return ps
}

func (ps *PenScroller) bindElement(el ui.Element) {
	ps.el = el
	if !ps.opts.SkipPointerHook {
		el.OnPointer(func(ev ui.PointerEvent) {
			ps.handlePointer(ev)
		})
	}
	if ps.list == nil && !ps.opts.SkipScrollHook {
		el.OnScroll(func(ui.ScrollEvent) bool {
			ps.StopFling()
			return false
		})
	}
}

// NestIn lets the dominant direction choose one of two perpendicular
// containers. MyGo captures the press on the child and does not bubble moves.
func (ps *PenScroller) NestIn(outer *PenScroller) *PenScroller {
	if ps != nil && outer != nil && ps.opts.Axis != outer.opts.Axis &&
		ps.opts.Axis != PenScrollBoth && outer.opts.Axis != PenScrollBoth {
		ps.cross = outer
	}
	return ps
}

// HandlePointer feeds a pointer event to this scroller and reports whether the
// event belongs to an active stylus scroll gesture (so callers with existing
// OnPointer handlers can yield to stylus panning while keeping mouse/touch
// interactions untouched).
func (ps *PenScroller) HandlePointer(ev ui.PointerEvent) bool {
	if ps == nil {
		return false
	}
	if !ps.enabled() {
		ps.handlePointer(ev)
		return false
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 0 && ev.Pointer == ui.PointerPen && ev.Mods == 0 {
			ps.handlePointer(ev)
			return true
		}
		ps.handlePointer(ev)
		return false
	case ui.PointerMove:
		if ps.phase != penScrollIdle && ev.Button == 0 {
			ps.handlePointer(ev)
			return true
		}
		return false
	case ui.PointerRelease, ui.PointerCancel:
		if ps.phase != penScrollIdle {
			ps.handlePointer(ev)
			return true
		}
		return false
	default:
		return false
	}
}

// Forward routes stylus pointer events on a clickable child (such as a sidebar
// row, outline item, or list card) into this scroller so dragging over rows
// pans the container instead of doing nothing.
func (ps *PenScroller) Forward(el ui.Element) ui.Element {
	if ps == nil {
		return el
	}
	el.OnPointer(func(ev ui.PointerEvent) {
		ps.handlePointer(ev)
	})
	return el
}

// ForwardSelectable routes stylus pointer events on a .Selectable() text node
// into this scroller and clears any accidental text selection highlight once a
// stylus drag pans, while keeping mouse selection intact.
func (ps *PenScroller) ForwardSelectable(el ui.Element) ui.Element {
	if ps == nil {
		return el
	}
	return el.OnPointer(func(ev ui.PointerEvent) {
		ps.handlePointer(ev)
		// Only release the selection owned by this press. A delayed Focus
		// could steal focus from another field or reveal a distant container.
		if ev.Kind == ui.PointerMove && (ps.Panning() || ps.cross.Panning()) && el.Focused() && el.Selecting() {
			ps.el.Focus(ui.FocusOptions{PreventScroll: true})
		}
	})
}

// Drag keeps native drag and drop for presses that are not pen gestures.
func (ps *PenScroller) Drag(el ui.Element, value any) {
	el.DragFrom(func() any {
		if ps.Active() {
			return nil
		}
		return value
	})
}

// OnClick attaches a click handler to el that is forwarded to ps and skipped
// when the stylus press turned into a pan drag or inertia brake.
func (ps *PenScroller) OnClick(el ui.Element, fn func()) ui.Element {
	if ps == nil {
		return el.OnClick(fn)
	}
	ps.Forward(el)
	return el.OnClick(func() {
		if ps.ConsumeSuppressedClick() {
			return
		}
		if fn != nil {
			fn()
		}
	})
}

// ConsumeSuppressedClick reports whether the just-ended stylus press should
// suppress a click (because it panned or braked inertia) and clears the flag.
func (ps *PenScroller) ConsumeSuppressedClick() bool {
	if ps == nil || !ps.suppressClick {
		return false
	}
	ps.suppressClick = false
	return true
}

// Active reports whether a stylus press or pan gesture is currently tracked.
func (ps *PenScroller) Active() bool {
	return ps != nil && ps.phase != penScrollIdle
}

// Panning reports whether a stylus drag is currently panning this container.
func (ps *PenScroller) Panning() bool {
	return ps != nil && ps.phase == penScrollPanning
}

// Flinging reports whether stylus inertia is currently coasting.
func (ps *PenScroller) Flinging() bool {
	return ps != nil && ps.flingActive
}

// StopFling stops any active inertial coasting immediately.
func (ps *PenScroller) StopFling() {
	if ps == nil {
		return
	}
	ps.flingActive = false
	ps.flingVelX, ps.flingVelY = 0, 0
	if ps.loop != nil {
		ps.loop.Stop()
	}
}

// Reset cancels any active stylus gesture and stops inertia.
func (ps *PenScroller) Reset() {
	if ps == nil {
		return
	}
	ps.StopFling()
	ps.phase = penScrollIdle
	ps.stoppedFling = false
	ps.suppressClick = false
	ps.vel.Reset()
	ps.hasLocal = false
}

func (ps *PenScroller) enabled() bool {
	return ps.opts.Enabled == nil || ps.opts.Enabled()
}

func (ps *PenScroller) handlePointer(ev ui.PointerEvent) {
	// MyGo dispatches a click synchronously after release, if still over
	// the target. Do not suppress a future keyboard activation if it didn't.
	if (ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel) && ps.suppressClick {
		ps.c.Post(func() {
			if !ps.Active() {
				ps.suppressClick = false
			}
			if ps.cross != nil && !ps.cross.Active() {
				ps.cross.suppressClick = false
			}
		})
	}
	other := ps.cross
	if other == nil {
		ps.handleAxis(ev)
		return
	}
	if ev.Kind == ui.PointerMove && ps.Active() && other.Active() {
		dx, dy := absF32(ev.Window.X-ps.downWin.X), absF32(ev.Window.Y-ps.downWin.Y)
		if other.Panning() || !ps.Panning() && (dx > dy) == (other.opts.Axis == PenScrollX) {
			other.handleAxis(ev)
			ps.suppressClick = ps.suppressClick || other.Panning()
		} else {
			ps.handleAxis(ev)
		}
		return
	}
	other.handleAxis(ev)
	ps.handleAxis(ev)
	ps.suppressClick = ps.suppressClick || other.suppressClick
}

func (ps *PenScroller) handleAxis(ev ui.PointerEvent) {
	if !ps.enabled() {
		if ps.phase != penScrollIdle || ps.flingActive {
			ps.Reset()
		}
		ps.suppressClick = false
		return
	}
	now := ps.c.Now()
	switch ev.Kind {
	case ui.PointerPress:
		ps.suppressClick = false
		if ev.Button != 0 || ev.Pointer != ui.PointerPen || ev.Mods != 0 {
			ps.Reset()
			return
		}
		braked := ps.flingActive
		ps.StopFling()
		ps.phase = penScrollPending
		ps.downWin = ev.Window
		ps.lastWin = ev.Window
		ps.vel.Reset()
		ps.vel.Add(now, 0, 0)
		ps.stoppedFling = braked
		ps.hasLocal = false
		if braked {
			ps.suppressClick = true
		}

	case ui.PointerMove:
		// Accept moves for the active primary-button stylus press even if a
		// Windows pen driver omits MI_WP_SIGNATURE on intermediate move frames.
		if ev.Button != 0 || ps.phase == penScrollIdle {
			return
		}
		if ps.phase == penScrollPending {
			dx := ev.Window.X - ps.downWin.X
			dy := ev.Window.Y - ps.downWin.Y
			slop := PenScrollSlop
			if ps.stoppedFling {
				slop = PenScrollBrakeSlop
			}
			var stepDX, stepDY float32
			switch ps.opts.Axis {
			case PenScrollX:
				ax, ay := float32(math.Abs(float64(dx))), float32(math.Abs(float64(dy)))
				if ax <= slop || ax < ay*0.75 {
					return
				}
				rem := ax - slop
				if dx > 0 {
					stepDX = -rem
				} else {
					stepDX = rem
				}
			case PenScrollBoth:
				dist := float32(math.Hypot(float64(dx), float64(dy)))
				if dist <= slop {
					return
				}
				scale := (dist - slop) / dist
				stepDX, stepDY = -dx*scale, -dy*scale
			default: // PenScrollY
				ax, ay := float32(math.Abs(float64(dx))), float32(math.Abs(float64(dy)))
				if ay <= slop || ay < ax*0.75 {
					return
				}
				rem := ay - slop
				if dy > 0 {
					stepDY = -rem
				} else {
					stepDY = rem
				}
			}
			ps.phase = penScrollPanning
			ps.suppressClick = true
			if ps.opts.OnPanStart != nil {
				ps.opts.OnPanStart(stepDX, stepDY)
			}
			ps.applyDelta(stepDX, stepDY)
			ps.vel.Add(now, stepDX, stepDY)
			ps.lastWin = ev.Window
			return
		}
		dx := ev.Window.X - ps.lastWin.X
		dy := ev.Window.Y - ps.lastWin.Y
		ps.lastWin = ev.Window
		scrollDX, scrollDY := ps.projectDelta(-dx, -dy)
		ps.applyDelta(scrollDX, scrollDY)
		ps.vel.Add(now, scrollDX, scrollDY)

	case ui.PointerRelease, ui.PointerCancel:
		if ps.phase == penScrollIdle {
			return
		}
		wasPanning := ps.phase == penScrollPanning
		vx, vy, hasVel := ps.vel.Velocity(now)
		ps.phase = penScrollIdle
		ps.stoppedFling = false
		ps.vel.Reset()
		ps.hasLocal = false

		if ev.Kind == ui.PointerCancel || ev.Button != 0 || !wasPanning || !hasVel {
			return
		}
		if ps.c.Preferences().ReduceMotion {
			return
		}
		vx, vy = ps.projectDelta(vx, vy)
		speed := float32(math.Hypot(float64(vx), float64(vy)))
		if speed < PenFlingMinStart {
			return
		}
		if !ps.canMoveDirection(vx, vy) {
			return
		}
		ps.flingActive = true
		ps.flingVelX = ClampPenVel(vx)
		ps.flingVelY = ClampPenVel(vy)
		ps.flingAt = now
		if ps.state != nil {
			x, y := ps.readStateXY()
			ps.flingLastX, ps.flingLastY = x, y
			ps.flingPendingX, ps.flingPendingY = x, y
		}
		ps.loop.Start()
	}
}

func (ps *PenScroller) projectDelta(dx, dy float32) (float32, float32) {
	switch ps.opts.Axis {
	case PenScrollX:
		return dx, 0
	case PenScrollBoth:
		return dx, dy
	default:
		return 0, dy
	}
}

func (ps *PenScroller) readStateXY() (float32, float32) {
	if ps.state == nil {
		return 0, 0
	}
	xy := ui.Untrack(func() [2]float32 {
		return [2]float32{ps.state.X(), ps.state.Y()}
	})
	return xy[0], xy[1]
}

func (ps *PenScroller) readStateMax() (float32, float32) {
	if ps.state == nil {
		return 0, 0
	}
	xy := ui.Untrack(func() [2]float32 {
		return [2]float32{ps.state.MaxX(), ps.state.MaxY()}
	})
	return xy[0], xy[1]
}

func (ps *PenScroller) currentXY() (float32, float32) {
	x, y := ps.readStateXY()
	if ps.hasLocal {
		if x == ps.fromX && y == ps.fromY {
			return ps.localX, ps.localY
		}
		ps.hasLocal = false
	}
	return x, y
}

func (ps *PenScroller) canMoveDirection(vx, vy float32) bool {
	if ps.list != nil {
		if vy > 0 && ui.Untrack(func() bool { return ps.list.AtEnd() }) {
			return false
		}
		if ps.state != nil && vy < 0 {
			_, y := ps.readStateXY()
			if y <= 0.5 {
				return false
			}
		}
		return true
	}
	if ps.state == nil {
		return false
	}
	x, y := ps.currentXY()
	maxX, maxY := ps.readStateMax()
	canX := (vx < 0 && x > 0.5) || (vx > 0 && x < maxX-0.5)
	canY := (vy < 0 && y > 0.5) || (vy > 0 && y < maxY-0.5)
	return canX || canY
}

func (ps *PenScroller) applyDelta(dx, dy float32) bool {
	if dx == 0 && dy == 0 {
		return false
	}
	if ps.opts.OnPanStep != nil {
		ps.opts.OnPanStep(dx, dy)
	}
	if ps.list != nil {
		if dy == 0 {
			return false
		}
		return ps.list.ScrollBy(dy)
	}
	if ps.state == nil {
		return false
	}
	curX, curY := ps.currentXY()
	maxX, maxY := ps.readStateMax()
	nextX := min(max(0, curX+dx), maxX)
	nextY := min(max(0, curY+dy), maxY)
	if math.Abs(float64(nextX-curX)) < 0.01 && math.Abs(float64(nextY-curY)) < 0.01 {
		return false
	}
	rawX, rawY := ps.readStateXY()
	ps.fromX, ps.fromY = rawX, rawY
	ps.localX, ps.localY = nextX, nextY
	ps.hasLocal = true
	ps.state.ScrollTo(nextX, nextY)
	return true
}

func (ps *PenScroller) stepFling() bool {
	if !ps.flingActive {
		return false
	}
	if !ps.enabled() || ps.c.Preferences().ReduceMotion {
		ps.StopFling()
		return false
	}
	now := ps.c.Now()
	dt := now.Sub(ps.flingAt)
	if dt <= 0 {
		return true
	}
	if dt > 100*time.Millisecond {
		dt = 100 * time.Millisecond
	}
	ps.flingAt = now

	dtMs := float64(dt) / float64(time.Millisecond)
	decay := math.Pow(PenFlingDecay, dtMs)
	k := math.Log(PenFlingDecay) * 1000.0
	factor := (decay - 1.0) / k
	distX := float32(float64(ps.flingVelX) * factor)
	distY := float32(float64(ps.flingVelY) * factor)
	ps.flingVelX = float32(float64(ps.flingVelX) * decay)
	ps.flingVelY = float32(float64(ps.flingVelY) * decay)

	if ps.list != nil {
		if !ps.canMoveDirection(0, ps.flingVelY) || absF32(ps.flingVelY) < PenFlingStop {
			ps.StopFling()
			return false
		}
		if ps.opts.OnPanStep != nil {
			ps.opts.OnPanStep(0, distY)
		}
		if !ps.list.ScrollBy(distY) {
			ps.StopFling()
			return false
		}
		return true
	}

	if ps.state == nil {
		ps.StopFling()
		return false
	}
	curX, curY := ps.readStateXY()
	extX := math.Abs(float64(curX-ps.flingLastX)) > 1 && math.Abs(float64(curX-ps.flingPendingX)) > 1
	extY := math.Abs(float64(curY-ps.flingLastY)) > 1 && math.Abs(float64(curY-ps.flingPendingY)) > 1
	if extX || extY {
		ps.StopFling()
		return false
	}
	baseX, baseY := curX, curY
	if math.Abs(float64(curX-ps.flingLastX)) <= 1 && math.Abs(float64(ps.flingPendingX-curX)) > 1 {
		baseX = ps.flingPendingX
	}
	if math.Abs(float64(curY-ps.flingLastY)) <= 1 && math.Abs(float64(ps.flingPendingY-curY)) > 1 {
		baseY = ps.flingPendingY
	}
	maxX, maxY := ps.readStateMax()
	nextX := min(max(0, baseX+distX), maxX)
	nextY := min(max(0, baseY+distY), maxY)
	movedX := math.Abs(float64(nextX-baseX)) >= 0.05
	movedY := math.Abs(float64(nextY-baseY)) >= 0.05
	if movedX || movedY {
		if ps.opts.OnPanStep != nil {
			ps.opts.OnPanStep(nextX-baseX, nextY-baseY)
		}
		ps.state.ScrollTo(nextX, nextY)
		ps.flingPendingX, ps.flingPendingY = nextX, nextY
		ps.flingLastX, ps.flingLastY = ps.readStateXY()
	}
	if nextX == 0 || nextX == maxX {
		ps.flingVelX = 0
	}
	if nextY == 0 || nextY == maxY {
		ps.flingVelY = 0
	}
	speed := float32(math.Hypot(float64(ps.flingVelX), float64(ps.flingVelY)))
	if (!movedX && !movedY) || speed < PenFlingStop {
		ps.StopFling()
		return false
	}
	return true
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
