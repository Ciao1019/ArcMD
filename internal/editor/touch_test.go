package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

type touchTestOpts struct {
	width, height float32
	phone         bool
	readOnly      bool
	outline       bool
	codeMaxH      float32
	imageMaxH     float32
	loadImage     func(string) ImageResource
	openLink      func(string)
}

func newTouchTester(md string, cfg touchTestOpts) (*Editor, *ui.Tester) {
	if cfg.width == 0 {
		cfg.width = 390
	}
	if cfg.height == 0 {
		cfg.height = 844
	}
	e := New(md)
	e.ReadOnly = cfg.readOnly
	return newTouchTesterForEditor(e, cfg)
}

func newTouchTesterForEditor(e *Editor, cfg touchTestOpts) (*Editor, *ui.Tester) {
	if cfg.width == 0 {
		cfg.width = 390
	}
	if cfg.height == 0 {
		cfg.height = 844
	}
	outline := cfg.outline
	tt := ui.NewTester(func() {
		c := ui.Current()
		w := c.Size().Get().Width
		opts := Options{
			Width:          w,
			Theme:          c.Theme(),
			Phone:          cfg.phone,
			CodeMaxHeight:  cfg.codeMaxH,
			ImageMaxHeight: cfg.imageMaxH,
			LoadImage:      cfg.loadImage,
			OpenLink:       cfg.openLink,
		}
		if cfg.outline {
			opts.Outline = outline
			opts.SetOutline = func(v bool) { outline = v }
		}
		View(e, opts)
	}, cfg.width, cfg.height)
	tt.Frame()
	return e, tt
}

func fingerDrag(tt *ui.Tester, from, to ui.Point, steps int, stepDelay time.Duration) {
	tt.FingerDown(from)
	for i := 1; i <= steps; i++ {
		if stepDelay > 0 {
			tt.Advance(stepDelay)
		}
		f := float32(i) / float32(steps)
		tt.FingerMove(ui.Point{
			X: from.X + (to.X-from.X)*f,
			Y: from.Y + (to.Y-from.Y)*f,
		})
	}
	tt.FingerUp(to)
	tt.Frame()
}

func pointerTouchDrag(tt *ui.Tester, from, to ui.Point, steps int, stepDelay time.Duration) {
	tt.UsePointer(ui.PointerTouch, 0)
	tt.Press(from, 0)
	for i := 1; i <= steps; i++ {
		if stepDelay > 0 {
			tt.Advance(stepDelay)
		}
		f := float32(i) / float32(steps)
		tt.MoveTo(ui.Point{
			X: from.X + (to.X-from.X)*f,
			Y: from.Y + (to.Y-from.Y)*f,
		})
	}
	tt.Release(to)
	tt.Frame()
	tt.UsePointer(ui.PointerMouse, 0)
}

func longScrollMarkdown() string {
	return strings.Repeat("Scrolling touch paragraph with English words and 中文内容 for verification.\n\n", 80)
}

func docPointFor(t *testing.T, e *Editor, tt *ui.Tester, at int) ui.Point {
	t.Helper()
	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing writing surface")
	}
	r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: at, End: at})
	if !ok {
		t.Fatalf("missing bounds for offset %d", at)
	}
	return ui.Point{X: b.X + r.X + 2, Y: b.Y + r.Y + r.H/2}
}

func assertNoIME(t *testing.T, tt *ui.Tester, msg string) {
	t.Helper()
	if active, _ := tt.TextInputActive(); active {
		t.Fatalf("%s: expected TextInputActive() == false", msg)
	}
}

func assertIMEActive(t *testing.T, tt *ui.Tester, msg string) {
	t.Helper()
	if active, noIME := tt.TextInputActive(); !active || noIME {
		t.Fatalf("%s: expected TextInputActive() == (true, false), got (%v, %v)", msg, active, noIME)
	}
}

func assertNoNativeEditMenu(t *testing.T, tt *ui.Tester, msg string) {
	t.Helper()
	if items, _ := tt.EditMenu(); len(items) != 0 {
		t.Fatalf("%s: expected no mygo native EditMenu/ActionMode, got %v", msg, items)
	}
}

func TestTouchDragScrollsWithoutSelectionOrIME(t *testing.T) {
	cases := []struct {
		name     string
		phone    bool
		readOnly bool
		useFing  bool
		width    float32
		height   float32
	}{
		{name: "phone-editable", phone: true, readOnly: false, useFing: true, width: 390, height: 844},
		{name: "phone-readonly", phone: true, readOnly: true, useFing: true, width: 390, height: 844},
		{name: "desktop-touch-editable", phone: false, readOnly: false, useFing: false, width: 900, height: 650},
		{name: "desktop-touch-readonly", phone: false, readOnly: true, useFing: false, width: 900, height: 650},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{
				width:    tc.width,
				height:   tc.height,
				phone:    tc.phone,
				readOnly: tc.readOnly,
			})
			if tc.phone {
				assertNoIME(t, tt, "initial browse state")
			}
			start := ui.Point{X: tc.width / 2, Y: tc.height * 0.72}
			end := ui.Point{X: tc.width / 2, Y: tc.height * 0.25}
			if tc.useFing {
				fingerDrag(tt, start, end, 10, 20*time.Millisecond)
			} else {
				pointerTouchDrag(tt, start, end, 10, 20*time.Millisecond)
			}
			if e.Scroll.Y() <= 100 {
				t.Fatalf("expected touch drag to scroll down, got Scroll.Y()=%v", e.Scroll.Y())
			}
			if e.Anchor != e.Caret {
				t.Fatalf("touch drag created selection: Anchor=%d Caret=%d", e.Anchor, e.Caret)
			}
			if tc.phone {
				assertNoIME(t, tt, "after touch drag")
				assertNoNativeEditMenu(t, tt, "after touch drag")
			} else {
				// On desktop (!Phone), editorTextInput.ReadOnly() must never lock out physical keyboard typing.
				assertIMEActive(t, tt, "after desktop touch drag")
			}
		})
	}
}

