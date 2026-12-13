package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func longPenDoc() string {
	var sb strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&sb, "第 %02d 段测试文本，用于验证手写笔滑动滚动页面与长按临时选字的交互手感。\n\n", i)
	}
	return sb.String()
}

func newPenScrollTester(t *testing.T, md string, penScroll bool, openLink func(string)) (*Editor, *ui.Tester) {
	t.Helper()
	e := New(md)
	tt := ui.NewTester(func() {
		c := ui.Current()
		w := c.Size().Get().Width
		View(e, Options{
			Width:     w,
			Theme:     c.Theme(),
			PenScroll: penScroll,
			OpenLink:  openLink,
		})
	}, 900, 480)
	tt.Frame()
	return e, tt
}

func TestPenScrollDragPansWithoutSelectingAndMouseStillSelects(t *testing.T) {
	e, tt := newPenScrollTester(t, longPenDoc(), true, nil)
	if e.Scroll.MaxY() < 300 {
		t.Fatalf("expected scrollable document, maxY=%.1f", e.Scroll.MaxY())
	}

	// Stylus drag pans the page without selecting text.
	tt.UsePointer(ui.PointerPen, 0.6)
	start := ui.Point{X: 360, Y: 340}
	tt.Press(start, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 280})
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 200})
	// Hold briefly before releasing so we measure pure direct pan distance first.
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: 360, Y: 200})
	tt.Frame()

	if e.Scroll.Y() < 110 || e.Scroll.Y() > 170 {
		t.Fatalf("stylus pan scrollY = %.1f, want ~140", e.Scroll.Y())
	}
	if e.Anchor != e.Caret {
		t.Fatalf("stylus pan should not select text, got selection [%d,%d]", e.Anchor, e.Caret)
	}

	// Mouse drag on the exact same editor still selects text normally.
	scrollBeforeMouse := e.Scroll.Y()
	tt.UsePointer(ui.PointerMouse, 0)
	tt.Press(ui.Point{X: 260, Y: 200}, 0)
	tt.MoveTo(ui.Point{X: 460, Y: 200})
	tt.Release(ui.Point{X: 460, Y: 200})
	tt.Frame()

	if e.Anchor == e.Caret {
		t.Fatalf("mouse drag should still select text when PenScroll is enabled")
	}
	if abs32(e.Scroll.Y()-scrollBeforeMouse) > 1 {
		t.Fatalf("mouse drag unexpectedly scrolled page: %.1f -> %.1f", scrollBeforeMouse, e.Scroll.Y())
	}

	// When PenScroll is disabled, stylus drag selects text as before.
	eOff, ttOff := newPenScrollTester(t, longPenDoc(), false, nil)
	ttOff.UsePointer(ui.PointerPen, 0.6)
	ttOff.Press(ui.Point{X: 260, Y: 160}, 0)
	ttOff.MoveTo(ui.Point{X: 460, Y: 160})
	ttOff.Release(ui.Point{X: 460, Y: 160})
	ttOff.Frame()
	if eOff.Anchor == eOff.Caret {
		t.Fatalf("stylus drag should select text when PenScroll is disabled")
	}
}

