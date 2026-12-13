package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/egoist/mygo/style"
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
	if len(opened) != 0 {
		t.Fatalf("selection opened links: %v", opened)
	}
}

func TestPenScrollHoldCancelAndFocus(t *testing.T) {
	var opened []string
	e, tt := newPenScrollTester(t, "[Jump to guide](guide.md)\n\n"+longPenDoc(), true, func(s string) { opened = append(opened, s) })
	e.SetReadOnly(true)
	changeOptions(e, func(o *Options) { o.DirectLinks = true })
	tt.Frame()
	r := e.rows[0]
	p := ui.Point{X: r.x + 15, Y: r.y + 10}
	tt.UsePointer(ui.PointerPen, .5)
	tt.Press(p, 0)
	if !tt.Focused("文档") || e.pen.phase != penPending {
		t.Fatal("initial press did not focus the writing surface")
	}
	tt.CancelPress()
	tt.Advance(time.Second)
	if e.pen.phase != penIdle || e.pen.cancelLongPress != nil || e.dragging || len(opened) != 0 {
		t.Fatal("canceled press survived its timer")
	}
	for _, cancel := range []bool{true, false} {
		tt.Press(p, 0)
		tt.Advance(penLongPressDelay + time.Millisecond)
		if !e.dragging || e.pen.phase != penSelecting || e.SelectedText() != "Jump" {
			t.Fatalf("hold did not highlight word for selection: %v %q (%d..%d)", e.pen.phase, e.SelectedText(), e.Anchor, e.Caret)
		}
		if cancel {
			tt.CancelPress()
		} else {
			tt.Release(p)
		}
		if e.dragging || e.pen.phase != penIdle || len(opened) != 0 {
			t.Fatalf("hold armed a click or left a selection drag: %v", opened)
		}
	}
	tt.Press(p, 0)
	tt.SetWindowActive(false)
	tt.Advance(time.Second)
	if e.pen.phase != penIdle || e.pen.cancelLongPress != nil || e.dragging {
		t.Fatal("inactive window retained a pen gesture")
	}
	tt.CancelPress()
	tt.SetWindowActive(true)
	tt.ClickAt(p)
	if len(opened) != 1 || opened[0] != "guide.md" {
		t.Fatalf("tap opened %v", opened)
	}
}

