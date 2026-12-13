package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestPenScrollAssistantLinkDragAndTap(t *testing.T) {
	a, tt := qaApp(t, &scripted{})
	a.prefs.PenScroll = true
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	s := a.qaSession(a.state.ActiveSpace().ID)
	s.turns = []*qaTurn{{question: "Question", answer: "[Read this guide](https://example.com/guide)"}}
	a.toggleQA()
	settle(tt)
	r, ok := tt.Find("Read this guide")
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatal("link missing from the answer")
	}
	// Find may return the full-width paragraph containing the link.
	p := ui.Point{X: r.X + 12, Y: r.Center().Y}
	tt.UsePointer(ui.PointerPen, .5)
	tt.Press(p, 0)
	tt.MoveTo(ui.Point{X: p.X, Y: p.Y + 12})
	if !s.pen.Panning() {
		t.Fatal("drag on the inline link did not start a pan")
	}
	tt.MoveTo(p)
	tt.Release(p)
	if got := tt.OpenedURLs(); len(got) != 0 {
		t.Fatalf("pan returning to link opened %v", got)
	}
	tt.ClickAt(p)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/guide" {
		t.Fatalf("tap at %v opened %v", r, got)
	}
}

func TestPenScrollRefreshesRetainedViewerOptions(t *testing.T) {
	a, _ := newTestApp(t)
	for _, d := range []*document{{pdf: &editor.PDFViewer{}}, {book: &editor.BookViewer{}}, {board: &editor.Board{}}} {
		a.prefs.PenScroll = false
		before := a.pagePresentation(d)
		a.prefs.PenScroll = true
		if a.pagePresentation(d) == before {
			t.Fatalf("switching pen mode would keep stale options for %s", d.viewKey())
		}
	}
}

func TestPenScrollNarrowSettingsLanguages(t *testing.T) {
	a, tt := newTestApp(t)
	defer func() {
		a.prefs.Language = "zh-Hans"
		a.applyLanguage()
	}()
	tt.Resize(580, 680)
	a.openSettings(tabGeneral)
	for _, tc := range []struct{ lang, title, selectText, scroll string }{
		{"zh-Hans", "手写笔滑动", "选择文字", "滚动页面"},
		{"zh-Hant", "手寫筆滑動", "選取文字", "捲動頁面"},
		{"en", "Stylus Drag", "Select Text", "Scroll Page"},
	} {
		a.prefs.Language = tc.lang
		a.applyLanguage()
		tt.SetDark(tc.lang != "zh-Hans")
		tt.Frame()
		for _, label := range []string{tc.title, tc.selectText, tc.scroll} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > 580 {
				t.Fatalf("%s: missing or clipped %q: %+v", tc.lang, label, r)
			}
		}
	}
}

func TestPenScrollSettingsAndEditorIntegration(t *testing.T) {
	a, tt := newTestApp(t)
	var sb strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&sb, "第 %02d 段手写笔设置联动验证正文，用来撑开足够的页面滚动空间。\n\n", i)
	}
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, sb.String())
	a.modelChanged()
	tt.Frame()

	// Switch to Scroll Page in Settings › General.
	a.openSettings(tabGeneral)
	scrollSettingsTo(t, tt, "手写笔滑动")
	if !tt.HasText("手写笔滑动") || !tt.HasText("选择文字") || !tt.HasText("滚动页面") {
		t.Fatalf("general settings missing pen scroll row: %q", tt.Texts())
	}
	if err := tt.Click("滚动页面"); err != nil {
		t.Fatalf("select Scroll Page: %v", err)
	}
	tt.Frame()
	if !a.prefs.PenScroll {
		t.Fatal("a.prefs.PenScroll should be true after clicking 滚动页面")
	}
	saved, err := prefs.Store{Path: a.prefStore.Path}.Load()
	if err != nil || !saved.PenScroll {
		t.Fatalf("persisted PenScroll = %v (err=%v), want true", saved.PenScroll, err)
	}

	// Close settings and confirm stylus drag scrolls the main document without selecting.
	a.settingsOpen = false
	a.modelChanged()
	tt.Frame()

	docRect, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing document surface")
	}
	cx := docRect.X + docRect.W/2
	cy := docRect.Y + docRect.H*0.65
	tt.UsePointer(ui.PointerPen, 0.6)
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: cx, Y: cy - 120})
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: cx, Y: cy - 120})
	tt.Frame()

	if a.doc.ed.Scroll.Y() < 80 {
		t.Fatalf("main document did not scroll with stylus: y=%.1f", a.doc.ed.Scroll.Y())
	}
	if a.doc.ed.Anchor != a.doc.ed.Caret {
		t.Fatalf("stylus drag selected text instead of scrolling: [%d,%d]", a.doc.ed.Anchor, a.doc.ed.Caret)
	}

	// Switch back to Select Text and verify persistence resets to default.
	a.openSettings(tabGeneral)
	scrollSettingsTo(t, tt, "手写笔滑动")
	if err := tt.Click("选择文字"); err != nil {
		t.Fatalf("select Select Text: %v", err)
	}
	tt.Frame()
	saved, err = prefs.Store{Path: a.prefStore.Path}.Load()
	if err != nil || saved.PenScroll {
		t.Fatalf("reset PenScroll = %v (err=%v), want false", saved.PenScroll, err)
	}
}

