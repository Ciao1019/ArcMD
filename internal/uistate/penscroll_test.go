package uistate

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPenScrollSelectableFocusAndCopy(t *testing.T) {
	enabled := true
	var field, text ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(300), style.Height(300)).Children(func() {
			field = ui.Box().Focusable().Style(style.Height(36))
			sv := ui.ScrollView().Style(style.Height(200))
			pen := AttachPenScroll(sv, nil, PenScrollOptions{Enabled: func() bool { return enabled }})
			sv.Children(func() {
				text = pen.ForwardSelectable(ui.Text("Selectable answer").Selectable().Style(style.Height(80)))
				ui.Box().Style(style.Height(500))
			})
		})
	}, 320, 320)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	p := text.Bounds().Center()
	p.X = 4
	tt.UsePointer(ui.PointerPen, .5)
	tt.Press(p, 0)
	tt.MoveTo(ui.Point{X: p.X, Y: p.Y + 24})
	field.Focus()
	tt.Release(ui.Point{X: p.X, Y: p.Y + 24})
	tt.Frame()
	if !field.Focused() {
		t.Fatal("pan release stole focus from a newly focused control")
	}
	for _, device := range []ui.PointerType{ui.PointerMouse, ui.PointerPen} {
		enabled = device == ui.PointerMouse
		tt.UsePointer(device, .5)
		tt.SetClipboard("")
		tt.Drag(p, ui.Point{X: p.X + 130, Y: p.Y})
		tt.Key(ui.Cmd, ui.KeyC)
		if !text.Focused() || tt.Clipboard() == "" {
			t.Fatalf("selection or copy failed for %v", device)
		}
	}
}

func TestPenVelocityUsesElapsedTimeAndDropsStaleDeltas(t *testing.T) {
	var v PenVelocityTracker
	start := time.Unix(1, 0)
	v.Add(start, 0, 0)
	v.Add(start.Add(40*time.Millisecond), 0, 6)
	if _, y, ok := v.Velocity(start.Add(40 * time.Millisecond)); !ok || y != 150 {
		t.Fatalf("slow stroke should not start a fling, got %v", y)
	}
	v.Add(start.Add(100*time.Millisecond), 0, 0)
	if _, y, ok := v.Velocity(start.Add(100 * time.Millisecond)); !ok || y != 37.5 {
		t.Fatalf("expected only the last half of the initial move, got %v", y)
	}
	v.Add(start.Add(time.Second), 0, 90)
	if _, y, _ := v.Velocity(start.Add(time.Second)); y != 0 {
		t.Fatalf("stale move started a fling at %v", y)
	}
}