func TestTouchFlingInertiaAndTapToStop(t *testing.T) {
	t.Run("coasts-and-clamps-edges", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		from := ui.Point{X: 195, Y: 700}
		tt.FingerDown(from)
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*60})
		}
		liftY := e.Scroll.Y()
		tt.FingerUp(ui.Point{X: 195, Y: 400})
		if liftY <= 0 {
			t.Fatalf("expected drag to scroll before lift, got %v", liftY)
		}
		prev := liftY
		for range 12 {
			tt.Advance(16 * time.Millisecond)
			cur := e.Scroll.Y()
			if cur < prev {
				t.Fatalf("fling moved backward from %v to %v", prev, cur)
			}
			prev = cur
		}
		if prev <= liftY+40 {
			t.Fatalf("expected fling inertia after lift: lift=%v after=%v", liftY, prev)
		}
		assertNoIME(t, tt, "during fling")
		if e.Anchor != e.Caret {
			t.Fatalf("fling selected text: %d:%d", e.Anchor, e.Caret)
		}
		// Let fling settle completely.
		tt.Advance(2 * time.Second)
		if e.scrollGlide.active {
			t.Fatal("expected fling to settle after 2s")
		}
		// Clamp at bottom edge with huge downward fling.
		e.Scroll.SetY(max(0, e.Scroll.MaxY()-80))
		tt.Frame()
		tt.FingerDown(ui.Point{X: 195, Y: 700})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*80})
		}
		tt.FingerUp(ui.Point{X: 195, Y: 300})
		tt.Advance(time.Second)
		if e.Scroll.Y() != e.Scroll.MaxY() {
			t.Fatalf("expected fling clamped at MaxY=%v, got %v", e.Scroll.MaxY(), e.Scroll.Y())
		}
		// Clamp at top edge with huge upward fling.
		e.Scroll.SetY(80)
		tt.Frame()
		tt.FingerDown(ui.Point{X: 195, Y: 200})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 200 + float32(i)*80})
		}
		tt.FingerUp(ui.Point{X: 195, Y: 600})
		tt.Advance(time.Second)
		if e.Scroll.Y() != 0 {
			t.Fatalf("expected fling clamped at 0, got %v", e.Scroll.Y())
		}
	})

	t.Run("respects-reduce-motion", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.FingerDown(ui.Point{X: 195, Y: 700})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*60})
		}
		tt.FingerUp(ui.Point{X: 195, Y: 400})
		liftY := e.Scroll.Y()
		tt.Advance(400 * time.Millisecond)
		if e.Scroll.Y() != liftY {
			t.Fatalf("expected ReduceMotion to disable fling: lift=%v after=%v", liftY, e.Scroll.Y())
		}
	})

	t.Run("tap-stops-fling-without-caret-link-or-ime", func(t *testing.T) {
		var opened string
		md := "[Open Link](https://example.org)\n\n" + longScrollMarkdown()
		e, tt := newTouchTester(md, touchTestOpts{
			phone:    true,
			openLink: func(u string) { opened = u },
		})
		e.SetSelection(0, 0)
		tt.Frame()
		// Start a fast downward fling.
		tt.FingerDown(ui.Point{X: 195, Y: 700})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*60})
		}
		tt.FingerUp(ui.Point{X: 195, Y: 400})
		tt.Advance(32 * time.Millisecond)
		if !e.scrollGlide.active || !e.scrollGlide.fling {
			t.Fatal("expected active fling before tap-to-stop")
		}
		caretBefore := e.Caret
		// Tap mid-fling to stop it.
		tapPt := ui.Point{X: 120, Y: 300}
		tt.FingerDown(tapPt)
		stoppedY := e.Scroll.Y()
		tt.FingerUp(tapPt)
		tt.Advance(400 * time.Millisecond)
		if e.scrollGlide.active {
			t.Fatal("expected tap to stop active fling")
		}
		if e.Scroll.Y() != stoppedY {
			t.Fatalf("scroll moved after tap-to-stop: stopped=%v after=%v", stoppedY, e.Scroll.Y())
		}
		if e.Caret != caretBefore || e.Anchor != e.Caret {
			t.Fatalf("tap-to-stop moved caret: before=%d after=%d:%d", caretBefore, e.Anchor, e.Caret)
		}
		if opened != "" {
			t.Fatalf("tap-to-stop opened link %q", opened)
		}
		assertNoIME(t, tt, "after tap-to-stop")
	})

	t.Run("drag-during-fling-resumes-scroll", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		tt.FingerDown(ui.Point{X: 195, Y: 700})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*60})
		}
		tt.FingerUp(ui.Point{X: 195, Y: 400})
		tt.Advance(32 * time.Millisecond)
		if !e.scrollGlide.active || !e.scrollGlide.fling {
			t.Fatal("expected active fling before resuming drag")
		}
		// Grab during fling and drag past slop.
		tt.FingerDown(ui.Point{X: 195, Y: 600})
		grabY := e.Scroll.Y()
		tt.FingerMove(ui.Point{X: 195, Y: 550})
		tt.FingerMove(ui.Point{X: 195, Y: 470})
		if e.Scroll.Y() <= grabY+40 {
			t.Fatalf("expected drag during fling to keep scrolling: grab=%v cur=%v", grabY, e.Scroll.Y())
		}
		tt.FingerUp(ui.Point{X: 195, Y: 470})
		assertNoIME(t, tt, "after drag during fling")
	})

	t.Run("single-step-fast-flick", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		from := ui.Point{X: 195, Y: 700}
		to := ui.Point{X: 195, Y: 580} // 120dp move (112dp past 8dp slop)
		tt.FingerDown(from)
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(to)
		liftY := e.Scroll.Y()
		if liftY < 100 {
			t.Fatalf("expected single-step fast flick to apply excess scroll past slop immediately, got %v", liftY)
		}
		tt.FingerUp(to)
		tt.Advance(200 * time.Millisecond)
		if e.Scroll.Y() <= liftY+40 {
			t.Fatalf("expected single-step fast flick to coast with fling inertia: lift=%v after=%v", liftY, e.Scroll.Y())
		}
		if e.Anchor != e.Caret {
			t.Fatalf("single-step fast flick created selection: %d:%d", e.Anchor, e.Caret)
		}
		assertNoIME(t, tt, "after single-step fast flick")
	})
}

