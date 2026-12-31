package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestToolbarPinsDoNotExecuteActions(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1250, 780)
	focusDocument(a, tt)
	ed := a.doc.ed
	ed.SetSelection(1, 3)
	rev, outline := ed.Revision(), ed.OutlineOpen()
	a.setToolbarItems(nil)
	settle(tt)
	clickToolbarPicker(t, tt, "更多")
	var saved []string
	ids := []string{"focus", "outline", "source", "mind-map", "add-split", "comments", "history", "page-display", "page-width", "page-zoom"}
	for _, id := range ids {
		if id == "page-width" {
			clickToolbarPicker(t, tt, "页面显示")
		}
		name := toolbarPreviewDef(id).label
		label := "添加到工具栏：" + name
		r := toolbarToolBox(t, tt, label)
		tt.MoveTo(r.Center())
		settle(tt)
		clickToolbarPicker(t, tt, label)
		saved = append(saved, id)
		checkToolbarPickerOrder(t, a, saved...)
		if !a.moreMenuOpen || a.focus || ed.OutlineOpen() != outline || a.doc.source || a.doc.mindMap != nil || a.doc.commentsOpen || a.splitViewActive() || a.versions.open || a.pageZoom() != 1 || a.prefs.Page != "" || ed.Revision() != rev {
			t.Fatalf("pin executed %s", id)
		}
		if tt.HasText("更多外观设置…") != (id == "page-width" || id == "page-zoom") {
			t.Fatalf("pin changed submenu on %s", id)
		}
		if got := toolbarToolBox(t, tt, "从工具栏移除："+name); got != r {
			t.Fatalf("pin moved %v -> %v", r, got)
		}
	}
	if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
		tt.MoveTo(ui.Point{X: 10, Y: 400})
		settle(tt)
		savePNG(t, filepath.Join(dir, "pins-all.png"), tt)
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if i == 7 {
			tt.Key(0, ui.KeyEscape)
			settle(tt)
		}
		clickToolbarPicker(t, tt, "从工具栏移除："+toolbarPreviewDef(ids[i]).label)
		checkToolbarPickerOrder(t, a, ids[:i]...)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !ed.Focused() || ed.Anchor != 1 || ed.Caret != 3 || ed.Revision() != rev {
		t.Fatal("toolbar pins changed the editor selection or focus")
	}
}

func TestToolbarPinKeyboard(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	clickToolbarPicker(t, tt, "更多")
	tt.Key(0, ui.KeyHome)
	if tt.Focused("目录") {
		tt.Key(0, ui.KeyLeft)
	}
	tt.Frame()
	for _, id := range []string{prefs.ToolbarFocus, prefs.ToolbarPageDisplay, prefs.ToolbarPageWidth, prefs.ToolbarPageZoom} {
		switch id {
		case prefs.ToolbarPageDisplay:
			tt.Key(0, ui.KeyDown)
		case prefs.ToolbarPageWidth:
			tt.Key(0, ui.KeyRight)
		case prefs.ToolbarPageZoom:
			for range 4 {
				tt.Key(0, ui.KeyDown)
			}
		}
		settle(tt)
		before := slices.Clone(a.activeToolbarItems())
		tt.Key(ui.Alt, ui.KeyP)
		settle(tt)
		checkToolbarPickerOrder(t, a, append(slices.Clone(before), id)...)
		tt.Key(ui.Alt, ui.KeyP)
		settle(tt)
		checkToolbarPickerOrder(t, a, before...)
		if !a.moreMenuOpen {
			t.Fatalf("keyboard pin closed menu for %s", id)
		}
	}
}

func TestToolbarPinSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT for toolbar pins")
	for _, lang := range []string{"zh-Hans", "zh-Hant", "en"} {
		t.Run(lang, func(t *testing.T) {
			prev := i18n.Language()
			defer i18n.SetLanguage(prev)
			a, tt := newTestApp(t)
			a.prefs.Language = lang
			a.applyLanguage()
			tt.SetLocale(lang)
			tt.Resize(1100, 760)
			tt.SetDark(lang == "zh-Hant")
			a.setPageZoom(1.25)
			a.setToolbarItems(append(prefs.DefaultDocumentToolbar(), "page-display", "page-zoom", "history", "focus", "outline", "mind-map", "source"))
			settle(tt)
			clickToolbarPicker(t, tt, i18n.T("更多"))
			clickToolbarPicker(t, tt, i18n.T("页面显示"))
			r := toolbarToolBox(t, tt, i18n.T("页面宽度"))
			tt.MoveTo(r.Center())
			settle(tt)
			savePNG(t, filepath.Join(dir, "pins-"+lang+".png"), tt)
		})
	}
}

func TestToolbarPinTouchAndDisabled(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	clickToolbarPicker(t, tt, "更多")
	r := toolbarToolBox(t, tt, "添加到工具栏：思维导图")
	tt.MoveTo(ui.Point{X: 1, Y: 1})
	settle(tt)
	pt := r.Center()
	tt.Touch(1, ui.TouchBegan, pt)
	tt.FingerDown(pt)
	tt.Touch(1, ui.TouchEnded, pt)
	tt.FingerUp(pt)
	settle(tt)
	if a.toolbarPinned("mind-map") {
		t.Fatal("an invisible pin handled a tap")
	}
	if a.moreMenuOpen {
		tt.Key(0, ui.KeyEscape)
		settle(tt)
	}
	if a.doc.mindMap != nil {
		a.toggleDocumentMap(a.doc)
	}
	a.toggleSource()
	settle(tt)
	clickToolbarPicker(t, tt, "更多")
	for _, label := range []string{"目录", "思维导图", "页面显示"} {
		pin, ok := tt.AccessByRole(ui.RoleButton, "添加到工具栏："+label)
		if !ok || !pin.Disabled {
			t.Fatalf("missing disabled pin for %s", label)
		}
		tt.MoveTo(pin.Bounds.Center())
		settle(tt)
		tt.ClickAt(pin.Bounds.Center())
		settle(tt)
		checkToolbarPickerOrder(t, a, prefs.DefaultDocumentToolbar()...)
	}
}

func TestToolbarPinBesideTitle(t *testing.T) {
	a, tt := newTestApp(t)
	settle(tt)
	clickToolbarPicker(t, tt, "更多")
	reference := toolbarToolBox(t, tt, "导入数据")
	for _, name := range []string{"页面显示", "添加分屏"} {
		row := toolbarToolBox(t, tt, name)
		pin := toolbarToolBox(t, tt, "添加到工具栏："+name)
		if row.X+row.W != reference.X+reference.W || pin.X <= row.X+40 || pin.X+pin.W >= row.Center().X {
			t.Fatalf("%s: pin %v should follow the label, row %v should align with %v", name, pin, row, reference)
		}
	}
	pt := toolbarToolBox(t, tt, "添加到工具栏：页面显示").Center()
	tt.Touch(1, ui.TouchBegan, pt)
	tt.FingerDown(pt)
	tt.Touch(1, ui.TouchEnded, pt)
	tt.FingerUp(pt)
	settle(tt)
	if a.toolbarPinned(prefs.ToolbarPageDisplay) || !tt.HasText("更多外观设置…") {
		t.Fatal("touch on an unpinned row must reach the submenu")
	}
}
