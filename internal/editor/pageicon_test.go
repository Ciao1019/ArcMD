package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPageIconPreviewSnapshot(t *testing.T) {
	e, tt := newTester("# 登山计划\n\n周六早上在山脚集合。")
	var recent []string
	writes := 0
	changeOptions(e, func(o *Options) {
		o.RecentEmoji = func() []string { return recent }
		o.SaveRecentEmoji = func(items []string) { recent = items; writes++ }
	})
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	snap := func(name string) {
		t.Helper()
		if dir := os.Getenv("ARCMD_EMOJI_SNAPSHOT"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	focus(e, tt)
	top, rev, before := e.header.titleTop, e.Revision(), ExportMarkdown(e.Doc)
	tt.MoveTo(ui.Point{X: e.padding + 10, Y: 42})
	tt.Frame()
	click("添加图标")
	if !tt.Focused("搜索表情") || e.header.iconRect.H == 0 || tt.HasText("移除图标") {
		t.Fatal("missing temporary slot or focus")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.header.titleTop != top || e.header.iconRect.H != 0 || !tt.Focused("文档") {
		t.Fatalf("cancel: top=%v want %v focus=%v", e.header.titleTop, top, tt.Focused("文档"))
	}
	e.EditPageIcon()
	tt.Frame()
	click("随机表情")
	if e.header.icon.glyph.Peek() == "" {
		t.Fatal("empty random preview")
	}
	click("图标：🎯")
	click("图标：🚀")
	if e.header.icon.glyph.Peek() != "🚀" || e.CanUndo() || writes != 0 || e.Revision() != rev || ExportMarkdown(e.Doc) != before {
		t.Fatal("preview leaked")
	}
	snap("page-light")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.Doc.Icon != "" || e.CanUndo() || writes != 0 || e.header.titleTop != top {
		t.Fatal("cancel changed page")
	}
	e.EditPageIcon()
	tt.Frame()
	tt.Type("ROCKET")
	tt.Frame()
	recent = []string{"💡", "💡", "🚀", "🔥"}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.Doc.Icon != "🚀" || !slices.Equal(recent, []string{"🚀", "💡", "🔥"}) || writes != 1 || !tt.Focused("文档") {
		t.Fatalf("confirm %q recent %v focus %v", e.Doc.Icon, recent, tt.Focused("文档"))
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Doc.Icon != "" || e.CanUndo() {
		t.Fatal("undo")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if e.Doc.Icon != "🚀" {
		t.Fatal("redo")
	}
	e.SetCover("gradient:sea")
	tt.SetDark(true)
	changeOptions(e, func(o *Options) { o.Theme = ui.DarkTheme() })
	tt.Advance(300 * time.Millisecond)
	click("更换图标")
	snap("page-dark")
	tt.Type("zzzzzzzzz")
	tt.Frame()
	if !tt.HasText("未能找到相关表情") {
		t.Fatal("empty search")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.Doc.Icon != "🚀" || writes != 1 {
		t.Fatal("empty search changed icon")
	}
	click("更换图标")
	click("随机表情")
	want := e.header.icon.glyph.Peek()
	// Press the visible icon through the layer that protects the writing surface.
	tt.ClickAt(e.header.iconRect.Center())
	tt.Frame()
	if e.header.icon != nil || e.Doc.Icon != want || writes != 2 || !tt.Focused("文档") {
		t.Fatalf("toggle: %q want %q focus %t", e.Doc.Icon, want, tt.Focused("文档"))
	}
	click("更换图标")
	click("移除图标")
	if e.Doc.Icon != "" || e.header.icon != nil || writes != 2 || e.Doc.Cover != "gradient:sea" {
		t.Fatal("remove")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Doc.Icon != want {
		t.Fatal("undo removal")
	}
	e.SetReadOnly(true)
	e.EditPageIcon()
	tt.Frame()
	if e.header.icon != nil || tt.HasText("页面图标") {
		t.Fatal("read only")
	}
}

func TestPageIconOutsidePress(t *testing.T) {
	e, tt := newTester("# Notes\n\nSome text\n\n- [ ] Task")
	focus(e, tt)
	caret := e.Caret
	e.EditPageIcon()
	tt.Frame()
	if err := tt.Click("图标：🎯"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(ui.Point{X: 720, Y: 200})
	tt.Frame()
	if e.Doc.Icon != "🎯" || e.header.icon != nil || e.Caret != caret || !tt.Focused("文档") {
		t.Fatalf("outside: %q caret=%d focus=%t", e.Doc.Icon, e.Caret, tt.Focused("文档"))
	}
}

func TestPageIconShortWindow(t *testing.T) {
	e, tt := newTester("---\nicon: 🎯\ncover: gradient:sea\n---\n# Hike")
	tt.Resize(640, 420)
	tt.Frame()
	e.EditPageIcon()
	tt.Advance(300 * time.Millisecond)
	icon, ok := tt.Find("更换图标")
	if !ok {
		t.Fatal("missing header icon")
	}
	title, ok := tt.Find("页面图标")
	if !ok || title.X < icon.X+icon.W {
		t.Fatalf("expected picker beside icon %v, got title at %v", icon, title)
	}
	if err := tt.Click("图标：🚀"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(icon.Center())
	tt.Frame()
	if e.header.icon != nil || e.Doc.Icon != "🚀" {
		t.Fatal("icon did not confirm preview")
	}
}

func TestPageIconPanelBounds(t *testing.T) {
	for _, tc := range []struct {
		name       string
		x, y, w, h float32
	}{
		{"left pane", 85, 215, 640, 480},
		{"right pane", 523, 215, 640, 420},
		{"center", 284, 174, 640, 420},
		{"tall", 307, 215, 900, 660},
	} {
		t.Run(tc.name, func(t *testing.T) {
			anchor := ui.Rect{X: tc.x, Y: tc.y, W: 72, H: 72}
			r := pageIconPanelBounds(anchor, ui.Size{Width: tc.w, Height: tc.h})
			if r.X < 8 || r.Y < 8 || r.X+r.W > tc.w-8 || r.Y+r.H > tc.h-8 || r.H < 150 {
				t.Fatalf("panel outside window or too short: %v", r)
			}
			if r.X < anchor.X+anchor.W+6 && r.X+r.W+6 > anchor.X && r.Y < anchor.Y+anchor.H+6 && r.Y+r.H+6 > anchor.Y {
				t.Fatalf("panel %v overlaps preview %v", r, anchor)
			}
			if tc.name == "tall" && (r.X != anchor.X || r.Y != anchor.Y+anchor.H+6) {
				t.Fatal("lost placement below icon", r)
			}
		})
	}
}

func TestPageIconScrollWithCover(t *testing.T) {
	e, tt := newTester("---\ncover: gradient:sea\n---\n# Hike\n\n" + strings.Repeat("Trail notes.\n\n", 80))
	e.Engine.SetPageIcon("🌲")
	tt.Frame()
	if e.Scroll.Y() != 0 || e.header.iconRect.H == 0 {
		t.Fatal("adding an icon at the top should keep the header visible")
	}
	e.Scroll.SetY(850)
	tt.Frame()
	before := e.header.titleTop - e.Scroll.Y()
	e.Engine.SetPageIcon("")
	tt.Frame()
	if after := e.header.titleTop - e.Scroll.Y(); after != before || e.header.iconRect.H != 0 {
		t.Fatalf("removing an offscreen icon moved the body: %v -> %v", before, after)
	}
}