func TestPenScrollFlingInterruptionAndAnchor(t *testing.T) {
	e, tt := newPenScrollTester(t, strings.Repeat("Virtual paragraph.\n\n", virtualizeLeafThreshold+100), true, nil)
	changeOptions(e, func(o *Options) { o.OnZoom = func(float32) {} })
	tt.Frame()
	tt.UsePointer(ui.PointerPen, .6)
	p, q := ui.Point{X: 300, Y: 330}, ui.Point{X: 300, Y: 240}
	flick := func() {
		t.Helper()
		tt.Press(p, 0)
		tt.Advance(16 * time.Millisecond)
		tt.MoveTo(q)
		tt.Release(q)
		if !e.pen.flingActive {
			t.Fatal("fast release did not start inertia")
		}
	}
	flick()
	a := e.materializeAnchor()
	a.offset += 5
	before := e.Scroll.Y()
	e.restoreResizeAnchor(a)
	corrected := e.Scroll.Y()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if corrected <= before+1 || !e.pen.flingActive || e.Scroll.Y() <= corrected {
		t.Fatalf("reflow interrupted fling: %g -> %g -> %g", before, corrected, e.Scroll.Y())
	}
	tt.Pinch(q, 1.1)
	if e.pen.flingActive {
		t.Fatal("handled pinch left inertia active")
	}
	flick()
	tt.Wheel(q, 0, -30, false, ui.Ctrl)
	if e.pen.flingActive {
		t.Fatal("zoom wheel left inertia active")
	}
	flick()
	tt.Key(0, ui.KeyEscape)
	if e.pen.flingActive {
		t.Fatal("key did not interrupt inertia")
	}
	flick()
	tt.Scroll(q, 0, 35)
	if e.pen.flingActive {
		t.Fatal("wheel did not interrupt inertia")
	}
	flick()
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if e.pen.flingActive {
		t.Fatal("ReduceMotion did not stop ongoing inertia")
	}
	tt.SetPreferences(ui.Preferences{})
	e.Scroll.SetY(0)
	tt.Frame()
	tt.Press(q, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(p)
	tt.Release(p)
	if e.pen.flingActive || e.Scroll.Y() != 0 {
		t.Fatal("outward drag at top started a phantom fling")
	}
}

func TestPenScrollControlTapsAndHover(t *testing.T) {
	e, tt := newPenScrollTester(t, "- [ ] task\n\n<details>\n<summary>More</summary>\n\nBody\n\n</details>\n\n"+longPenDoc(), true, nil)
	tt.UsePointer(ui.PointerPen, .5)
	r := e.rows[0]
	task := ui.Point{X: r.x - 12, Y: r.y + 10}
	tt.Press(task, 0)
	e.input(canvasinput.Event{Kind: canvasinput.PointerMove, Button: -1, Y: 300}, nil, nil, nil)
	if e.pen.phase != penPending {
		t.Fatal("hover started a pan")
	}
	tt.Release(task)
	if !e.Doc.Blocks[0].Checked {
		t.Fatal("task tap lost")
	}
	tt.Press(task, 0)
	tt.CancelPress()
	if !e.Doc.Blocks[0].Checked {
		t.Fatal("canceled second press toggled task")
	}
	tt.ClickCount(task, 2)
	if e.Doc.Blocks[0].Checked {
		t.Fatal("second native click did not uncheck task")
	}
	if len(e.foldButtons) == 0 {
		t.Fatal("missing toggle button")
	}
	f := e.foldButtons[0].rect
	p := ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2}
	for _, folded := range []bool{false, true} {
		tt.ClickAt(p)
		tt.Frame()
		if e.IsFolded(e.Doc.Blocks[1]) != folded {
			t.Fatalf("fold state after successive taps, want %v", folded)
		}
	}
}

func TestPenScrollUnmountCancelsOnlyOwningPane(t *testing.T) {
	for _, second := range []bool{true, false} {
		e := New(longPenDoc())
		show := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			o := Options{Width: 420, Theme: ui.Current().Theme(), PenScroll: true}
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				View(e, o)
				ui.Show(show.Get, func() { View(e, o) })
			})
		}, 900, 620)
		tt.Frame()
		right := e.mount
		p := ui.Point{X: 200, Y: 180}
		if second {
			p.X = 650
		}
		tt.UsePointer(ui.PointerPen, .5)
		tt.Press(p, 0)
		if e.pen.phase != penPending || (e.pen.owner == right) != second {
			t.Fatalf("wrong gesture owner for second=%v", second)
		}
		show.Set(false)
		tt.Frame()
		tt.Advance(time.Second)
		if second {
			if e.pen.owner != nil || e.pen.cancelLongPress != nil || e.dragging {
				t.Fatal("removed pane kept its press")
			}
		} else if e.pen.phase != penSelecting || !e.dragging {
			t.Fatal("removing another pane interrupted selection")
		}
		tt.CancelPress()
	}
}

func TestPenScrollCodeButtonsAndHorizontalDrag(t *testing.T) {
	e, tt := newPenScrollTester(t, "```go\n"+strings.Repeat("var a = 1; ", 35)+"\n```\n\n"+longPenDoc(), true, nil)
	tt.UsePointer(ui.PointerPen, .6)
	d := findCodeDecoration(t, e, "")
	b := wrapButton(d)
	tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	box, _, _, _, _, nowrap := e.codeScrollFor(e.rows[0])
	if !nowrap || box.H <= 14 {
		t.Fatalf("pen tap did not toggle wrapping: %+v", box)
	}
	p := ui.Point{X: box.X + 200, Y: box.Y + 6}
	q := ui.Point{X: p.X - 80, Y: p.Y}
	tt.Press(p, 0)
	tt.MoveTo(q)
	tt.Release(q)
	if e.codeScrollX[d.id] != 80-penSlop || e.pressedCodeID != "" || e.Scroll.Y() != 0 {
		t.Fatalf("horizontal drag x=%v, pressed=%q", e.codeScrollX[d.id], e.pressedCodeID)
	}
	p.Y = box.Y + box.H - 5
	tt.Press(p, 0)
	if e.codeBarDrag != d.id || e.pen.phase != penIdle {
		t.Fatal("pen stole the horizontal scrollbar")
	}
	tt.Release(p)
}