func TestTouchTapActivatesIMEOnlyOnEditableText(t *testing.T) {
	t.Run("plain-text-places-caret-and-activates-ime", func(t *testing.T) {
		e, tt := newTouchTester("Hello touch editing world", touchTestOpts{phone: true})
		pt := docPointFor(t, e, tt, 6)
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if e.Caret != 6 || e.Anchor != 6 {
			t.Fatalf("expected caret at 6, got %d:%d", e.Anchor, e.Caret)
		}
		assertIMEActive(t, tt, "after clean tap on editable text")
	})

	t.Run("checkbox-toggles-without-ime", func(t *testing.T) {
		e, tt := newTouchTester("- [ ] Buy milk\n\nPlain line", touchTestOpts{phone: true})
		b, _ := tt.Find("文档")
		r := e.rows[0]
		pt := ui.Point{X: b.X + r.x - 14, Y: b.Y + r.y + r.rect.H/2}
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if !e.Doc.Blocks[0].Checked {
			t.Fatal("expected tap on checkbox to toggle checked state")
		}
		assertNoIME(t, tt, "after tapping checkbox")
	})

	t.Run("fold-chevron-toggles-without-ime", func(t *testing.T) {
		md := "```go\npackage main\n\nfunc f() {}\n```\n\nAfter code"
		e, tt := newTouchTester(md, touchTestOpts{phone: true})
		b, _ := tt.Find("文档")
		d := findCodeDecoration(t, e, e.Doc.Blocks[0].ID)
		fb := codeFoldButton(d)
		pt := ui.Point{X: b.X + fb.X + fb.W/2, Y: b.Y + fb.Y + fb.H/2}
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if !e.IsCodeFolded(e.Doc.Blocks[0].ID) {
			t.Fatal("expected tap on code fold chevron to fold code block")
		}
		assertNoIME(t, tt, "after tapping code fold chevron")
	})

	t.Run("code-copy-button-copies-without-ime", func(t *testing.T) {
		const code = "fmt.Println(\"touch\")"
		e, tt := newTouchTester("```go\n"+code+"\n```", touchTestOpts{phone: true})
		b, _ := tt.Find("文档")
		d := findCodeDecoration(t, e, e.Doc.Blocks[0].ID)
		cb := copyButton(d)
		pt := ui.Point{X: b.X + cb.X + cb.W/2, Y: b.Y + cb.Y + cb.H/2}
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if got := tt.Clipboard(); got != code {
			t.Fatalf("expected clipboard %q, got %q", code, got)
		}
		assertNoIME(t, tt, "after tapping code copy button")
	})

	t.Run("web-link-card-opens-without-ime", func(t *testing.T) {
		const url = "https://example.org/touch-card"
		var opened string
		doc := New("").Doc
		doc.Blocks = []*document.Block{{
			ID:   "card-1",
			Kind: "paragraph",
			Runs: []document.Run{{
				Text: "Example Touch Card",
				Style: document.Style{
					Link: url,
					Web:  (document.LinkDisplay{Card: true, Summary: "Card summary"}).WebLink(),
				},
			}},
		}}
		e := FromDocument(doc)
		e, tt := newTouchTesterForEditor(e, touchTestOpts{
			phone:    true,
			openLink: func(u string) { opened = u },
		})
		if !isWebCard(e.Doc.Blocks[0]) {
			t.Fatal("test fixture is not a web card")
		}
		b, _ := tt.Find("文档")
		r := e.rows[0]
		pt := ui.Point{X: b.X + r.rect.X + r.rect.W/2, Y: b.Y + r.rect.Y + r.rect.H/2}
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if opened != url {
			t.Fatalf("expected web card tap to open %q, got %q", url, opened)
		}
		assertNoIME(t, tt, "after tapping web link card")
	})

	t.Run("inline-link-opens-without-ime", func(t *testing.T) {
		const url = "https://example.org/inline"
		var opened string
		e, tt := newTouchTester("See [ArcMD]("+url+") now", touchTestOpts{
			phone:    true,
			openLink: func(u string) { opened = u },
		})
		pt := docPointFor(t, e, tt, 6) // inside "ArcMD"
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if opened != url {
			t.Fatalf("expected inline link tap to open %q, got %q", url, opened)
		}
		assertNoIME(t, tt, "after tapping inline link")
	})

	t.Run("readonly-tap-collapses-selection-and-keeps-ime-off", func(t *testing.T) {
		e, tt := newTouchTester("Read only touch text", touchTestOpts{phone: true, readOnly: true})
		e.SetSelection(0, 9)
		tt.Frame()
		pt := docPointFor(t, e, tt, 12)
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		if e.Anchor != e.Caret {
			t.Fatalf("expected ReadOnly tap to collapse selection, got %d:%d", e.Anchor, e.Caret)
		}
		assertNoIME(t, tt, "after ReadOnly tap")
	})

	t.Run("side-margin-tap-blurs-and-hides-ime", func(t *testing.T) {
		e, tt := newTouchTester("Margin blur paragraph", touchTestOpts{
			phone:  true,
			width:  900,
			height: 650,
		})
		e.Focus()
		tt.Frame()
		assertIMEActive(t, tt, "after focus")
		b, _ := tt.Find("文档")
		rightMarginX := b.X + e.padding + e.BodyWidth() + 40
		lineY := b.Y + e.handles[0].top + 10
		tt.FingerDown(ui.Point{X: rightMarginX, Y: lineY})
		tt.FingerUp(ui.Point{X: rightMarginX, Y: lineY})
		tt.Frame()
		if e.Focused() {
			t.Fatal("expected side margin tap to blur editor")
		}
		assertNoIME(t, tt, "after side margin tap")
	})
}

func TestTouchScrollPreservesActiveIMECompositionAndSelection(t *testing.T) {
	e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
	e.Focus()
	e.SetSelection(5, 14)
	tt.Frame()
	assertIMEActive(t, tt, "after e.Focus()")

	// 1. Non-collapsed selection survives vertical finger drag.
	selBefore := e.Selection().Range
	fingerDrag(tt, ui.Point{X: 195, Y: 700}, ui.Point{X: 195, Y: 320}, 8, 20*time.Millisecond)
	if e.Scroll.Y() <= 100 {
		t.Fatalf("expected scroll while editing with selection, got %v", e.Scroll.Y())
	}
	if e.Selection().Range != selBefore {
		t.Fatalf("touch scroll changed selection from %+v to %+v", selBefore, e.Selection().Range)
	}
	assertIMEActive(t, tt, "after touch scroll with active selection")

	// 2. Active IME composition survives vertical finger drag.
	e.SetSelection(2, 2)
	tt.Frame()
	tt.Compose("pinyin", 6)
	tt.Frame()
	markedBefore, composingBefore := e.MarkedRange()
	if !composingBefore || !e.Composing() {
		t.Fatal("expected active IME composition before touch scroll")
	}
	scrollBefore := e.Scroll.Y()
	fingerDrag(tt, ui.Point{X: 195, Y: 700}, ui.Point{X: 195, Y: 350}, 8, 20*time.Millisecond)
	if e.Scroll.Y() <= scrollBefore+80 {
		t.Fatalf("expected scroll while composing: before=%v after=%v", scrollBefore, e.Scroll.Y())
	}
	markedAfter, composingAfter := e.MarkedRange()
	if !composingAfter || !e.Composing() || markedAfter != markedBefore {
		t.Fatalf("touch scroll broke composition: before=%+v/%v after=%+v/%v", markedBefore, composingBefore, markedAfter, composingAfter)
	}
	assertIMEActive(t, tt, "after touch scroll with active composition")
}

