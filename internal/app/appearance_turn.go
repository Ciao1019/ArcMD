package app

import (
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const appearanceTurnTime = 260 * time.Millisecond

// appearanceTurn is a space on its way from light to dark, or back. The chrome
// moves from the one look to the other. The page cannot, as its colors are part
// of its layout: its text fades out, it changes once while nothing of it
// shows, and its text fades in.
type appearanceTurn struct {
	space string
	// from is what showed before, and to what shows after. Of a space that only
	// a window of its own shows, they have no look.
	from, to turnColors
	// start is the time of the first frame, so that a slow one before it takes
	// nothing off the motion. at goes from 0 to 1.
	start time.Time
	at    float32
}

type turnColors struct {
	dark            bool
	look, paperLook spaceLook
	shade           shade
}

// startAppearanceTurn is called before sp gets its other appearance.
func (a *App) startAppearanceTurn(sp *space.Space, dark bool) {
	if a.reduceMotion {
		a.turn = nil
		return
	}
	next := &appearanceTurn{space: sp.ID, from: turnColors{dark: dark}}
	if sp == a.state.ActiveSpace() {
		next.from = turnColors{dark, a.look, a.paperLook, a.paperShade}
	}
	if t := a.turnOf(sp.ID); t != nil {
		// Pressed again on the way: go back from where it is.
		next.from, next.at = t.to, 1-t.at
		next.from.dark = dark
	}
	a.turn = next
}

// stepAppearanceTurn moves the turn to a frame's time and reports whether it
// goes on after it.
func (a *App) stepAppearanceTurn(now time.Time) bool {
	t := a.turn
	if t == nil {
		return false
	}
	if t.start.IsZero() {
		t.start = now.Add(-time.Duration(t.at * float32(appearanceTurnTime)))
	}
	t.at = float32(now.Sub(t.start)) / float32(appearanceTurnTime)
	if t.at >= 1 {
		a.turn = nil
	}
	return a.turn != nil
}

// turnOf is the turn of the space with the ID, or nil while it rests.
func (a *App) turnOf(id string) *appearanceTurn {
	if a.turn == nil || a.turn.space != id {
		return nil
	}
	return a.turn
}

// before reports whether the page still has its old colors.
func (t *appearanceTurn) before() bool { return t != nil && t.at < 0.5 }

// turnLook gives the window the colors of this frame of the turn of its space.
func (a *App) turnLook(sp *space.Space) {
	if sp == nil {
		return
	}
	t := a.turnOf(sp.ID)
	if t == nil {
		return
	}
	t.to = turnColors{a.paperDark, a.look, a.paperLook, a.paperShade}
	if len(t.from.look.stops) == 0 {
		return
	}
	a.look = mixLooks(t.from.look, a.look, smooth(t.at))
	if t.before() {
		a.paperDark, a.paperLook, a.paperShade = t.from.dark, t.from.paperLook, t.from.shade
	}
}

// turnVeil covers a page in its own color while its text is faded out. It goes
// last into the page, which clips it.
func (a *App) turnVeil(sp func() *space.Space) {
	turn := func() *appearanceTurn {
		a.watchModel()
		if sp := sp(); sp != nil {
			return a.turnOf(sp.ID)
		}
		return nil
	}
	ui.DynamicOn(func() bool { return turn() != nil }, func(turning bool) {
		if !turning {
			return
		}
		ui.Box().Key("appearance-veil").HitTest(func(float32, float32, ui.Rect) bool { return false }).
			Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(func() s.Color {
				t := turn()
				if t == nil {
					return s.Transparent
				}
				from, to := a.documentTheme(t.from.dark).Background, a.documentTheme(!t.from.dark).Background
				// The middle of it stays covered for more than one frame.
				cover := min(1, 1.4*min(2*t.at, 2-2*t.at))
				return mixColor(from, to, smooth(t.at)).Alpha(cover)
			}))
	})
}

// appearanceIcon is a sun that turns into a moon with the space of d.
func (a *App) appearanceIcon(d *document, color s.Color) {
	moon := func() float32 {
		a.watchModel()
		if sp := a.spaceColoring(d); sp != nil {
			if t := a.turnOf(sp.ID); t != nil {
				if t.from.dark {
					return 1 - smooth(t.at)
				}
				return smooth(t.at)
			}
		}
		if a.paperDarkForDoc(d) {
			return 1
		}
		return 0
	}
	ui.Box().Style(s.Width(16), s.Height(16)).Children(func() {
		one := func(icon *ui.SVG, away float32, shown func() float32) {
			ui.Icon(icon).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.FontSize(16), s.TextColor(color),
				s.Opacity(shown),
				s.Scale(func() float32 { return 0.5 + 0.5*shown() }),
				s.Rotate(func() float32 { return away * (1 - shown()) }))
		}
		one(iconSun, 90, func() float32 { return 1 - moon() })
		one(iconMoon, -90, moon)
	})
}
