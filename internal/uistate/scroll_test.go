package uistate

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestScrollPositionClampAndPendingReset(t *testing.T) {
	var pos ScrollPosition
	contentH := ui.NewSignal[float32](1200)

	tt := ui.NewTester(func() {
		sv := ui.ScrollView().Style(style.Width(200), style.Height(300)).TrackScroll(pos.Track())
		sv.Children(func() {
			ui.Box().Style(style.Width(200), style.Height(contentH.Get))
		})
	}, 200, 300)
	tt.Frame()

	// Before layout (MaxY == 0), positive target stays pending and reads back cleanly.
	var unmounted ScrollPosition
	unmounted.SetY(500)
	if unmounted.Y() != 500 {
		t.Fatalf("expected unmounted Y=500, got %v", unmounted.Y())
	}

	// Negative target clamps to 0 without leaving pending stuck.
	pos.ScrollTo(-25, -40)
	if pos.X() != 0 || pos.Y() != 0 || pos.pending {
		t.Fatalf("negative ScrollTo should clamp cleanly without pending: x=%v y=%v pending=%v", pos.X(), pos.Y(), pos.pending)
	}

	// Scroll to edge clamps at MaxY and clears pending once native state settles.
	pos.SetY(2000)
	tt.Frame()
	if pos.Y() != pos.MaxY() || pos.MaxY() <= 0 {
		t.Fatalf("expected clamped Y=%v (max=%v)", pos.Y(), pos.MaxY())
	}
	if got := pos.Y(); got != 900 || pos.pending {
		t.Fatalf("expected settled Y=900 and pending=false, got y=%v pending=%v", got, pos.pending)
	}

	// Grow document and scroll into the newly added range: settles cleanly on layout.
	contentH.Set(2000)
	pos.SetY(1500)
	tt.Frame()
	if pos.Y() != 1500 || pos.pending {
		t.Fatalf("expected Y=1500 after grown layout, got y=%v pending=%v", pos.Y(), pos.pending)
	}

	// Calling SetY with the current native offset must not overwrite the next wheel scroll.
	pos.SetY(0)
	tt.Frame()
	tt.Scroll(ui.Point{X: 100, Y: 150}, 0, 40)
	pos.SetY(pos.Y())
	tt.Scroll(ui.Point{X: 100, Y: 150}, 0, 40)
	if pos.Y() != 80 {
		t.Fatalf("expected consecutive wheel scrolls to accumulate to 80 after no-op SetY, got %v", pos.Y())
	}
}

func TestScrollPositionTarget(t *testing.T) {
	var pos ScrollPosition
	tt := ui.NewTester(func() {
		sv := ui.ScrollView().Style(style.Width(200), style.Height(300)).TrackScroll(pos.Track())
		sv.Children(func() {
			ui.Box().Style(style.Width(200), style.Height(1200))
		})
	}, 200, 300)
	tt.Frame()

	pos.ScrollTo(0, 400, ui.Animation{Duration: 200 * time.Millisecond})
	for range 3 {
		tt.Advance(30 * time.Millisecond)
		tt.Frame()
	}
	if y := pos.Y(); y <= 0 || y >= 400 || pos.TargetY() != 400 {
		t.Fatalf("on the way to 400: at %v, going to %v", y, pos.TargetY())
	}

	// The wheel takes over: nothing is left to go to.
	tt.Scroll(ui.Point{X: 100, Y: 150}, 0, -10)
	tt.Frame()
	if y := pos.Y(); y >= 400 || pos.TargetY() != y {
		t.Fatalf("after the wheel: at %v, going to %v", y, pos.TargetY())
	}

	pos.SetY(700)
	if pos.TargetY() != 700 {
		t.Fatalf("going to %v before the next frame, want 700", pos.TargetY())
	}
	tt.Frame()
	if pos.Y() != 700 || pos.TargetY() != 700 {
		t.Fatalf("at %v, going to %v, want 700", pos.Y(), pos.TargetY())
	}
}
