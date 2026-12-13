package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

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