func TestTouchCancelAbortsPendingAndDragCleanly(t *testing.T) {
	t.Run("phone-cancel-pending", func(t *testing.T) {
		var opened string
		e, tt := newTouchTester("[Link](https://example.org) and plain text", touchTestOpts{
			phone:    true,
			openLink: func(u string) { opened = u },
		})
		e.SetSelection(10, 10)
		tt.Frame()
		pt := docPointFor(t, e, tt, 2)
		tt.FingerDown(pt)
		tt.FingerMove(ui.Point{X: pt.X + 2, Y: pt.Y + 2}) // inside touchSlopDIP
		tt.FingerCancel()
		tt.Frame()
		if e.touch.active() {
			t.Fatal("expected touch state reset after pending FingerCancel")
		}
		if e.Caret != 10 || e.Anchor != 10 {
			t.Fatalf("pending cancel moved caret to %d:%d", e.Anchor, e.Caret)
		}
		if opened != "" {
			t.Fatalf("pending cancel opened link %q", opened)
		}
		assertNoIME(t, tt, "after pending FingerCancel")
	})

	t.Run("phone-cancel-active-scroll", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		tt.FingerDown(ui.Point{X: 195, Y: 700})
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 195, Y: 700 - float32(i)*50})
		}
		yAtCancel := e.Scroll.Y()
		if yAtCancel <= 0 {
			t.Fatalf("expected scroll before cancel, got %v", yAtCancel)
		}
		tt.FingerCancel()
		tt.Advance(400 * time.Millisecond)
		if e.touch.active() {
			t.Fatal("expected touch state reset after active scroll FingerCancel")
		}
		if e.scrollGlide.active {
			t.Fatal("expected no fling after FingerCancel")
		}
		if e.Scroll.Y() != yAtCancel {
			t.Fatalf("scroll moved after FingerCancel: cancel=%v after=%v", yAtCancel, e.Scroll.Y())
		}
		if e.Anchor != e.Caret {
			t.Fatalf("cancel created selection: %d:%d", e.Anchor, e.Caret)
		}
		assertNoIME(t, tt, "after active scroll FingerCancel")
	})

	t.Run("desktop-touch-cancel-press", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: false, width: 900, height: 650})
		tt.UsePointer(ui.PointerTouch, 0)
		defer tt.UsePointer(ui.PointerMouse, 0)
		// Pending cancel.
		pt := docPointFor(t, e, tt, 4)
		e.SetSelection(0, 0)
		tt.Press(pt, 0)
		tt.CancelPress()
		tt.Frame()
		if e.touch.active() || e.Caret != 0 || e.Anchor != 0 {
			t.Fatalf("pending CancelPress leaked state: active=%v sel=%d:%d", e.touch.active(), e.Anchor, e.Caret)
		}
		assertIMEActive(t, tt, "desktop CancelPress keeps keyboard active")
		// Active drag cancel.
		tt.Press(ui.Point{X: 450, Y: 550}, 0)
		for i := 1; i <= 5; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.MoveTo(ui.Point{X: 450, Y: 550 - float32(i)*50})
		}
		yAtCancel := e.Scroll.Y()
		tt.CancelPress()
		tt.Advance(400 * time.Millisecond)
		if e.touch.active() || e.scrollGlide.active || e.Scroll.Y() != yAtCancel || e.Anchor != e.Caret {
			t.Fatalf("active CancelPress leaked state: active=%v glide=%v y=%v/%v sel=%d:%d",
				e.touch.active(), e.scrollGlide.active, e.Scroll.Y(), yAtCancel, e.Anchor, e.Caret)
		}
		assertIMEActive(t, tt, "desktop active CancelPress keeps keyboard active")
	})

	t.Run("android-cancel-sentinel-all-modes", func(t *testing.T) {
		sentinel := ui.Point{X: -1e6, Y: -1e6}
		sendSentinelCancel := func(e *Editor, pt ui.Point, evTime float64) {
			move := canvasinput.Event{
				Kind:      canvasinput.PointerMove,
				Button:    0,
				X:         sentinel.X,
				Y:         sentinel.Y,
				Window:    sentinel,
				HasWindow: true,
				Pointer:   ui.PointerTouch,
				EventTime: evTime,
			}
			cancel := canvasinput.Event{
				Kind:      canvasinput.PointerUp,
				Button:    0,
				X:         sentinel.X,
				Y:         sentinel.Y,
				Window:    sentinel,
				HasWindow: true,
				Canceled:  true,
				Pointer:   ui.PointerTouch,
				EventTime: evTime,
			}
			_ = pt
			e.handleTouchInput(move, nil, nil, nil)
			e.handleTouchInput(cancel, nil, nil, nil)
		}

		// 1. Document vertical scroll.
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		tt.FingerDown(ui.Point{X: 195, Y: 600})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: 195, Y: 500})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: 195, Y: 440})
		yBefore := e.Scroll.Y()
		if yBefore <= 50 {
			t.Fatalf("expected doc scroll before sentinel cancel, got %v", yBefore)
		}
		sendSentinelCancel(e, ui.Point{X: 195, Y: 440}, 0)
		tt.Advance(300 * time.Millisecond)
		if e.Scroll.Y() != yBefore || e.scrollGlide.active || e.touch.active() {
			t.Fatalf("doc scroll sentinel cancel corrupted state: y=%v (want %v) glide=%v active=%v",
				e.Scroll.Y(), yBefore, e.scrollGlide.active, e.touch.active())
		}

		// 2. Wide code horizontal scroll.
		longLine := "const message = \"" + strings.Repeat("sentinel-code-scroll-", 12) + "\""
		e, tt = newTouchTester("```js\n"+longLine+"\n```\n\n"+longScrollMarkdown(), touchTestOpts{phone: true})
		codeID := e.Doc.Blocks[0].ID
		e.ToggleCodeWrap(codeID)
		tt.Frame()
		b, _ := tt.Find("文档")
		r := *e.indexedRow(e.rowIDs[codeID])
		_, clip, _, _, _, _ := e.codeScrollFor(r)
		cy := b.Y + clip.Y + clip.H/2
		tt.FingerDown(ui.Point{X: b.X + clip.X + clip.W - 24, Y: cy})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: b.X + clip.X + 40, Y: cy})
		codeXBefore := e.codeScrollX[codeID]
		if codeXBefore <= 20 {
			t.Fatalf("expected codeScrollX before sentinel cancel, got %v", codeXBefore)
		}
		sendSentinelCancel(e, ui.Point{X: b.X + clip.X + 40, Y: cy}, 0)
		tt.Frame()
		if e.codeScrollX[codeID] != codeXBefore || e.Scroll.Y() != 0 {
			t.Fatalf("code X sentinel cancel corrupted state: codeX=%v (want %v) docY=%v",
				e.codeScrollX[codeID], codeXBefore, e.Scroll.Y())
		}

		// 3. Compact code vertical scroll.
		var lines []string
		for i := 1; i <= 24; i++ {
			lines = append(lines, fmt.Sprintf("fmt.Println(\"compact %02d\")", i))
		}
		e, tt = newTouchTester("```go\n"+strings.Join(lines, "\n")+"\n```\n\n"+longScrollMarkdown(), touchTestOpts{phone: true, codeMaxH: 140})
		codeID = e.Doc.Blocks[0].ID
		b, _ = tt.Find("文档")
		r = *e.indexedRow(e.rowIDs[codeID])
		cx := b.X + r.rect.X + r.rect.W/2
		cyStart := b.Y + r.y + r.codeViewH - 16
		tt.FingerDown(ui.Point{X: cx, Y: cyStart})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: cx, Y: cyStart - 60})
		codeYBefore := e.codeScrollY[codeID]
		docYBefore := e.Scroll.Y()
		if codeYBefore <= 10 {
			t.Fatalf("expected compact codeScrollY before sentinel cancel, got %v", codeYBefore)
		}
		sendSentinelCancel(e, ui.Point{X: cx, Y: cyStart - 60}, 0)
		tt.Frame()
		if e.codeScrollY[codeID] != codeYBefore || e.Scroll.Y() != docYBefore {
			t.Fatalf("compact code sentinel cancel corrupted state: codeY=%v (want %v) docY=%v (want %v)",
				e.codeScrollY[codeID], codeYBefore, e.Scroll.Y(), docYBefore)
		}

		// 4. Image touch scroll (both (-1e6, -1e6) sentinel and (0, 0) cancel).
		bmp := makeTallGradientBitmap(400, 300)
		e, tt = newTouchTester("![sample](sample.png)\n\n"+longScrollMarkdown(), touchTestOpts{
			phone: true,
			loadImage: func(string) ImageResource {
				return ImageResource{Bitmap: bmp, Width: 400, Height: 300, Local: true}
			},
		})
		imgID := e.Doc.Blocks[0].ID
		pic, ok := tt.Find("查看图片：sample.png")
		if !ok {
			t.Fatal("missing image overlay")
		}
		icx := pic.X + pic.W/2
		e.handleImageTouchPointer(imgID, ui.PointerEvent{Kind: ui.PointerPress, Button: 0, Clicks: 1, Pointer: ui.PointerTouch, Window: ui.Point{X: icx, Y: pic.Y + 140}, Time: 10})
		e.handleImageTouchPointer(imgID, ui.PointerEvent{Kind: ui.PointerMove, Button: 0, Pointer: ui.PointerTouch, Window: ui.Point{X: icx, Y: pic.Y + 60}, Time: 26})
		imgDocY := e.Scroll.Y()
		if imgDocY <= 20 {
			t.Fatalf("expected image scroll before sentinel cancel, got %v", imgDocY)
		}
		e.handleImageTouchPointer(imgID, ui.PointerEvent{Kind: ui.PointerMove, Button: 0, Pointer: ui.PointerTouch, Window: sentinel, Time: 30})
		e.handleImageTouchPointer(imgID, ui.PointerEvent{Kind: ui.PointerCancel, Button: 0, Pointer: ui.PointerTouch, Window: sentinel, Time: 30})
		if e.Scroll.Y() != imgDocY || e.touch.active() {
			t.Fatalf("image sentinel cancel corrupted state: y=%v (want %v) active=%v", e.Scroll.Y(), imgDocY, e.touch.active())
		}

		// 5. Teardrop handle drag.
		md := "First alpha beta gamma delta paragraph with enough words to wrap across multiple lines.\n\n" + longScrollMarkdown()
		e, tt = newTouchTester(md, touchTestOpts{phone: true})
		pt := docPointFor(t, e, tt, 8)
		tt.FingerDown(pt)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(pt)
		tt.Frame()
		b, _ = tt.Find("文档")
		_, endR, ok := e.touchHandleRects()
		if !ok {
			t.Fatal("expected handle rects")
		}
		handlePt := ui.Point{X: b.X + endR.X + touchHandleRadius, Y: b.Y + endR.Y + endR.H + touchHandleRadius}
		tt.FingerDown(handlePt)
		tt.FingerMove(ui.Point{X: handlePt.X + 20, Y: handlePt.Y + 40})
		selBefore := e.Selection().Range
		ySelBefore := e.Scroll.Y()
		sendSentinelCancel(e, ui.Point{X: handlePt.X + 20, Y: handlePt.Y + 40}, 0)
		tt.Frame()
		if e.Selection().Range != selBefore || e.Scroll.Y() != ySelBefore || e.touch.active() {
			t.Fatalf("handle drag sentinel cancel corrupted state: sel=%+v (want %+v) y=%v (want %v)",
				e.Selection().Range, selBefore, e.Scroll.Y(), ySelBefore)
		}
	})
}

