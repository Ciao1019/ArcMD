package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func runToolbarLinkCommand(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	tt.Type(label)
	tt.Frame()
	if !tt.HasText(label) {
		t.Fatalf("missing command %q", label)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
}

func TestToolbarLinkPageWidth(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1800, 860)
	focusDocument(a, tt)
	ed := a.doc.ed
	ed.SetSelection(1, 3)
	settle(tt)
	rev, selection, standard := ed.Revision(), ed.SelectedText(), ed.BodyWidth()
	click := func(name string) { t.Helper(); clickToolbarPicker(t, tt, name) }
	esc := func() { tt.Key(0, ui.KeyEscape); settle(tt) }
	const add, remove = "添加到工具栏：页面宽度", "从工具栏移除：页面宽度"
	click("更多")
	click("页面显示")
	tt.MoveTo(toolbarToolBox(t, tt, "页面宽度").Center())
	tt.Frame()
	click(add)
	if !a.moreMenuOpen || !tt.Checked("标准") || a.prefs.Page != "" || ed.BodyWidth() != standard {
		t.Fatal("pinning width closed the submenu or changed the page")
	}
	toolbarToolBox(t, tt, remove)
	defaults := prefs.DefaultDocumentToolbar()
	checkToolbarPickerOrder(t, a, append(defaults, prefs.ToolbarPageWidth)...)
	esc()
	click("自定义工具栏…")
	click("视图")
	if !tt.Checked("页面宽度") {
		t.Fatal("menu pin was not reflected in the picker")
	}
	dragToolbarTool(t, tt, "页面宽度（工具栏预览）", "格式（工具栏预览）", .15)
	click("完成")
	reordered := append([]string{prefs.ToolbarPageWidth}, defaults...)
	checkToolbarPickerOrder(t, a, reordered...)
	width := toolbarToolBox(t, tt, "页面宽度")
	if width.X+width.W > toolbarToolBox(t, tt, "格式").X {
		t.Fatal("live toolbar did not follow the preview order")
	}

	runToolbarLinkCommand(t, tt, "页面宽度：较宽")
	if a.palette.open || a.prefs.Page != "wide" || ed.BodyWidth() <= standard {
		t.Fatalf("command left page %q, body width %v (standard %v)", a.prefs.Page, ed.BodyWidth(), standard)
	}
	checkToolbarPickerOrder(t, a, reordered...)
	click("页面宽度")
	if !tt.Checked("较宽") || tt.Checked("标准") {
		t.Fatal("toolbar selector missed the width command")
	}
	esc()
	click("更多")
	click("页面显示")
	toolbarToolBox(t, tt, remove)
	if !tt.Checked("较宽") || tt.Checked("标准") {
		t.Fatal("Page Display missed the width command")
	}
	esc()
	click("自定义工具栏…")
	click("页面宽度")
	if tt.Checked("页面宽度") {
		t.Fatal("stale width check in the picker")
	}
	click("完成")
	checkToolbarPickerOrder(t, a, defaults...)
	if _, ok := tt.Find("页面宽度"); ok || a.prefs.Page != "wide" || ed.BodyWidth() <= standard {
		t.Fatal("removing the selector failed or reset the chosen width")
	}
	click("更多")
	click("页面显示")
	tt.MoveTo(toolbarToolBox(t, tt, "页面宽度").Center())
	tt.Frame()
	toolbarToolBox(t, tt, add)
	esc()
	esc()
	runToolbarLinkCommand(t, tt, "页面宽度：标准")
	if a.prefs.Page != "" || ed.BodyWidth() != standard || ed.Revision() != rev || ed.Anchor != 1 || ed.Caret != 3 || ed.SelectedText() != selection {
		t.Fatalf("after restoring standard width: page %q, width %v, revision %d, selection %d:%d", a.prefs.Page, ed.BodyWidth(), ed.Revision(), ed.Anchor, ed.Caret)
	}
	checkToolbarPickerOrder(t, a, defaults...)
}

func TestToolbarLinkPageZoom(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1500, 860)
	focusDocument(a, tt)
	ed := a.doc.ed
	ed.SetSelection(1, 3)
	rev := ed.Revision()
	click := func(name string) { t.Helper(); clickToolbarPicker(t, tt, name) }
	check := func(pinned bool, zoom float32) {
		t.Helper()
		items := prefs.DefaultDocumentToolbar()
		if pinned {
			items = append(items, prefs.ToolbarPageZoom)
		}
		checkToolbarPickerOrder(t, a, items...)
		want := 0
		if pinned || zoom != 1 {
			want = 1
		}
		count := 0
		for _, item := range tt.AccessAll() {
			if item.Name == "页面缩放" && item.Role == ui.RoleMenuButton {
				count++
			}
		}
		if count != want || a.pageZoom() != zoom || tt.HasText("125%") != (zoom == 1.25) {
			t.Fatalf("pinned=%v zoom=%v: got %d zoom buttons at %v", pinned, zoom, count, a.pageZoom())
		}
		if zoom != 1 {
			zoomX := toolbarToolBox(t, tt, "页面缩放").X
			if (zoomX > toolbarToolBox(t, tt, "格式").X) != pinned {
				t.Fatal("zoom was not in its pinned or temporary position")
			}
		}
	}
	pin := func(action string) {
		t.Helper()
		click("更多")
		click("页面显示")
		label := action + "：页面缩放"
		tt.MoveTo(toolbarToolBox(t, tt, label).Center())
		tt.Frame()
		click(label)
		if !a.moreMenuOpen || !tt.HasText("更多外观设置…") {
			t.Fatal("pin action dismissed Page Display")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyEscape)
		settle(tt)
	}

	a.setPageZoom(1.25)
	settle(tt)
	check(false, 1.25)
	pin("添加到工具栏")
	check(true, 1.25)
	runToolbarLinkCommand(t, tt, "重置页面缩放")
	check(true, 1)
	click("页面缩放")
	click("125%")
	check(true, 1.25)
	pin("从工具栏移除")
	check(false, 1.25)
	click("页面缩放")
	click("重置为 100%")
	check(false, 1)
	if ed.Revision() != rev || ed.Anchor != 1 || ed.Caret != 3 {
		t.Fatalf("zoom changed the document: revision %d, selection %d:%d", ed.Revision(), ed.Anchor, ed.Caret)
	}
}