func TestAttachPenScrollVerticalInertiaAndForwardSuppressesClick(t *testing.T) {
	enabled := true
	state := ui.NewScrollState()
	clicked := 0
	var scroller *PenScroller

	tt := ui.NewTester(func() {
		sv := ui.ScrollView().Key("sv").Style(style.Width(320), style.Height(240)).TrackScroll(state)
		scroller = AttachPenScroll(sv, state, PenScrollOptions{
			Enabled: func() bool { return enabled },
		})
		sv.Children(func() {
			for i := range 30 {
				row := ui.Box().Key(fmt.Sprintf("row-%d", i)).Style(style.Height(36)).Label(fmt.Sprintf("item-%d", i))
				scroller.OnClick(row, func() { clicked++ })
				row.Children(func() {
					ui.Text(fmt.Sprintf("Row %d", i))
				})
			}
		})
	}, 400, 300)
	tt.Frame()

	// 1. Stylus tap on a row still triggers OnClick.
	tt.UsePointer(ui.PointerPen, 0.5)
	rowRect, ok := tt.Find("item-1")
	if !ok {
		t.Fatal("missing item-1")
	}
	tapPt := ui.Point{X: rowRect.X + 40, Y: rowRect.Y + rowRect.H/2}
	tt.Press(tapPt, 0)
	tt.Advance(20 * time.Millisecond)
	tt.Release(tapPt)
	tt.Frame()
	if clicked != 1 {
		t.Fatalf("stylus tap clicked=%d, want 1", clicked)
	}

	// 2. Stylus drag starting on a clickable row pans smoothly, coasts with inertia, and does not click.
	dragStart := ui.Point{X: 120, Y: 200}
	tt.Press(dragStart, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 120, Y: 140})
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 120, Y: 60})
	tt.Advance(16 * time.Millisecond)
	tt.Release(ui.Point{X: 120, Y: 60})
	tt.Frame()

	if clicked != 1 {
		t.Fatalf("stylus pan unexpectedly fired OnClick: clicked=%d", clicked)
	}
	yAtRelease := state.Y()
	if yAtRelease < 110 {
		t.Fatalf("stylus drag did not scroll: y=%.1f", yAtRelease)
	}
	if !scroller.Flinging() {
		t.Fatal("expected inertia fling after fast stylus flick")
	}
	for range 6 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if state.Y() <= yAtRelease+30 {
		t.Fatalf("inertia did not coast further: release=%.1f now=%.1f", yAtRelease, state.Y())
	}

	// 3. Tapping mid-fling brakes cleanly without clicking the row underneath.
	brakePt := ui.Point{X: 120, Y: 120}
	tt.Press(brakePt, 0)
	tt.Advance(16 * time.Millisecond)
	tt.Release(brakePt)
	tt.Frame()
	if scroller.Flinging() {
		t.Fatal("tap during fling should stop inertia")
	}
	if clicked != 1 {
		t.Fatalf("braking tap should not fire OnClick: clicked=%d", clicked)
	}

	// 4. Mouse drag does not pan.
	beforeMouse := state.Y()
	tt.UsePointer(ui.PointerMouse, 0)
	tt.Press(ui.Point{X: 120, Y: 200}, 0)
	tt.MoveTo(ui.Point{X: 120, Y: 80})
	tt.Release(ui.Point{X: 120, Y: 80})
	tt.Frame()
	if absF32(state.Y()-beforeMouse) > 0.5 {
		t.Fatalf("mouse drag scrolled pen scroller: %.1f -> %.1f", beforeMouse, state.Y())
	}

	// 5. Disabled mode ignores stylus drags.
	enabled = false
	tt.UsePointer(ui.PointerPen, 0.5)
	tt.Press(ui.Point{X: 120, Y: 200}, 0)
	tt.MoveTo(ui.Point{X: 120, Y: 80})
	tt.Release(ui.Point{X: 120, Y: 80})
	tt.Frame()
	if absF32(state.Y()-beforeMouse) > 0.5 {
		t.Fatalf("disabled pen scroller moved: %.1f -> %.1f", beforeMouse, state.Y())
	}
}

