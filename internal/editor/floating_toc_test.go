package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFloatingLineTOCHoverFoldPinAndCollapsedTicks(t *testing.T) {
	md := "# 页面总览\n\n## 第一章\n\n内容一。\n\n### 第一节\n\n细节一。\n\n### 第二节\n\n细节二。\n\n## 第二章\n\n内容二。\n"
	e := New(md)
	pinned := false
	tt := ui.NewTester(func() {
		c := ui.Current()
		w := c.Size().Get().Width
		View(e, Options{
			Width:      w,
			Theme:      c.Theme(),
			Outline:    pinned,
			SetOutline: func(o bool) { pinned = o },
		})
	}, 1280, 720)
	tt.Frame()

	// 1. Unpinned by default: page is not pushed aside, minimalist ticks show, full rows are hidden.
	if e.OutlineOpen() || e.outlineState.room != 0 {
		t.Fatalf("expected unpinned floating TOC by default, open=%v room=%v", e.OutlineOpen(), e.outlineState.room)
	}
	rail, ok := tt.Find("展开目录")
	if !ok {
		t.Fatal("expected minimalist tick rail visible when unpinned")
	}
	if _, ok := tt.Find("跳到 第一节"); ok {
		t.Fatal("expected full outline rows hidden before hover")
	}

	// 2. Hover the tick rail: full floating outline card reveals with bezier transition.
	tt.MoveTo(rail.Center())
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 第一节"); !ok {
		t.Fatal("expected full outline rows visible on hover")
	}
	if _, ok := tt.Find("全部折叠子层级"); !ok {
		t.Fatal("expected fold-all icon in floating TOC header")
	}
	if _, ok := tt.Find("全部展开子层级"); !ok {
		t.Fatal("expected expand-all icon in floating TOC header")
	}

	// 3. Fold "第一章" inside the outline: its sub-headings disappear from both
	// the full outline and the collapsed tick-line rail.
	beforeTicks := len(e.outlineTree().visible)
	if err := tt.Click("折叠子层级 第一章"); err != nil {
		t.Fatalf("click fold chevron on 第一章: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("跳到 第一节"); ok {
		t.Fatal("expected sub-heading 第一节 hidden after folding 第一章")
	}
	if _, ok := tt.Find("跳到 第二节"); ok {
		t.Fatal("expected sub-heading 第二节 hidden after folding 第一章")
	}
	// Document body itself must remain unfolded (outline-only collapse).
	for _, b := range e.Doc.Blocks {
		if b.Folded {
			t.Fatalf("outline folding must not mutate document block %q fold state", b.Text())
		}
	}
	afterTicks := len(e.outlineTree().visible)
	if afterTicks >= beforeTicks {
		t.Fatalf("expected collapsed sub-headings to collapse tick lines too: before=%d after=%d", beforeTicks, afterTicks)
	}

	// 4. Leave hover area while unpinned: full card hides back into tick rail.
	tt.MoveTo(ui.Point{X: 900, Y: 400})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 第一章"); ok {
		t.Fatal("expected unpinned floating TOC to hide back to tick lines on pointer leave")
	}

	// 5. Re-hover, expand all, then collapse all via header buttons.
	rail, ok = tt.Find("展开目录")
	if !ok {
		t.Fatal("expected tick rail back after leaving hover area")
	}
	tt.MoveTo(rail.Center())
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("全部展开子层级"); err != nil {
		t.Fatalf("click expand-all: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("跳到 第一节"); !ok {
		t.Fatal("expected 第一节 visible after expand-all")
	}
	if err := tt.Click("全部折叠子层级"); err != nil {
		t.Fatalf("click fold-all: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("跳到 第一节"); ok {
		t.Fatal("expected 第一节 hidden after fold-all")
	}

	// 6. Click Pin on wide pane: reserves outline room beside page so prose stays
	//    symmetrically centered in the remaining space and stays open on pointer leave.
	if err := tt.Click("固定目录"); err != nil {
		t.Fatalf("click pin button: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !pinned || !e.OutlineOpen() || e.outlineState.room != outlineWidth {
		t.Fatalf("expected pinned outline to reserve symmetric beside room: pinned=%v open=%v room=%v",
			pinned, e.OutlineOpen(), e.outlineState.room)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 400})
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 第一章"); !ok {
		t.Fatal("expected pinned outline to stay open when pointer leaves")
	}
}

