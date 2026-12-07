package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// splitter wires a divider to the window-space pointer so moving the divider
// during a drag does not change the origin of the next delta.
func splitter(el ui.Element, vertical bool, move func(float32), reset func()) {
	var last ui.Point
	dragging := false
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			last, dragging = ev.Window, true
			if ev.Clicks == 2 {
				reset()
			}
		case ui.PointerMove:
			if !dragging {
				return
			}
			delta := ev.Window.X - last.X
			if vertical {
				delta = ev.Window.Y - last.Y
			}
			last = ev.Window
			if delta != 0 {
				move(delta)
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})
	back, forward := ui.KeyLeft, ui.KeyRight
	if vertical {
		back, forward = ui.KeyUp, ui.KeyDown
	}
	el.OnShortcut(0, back, func() { move(-12) })
	el.OnShortcut(0, forward, func() { move(12) })
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		color := s.Palette.Border
		active := p.Hovered() || p.Pressed()
		if active {
			color = s.Palette.Accent.Alpha(.55)
		}
		if vertical {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + (r.H-1)/2, W: r.W, H: 1}, color, 0)
			if active {
				p.Fill(ui.Rect{X: r.X + (r.W-28)/2, Y: r.Y + (r.H-3)/2, W: 28, H: 3}, s.Palette.Accent.Alpha(.72), 1.5)
			}
		} else {
			p.Fill(ui.Rect{X: r.X + (r.W-1)/2, Y: r.Y, W: 1, H: r.H}, color, 0)
			if active {
				p.Fill(ui.Rect{X: r.X + (r.W-3)/2, Y: r.Y + (r.H-28)/2, W: 3, H: 28}, s.Palette.Accent.Alpha(.72), 1.5)
			}
		}
	})
}

// hoverState lets child content follow its enclosing control's hover.
func hoverState(el ui.Element) *ui.Signal[bool] {
	state := ui.NewSignal(false)
	el.OnHover(state.Set)
	return state
}

// hoverValue binds a child's style to the hovered state of its parent.
func hoverValue[T any](over *ui.Signal[bool], normal, hovered T) func() T {
	return func() T {
		if over.Get() {
			return hovered
		}
		return normal
	}
}