func TestPenScrollCompactBlocks(t *testing.T) {
	for _, picture := range []bool{false, true} {
		md := "```go\n" + strings.Repeat("println(1)\n", 40) + "```"
		if picture {
			md = "![Tall](tall.png)"
		}
		e, tt := compactTester(md+"\n\n"+longPenDoc(), 900, 180, 180, ImageResource{Bitmap: makeTallGradientBitmap(400, 520), Width: 400, Height: 520, Local: true})
		changeOptions(e, func(o *Options) { o.PenScroll = true })
		tt.Frame()
		r := e.rows[0]
		p := ui.Point{X: r.rect.X + r.rect.W/2, Y: r.y + 110}
		if picture {
			b := r.picture.bounds
			p = ui.Point{X: b.X + b.W/2, Y: b.Y + 110}
		}
		tt.UsePointer(ui.PointerPen, .6)
		q := ui.Point{X: p.X, Y: p.Y - 60}
		tt.Press(p, 0)
		tt.Advance(20 * time.Millisecond)
		tt.MoveTo(q)
		tt.Advance(150 * time.Millisecond)
		tt.Release(q)
		tt.Frame()
		id := r.leaf.Block.ID
		got := e.codeScrollY[id]
		if picture {
			got = e.imageScrollY[id]
		}
		if got != 60-penSlop || e.Scroll.Y() != 0 || e.pen.flingActive || e.pressedCodeID != "" || e.pen.phase != penIdle {
			t.Fatalf("picture=%v: inner=%g outer=%g pressed=%q phase=%v", picture, got, e.Scroll.Y(), e.pressedCodeID, e.pen.phase)
		}
		tt.Press(p, 0)
		tt.Advance(20 * time.Millisecond)
		tt.MoveTo(q)
		tt.Release(q)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if !e.pen.flingActive || e.codeScrollY[id]+e.imageScrollY[id] <= 2*(60-penSlop) || e.Scroll.Y() != 0 {
			t.Fatalf("picture=%v: expected inertia inside compact block", picture)
		}
		tt.Wheel(p, 0, 3000, false, 0)
		tt.Press(p, 0)
		tt.MoveTo(q)
		tt.Release(q)
		if e.Scroll.Y() < 50 {
			t.Fatalf("picture=%v: edge did not hand off to page", picture)
		}
	}
}