func TestFloatingTOCTickLengthsCenteredAndFullHeight(t *testing.T) {
	// Verify H1..H6 distinct descending lengths and uniform +10px active extension.
	wantBase := [6]float32{34, 28, 23, 18, 13, 9}
	for lvl := 1; lvl <= 6; lvl++ {
		got := outlineTickWidth(lvl, false)
		if got != wantBase[lvl-1] {
			t.Fatalf("H%d tick width = %v, want %v", lvl, got, wantBase[lvl-1])
		}
		gotAct := outlineTickWidth(lvl, true)
		if gotAct != wantBase[lvl-1]+10 {
			t.Fatalf("H%d active tick width = %v, want %v", lvl, gotAct, wantBase[lvl-1]+10)
		}
		if lvl > 1 && got >= outlineTickWidth(lvl-1, false) {
			t.Fatalf("expected H%d (%v) strictly shorter than H%d", lvl, got, lvl-1)
		}
	}

	md := "# 顶层标题\n\n## 二级标题\n\n### 三级标题\n\n#### 四级标题\n\n##### 五级标题\n\n###### 六级标题\n\n正文内容。\n"
	e := New(md)
	pinned := false
	tt := ui.NewTester(func() {
		c := ui.Current()
		w := c.Size().Get().Width
		View(e, Options{
			Width:      w,
			Theme:      c.Theme(),
			Outline:    pinned,
			SetOutline: func(o bool) { pinned = o },
		})
	}, 1280, 760)
	tt.Frame()

	rail, ok := tt.Find("展开目录")
	if !ok {
		t.Fatal("expected centered tick rail when unpinned")
	}
	if rail.X != outlineRailInset {
		t.Fatalf("expected tick rail shifted right to X=%v, got %.1f", outlineRailInset, rail.X)
	}
	railCenterY := rail.Y + rail.H/2
	if d := railCenterY - 380; d < -4 || d > 4 {
		t.Fatalf("expected tick rail vertically centered around 380, got centerY=%.1f rect=%+v", railCenterY, rail)
	}

	// Hover tick rail: expanded floating TOC must span full viewport height (not capped at 480px)
	// and keep hover rock-solid when sweeping up across empty padding & gaps to the top toolbar.
	tt.MoveTo(rail.Center())
	tt.Advance(360 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 六级标题"); !ok {
		t.Fatal("expected expanded floating TOC rows visible on hover")
	}
	pinBtn, ok := tt.Find("固定目录")
	if !ok {
		t.Fatal("expected pin button in floating TOC toolbar")
	}
	lastRow, ok := tt.Find("跳到 六级标题")
	if !ok {
		t.Fatal("expected last outline heading row")
	}
	// On a wide pane with short content, the expanded outline cluster must be
	// vertically centered around viewport/2 (matching the centered tick rail).
	clusterCenterY := (pinBtn.Y + lastRow.Y + lastRow.H) / 2
	if d := clusterCenterY - 380; d < -16 || d > 16 {
		t.Fatalf("expected short wide outline vertically centered around 380, got centerY=%.1f (top=%.1f bottom=%.1f)",
			clusterCenterY, pinBtn.Y, lastRow.Y+lastRow.H)
	}
	// Sweep through panel top padding, toolbar gap, and onto Pin button — TOC must never collapse!
	for _, pt := range []ui.Point{
		{X: 40, Y: pinBtn.Y + pinBtn.H + 4},                    // gap between toolbar and scroll list
		{X: 120, Y: 10},                                        // top area inside full-height panel
		{X: pinBtn.X + pinBtn.W + 2, Y: pinBtn.Y + pinBtn.H/2}, // 4px gap between Pin and Fold-All
		pinBtn.Center(),
	} {
		tt.MoveTo(pt)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if _, ok := tt.Find("固定目录"); !ok {
			t.Fatalf("floating TOC collapsed unexpectedly while hovering %+v", pt)
		}
	}
	// Clicking Pin keeps the exact same centered position (zero vertical jump).
	pinYBefore := pinBtn.Y
	if err := tt.Click("固定目录"); err != nil {
		t.Fatalf("click pin: %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	unpinBtn, ok := tt.Find("收起目录")
	if !ok {
		t.Fatal("expected unpin button after pinning")
	}
	if d := unpinBtn.Y - pinYBefore; d < -1 || d > 1 {
		t.Fatalf("pinning shifted outline vertically: before=%.1f after=%.1f", pinYBefore, unpinBtn.Y)
	}
	group, ok := tt.Find("文档大纲")
	if !ok {
		t.Fatal("expected 文档大纲 container")
	}
	if group.H < 750 {
		t.Fatalf("expected full-height floating TOC matching viewport (~760), got H=%.1f", group.H)
	}
}

func TestPinnedOutlineSymmetricCenteringDuringDrag(t *testing.T) {
	md := "# 标题\n\n## 第一章\n\n正文内容段落。\n\n## 第二章\n\n更多正文内容。\n"
	e := New(md)
	pinned := true
	width := float32(outlineWidth)
	tt := ui.NewTester(func() {
		c := ui.Current()
		w := c.Size().Get().Width
		View(e, Options{
			Width:           w,
			Theme:           c.Theme(),
			Outline:         pinned,
			SetOutline:      func(o bool) { pinned = o },
			OutlineWidth:    width,
			SetOutlineWidth: func(w float32) { width = w },
		})
	}, 1500, 720)
	tt.Frame()

	// 1. At default pinned width (248px), remaining width is 1252px; prose (820px)
	//    must have equal left and right margins (216px == 216px).
	if e.padding != 216 || e.rightPadding != 216 {
		t.Fatalf("expected equal symmetric margins (216/216) beside pinned outline, got left=%v right=%v", e.padding, e.rightPadding)
	}

	// 2. Dragging pinned outline divider wider to 360px keeps remaining space (1140px)
	//    symmetrically centered around prose (160px == 160px) in real time.
	div, ok := tt.Find("调整目录宽度")
	if !ok {
		t.Fatal("missing outline resize divider when pinned")
	}
	cx, cy := div.X+div.W/2, div.Y+div.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.MoveTo(ui.Point{X: cx + 112, Y: cy}) // 248 + 112 = 360
	tt.Frame()
	if e.padding != 160 || e.rightPadding != 160 {
		t.Fatalf("live drag must preserve equal left/right margins (160/160), got left=%v right=%v", e.padding, e.rightPadding)
	}
	tt.Release(ui.Point{X: cx + 112, Y: cy})
	tt.Frame()
	if width != 360 {
		t.Fatalf("expected saved outline width 360, got %v", width)
	}
	// When pinned beside the page, the outline container width matches the exact
	// dragged width (no extra 24px feather overhang covering the document margin).
	if group, ok := tt.Find("文档大纲"); !ok || group.W != 360 {
		t.Fatalf("expected pinned beside outline width = 360 without feather overhang, got %+v", group)
	}
}

func TestNarrowSplitViewCompactsTOCToTopCornerAvoidsEditButtons(t *testing.T) {
	md := "# 页面标题\n\n## 第一章\n\n内容段落一。\n\n## 第二章\n\n内容段落二。\n"
	e := New(md)
	pinned := false
	fullWidth := false
	var theme *ui.Theme
	tt := ui.NewTester(func() {
		c := ui.Current()
		theme = c.Theme()
		w := c.Size().Get().Width
		View(e, Options{
			Width:      w,
			Theme:      theme,
			FullWidth:  fullWidth,
			Outline:    pinned,
			SetOutline: func(o bool) { pinned = o },
		})
	}, 960, 700)
	tt.Frame()

	// On a 960px pane (natural margin = 70 -> clamped to 80 < 156), the TOC
	// must compact into the top-left 28x28 3-line corner button instead of the
	// vertically-centered rail so left edit controls (+ / grip / H+n) never overlap.
	if !e.outlineUseCompactTrigger() {
		t.Fatalf("expected compact corner trigger on 960px pane (padding=%v)", e.padding)
	}
	trigger, ok := tt.Find("展开目录")
	if !ok {
		t.Fatal("missing compact top-corner TOC trigger")
	}
	if trigger.Y != outlinePadY || trigger.W != 28 || trigger.H != 28 {
		t.Fatalf("expected 28x28 top-corner trigger aligned at Y=%v, got %+v", outlinePadY, trigger)
	}
	// Verify zero overlap with any block's left + / grip handle.
	for _, h := range e.handles {
		p := h.plus()
		if trigger.X < h.rect.X+h.rect.W && h.rect.X < trigger.X+trigger.W &&
			trigger.Y < h.rect.Y+h.rect.H && h.rect.Y < trigger.Y+trigger.H {
			t.Fatalf("compact trigger %+v overlaps grip %+v", trigger, h.rect)
		}
		if trigger.X < p.X+p.W && p.X < trigger.X+trigger.W &&
			trigger.Y < p.Y+p.H && p.Y < trigger.Y+trigger.H {
			t.Fatalf("compact trigger %+v overlaps plus %+v", trigger, p)
		}
	}

	// Hovering the compact corner trigger still expands the full borderless TOC,
	// top-aligned right below the top-left trigger so the pointer stays near the toolbar.
	tt.MoveTo(trigger.Center())
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 第二章"); !ok {
		t.Fatal("expected full outline revealed on hovering compact corner trigger")
	}
	if pinBtn, ok := tt.Find("固定目录"); !ok || pinBtn.Y > outlinePadY+8 {
		t.Fatalf("expected narrow compact expanded TOC top-aligned near Y=%v, got %+v", outlinePadY, pinBtn)
	}
	// Leaving collapses back to the compact trigger.
	tt.MoveTo(ui.Point{X: 700, Y: 400})
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("跳到 第二章"); ok {
		t.Fatal("expected floating TOC to collapse when leaving compact hover")
	}

	// Widening back to 1360px (padding = 270 >= 156) restores the vertically-centered tick rail.
	tt.Resize(1360, 700)
	tt.Frame()
	if e.outlineUseCompactTrigger() {
		t.Fatalf("expected full tick rail restored on 1360px pane (padding=%v)", e.padding)
	}
	rail, ok := tt.Find("展开目录")
	if !ok || rail.Y < 200 {
		t.Fatalf("expected vertically-centered tick rail on wide pane, got %+v", rail)
	}

	// On wide full-width pages, the compact 3-line trigger also aligns at Top = outlinePadY (28px).
	fullWidth = true
	e.SetOptions(Options{
		Width:      1360,
		Theme:      theme,
		FullWidth:  true,
		Outline:    pinned,
		SetOutline: func(o bool) { pinned = o },
	})
	tt.Frame()
	if !e.outlineUseCompactTrigger() {
		t.Fatal("expected compact 3-line trigger on wide full-width page")
	}
	wideTrigger, ok := tt.Find("展开目录")
	if !ok || wideTrigger.Y != outlinePadY || wideTrigger.W != 28 || wideTrigger.H != 28 {
		t.Fatalf("expected 28x28 compact trigger at Y=%v on wide full-width page, got %+v", outlinePadY, wideTrigger)
	}
}

func TestActiveOutlineHeadingBottomSweepAndShortDocCaret(t *testing.T) {
	// 1. Scrollable document with several short trailing headings at the bottom:
	//    scrolling to the bottom must sweep smoothly to the final heading.
	var sb strings.Builder
	sb.WriteString("# 长文档总览\n\n")
	for i := 1; i <= 10; i++ {
		sb.WriteString("## 章节 ")
		sb.WriteString(itoa(i))
		sb.WriteString("\n\n这一段有足够的正文内容让文档产生明显的垂直滚动高度，用来模拟真实长文档阅读体验。\n\n第二段补充细节说明。\n\n")
	}
	sb.WriteString("## 倒数第二节\n\n简短内容。\n\n## 最终结语\n\n收尾一句话。\n")
	e := New(sb.String())
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width:      c.Size().Get().Width,
			Theme:      c.Theme(),
			Outline:    false,
			SetOutline: func(bool) {},
		})
	}, 1280, 720)
	tt.Frame()
	if e.outlineState.scrollMax <= 100 {
		t.Fatalf("expected scrollable document, got scrollMax=%v", e.outlineState.scrollMax)
	}
	if got := e.activeOutlineHeading(); got != 0 {
		t.Fatalf("at top activeOutlineHeading = %d, want 0", got)
	}
	// Scroll all the way to the bottom: final heading must be active.
	e.Scroll.SetY(e.outlineState.scrollMax)
	tt.Frame()
	wantLast := len(e.outline) - 1
	if got := e.activeOutlineHeading(); got != wantLast {
		t.Fatalf("at bottom activeOutlineHeading = %d, want last (%d)", got, wantLast)
	}

	// 2. Short unscrollable document: active heading follows caret's section.
	shortEd := New("# 短文档\n\n## 第一节\n\n内容一。\n\n## 第二节\n\n内容二。\n")
	ttShort := ui.NewTester(func() {
		c := ui.Current()
		View(shortEd, Options{
			Width:      c.Size().Get().Width,
			Theme:      c.Theme(),
			Outline:    false,
			SetOutline: func(bool) {},
		})
	}, 1280, 720)
	ttShort.Frame()
	if shortEd.outlineState.scrollMax > 1 {
		t.Fatalf("expected unscrollable short doc, got scrollMax=%v", shortEd.outlineState.scrollMax)
	}
	// Place caret inside the last paragraph under "第二节".
	lastBlock := shortEd.Doc.Blocks[len(shortEd.Doc.Blocks)-1]
	shortEd.Engine.FocusBlock(lastBlock.ID)
	shortEd.sync()
	ttShort.Frame()
	if got := shortEd.activeOutlineHeading(); got != len(shortEd.outline)-1 {
		t.Fatalf("short doc caret in final section activeOutlineHeading = %d, want %d", got, len(shortEd.outline)-1)
	}
	// Clicking an earlier heading in the short doc's outline keeps it active
	// without snapping back after jumpDuration, until the caret actually moves.
	if rail, ok := ttShort.Find("展开目录"); ok {
		ttShort.MoveTo(rail.Center())
		ttShort.Advance(250 * time.Millisecond)
		ttShort.Frame()
		if err := ttShort.Click("跳到 第一节"); err != nil {
			t.Fatalf("click short doc outline row: %v", err)
		}
	} else {
		firstSec := shortEd.outline[1]
		shortEd.jumpTo(firstSec.id, firstSec.y)
	}
	ttShort.Advance(500 * time.Millisecond)
	ttShort.Frame()
	if got := shortEd.activeOutlineHeading(); got != 1 {
		t.Fatalf("short doc outline click snapped back: activeOutlineHeading = %d, want 1", got)
	}
	// Clicking back on the document body (even if caret stays at the same offset)
	// resumes caret-based tracking.
	shortEd.clickSeq++
	ttShort.Frame()
	if got := shortEd.activeOutlineHeading(); got != len(shortEd.outline)-1 {
		t.Fatalf("short doc click on body did not resume caret tracking: activeOutlineHeading = %d, want %d", got, len(shortEd.outline)-1)
	}
	// Moving caret also resumes caret-based tracking.
	shortEd.Engine.FocusBlock(shortEd.Doc.Blocks[0].ID)
	shortEd.sync()
	ttShort.Frame()
	if got := shortEd.activeOutlineHeading(); got != 0 {
		t.Fatalf("short doc caret move did not resume tracking: activeOutlineHeading = %d, want 0", got)
	}
}