func TestPenScrollAppViewsSettingsSidebarAndAssistant(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.PenScroll = true
	a.modelChanged()
	tt.Frame()

	// 1. Settings page scrolls with stylus drag.
	a.openSettings(tabGeneral)
	settle(tt)
	rowBefore, ok := tt.Find("新空间的默认位置")
	if !ok {
		t.Fatal("missing default location row in settings")
	}
	sx := rowBefore.X + rowBefore.W/2
	sy := rowBefore.Y + rowBefore.H/2
	tt.UsePointer(ui.PointerPen, 0.5)
	tt.Press(ui.Point{X: sx, Y: sy + 140}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: sx, Y: sy + 10})
	tt.Advance(120 * time.Millisecond)
	tt.Release(ui.Point{X: sx, Y: sy + 10})
	tt.Frame()
	rowAfter, ok := tt.Find("新空间的默认位置")
	if !ok || rowAfter.Y >= rowBefore.Y-50 {
		t.Fatalf("settings page did not scroll with stylus: before=%.1f after=%.1f (ok=%v)", rowBefore.Y, rowAfter.Y, ok)
	}

	// Close settings.
	a.settingsOpen = false
	a.modelChanged()
	tt.Frame()

	// 2. Sidebar file tree scrolls when dragging directly on a file row without opening it,
	// while a stylus tap on a file row still opens it.
	sp := a.state.ActiveSpace()
	for i := 1; i <= 30; i++ {
		name := fmt.Sprintf("PenNote-%02d.md", i)
		if err := os.WriteFile(filepath.Join(sp.Root, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	a.refreshTree()
	a.modelChanged()
	tt.Frame()

	openedBefore := ""
	if a.doc != nil {
		openedBefore = a.doc.rel
	}
	itemBefore, ok := tt.Find("PenNote-05")
	if !ok {
		t.Fatal("missing PenNote-05 in sidebar")
	}
	tx := itemBefore.X + itemBefore.W/2
	ty := itemBefore.Y + itemBefore.H/2
	tt.UsePointer(ui.PointerPen, 0.5)
	tt.Press(ui.Point{X: tx, Y: ty + 140}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: tx, Y: ty})
	tt.Advance(120 * time.Millisecond)
	tt.Release(ui.Point{X: tx, Y: ty})
	tt.Frame()

	itemAfter, _ := tt.Find("PenNote-05")
	if itemAfter.Y >= itemBefore.Y-40 {
		t.Fatalf("sidebar tree did not scroll with stylus drag on rows: before=%.1f after=%.1f", itemBefore.Y, itemAfter.Y)
	}
	if a.doc != nil && a.doc.rel != openedBefore {
		t.Fatalf("stylus drag on sidebar row accidentally opened %q (was %q)", a.doc.rel, openedBefore)
	}

	// Stylus tap on a visible sidebar row still opens that document.
	tapRow, ok := tt.Find("PenNote-12")
	if !ok {
		t.Fatal("missing PenNote-12 after sidebar scroll")
	}
	tapPt := ui.Point{X: tapRow.X + tapRow.W/2, Y: tapRow.Y + tapRow.H/2}
	tt.Press(tapPt, 0)
	tt.Advance(20 * time.Millisecond)
	tt.Release(tapPt)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "PenNote-12.md" {
		got := ""
		if a.doc != nil {
			got = a.doc.rel
		}
		t.Fatalf("stylus tap on sidebar row opened %q, want PenNote-12.md", got)
	}

	// 3. AI assistant list scrolls upward with stylus drag and preserves mouse wheel scrolling.
	s := a.qaSession(sp.ID)
	s.turns = nil
	for i := 1; i <= 12; i++ {
		s.turns = append(s.turns, &qaTurn{
			question: fmt.Sprintf("第 %02d 个手写笔助手提问", i),
			answer:   fmt.Sprintf("这是第 %02d 轮较长的 AI 回答内容，用来撑开足够高度验证列表手写笔滑动与鼠标滚轮共存。\n\n补充段落 %02d。", i, i),
		})
	}
	a.qa.open = true
	a.modelChanged()
	settle(tt)
	if s.list != nil {
		s.list.ScrollToEnd()
		tt.Frame()
	}
	if s.list == nil || s.scroll.Y() < 100 {
		t.Fatalf("assistant list did not reach bottom: list=%v y=%.1f", s.list != nil, s.scroll.Y())
	}

	qaRect, ok := tt.Find("第 12 个手写笔助手提问")
	if !ok {
		t.Fatal("missing latest QA question in viewport")
	}
	qx := qaRect.X + qaRect.W/2
	qy := qaRect.Y + qaRect.H/2
	yBeforePen := s.scroll.Y()
	tt.UsePointer(ui.PointerPen, 0.5)
	tt.Press(ui.Point{X: qx, Y: qy - 40}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: qx, Y: qy + 100})
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: qx, Y: qy + 100})
	tt.Frame()
	if s.scroll.Y() >= yBeforePen-40 {
		t.Fatalf("assistant list did not scroll up with stylus: before=%.1f after=%.1f", yBeforePen, s.scroll.Y())
	}

	yBeforeWheel := s.scroll.Y()
	tt.UsePointer(ui.PointerMouse, 0)
	tt.Wheel(ui.Point{X: qx, Y: qy}, 0, -99, false, 0)
	tt.Advance(250 * time.Millisecond)
	if s.scroll.Y() >= yBeforeWheel-20 {
		t.Fatalf("assistant list mouse wheel up regressed: before=%.1f after=%.1f", yBeforeWheel, s.scroll.Y())
	}
}