func TestPenScrollDirectHandlesAndEndParagraph(t *testing.T) {
	e, tt := newPenScrollTester(t, "First\n\nSecond\n\n| A | B |\n|---|---|\n| 1 | 2 |", true, nil)
	tt.UsePointer(ui.PointerPen, .6)
	first, second := e.handles[0].rect, e.handles[1].rect
	tt.Press(ui.Point{X: first.X + 10, Y: first.Y + 10}, 0)
	tt.Release(ui.Point{X: second.X + 10, Y: second.Y + 10})
	if e.Doc.Blocks[1].Text() != "First" {
		t.Fatal("block handle did not move the block")
	}
	h := e.resizers[0]
	tt.Press(ui.Point{X: h.x, Y: h.y + 12}, 0)
	tt.Release(ui.Point{X: h.x + 35, Y: h.y + 12})
	if widths := e.Doc.Blocks[2].Widths; len(widths) != 2 || widths[0] <= widths[1] {
		t.Fatalf("resize handle did not resize: %v", widths)
	}
	d, ok := e.tableDecoration(e.Doc.Blocks[2].ID)
	if !ok {
		t.Fatal("missing table")
	}
	b := columnBar(d, 0)
	p := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	tt.Press(p, 0)
	if !e.tableColDrag.holding || e.pen.phase != penIdle {
		t.Fatal("column bar lost the pen press")
	}
	tt.Release(p)
	end, ok := e.endParagraphRect()
	if !ok {
		t.Fatal("missing insertion affordance")
	}
	p = ui.Point{X: end.X + 80, Y: end.Y + 15}
	tt.Press(p, 0)
	tt.Advance(time.Second)
	tt.CancelPress()
	if len(e.Doc.Blocks) != 3 {
		t.Fatal("canceled hold inserted a paragraph")
	}
	tt.ClickAt(p)
	if len(e.Doc.Blocks) != 4 {
		t.Fatal("tap did not insert exactly one paragraph")
	}
}

func TestPenScrollAnnotationAndInlineMath(t *testing.T) {
	e, tt := newPenScrollTester(t, "Hand drawn notes\n\nBefore $x^2+1$ after.", true, nil)
	tt.UsePointer(ui.PointerPen, .5)
	focus(e, tt)
	e.SetSelection(5, 10)
	e.Annotate("wavy", "")
	tt.Frame()
	clickAt(e, tt, 7)
	if !e.markPop.open || e.markPop.start != 5 || e.markPop.end != 10 {
		t.Fatal("pen tap did not open the annotation")
	}
	tt.Key(0, ui.KeyEscape)
	r := e.rows[1]
	obj := r.layout.objects[0].rect
	tt.ClickAt(ui.Point{X: r.x + obj.X + obj.W/2, Y: r.y + obj.Y + obj.H/2})
	if e.inlinePopLayout == nil {
		t.Fatal("pen tap did not open the formula")
	}
	p := ui.Point{X: e.inlinePopSource.X + e.inlinePopLayout.Caret(0).X, Y: e.inlinePopRect.Y + e.inlinePopRect.H/2}
	q := ui.Point{X: e.inlinePopSource.X + e.inlinePopLayout.Caret(3).X, Y: p.Y}
	tt.Press(p, 0)
	tt.MoveTo(q)
	tt.Release(q)
	if e.Anchor != e.inlinePopStart || e.Caret != e.inlinePopStart+3 || e.pen.phase != penIdle {
		t.Fatalf("pen did not select formula source: %d..%d", e.Anchor, e.Caret)
	}
}

func penPointFor(e *Editor, tt *ui.Tester, at int) ui.Point {
	r, _, _ := e.BoundsForRange(ui.TextInputRange{Start: at, End: at})
	b, _ := tt.Find("文档")
	return ui.Point{X: b.X + r.X + 2, Y: b.Y + r.Y + r.H/2}
}