func TestRightCompactTOCAlignedAndClearOfFindBox(t *testing.T) {
	e := New("# 页面标题\n\n## 第一章\n\n内容。\n\n## 第二章\n\n内容。\n")
	pinned := false
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width:        c.Size().Get().Width,
			Theme:        c.Theme(),
			FullWidth:    true,
			Outline:      pinned,
			OutlineRight: true,
			SetOutline:   func(o bool) { pinned = o },
		})
	}, 1200, 700)
	tt.Frame()

	trigger, ok := tt.Find("展开目录")
	if !ok {
		t.Fatal("missing right-side compact TOC trigger")
	}
	if trigger.Y != outlinePadY || trigger.W != 28 || trigger.H != 28 {
		t.Fatalf("expected right-side 28x28 compact trigger at Y=%v, got %+v", outlinePadY, trigger)
	}
	// Right-side trigger must stay clear of the 10px right scrollbar gutter.
	if trigger.X+trigger.W > 1200-10 {
		t.Fatalf("right compact trigger intrudes into right scrollbar gutter: %+v", trigger)
	}
	// Opening Find box (Ctrl+F) must not overlap the right compact trigger.
	e.OpenFind(false)
	tt.Frame()
	if findInput, ok := tt.Find("查找"); ok {
		if findInput.X+findInput.W >= trigger.X {
			t.Fatalf("find input %+v overlaps right compact trigger %+v", findInput, trigger)
		}
	}
}