func TestTouchExplicitSelectionLongPressDoubleTapAndHandles(t *testing.T) {
	md := "First alpha beta gamma delta paragraph with enough words to wrap across multiple lines on a narrow phone screen.\n\n" +
		"Second line paragraph with more selectable words for handle dragging.\n\n" +
		longScrollMarkdown()

	t.Run("long-press-word-pill-handles-and-select-all-scroll", func(t *testing.T) {
		e, tt := newTouchTester(md, touchTestOpts{phone: true})
		pt := docPointFor(t, e, tt, 8) // inside "alpha"
		tt.FingerDown(pt)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(pt)
		tt.Frame()
		if e.Anchor == e.Caret {
			t.Fatal("expected 500ms long-press to select a word")
		}
		assertNoIME(t, tt, "after long-press")
		copyBounds, ok := tt.Find("复制")
		if !ok {
			t.Fatal("expected phoneSelectionBar 复制 action after long-press")
		}
		allBounds, ok := tt.Find("全选")
		if !ok {
			t.Fatal("expected phoneSelectionBar 全选 action after long-press")
		}
		for label, r := range map[string]ui.Rect{"复制": copyBounds, "全选": allBounds} {
			if r.X < 0 || r.Y < 0 || r.X+r.W > 390 || r.Y+r.H > 844 {
				t.Fatalf("phoneSelectionBar %s out of viewport bounds: %+v", label, r)
			}
		}

		// Drag end teardrop handle down across lines to extend selection.
		b, _ := tt.Find("文档")
		selBefore := e.Selection().Range
		_, endR, ok := e.touchHandleRects()
		if !ok {
			t.Fatal("expected touch handle rects for active selection")
		}
		handlePt := ui.Point{
			X: b.X + endR.X + touchHandleRadius,
			Y: b.Y + endR.Y + endR.H + touchHandleRadius,
		}
		targetPt := ui.Point{X: handlePt.X + 40, Y: handlePt.Y + 90}
		fingerDrag(tt, handlePt, targetPt, 6, 16*time.Millisecond)
		selAfter := e.Selection().Range
		if selAfter.End <= selBefore.End+10 {
			t.Fatalf("expected teardrop handle drag to extend selection across lines: before=%+v after=%+v", selBefore, selAfter)
		}
		assertNoIME(t, tt, "after teardrop handle drag")

		// Select All via pill button, then swipe in the middle of the selection: must still scroll!
		if err := tt.Click("全选"); err != nil {
			t.Fatalf("click 全选: %v", err)
		}
		tt.Frame()
		if e.Anchor != 0 || e.Caret != e.Len() {
			t.Fatalf("expected Select All to select [0, %d], got %d:%d", e.Len(), e.Anchor, e.Caret)
		}
		scrollBefore := e.Scroll.Y()
		fingerDrag(tt, ui.Point{X: 195, Y: 600}, ui.Point{X: 195, Y: 260}, 10, 20*time.Millisecond)
		if e.Scroll.Y() <= scrollBefore+100 {
			t.Fatalf("expected vertical swipe inside Select All to still scroll: before=%v after=%v", scrollBefore, e.Scroll.Y())
		}
		assertNoIME(t, tt, "after scrolling inside Select All")
	})

	t.Run("readonly-pill-shows-copy-and-select-all-only", func(t *testing.T) {
		e, tt := newTouchTester(md, touchTestOpts{phone: true, readOnly: true})
		pt := docPointFor(t, e, tt, 8)
		tt.FingerDown(pt)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(pt)
		tt.Frame()
		if e.Anchor == e.Caret {
			t.Fatal("expected long-press word selection in ReadOnly")
		}
		if _, ok := tt.Find("复制"); !ok {
			t.Fatal("expected 复制 in ReadOnly phoneSelectionBar")
		}
		if _, ok := tt.Find("全选"); !ok {
			t.Fatal("expected 全选 in ReadOnly phoneSelectionBar")
		}
		if _, ok := tt.Find("剪切"); ok {
			t.Fatal("did not expect 剪切 in ReadOnly phoneSelectionBar")
		}
		if _, ok := tt.Find("粘贴"); ok {
			t.Fatal("did not expect 粘贴 in ReadOnly phoneSelectionBar")
		}
		assertNoIME(t, tt, "after ReadOnly long-press")
	})

	t.Run("double-tap-word-and-handle-drag", func(t *testing.T) {
		e, tt := newTouchTester(md, touchTestOpts{phone: true})
		tt.UsePointer(ui.PointerTouch, 0)
		defer tt.UsePointer(ui.PointerMouse, 0)
		pt := docPointFor(t, e, tt, 8)
		tt.PressButton(pt, 0, 2)
		tt.Release(pt)
		tt.Frame()
		doubleSel := e.Selection().Range
		if doubleSel.Start == doubleSel.End {
			t.Fatal("expected clean double-tap to select word")
		}
		assertNoIME(t, tt, "after double-tap")
		assertNoNativeEditMenu(t, tt, "after double-tap")
		if _, ok := tt.Find("复制"); !ok {
			t.Fatal("expected phoneSelectionBar after double-tap")
		}

		// Extend selection via teardrop handle drag (Bug 1 routes Clicks>=2 presses through touchPending).
		b, _ := tt.Find("文档")
		_, endR, ok := e.touchHandleRects()
		if !ok {
			t.Fatal("expected touch handles after clean double-tap")
		}
		handlePt := ui.Point{
			X: b.X + endR.X + touchHandleRadius,
			Y: b.Y + endR.Y + endR.H + touchHandleRadius,
		}
		dragTo := ui.Point{X: handlePt.X + 40, Y: handlePt.Y + 80}
		fingerDrag(tt, handlePt, dragTo, 6, 16*time.Millisecond)
		dragSel := e.Selection().Range
		if dragSel.End <= doubleSel.End+5 {
			t.Fatalf("expected handle drag after double-tap to extend selection: double=%+v drag=%+v", doubleSel, dragSel)
		}
		assertNoIME(t, tt, "after handle drag")
		assertNoNativeEditMenu(t, tt, "after handle drag")
	})

	t.Run("rapid-consecutive-swipes-clicks-2-and-3-scroll", func(t *testing.T) {
		e, tt := newTouchTester(md, touchTestOpts{phone: true})
		tt.UsePointer(ui.PointerTouch, 0)
		defer tt.UsePointer(ui.PointerMouse, 0)
		for _, clicks := range []int{2, 3} {
			yBefore := e.Scroll.Y()
			from := ui.Point{X: 195, Y: 620}
			to := ui.Point{X: 195, Y: 380}
			tt.PressButton(from, 0, clicks)
			for i := 1; i <= 6; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.MoveTo(ui.Point{X: 195, Y: 620 - float32(i)*40})
			}
			tt.Release(to)
			tt.Frame()
			if e.Scroll.Y() <= yBefore+100 {
				t.Fatalf("rapid swipe with Clicks=%d did not scroll: before=%v after=%v", clicks, yBefore, e.Scroll.Y())
			}
			if e.Anchor != e.Caret {
				t.Fatalf("rapid swipe with Clicks=%d selected text: %d:%d", clicks, e.Anchor, e.Caret)
			}
			assertNoIME(t, tt, fmt.Sprintf("after rapid swipe Clicks=%d", clicks))
			assertNoNativeEditMenu(t, tt, fmt.Sprintf("after rapid swipe Clicks=%d", clicks))
		}
	})

	t.Run("edit-mode-long-press-and-double-tap-handles-single-menu", func(t *testing.T) {
		e, tt := newTouchTester(md, touchTestOpts{phone: true})
		pt := docPointFor(t, e, tt, 8)
		// Enter edit mode via clean single tap.
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		assertIMEActive(t, tt, "after single tap edit mode")
		assertNoNativeEditMenu(t, tt, "after single tap")

		// Second tap at same caret must NOT trigger native ActionMode.
		tt.Advance(time.Second)
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		assertNoNativeEditMenu(t, tt, "after second tap at same caret")

		// 600ms long-press in edit mode selects word, drops IME, shows handles + phoneSelectionBar ONLY.
		tt.Advance(time.Second)
		tt.FingerDown(pt)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(pt)
		tt.Frame()
		if e.Anchor == e.Caret {
			t.Fatal("expected edit-mode long-press to select a word")
		}
		assertNoIME(t, tt, "after edit-mode long-press")
		assertNoNativeEditMenu(t, tt, "after edit-mode long-press")
		if _, ok := tt.Find("复制"); !ok {
			t.Fatal("expected phoneSelectionBar 复制 after edit-mode long-press")
		}

		// Calling e.Focus() while Anchor != Caret (e.g. formatting bar click) keeps handles & IME off.
		e.Focus()
		tt.Frame()
		assertNoIME(t, tt, "after e.Focus() with active range selection")
		assertNoNativeEditMenu(t, tt, "after e.Focus() with active range selection")

		// Drag end teardrop handle: extends selection across lines without scrolling document.
		b, _ := tt.Find("文档")
		scrollBefore := e.Scroll.Y()
		selBefore := e.Selection().Range
		_, endR, ok := e.touchHandleRects()
		if !ok {
			t.Fatal("expected ArcMD teardrop handles after edit-mode long-press")
		}
		handlePt := ui.Point{
			X: b.X + endR.X + touchHandleRadius,
			Y: b.Y + endR.Y + endR.H + touchHandleRadius,
		}
		fingerDrag(tt, handlePt, ui.Point{X: handlePt.X + 30, Y: handlePt.Y + 80}, 6, 16*time.Millisecond)
		if e.Selection().Range.End <= selBefore.End+10 {
			t.Fatalf("expected edit-mode handle drag to extend selection: before=%+v after=%+v", selBefore, e.Selection().Range)
		}
		if e.Scroll.Y() != scrollBefore {
			t.Fatalf("edit-mode handle drag scrolled page: before=%v after=%v", scrollBefore, e.Scroll.Y())
		}
		assertNoIME(t, tt, "after edit-mode handle drag")
		assertNoNativeEditMenu(t, tt, "after edit-mode handle drag")

		// Re-enter edit mode via tap, then clean double-tap: same single-menu + handles contract.
		tt.Advance(time.Second)
		tt.FingerDown(pt)
		tt.FingerUp(pt)
		tt.Frame()
		assertIMEActive(t, tt, "re-enter edit mode")
		tt.UsePointer(ui.PointerTouch, 0)
		defer tt.UsePointer(ui.PointerMouse, 0)
		tt.Advance(time.Second)
		tt.PressButton(pt, 0, 2)
		tt.Release(pt)
		tt.Frame()
		if e.Anchor == e.Caret {
			t.Fatal("expected edit-mode clean double-tap to select word")
		}
		assertNoIME(t, tt, "after edit-mode double-tap")
		assertNoNativeEditMenu(t, tt, "after edit-mode double-tap")
		if _, _, ok := e.touchHandleRects(); !ok {
			t.Fatal("expected ArcMD teardrop handles after edit-mode double-tap")
		}
	})
}