func TestPenScrollLongPressHighlightsWordOrCharAndDragsBothWays(t *testing.T) {
	md := "Hello Stable Diffusion world.\n\n波兰数字艺术家长用古典油画质感画奇幻游戏原画。"
	e, tt := newPenScrollTester(t, md, true, nil)
	tt.UsePointer(ui.PointerPen, 0.5)

	// 1. Long-press on an ASCII word immediately highlights the whole word and keeps it on release.
	wordIdx := strings.Index(md, "Stable") + 2
	wordPt := penPointFor(e, tt, wordIdx)
	tt.Press(wordPt, 0)
	tt.Advance(penLongPressDelay + 20*time.Millisecond)
	tt.Frame()
	if got := e.SelectedText(); got != "Stable" {
		t.Fatalf("long-press on ASCII word selected %q, want %q", got, "Stable")
	}
	tt.MoveTo(penPointFor(e, tt, wordIdx+1))
	tt.Advance(40 * time.Millisecond)
	if got := e.SelectedText(); got != "Stable" {
		t.Fatalf("movement within the original word shrank it to %q", got)
	}
	tt.Release(wordPt)
	tt.Frame()
	if got := e.SelectedText(); got != "Stable" {
		t.Fatalf("releasing after long-press lost word selection: got %q", got)
	}

	// 2. Long-press on CJK text selects the single character under the nib (not the whole paragraph),
	// and dragging left keeps the initial character included even if the driver drops PointerPen mid-drag.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	cjkStart := ui.UTF16Len("Hello Stable Diffusion world.\n") // UTF-16 offset of second paragraph
	cjkPt := penPointFor(e, tt, cjkStart+5)                    // '艺'
	leftPt := penPointFor(e, tt, cjkStart+2)                   // '数'
	rightPt := penPointFor(e, tt, cjkStart+9)                  // '典'

	tt.Press(cjkPt, 0)
	tt.Advance(penLongPressDelay + 20*time.Millisecond)
	tt.Frame()
	if got := e.SelectedText(); len([]rune(got)) != 1 {
		t.Fatalf("long-press on CJK should select 1 rune, got %q", got)
	}
	// Simulate a stylus driver omitting MI_WP_SIGNATURE on subsequent Move/Up frames.
	tt.UsePointer(ui.PointerMouse, 0)
	tt.MoveTo(leftPt)
	tt.Frame()
	if got := e.SelectedText(); len([]rune(got)) < 3 {
		t.Fatalf("dragging left after long-press did not extend selection: %q", got)
	}
	tt.MoveTo(rightPt)
	tt.Release(rightPt)
	tt.Frame()
	if got := e.SelectedText(); len([]rune(got)) < 3 {
		t.Fatalf("dragging right after long-press did not extend selection: %q", got)
	}
}

func TestPenScrollHoldOffTextAndOnRightHalfOfGlyph(t *testing.T) {
	e, tt := newPenScrollTester(t, "中文 hello", true, nil)
	tt.UsePointer(ui.PointerPen, .5)
	p, next := penPointFor(e, tt, 0), penPointFor(e, tt, 1)
	p.X = next.X - 4
	tt.Press(p, 0)
	tt.Advance(penLongPressDelay + time.Millisecond)
	tt.Release(p)
	if got := e.SelectedText(); got != "中" {
		t.Fatalf("right half of first glyph selected %q", got)
	}
	p.X += 200
	tt.Press(p, 0)
	tt.Advance(penLongPressDelay + time.Millisecond)
	tt.Release(p)
	if got := e.SelectedText(); got != "" {
		t.Fatalf("blank space selected %q", got)
	}
}

func TestPenScrollBrakeFineTuneHasNoSlopLag(t *testing.T) {
	e, tt := newPenScrollTester(t, longPenDoc(), true, nil)
	tt.UsePointer(ui.PointerPen, 0.6)

	// Start inertial coasting with a quick flick.
	tt.Press(ui.Point{X: 360, Y: 380}, 0)
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 300})
	tt.Advance(16 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 200})
	tt.Advance(16 * time.Millisecond)
	tt.Release(ui.Point{X: 360, Y: 200})
	tt.Frame()
	if !e.pen.flingActive {
		t.Fatal("expected fling to be active")
	}
	tt.Advance(16 * time.Millisecond)
	tt.Frame()

	// Press again mid-fling to brake and nudge by only 3 DIP (< penSlop=5):
	// fine-tuning must respond immediately without waiting for the full slop.
	yBefore := e.Scroll.Y()
	tt.Press(ui.Point{X: 360, Y: 220}, 0)
	tt.Advance(10 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 360, Y: 217})
	tt.Frame()
	if e.pen.phase != penPanning || e.Scroll.Y() <= yBefore+1 {
		t.Fatalf("fine-tuning mid-fling lagged behind slop: phase=%v y %.1f -> %.1f", e.pen.phase, yBefore, e.Scroll.Y())
	}
	tt.Release(ui.Point{X: 360, Y: 217})
	tt.Frame()
}
