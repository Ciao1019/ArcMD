package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

const addressSample = "项目管理/ArcMD/需求分析/产品设计.md"

func addressApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	sp.Name = "工作"
	sp.Symbol = "layers"
	sp.Icon = ""
	sp.Theme = &space.Theme{Colors: []string{"#8CCCF0", "#A4DAD8", "#B4BDEF"}, Intensity: 0.6}
	a.setTopTabsOnFold(false)
	writePage(t, a, addressSample, "# 产品设计\n\n周五傍晚，读者在回家的地铁上打开一本书。上次读到的那一段，应该刚好出现在眼前。\n\n## 继续阅读\n\n- [x] 记住最后阅读的段落和页码。\n- [ ] 在书架上显示阅读进度和上次打开的时间。\n- [ ] 切换设备后，回到同一段文字。\n")
	a.open(addressSample)
	settle(tt)
	return a, tt
}

func clickAddressPart(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestAddressHoverAndJump(t *testing.T) {
	a, tt := addressApp(t)
	d := a.doc
	sp := d.space
	sp.Expanded = nil
	a.sidebarChanged()
	settle(tt)
	d.ed.SetSelection(1, 3)
	addr, ok := tt.Find("文档路径")
	if !ok || tt.HasExactText("产品设计.md") || tt.HasExactText("完整文档路径") {
		t.Fatal("wrong collapsed address")
	}
	tt.MoveTo(ui.Point{X: addr.X + addr.W - 15, Y: addr.Center().Y})
	tt.Advance(100 * time.Millisecond)
	if tt.HasExactText("完整文档路径") {
		t.Fatal("opened during a short flyover")
	}
	settle(tt)
	if box, _ := tt.Find("文档路径"); box != addr || !tt.HasExactText("完整文档路径") {
		t.Fatalf("hover moved address or did not open: %v %v %v", addr, box, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: addr.X, Y: addr.Y + addr.H + 2})
	tt.Advance(60 * time.Millisecond)
	if err := tt.Hover("在侧边栏中定位 需求分析"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickAddressPart(t, tt, "在侧边栏中定位 需求分析")
	if a.palette.open || a.doc != d || d.ed.Anchor != 1 || d.ed.Caret != 3 || d.dirty() || tt.HasExactText("完整文档路径") || a.hasPicks(sp) {
		t.Fatal("folder navigation affected the document or selection")
	}
	for _, dir := range []string{"项目管理", "项目管理/ArcMD", "项目管理/ArcMD/需求分析"} {
		if !sp.IsExpanded(dir) {
			t.Fatalf("not expanded: %s", dir)
		}
	}
	if a.addressHighlight == nil || a.addressHighlight.rel != parentDir(d.rel) {
		t.Fatal("folder not highlighted")
	}
	tt.Advance(2 * time.Second)
	if a.addressHighlight != nil {
		t.Fatal("highlight did not clear")
	}
}

func TestAddressPinAndDismiss(t *testing.T) {
	a, tt := addressApp(t)
	clickAddressPart(t, tt, "展开文档路径")
	tt.MoveTo(ui.Point{X: 750, Y: 300})
	settle(tt)
	if !tt.HasExactText("完整文档路径") || a.palette.open {
		t.Fatal("path not pinned")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasExactText("完整文档路径") || a.doc == nil {
		t.Fatal("Escape should only close the path")
	}
	clickAddressPart(t, tt, "展开文档路径")
	tt.ClickAt(ui.Point{X: 750, Y: 300})
	tt.Frame()
	if tt.HasExactText("完整文档路径") {
		t.Fatal("outside click did not dismiss")
	}
	if err := tt.Hover("展开文档路径"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.MoveTo(ui.Point{X: 750, Y: 300})
	settle(tt)
	if tt.HasExactText("完整文档路径") {
		t.Fatal("hover popup did not close")
	}
	addr, _ := tt.Find("文档路径")
	tt.ClickAt(ui.Point{X: addr.X + addr.W - 15, Y: addr.Center().Y})
	settle(tt)
	if !a.palette.open || tt.HasExactText("完整文档路径") {
		t.Fatal("title should only open palette")
	}
}

func TestAddressResponsive(t *testing.T) {
	a, tt := addressApp(t)
	clickAddressPart(t, tt, "展开文档路径")
	settle(tt)
	for _, w := range []float32{1200, 550, 1200} {
		tt.Resize(w, 620)
		settle(tt)
		settle(tt)
		if !tt.HasExactText("完整文档路径") {
			clickAddressPart(t, tt, "展开文档路径")
			settle(tt)
		}
		first, ok := tt.Find("在侧边栏中定位 项目管理")
		last, _ := tt.Find("在侧边栏中定位 产品设计")
		if !ok || first.W == 0 || last.W == 0 || last.X+last.W > w || (last.Y > first.Y) != (w == 550) {
			t.Fatalf("unexpected layout at %.0f: %v %v", w, first, last)
		}
	}
	clickAddressPart(t, tt, "在侧边栏中定位 产品设计")
	if a.doc == nil || a.addressHighlight == nil || a.addressHighlight.rel != addressSample {
		t.Fatal("document not located")
	}
	bar, _ := tt.Find("文档路径")
	tt.ClickAt(ui.Point{X: bar.X + 16, Y: bar.Center().Y})
	tt.Frame()
	if a.doc != nil || a.palette.open {
		t.Fatal("space name did not open home")
	}
}

func TestAddressDeepPathAndDocumentChange(t *testing.T) {
	a, tt := addressApp(t)
	dir := "一个很长的文件夹名，用来测试地址栏在路径超出窗口宽度时是否换成可滚动的列表"
	rel := dir + "/" + dir + "/📎 方案.v2.md"
	writePage(t, a, rel, "# Draft")
	a.open(rel)
	settle(tt)
	if addr, ok := tt.AccessNamed("文档路径"); !ok || addr.Value != "方案.v2" || !tt.HasExactText("📎") {
		t.Fatalf("icon or title: %+v", addr)
	}
	clickAddressPart(t, tt, "展开文档路径")
	settle(tt)
	first, _ := tt.Find("在侧边栏中定位 " + dir)
	last, ok := tt.Find("在侧边栏中定位 方案.v2")
	if !ok || last.Y <= first.Y || last.W > 300 {
		t.Fatalf("long path did not stack: %v %v", first, last)
	}
	a.open(addressSample)
	settle(tt)
	if tt.HasExactText("在侧边栏中定位 方案.v2") {
		t.Fatal("stale path after switching documents")
	}
}

func TestAddressSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT for address paths")
	_, tt := addressApp(t)
	snap := func(name string) { tt.Frame(); savePNG(t, filepath.Join(dir, "address-"+name+".png"), tt) }
	snap("default")
	clickAddressPart(t, tt, "展开文档路径")
	settle(tt)
	if err := tt.Hover("在侧边栏中定位 需求分析"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	snap("path")
	clickAddressPart(t, tt, "在侧边栏中定位 需求分析")
	tt.Advance(300 * time.Millisecond)
	snap("jump")
	tt.SetDark(true)
	tt.Resize(550, 560)
	settle(tt)
	settle(tt)
	clickAddressPart(t, tt, "展开文档路径")
	settle(tt)
	snap("narrow")
}