func TestTouchWideCodeHorizontalAndCompactVerticalChaining(t *testing.T) {
	t.Run("wide-nowrap-code-horizontal-scroll", func(t *testing.T) {
		longLine := "const message = \"" + strings.Repeat("horizontal-touch-scroll-", 12) + "\""
		e, tt := newTouchTester("```js\n"+longLine+"\n```\n\n"+longScrollMarkdown(), touchTestOpts{phone: true})
		codeID := e.Doc.Blocks[0].ID
		e.ToggleCodeWrap(codeID)
		tt.Frame()
		idx, ok := e.rowIDs[codeID]
		if !ok {
			t.Fatal("missing code row")
		}
		r := *e.indexedRow(idx)
		_, clip, availW, contentW, _, noWrap := e.codeScrollFor(r)
		if !noWrap || contentW <= availW+10 {
			t.Fatalf("expected wide no-wrap code block: noWrap=%v availW=%v contentW=%v", noWrap, availW, contentW)
		}
		b, _ := tt.Find("文档")
		cy := b.Y + clip.Y + clip.H/2
		from := ui.Point{X: b.X + clip.X + clip.W - 24, Y: cy}
		to := ui.Point{X: b.X + clip.X + 24, Y: cy}
		fingerDrag(tt, from, to, 8, 16*time.Millisecond)
		if e.codeScrollX[codeID] <= 40 {
			t.Fatalf("expected horizontal swipe to scroll codeScrollX, got %v", e.codeScrollX[codeID])
		}
		if e.Scroll.Y() != 0 {
			t.Fatalf("expected horizontal code swipe not to scroll document vertically, got %v", e.Scroll.Y())
		}
		if e.Anchor != e.Caret {
			t.Fatalf("horizontal code swipe created selection: %d:%d", e.Anchor, e.Caret)
		}
		assertNoIME(t, tt, "after horizontal code swipe")
	})

	t.Run("compact-code-vertical-scroll-chains-to-document", func(t *testing.T) {
		var lines []string
		for i := 1; i <= 24; i++ {
			lines = append(lines, fmt.Sprintf("fmt.Println(\"compact line %02d\")", i))
		}
		md := "```go\n" + strings.Join(lines, "\n") + "\n```\n\n" + longScrollMarkdown()
		e, tt := newTouchTester(md, touchTestOpts{phone: true, codeMaxH: 140})
		codeID := e.Doc.Blocks[0].ID
		if !e.IsCodeCompact(codeID) {
			t.Fatal("expected code block to be compact")
		}
		idx := e.rowIDs[codeID]
		r := *e.indexedRow(idx)
		maxInner := r.codeContentH - r.codeViewH
		if maxInner <= 40 {
			t.Fatalf("expected scrollable compact code height, maxInner=%v", maxInner)
		}
		b, _ := tt.Find("文档")
		cx := b.X + r.rect.X + r.rect.W/2
		cyStart := b.Y + r.y + r.codeViewH - 16
		// Short drag consumes inside compact code block without scrolling document.
		fingerDrag(tt, ui.Point{X: cx, Y: cyStart}, ui.Point{X: cx, Y: cyStart - 60}, 6, 20*time.Millisecond)
		if e.codeScrollY[codeID] <= 20 {
			t.Fatalf("expected compact codeScrollY > 20, got %v", e.codeScrollY[codeID])
		}
		if e.Scroll.Y() != 0 {
			t.Fatalf("expected outer Scroll.Y to remain 0 while compact code has room, got %v", e.Scroll.Y())
		}
		// Large drag reaches bottom of compact code block and chains remaining delta into e.Scroll.
		largeStep := maxInner + 200
		tt.FingerDown(ui.Point{X: cx, Y: cyStart})
		for i := 1; i <= 10; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: cx, Y: cyStart - largeStep*float32(i)/10})
		}
		tt.FingerUp(ui.Point{X: cx, Y: cyStart - largeStep})
		tt.Frame()
		if math.Abs(float64(e.codeScrollY[codeID]-maxInner)) > 1 {
			t.Fatalf("expected codeScrollY clamped to maxInner=%v, got %v", maxInner, e.codeScrollY[codeID])
		}
		if e.Scroll.Y() <= 50 {
			t.Fatalf("expected overflow scroll to chain into document e.Scroll, got %v", e.Scroll.Y())
		}
		assertNoIME(t, tt, "after compact code vertical chaining")
	})
}

