package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/cards"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestPolishDetailsSnapshot(t *testing.T) {
	dir := os.Getenv("ARCMD_SNAPSHOT")
	if dir == "" {
		t.Skip("set ARCMD_SNAPSHOT to render polish detail snapshots")
	}
	a, tt := newTestApp(t)
	tt.Resize(1280, 760)
	sp := a.state.ActiveSpace()
	sp.SetTheme(space.Theme{
		Colors:     []string{"#E8CA68", "#D7B44A"},
		Intensity:  0.88,
		Noise:      0.45,
		Appearance: space.AppearanceLight,
	})
	a.state.Add("工作空间", t.TempDir())
	a.state.Add("灵感集", t.TempDir())

	// Populate enough sidebar items to guarantee vertical scrolling.
	for i := 1; i <= 26; i++ {
		name := fmt.Sprintf("01-故事灵感/第%02d章-如果可以笑着告别.md", i)
		if err := vault.Write(root(a), name, fmt.Sprintf("# 第%02d章\n\n内容段落。\n", i)); err != nil {
			t.Fatal(err)
		}
	}
	// Create a knowledge card so we can verify card bookmark recognition & 2-line summary.
	cardPath := filepath.ToSlash(filepath.Join(cards.DirName, "Dot子代理工作流.md"))
	cardBody := "---\nid: card-dot-1\ntitle: Dot子代理工作流\nkind: text\n---\n\n工作目标：使用 blender 制作 5000 种低多边形 3D 模型，覆盖现代日常生活和各种风格。\n\n工作要求：每完成 50 个模型就打包提交到 drive 中，并做好文件信息标记。\n"
	if err := vault.Write(root(a), cardPath, cardBody); err != nil {
		t.Fatal(err)
	}
	docMD := "# Dot使用指南\n\n## 第一章 工作流概述\n\n这里介绍整体协作流程与背景。\n\n### 1.1 子代理拆解\n\n每个子代理独立完成特定任务并汇报结果。\n\n#### 1.1.1 阶段分工\n\n按照调研、创作、评审三步拆分。\n\n##### 1.1.1.1 细节核对\n\n确认格式与输出路径无误。\n\n###### 1.1.1.1.1 终审备注\n\n最终归档记录。\n\n## 第二章 知识卡片引用\n\n![[卡片/Dot子代理工作流]]\n\n## 第三章 常见问题\n\n记录实践中的坑点与解决方式。\n"
	if err := vault.Write(root(a), "Dot使用指南.md", docMD); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	sp.SetExpanded("01-故事灵感", true)
	a.open("Dot使用指南.md")
	settle(tt)

	// Bookmark the embedded knowledge card block.
	for _, b := range a.doc.ed.Doc.Blocks {
		if b.Kind == "image" && b.URL == "卡片/Dot子代理工作流" {
			a.toggleBookmark(a.doc, b.ID)
			break
		}
	}
	settle(tt)

	// 1. Select a sidebar file row + scroll + hover right 10px gutter.
	a.open("01-故事灵感/第06章-如果可以笑着告别.md")
	settle(tt)
	tt.Scroll(ui.Point{X: 110, Y: 360}, 0, 90)
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if rowRect, ok := tt.Find("第06章-如果可以笑着告别"); ok {
		tt.ClickAt(rowRect.Center())
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		tt.MoveTo(ui.Point{X: a.sidebarPaneWidth() - 4, Y: rowRect.Y + 40})
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	savePNG(t, filepath.Join(dir, "01-sidebar-scrollbar-and-focus.png"), tt)

	a.open("Dot使用指南.md")
	settle(tt)
	for _, b := range a.doc.ed.Doc.Blocks {
		if b.Kind == "image" && b.URL == "卡片/Dot子代理工作流" {
			if a.state.BookmarkIndex(sp.ID, "Dot使用指南.md", b.ID) < 0 {
				a.toggleBookmark(a.doc, b.ID)
			}
			break
		}
	}
	// Fold "### 1.1 子代理拆解" (visible in the initial viewport) so we can inspect
	// the folded H3 cube + trailing ellipsis pill right in the snapshot.
	for _, b := range a.doc.ed.Doc.Blocks {
		if b.Kind == "heading" && b.Text() == "1.1 子代理拆解" {
			a.doc.ed.Engine.ToggleFold(b.ID)
			break
		}
	}
	settle(tt)

	// 2. Wide window (1460x760 -> editor padding >= 156): centered H1-H6 tick-line rail
	//    completely clear of left edit buttons (+ / grip / H+n) + folded H3 trailing ellipsis.
	tt.Resize(1460, 760)
	settle(tt)
	if docRect, ok := tt.Find("文档"); ok {
		tt.MoveTo(ui.Point{X: docRect.X + 320, Y: docRect.Y + 135})
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	savePNG(t, filepath.Join(dir, "02-floating-toc-lines-and-heading-badge.png"), tt)

	// 3. Hover centered tick rail -> borderless full-height floating TOC reveals cleanly.
	if rail, ok := tt.Find("展开目录"); ok {
		tt.MoveTo(rail.Center())
		tt.Advance(380 * time.Millisecond)
		tt.Frame()
	}
	savePNG(t, filepath.Join(dir, "03-floating-toc-hover-expanded.png"), tt)

	// 4. Pin TOC on wide pane -> symmetric centering beside TOC, zero extra feather overhang.
	if err := tt.Click("固定目录"); err == nil {
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	}
	savePNG(t, filepath.Join(dir, "04-floating-toc-pinned-beside.png"), tt)

	// 5. Unpin and narrow to 1080x760 (split/tight margin -> padding < 156):
	//    TOC automatically compacts into top-left 3-line corner trigger, leaving
	//    left edit buttons (+ / grip / H+n) 100% unobstructed.
	if err := tt.Click("收起目录"); err == nil {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	tt.Resize(1080, 760)
	settle(tt)
	if docRect, ok := tt.Find("文档"); ok {
		tt.MoveTo(ui.Point{X: docRect.X + 200, Y: docRect.Y + 135})
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	savePNG(t, filepath.Join(dir, "05-narrow-compact-toc-no-overlap.png"), tt)
}
