// Package uistate holds native view state shared by the app and document surfaces.
package uistate

import "github.com/egoist/mygo/ui"

// ScrollPosition also works offscreen. Printing, embedded note sections and
// the image exporter all paint slices of a document without a scroll view.
type ScrollPosition struct {
	state        *ui.ScrollState
	x, y         float32
	fromX, fromY float32
	pending      bool
}

func (s *ScrollPosition) Track() *ui.ScrollState {
	if s.state == nil {
		s.state = ui.NewScrollState()
		s.state.ScrollTo(s.x, s.y)
	}
	return s.state
}

// MyGo publishes scroll offsets after painting. During reflow the editor
// must be able to read the anchor it just set, including before the next
// frame has applied it. A wheel or another native scroll takes precedence.
func (s *ScrollPosition) position() (float32, float32) {
	if s.state == nil {
		return s.x, s.y
	}
	x, y := s.state.X(), s.state.Y()
	if s.pending {
		if x == s.fromX && y == s.fromY {
			// At a content edge the native offset can already be the
			// clamped result, even when the requested value is larger.
			if s.x >= 0 && s.y >= 0 && min(s.x, s.state.MaxX()) == x && min(s.y, s.state.MaxY()) == y {
				return x, y
			}
			return s.x, s.y
		}
		s.pending = false
	}
	return x, y
}

func (s *ScrollPosition) X() float32 { x, _ := s.position(); return x }
func (s *ScrollPosition) Y() float32 { _, y := s.position(); return y }
func (s *ScrollPosition) MaxY() float32 {
	if s.state != nil {
		return s.state.MaxY()
	}
	return 0
}
func (s *ScrollPosition) Scrolling() bool {
	return s.state != nil && s.state.Scrolling()
}
func (s *ScrollPosition) SetY(y float32) { s.ScrollTo(s.X(), y) }
func (s *ScrollPosition) ScrollTo(x, y float32, animate ...ui.Animation) {
	s.x, s.y = x, y
	if s.state != nil {
		s.fromX, s.fromY = s.state.X(), s.state.Y()
		s.pending = len(animate) == 0 && (x != s.fromX || y != s.fromY)
		s.state.ScrollTo(x, y, animate...)
	}
}