func TestTouchVerticalSwipeOverImageScrollsDocument(t *testing.T) {
	bmp := makeTallGradientBitmap(400, 300)
	md := "![sample](sample.png)\n\n" + longScrollMarkdown()
	e, tt := newTouchTester(md, touchTestOpts{
		phone: true,
		loadImage: func(string) ImageResource {
			return ImageResource{Bitmap: bmp, Width: 400, Height: 300, Local: true}
		},
	})
	pic, ok := tt.Find("查看图片：sample.png")
	if !ok {
		t.Fatal("missing image picture overlay")
	}
	cx := pic.X + pic.W/2
	from := ui.Point{X: cx, Y: pic.Y + pic.H*0.8}
	to := ui.Point{X: cx, Y: pic.Y - 120}
	fingerDrag(tt, from, to, 10, 20*time.Millisecond)
	if e.Scroll.Y() <= 80 {
		t.Fatalf("expected vertical swipe over image to scroll document, got %v", e.Scroll.Y())
	}
	if e.imgDrag.active || e.imgDrag.holding {
		t.Fatal("vertical touch swipe over image triggered image drag-reorder")
	}
	if e.ImageViewerOpen() {
		t.Fatal("vertical touch swipe over image opened lightbox")
	}
	assertNoIME(t, tt, "after vertical swipe over image")

	// Rapid Clicks==2 vertical swipe starting on the image still scrolls and does not open lightbox.
	e.Scroll.SetY(0)
	tt.Frame()
	pic, ok = tt.Find("查看图片：sample.png")
	if !ok {
		t.Fatal("missing image picture overlay after scrolling back")
	}
	tt.UsePointer(ui.PointerTouch, 0)
	icx := pic.X + pic.W/2
	tt.PressButton(ui.Point{X: icx, Y: pic.Y + pic.H*0.8}, 0, 2)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.MoveTo(ui.Point{X: icx, Y: pic.Y + pic.H*0.8 - float32(i)*40})
	}
	tt.Release(ui.Point{X: icx, Y: pic.Y + pic.H*0.8 - 240})
	tt.Frame()
	tt.UsePointer(ui.PointerMouse, 0)
	if e.Scroll.Y() <= 80 {
		t.Fatalf("expected rapid Clicks==2 swipe over image to scroll, got %v", e.Scroll.Y())
	}
	if e.ImageViewerOpen() {
		t.Fatal("rapid Clicks==2 swipe over image opened lightbox")
	}

	// Dragging off the image and lifting outside must NOT swallow subsequent keyboard Enter/Space activation.
	e.Scroll.SetY(0)
	tt.Frame()
	pic, ok = tt.Find("查看图片：sample.png")
	if !ok {
		t.Fatal("missing image picture overlay for drag-out test")
	}
	tt.FingerDown(ui.Point{X: pic.X + pic.W/2, Y: pic.Y + pic.H*0.5})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(ui.Point{X: pic.X + pic.W/2, Y: pic.Y - 80})
	tt.FingerUp(ui.Point{X: pic.X + pic.W/2, Y: pic.Y - 120})
	tt.Frame()
	e.Scroll.SetY(0)
	tt.Frame()
	tt.Focus("查看图片：sample.png")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !e.ImageViewerOpen() {
		t.Fatal("drag-out lift swallowed subsequent keyboard Enter activation on image")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Scroll back to top and verify clean double-tap on the image still opens the lightbox.
	e.Scroll.SetY(0)
	tt.Frame()
	pic, ok = tt.Find("查看图片：sample.png")
	if !ok {
		t.Fatal("missing image picture overlay after scrolling back")
	}
	tt.ClickCount(ui.Point{X: pic.X + pic.W/2, Y: pic.Y + pic.H/2}, 2)
	tt.Frame()
	if !e.ImageViewerOpen() {
		t.Fatal("expected double-tap on image to open lightbox")
	}
}