func TestPenScrollFlingInertiaAndStopOnTapOrReduceMotion(t *testing.T) {
	var opened []string
	var sb strings.Builder
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&sb, "第 %02d 段包含一个 [参考链接](https://example.com/%d) 用于验证惯性滑行与刹停。\n\n", i, i)
	}
	e, tt := newPenScrollTester(t, sb.String(), true, func(u string) { opened = append(opened, u) })
	e.ReadOnly = true
	e.directLinks = true
	tt.Frame()

	// Fast stylus flick starts inertia scrolling.
	tt.UsePointer(ui.PointerPen, 0.7)
	tt.Press(ui.Point{X: 360, Y: 380}, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 310})
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 220})
	tt.Advance(16 * time.Millisecond)
	tt.Release(ui.Point{X: 360, Y: 220})
	tt.Frame()

	yAtRelease := e.Scroll.Y()
	if !e.pen.flingActive {
		t.Fatalf("expected pen fling inertia to be active after fast flick")
	}
	for range 6 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	yMidFling := e.Scroll.Y()
	if yMidFling <= yAtRelease+40 {
		t.Fatalf("expected inertia to keep scrolling: release=%.1f mid=%.1f", yAtRelease, yMidFling)
	}

	// Tapping mid-fling stops inertia cleanly without activating any link.
	tt.Press(ui.Point{X: 360, Y: 220}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.Release(ui.Point{X: 360, Y: 220})
	tt.Frame()
	if e.pen.flingActive {
		t.Fatalf("tapping during fling should stop inertia immediately")
	}
	if len(opened) != 0 {
		t.Fatalf("tapping to brake fling should not open link: %v", opened)
	}
	yStopped := e.Scroll.Y()
	for range 5 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if abs32(e.Scroll.Y()-yStopped) > 1 {
		t.Fatalf("scroll kept moving after braking tap: %.1f -> %.1f", yStopped, e.Scroll.Y())
	}

	// ReduceMotion disables fling inertia while keeping direct drag scroll.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Press(ui.Point{X: 360, Y: 360}, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 240})
	tt.Advance(16 * time.Millisecond)
	tt.Release(ui.Point{X: 360, Y: 240})
	tt.Frame()
	if e.pen.flingActive {
		t.Fatalf("ReduceMotion should disable pen fling inertia")
	}
}

func TestPenScrollTapPlacesCaretAndLongPressOrDoubleTapSelects(t *testing.T) {
	var opened []string
	md := "第一行普通文字用于测试轻点定位光标。\n\n第二行包含 [测试链接](https://example.com/pen) 与更多词语供长按和双击选字测试。\n\n" + longPenDoc()
	e, tt := newPenScrollTester(t, md, true, func(u string) { opened = append(opened, u) })

	// Tap places caret cleanly.
	e.SetSelection(0, 0)
	tt.Frame()
	tt.UsePointer(ui.PointerPen, 0.5)
	tapPt := ui.Point{X: 360, Y: 105}
	tt.Press(tapPt, 0)
	tt.Advance(40 * time.Millisecond)
	tt.Release(tapPt)
	tt.Frame()
	if e.Caret == 0 || e.Anchor != e.Caret {
		t.Fatalf("stylus tap should move collapsed caret, got [%d,%d]", e.Anchor, e.Caret)
	}

	// Long-press pause (>= 380ms) transitions into text selection on drag.
	lpStart := ui.Point{X: 250, Y: 105}
	tt.Press(lpStart, 0)
	tt.Advance(420 * time.Millisecond)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 430, Y: 105})
	tt.Release(ui.Point{X: 430, Y: 105})
	tt.Frame()
	if e.Anchor == e.Caret {
		t.Fatalf("stylus long-press + drag should select text, got collapsed caret %d", e.Caret)
	}

	// Double-tap (native Clicks==2) selects a word and bypasses pen-scroll panning.
	e.SetSelection(0, 0)
	tt.Frame()
	dblPt := ui.Point{X: 320, Y: 105}
	tt.PressButton(dblPt, 0, 2)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 440, Y: 105})
	tt.Release(ui.Point{X: 440, Y: 105})
	tt.Frame()
	if e.Anchor == e.Caret {
		t.Fatalf("stylus native double-tap + drag should select text, got collapsed caret %d", e.Caret)
	}

	// Tap-then-drag with slight nib drift (Clicks==1) also enters text selection cleanly.
	e.SetSelection(0, 0)
	tt.Frame()
	tt.Press(dblPt, 0)
	tt.Advance(30 * time.Millisecond)
	tt.Release(dblPt)
	tt.Advance(80 * time.Millisecond)
	driftPt := ui.Point{X: dblPt.X + 5, Y: dblPt.Y + 3}
	tt.Press(driftPt, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 440, Y: 105})
	tt.Release(ui.Point{X: 440, Y: 105})
	tt.Frame()
	if e.Anchor == e.Caret {
		t.Fatalf("stylus tap-then-drag with slight drift should select text, got collapsed caret %d", e.Caret)
	}
	_ = opened
}