func TestRightFloatingTOCCoexistsWithMinimap(t *testing.T) {
	md := "# 总览\n\n## 第一节\n\n正文一。\n\n## 第二节\n\n正文二。\n"
	for _, fullWidth := range []bool{false, true} {
		e := New(md)
		pinned := false
		tt := ui.NewTester(func() {
			c := ui.Current()
			View(e, Options{
				Width:        c.Size().Get().Width,
				Theme:        c.Theme(),
				FullWidth:    fullWidth,
				Minimap:      true,
				Outline:      pinned,
				OutlineRight: true,
				SetOutline:   func(o bool) { pinned = o },
			})
		}, 1200, 700)
		tt.Frame()

		trigger, ok := tt.Find("展开目录")
		if !ok {
			t.Fatalf("fullWidth=%v: missing right outline trigger", fullWidth)
		}
		mini, ok := tt.Find("文档小地图导航")
		if !ok {
			t.Fatalf("fullWidth=%v: missing minimap strip", fullWidth)
		}
		if !intersectRect(mini, trigger).Empty() {
			t.Fatalf("fullWidth=%v: right outline trigger %+v overlaps minimap %+v", fullWidth, trigger, mini)
		}
		if trigger.X+trigger.W > mini.X {
			t.Fatalf("fullWidth=%v: expected right outline trigger to sit left of minimap: trigger=%+v mini=%+v", fullWidth, trigger, mini)
		}
	}
}