func TestDesktopMouseRegressionWithTouchSupport(t *testing.T) {
	t.Run("drag-selection-double-and-triple-click", func(t *testing.T) {
		e, tt := newTouchTester("Alpha beta gamma delta\n\nSecond line here", touchTestOpts{
			phone:  false,
			width:  900,
			height: 650,
		})
		tt.UsePointer(ui.PointerMouse, 0)
		p1 := docPointFor(t, e, tt, 0)
		p2 := docPointFor(t, e, tt, 10)
		tt.Press(p1, 0)
		tt.MoveTo(p2)
		tt.Release(p2)
		tt.Frame()
		if e.Anchor != 0 || e.Caret != 10 {
			t.Fatalf("mouse drag selection got %d:%d, want 0:10", e.Anchor, e.Caret)
		}
		if e.Scroll.Y() != 0 {
			t.Fatalf("mouse drag scrolled viewport to %v", e.Scroll.Y())
		}

		// Double-click selects word.
		wpt := docPointFor(t, e, tt, 8) // inside "beta"
		tt.Advance(time.Second)
		tt.ClickCount(wpt, 2)
		tt.Frame()
		if got := e.Text()[e.Anchor:e.Caret]; got != "beta" {
			t.Fatalf("double-click selected %q, want %q", got, "beta")
		}

		// Triple-click selects whole line.
		tt.Advance(time.Second)
		tt.ClickCount(wpt, 3)
		tt.Frame()
		lo, hi := min(e.Anchor, e.Caret), max(e.Anchor, e.Caret)
		if got := e.Text()[lo:hi]; got != "Alpha beta gamma delta" {
			t.Fatalf("triple-click selected %q, want first line", got)
		}
	})

	t.Run("table-cross-cell-drag", func(t *testing.T) {
		md := "| Left | Right |\n|---|---|\n| alpha | beta |"
		e, tt := newTouchTester(md, touchTestOpts{
			phone:  false,
			width:  900,
			height: 650,
		})
		tt.UsePointer(ui.PointerMouse, 0)
		tbl := e.Doc.Blocks[0]
		cellA := tbl.Children[1].Children[0].ID
		cellB := tbl.Children[1].Children[1].ID
		leafA, _ := e.Engine.LeafByID(cellA)
		leafB, _ := e.Engine.LeafByID(cellB)
		pA := docPointFor(t, e, tt, leafA.Start+1)
		pB := docPointFor(t, e, tt, leafB.Start+1)
		tt.Press(pA, 0)
		tt.MoveTo(pB)
		tt.Release(pB)
		tt.Frame()
		if e.Anchor == e.Caret || e.Engine.LeafAt(min(e.Anchor, e.Caret)).Block.ID != cellA || e.Engine.LeafAt(max(e.Anchor, e.Caret)).Block.ID != cellB {
			t.Fatalf("expected cross-cell mouse drag to span %s..%s, got %d:%d", cellA, cellB, e.Anchor, e.Caret)
		}
		// Crossing out and back into the starting cell selects that cell (desktop behavior).
		tt.Press(pA, 0)
		tt.MoveTo(pB)
		tt.MoveTo(pA)
		tt.Release(pA)
		tt.Frame()
		if !e.tableCellSel.ok || e.tableCellSel.cellID != cellA {
			t.Fatalf("expected out-and-back mouse drag to select cell %s, got %+v", cellA, e.tableCellSel)
		}
	})

	t.Run("left-margin-marquee-drag", func(t *testing.T) {
		md := "# Title\n\n## Section\n\nAlpha block\n\nBeta block\n\nGamma block"
		e, tt := newTouchTester(md, touchTestOpts{
			phone:   false,
			outline: true,
			width:   1500,
			height:  650,
		})
		tt.UsePointer(ui.PointerMouse, 0)
		if e.padding <= 80 {
			t.Fatalf("expected wide left margin with outline beside page, padding=%v", e.padding)
		}
		b, _ := tt.Find("文档")
		farLeftX := b.X + e.padding - 80
		alphaY := b.Y + e.handles[2].top + 10
		betaY := b.Y + e.handles[3].top + 10
		tt.Press(ui.Point{X: farLeftX, Y: alphaY}, 0)
		tt.MoveTo(ui.Point{X: farLeftX, Y: betaY})
		tt.Release(ui.Point{X: farLeftX, Y: betaY})
		tt.Frame()
		got := e.BlockSelection()
		if len(got) != 2 || got[0] != e.Doc.Blocks[2].ID || got[1] != e.Doc.Blocks[3].ID {
			t.Fatalf("left-margin marquee selected %v, want Alpha+Beta", got)
		}
	})

	t.Run("readonly-typing-shows-refused-toast", func(t *testing.T) {
		e, tt := newTouchTester("Locked", touchTestOpts{
			phone:  false,
			width:  900,
			height: 650,
		})
		tt.UsePointer(ui.PointerMouse, 0)
		focus(e, tt)
		e.SetReadOnly(true)
		e.Focus()
		tt.Frame()
		tt.Type("x")
		tt.Frame()
		if e.Text() != "Locked" || e.refusedAt.IsZero() {
			t.Fatalf("expected ReadOnly typing toast (refusedAt set) with unchanged text, got text=%q refusedAt=%v", e.Text(), e.refusedAt)
		}
	})

	t.Run("touch-scroll-does-not-lock-out-keyboard", func(t *testing.T) {
		// No prior mouse click: direct PointerTouch scroll on desktop must never lock out physical keyboard.
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{
			phone:  false,
			width:  900,
			height: 650,
		})
		pointerTouchDrag(tt, ui.Point{X: 450, Y: 520}, ui.Point{X: 450, Y: 220}, 8, 20*time.Millisecond)
		if e.Scroll.Y() <= 100 {
			t.Fatalf("expected desktop PointerTouch drag to scroll, got %v", e.Scroll.Y())
		}
		assertIMEActive(t, tt, "desktop after direct PointerTouch scroll")
		// Physical keyboard typing must work immediately without re-clicking with mouse.
		tt.Type("hello")
		tt.Frame()
		if !strings.Contains(e.Text(), "hello") {
			t.Fatalf("desktop keyboard locked out after direct PointerTouch scroll: text starts with %q", e.Text()[:min(40, len(e.Text()))])
		}
		// Locking to ReadOnly after PointerTouch scroll must still show the desktop refused toast.
		before := e.Text()
		e.SetReadOnly(true)
		tt.Frame()
		tt.Type("x")
		tt.Frame()
		if e.Text() != before || e.refusedAt.IsZero() {
			t.Fatalf("expected ReadOnly typing toast after PointerTouch scroll: changed=%v refusedAt=%v", e.Text() != before, e.refusedAt)
		}
	})

	t.Run("phone-hardware-key-wakes-ime-only-when-editable", func(t *testing.T) {
		e, tt := newTouchTester(longScrollMarkdown(), touchTestOpts{phone: true})
		fingerDrag(tt, ui.Point{X: 195, Y: 620}, ui.Point{X: 195, Y: 320}, 8, 20*time.Millisecond)
		assertNoIME(t, tt, "after phone touch scroll")

		// KeyEscape / KeyBack and Ctrl/Cmd/Alt shortcuts must NOT wake IME or drop handles.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		assertNoIME(t, tt, "after KeyEscape on phone")
		e.key(canvasinput.Event{Kind: canvasinput.KeyDown, Key: ui.KeyBack}, nil, nil)
		tt.Frame()
		assertNoIME(t, tt, "after KeyBack on phone")
		tt.Key(ui.Ctrl, ui.KeyC)
		tt.Frame()
		assertNoIME(t, tt, "after Ctrl+C on phone")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Frame()
		assertNoIME(t, tt, "after Cmd+A on phone")
		tt.Key(ui.Ctrl, ui.KeyS)
		tt.Frame()
		assertNoIME(t, tt, "after Ctrl+S on phone")

		// Printable / editing keys wake IME on editable phone docs.
		for _, k := range []ui.Key{ui.KeyA, ui.KeyEnter, ui.KeyBackspace} {
			e.touch.imeAllowed = false
			e.invalidate()
			tt.Frame()
			assertNoIME(t, tt, "reset before hardware key")
			tt.Key(0, k)
			tt.Frame()
			assertIMEActive(t, tt, fmt.Sprintf("after hardware key %v", k))
		}

		// ReadOnly phone docs must NEVER wake IME on hardware keys.
		e.SetReadOnly(true)
		tt.Frame()
		tt.Key(0, ui.KeyA)
		tt.Frame()
		assertNoIME(t, tt, "after hardware key on ReadOnly phone doc")
	})
}