func TestAttachPenScrollHorizontalAndList(t *testing.T) {
	hState := ui.NewScrollState()
	lState := ui.NewScrollState()
	panStarted := 0

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(320), style.Height(360)).Children(func() {
			hs := ui.ScrollView().Key("hs").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(320), style.Height(80)).TrackScroll(hState)
			AttachPenScroll(hs, hState, PenScrollOptions{Axis: PenScrollX})
			hs.Children(func() {
				for i := range 20 {
					ui.Box().Key(fmt.Sprintf("h-%d", i)).Style(style.Width(80), style.Height(60), style.NoShrink(true))
				}
			})

			items := make([]int, 40)
			for i := range items {
				items[i] = i
			}
			list := ui.List(func() []int { return items }, func(v int) int { return v }, func(v int, _ ui.ListRow) {
				ui.Box().Style(style.Height(30)).Children(func() {
					ui.Text(fmt.Sprintf("List %d", v))
				})
			})
			list.Style(style.Grow(1), style.MinHeight(0)).TrackScroll(lState)
			AttachPenScrollList(list, lState, PenScrollOptions{
				OnPanStart: func(_, _ float32) { panStarted++ },
			})
		})
	}, 400, 400)
	tt.Frame()

	tt.UsePointer(ui.PointerPen, 0.5)
	// Horizontal scroll view pans left/right.
	tt.Press(ui.Point{X: 260, Y: 40}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 100, Y: 40})
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: 100, Y: 40})
	tt.Frame()
	if hState.X() < 120 {
		t.Fatalf("horizontal pen scroll did not pan: x=%.1f", hState.X())
	}

	// Virtual list pans vertically and fires OnPanStart.
	tt.Press(ui.Point{X: 160, Y: 300}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 160, Y: 140})
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: 160, Y: 140})
	tt.Frame()
	if lState.Y() < 100 || panStarted != 1 {
		t.Fatalf("list pen scroll failed: y=%.1f panStarted=%d", lState.Y(), panStarted)
	}

	// Native mouse wheel must continue working on the virtual list after AttachPenScrollList.
	beforeWheel := lState.Y()
	tt.UsePointer(ui.PointerMouse, 0)
	tt.Wheel(ui.Point{X: 160, Y: 200}, 0, -99, false, 0)
	tt.Advance(250 * time.Millisecond)
	if lState.Y() >= beforeWheel-40 {
		t.Fatalf("native mouse wheel on ui.List was blocked: before=%.1f after=%.1f", beforeWheel, lState.Y())
	}
}

func TestPenScrollAxisFilteringAndImmediateBrakeAdjust(t *testing.T) {
	state := ui.NewScrollState()
	var scroller *PenScroller
	tt := ui.NewTester(func() {
		sv := ui.ScrollView().Key("sv-axis").Style(style.Width(320), style.Height(240)).TrackScroll(state)
		scroller = AttachPenScroll(sv, state, PenScrollOptions{Axis: PenScrollY})
		sv.Children(func() {
			for i := range 35 {
				ui.Box().Key(fmt.Sprintf("r-%d", i)).Style(style.Height(36)).Children(func() {
					ui.Text(fmt.Sprintf("Line %d", i))
				})
			}
		})
	}, 400, 300)
	tt.Frame()

	tt.UsePointer(ui.PointerPen, 0.5)
	// Predominantly horizontal drag on a vertical-only scroller should not trigger panning.
	tt.Press(ui.Point{X: 100, Y: 120}, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 160, Y: 126})
	tt.Advance(16 * time.Millisecond)
	if scroller.Panning() || state.Y() > 0.5 {
		t.Fatalf("horizontal drag triggered vertical pen scroll: panning=%v y=%.1f", scroller.Panning(), state.Y())
	}
	tt.Release(ui.Point{X: 160, Y: 126})
	tt.Frame()

	// Fast vertical flick starts inertia; re-pressing mid-fling and nudging by 2.5 DIP
	// (< PenScrollSlop=5, > PenScrollBrakeSlop=1) must respond immediately.
	tt.Press(ui.Point{X: 160, Y: 210}, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 160, Y: 130})
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 160, Y: 40})
	tt.Advance(16 * time.Millisecond)
	tt.Release(ui.Point{X: 160, Y: 40})
	tt.Frame()
	if !scroller.Flinging() {
		t.Fatal("expected inertia fling to start")
	}
	tt.Advance(16 * time.Millisecond)
	tt.Frame()

	tt.Press(ui.Point{X: 160, Y: 120}, 0)
	if scroller.Flinging() {
		t.Fatal("press should immediately brake inertia")
	}
	yBraked := state.Y()
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 160, Y: 117}) // 3 DIP upward (< PenScrollSlop=5, > PenScrollBrakeSlop=1)
	tt.Frame()
	if !scroller.Panning() || state.Y() <= yBraked+0.5 {
		t.Fatalf("fine adjustment after braking lagged: panning=%v before=%.2f after=%.2f", scroller.Panning(), yBraked, state.Y())
	}
	tt.Release(ui.Point{X: 160, Y: 117})
	tt.Frame()
}
