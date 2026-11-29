package app

import (
	"image"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func hasRedCapsulePixel(img *image.RGBA, r ui.Rect) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	x0 := max(b.Min.X, int(r.X)+4)
	x1 := min(b.Max.X, int(r.X+r.W)-4)
	y0 := max(b.Min.Y, int(r.Y)+4)
	y1 := min(b.Max.Y, int(r.Y+r.H)-4)
	redCount := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R >= 180 && c.G <= 85 && c.B <= 85 {
				redCount++
				if redCount >= 24 {
					return true
				}
			}
		}
	}
	return false
}

func TestGlassMenuTitleBarHoverAndSubmenus(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1280, 780)
	// Windows-style right-side window buttons over the titlebar toolbar.
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138})
	settle(tt)

	// 1. "更多" menu in titlebar: hover opens "导出" submenu, then moving hover to
	// "页面宽度" switches submenu without needing any click.
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click 更多: %v", err)
	}
	settle(tt)
	exportR, ok := tt.Find("导出")
	if !ok {
		t.Fatalf("missing 导出 in 更多 menu; texts=%q", tt.Texts())
	}
	tt.Move(exportR.X+exportR.W/2, exportR.Y+exportR.H/2)
	settle(tt)
	if !tt.HasText("导出 PDF") {
		t.Fatalf("hovering 导出 did not open submenu; texts=%q", tt.Texts())
	}

	// Verify left-flipped submenu gap is ~4 DIP (no overlap with main panel).
	pdfR, ok := tt.Find("导出 PDF")
	if !ok {
		t.Fatal("missing 导出 PDF rect")
	}
	mainLeft := exportR.X - 7
	subRight := pdfR.X + pdfR.W + 7
	if gap := mainLeft - subRight; gap < 2.5 || gap > 5.5 {
		t.Fatalf("left-flipped toolbar submenu gap = %.2f DIP (subRight=%.1f mainLeft=%.1f); want ~4 DIP", gap, subRight, mainLeft)
	}

	// Hover another submenu item ("页面宽度") directly: highlight & submenu must follow.
	widthR, ok := tt.Find("页面宽度")
	if !ok {
		t.Fatal("missing 页面宽度 in 更多 menu")
	}
	tt.Move(widthR.X+widthR.W/2, widthR.Y+widthR.H/2)
	tt.Advance(350 * time.Millisecond) // past submenu aiming grace
	settle(tt)
	if !tt.HasText("标准") {
		t.Fatalf("hovering 页面宽度 did not switch submenu; texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	settle(tt)

	// 2. Word-count dropdown in titlebar: hover opens "字数目标" submenu.
	var wordLabel string
	for _, txt := range tt.Texts() {
		if strings.HasSuffix(txt, " 字") {
			wordLabel = txt
			break
		}
	}
	if wordLabel == "" {
		t.Fatalf("missing word-count button; texts=%q", tt.Texts())
	}
	if err := tt.Click(wordLabel); err != nil {
		t.Fatalf("click word-count %q: %v", wordLabel, err)
	}
	settle(tt)
	goalR, ok := tt.Find("字数目标")
	if !ok {
		t.Fatalf("missing 字数目标 in word-count menu; texts=%q", tt.Texts())
	}
	tt.Move(goalR.X+goalR.W/2, goalR.Y+goalR.H/2)
	settle(tt)
	if !tt.HasText("500 字") {
		t.Fatalf("hovering 字数目标 did not open submenu; texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	settle(tt)

	// 3. "更多格式" button in titlebar: hover opens "插入" submenu.
	if err := tt.Click("更多格式"); err != nil {
		t.Fatalf("click 更多格式: %v", err)
	}
	settle(tt)
	insR, ok := tt.Find("插入")
	if !ok {
		t.Fatalf("missing 插入 in 更多格式 menu; texts=%q", tt.Texts())
	}
	tt.Move(insR.X+insR.W/2, insR.Y+insR.H/2)
	settle(tt)
	if !tt.HasText("行内公式") {
		t.Fatalf("hovering 插入 did not open submenu; texts=%q", tt.Texts())
	}
	_ = a
}

func TestGlassMenuDangerHoverAndSidebarSubmenuGap(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(1200, 760)
			if dark {
				tt.SetDark(true)
			}
			// Create a folder so "移到文件夹" submenu has an item.
			if _, err := vault.Mkdir(root(a), "", "Notes"); err != nil {
				t.Fatal(err)
			}
			a.reload()
			settle(tt)

			if err := tt.RightClick("Ideas"); err != nil {
				t.Fatalf("right-click Ideas: %v", err)
			}
			settle(tt)

			// Right-opening submenu gap: hover "移到文件夹" and verify ~4 DIP gap.
			moveR, ok := tt.Find("移到文件夹")
			if !ok {
				t.Fatalf("missing 移到文件夹; texts=%q", tt.Texts())
			}
			tt.Move(moveR.X+moveR.W/2, moveR.Y+moveR.H/2)
			settle(tt)
			topR, ok := tt.Find("根目录")
			if !ok {
				t.Fatalf("missing 根目录 submenu item under 移到文件夹; texts=%q", tt.Texts())
			}
			mainRight := moveR.X + moveR.W + 7
			subLeft := topR.X - 7
			if gap := subLeft - mainRight; gap < 2.5 || gap > 5.5 {
				t.Fatalf("right-opening sidebar submenu gap = %.2f DIP (mainRight=%.1f subLeft=%.1f); want ~4 DIP", gap, mainRight, subLeft)
			}

			// Hover non-danger row first -> should NOT be red.
			renR, ok := tt.Find("重命名…")
			if !ok {
				t.Fatal("missing 重命名…")
			}
			tt.Move(renR.X+renR.W/2, renR.Y+renR.H/2)
			tt.Advance(350 * time.Millisecond)
			settle(tt)
			if hasRedCapsulePixel(tt.Image(), renR) {
				t.Fatalf("non-danger hovered row 重命名… unexpectedly rendered red")
			}

			// Hover danger row "移到废纸篓" -> MUST render crisp red capsule.
			trashR, ok := tt.Find("移到废纸篓")
			if !ok {
				t.Fatal("missing 移到废纸篓")
			}
			tt.Move(trashR.X+trashR.W/2, trashR.Y+trashR.H/2)
			settle(tt)
			if !hasRedCapsulePixel(tt.Image(), trashR) {
				t.Fatalf("danger hovered row 移到废纸篓 did not render red capsule (dark=%v)", dark)
			}
		})
	}
}

func TestGlassTextInputContextMenu(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 760)
	tt.SetDark(true)
	settle(tt)

	// Open command palette and type text into its ui.TextInput.
	a.openPalette()
	a.palette.query = "ArcMD glass menu"
	settle(tt)

	inR, ok := tt.Find("命令栏")
	if !ok {
		t.Fatalf("missing 命令栏 text input; texts=%q", tt.Texts())
	}
	tt.RightClickAt(inR.X+24, inR.Y+inR.H/2)
	settle(tt)

	selectAllR, ok := tt.Find("全选")
	if !ok {
		selectAllR, ok = tt.Find("Select All")
	}
	if !ok {
		t.Fatalf("expected glass edit menu on palette TextInput; texts=%q", tt.Texts())
	}

	// Verify dark theme edit menu is NOT opaque bright white (old default Look).
	img := tt.Image()
	c := img.RGBAAt(int(selectAllR.X+selectAllR.W-6), int(selectAllR.Y+selectAllR.H/2))
	if c.R > 200 && c.G > 200 && c.B > 200 {
		t.Fatalf("dark mode TextInput menu appears opaque white (%+v); expected dark Liquid Glass", c)
	}

	// Clicking 全选 closes the menu cleanly.
	tt.ClickAt(selectAllR.X+selectAllR.W/2, selectAllR.Y+selectAllR.H/2)
	settle(tt)
}

func TestGlassTextInputInlineRenameRightClickStaysOpen(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(1200, 760)
			if dark {
				tt.SetDark(true)
			}
			settle(tt)

			// Trigger inline rename on sidebar document "Ideas".
			if err := tt.RightClick("Ideas"); err != nil {
				t.Fatalf("right-click Ideas: %v", err)
			}
			settle(tt)
			renR, ok := tt.Find("重命名…")
			if !ok {
				t.Fatalf("missing 重命名…; texts=%q", tt.Texts())
			}
			tt.ClickAt(renR.X+renR.W/2, renR.Y+renR.H/2)
			settle(tt)
			if a.renaming == "" {
				t.Fatal("expected inline rename to be active")
			}

			inR, ok := tt.Find("名称")
			if !ok {
				t.Fatalf("missing inline rename input; texts=%q", tt.Texts())
			}

			// Right-click inside the rename input: rename must stay open and show the glass edit menu.
			tt.RightClickAt(inR.X+24, inR.Y+inR.H/2)
			settle(tt)
			if a.renaming == "" {
				t.Fatalf("right-clicking inline rename input closed renaming prematurely")
			}
			selectAllR, ok := tt.Find("全选")
			if !ok {
				selectAllR, ok = tt.Find("Select All")
			}
			if !ok {
				t.Fatalf("expected glass edit menu on inline rename input; texts=%q", tt.Texts())
			}

			// Clicking "全选" closes the edit menu and returns focus to the rename input (still open!).
			tt.ClickAt(selectAllR.X+selectAllR.W/2, selectAllR.Y+selectAllR.H/2)
			settle(tt)
			if a.renaming == "" {
				t.Fatal("clicking 全选 inside rename edit menu closed inline rename")
			}
			if !tt.Focused("名称") {
				t.Fatal("rename input did not regain focus after clicking 全选")
			}

			// Re-open edit menu and press Escape once: must close ONLY the menu, keeping rename open.
			inR, ok = tt.Find("名称")
			if !ok {
				t.Fatal("rename input disappeared after 全选")
			}
			tt.RightClickAt(inR.X+24, inR.Y+inR.H/2)
			settle(tt)
			if !tt.HasText("全选") && !tt.HasText("Select All") {
				t.Fatalf("edit menu did not re-open; texts=%q", tt.Texts())
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if a.renaming == "" {
				t.Fatal("first Escape closed inline rename instead of only closing the edit menu")
			}
			if tt.HasText("全选") || tt.HasText("Select All") {
				t.Fatal("Escape did not close the edit menu")
			}

			// Clicking outside the rename box commits and ends renaming as usual.
			tt.ClickAt(700, 320)
			settle(tt)
			if a.renaming != "" {
				t.Fatalf("clicking outside did not end inline rename (renaming=%q)", a.renaming)
			}
		})
	}
}

func TestPlatformRevealLabelAndEnglishTitleCase(t *testing.T) {
	i18n.SetLanguage("zh-Hans")
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })

	gotZH := i18n.RevealInFileManager()
	gotDocZH := i18n.RevealDocumentInFileManager()
	switch runtime.GOOS {
	case "darwin":
		if gotZH != "在访达中显示" || gotDocZH != "在访达中显示文档" {
			t.Fatalf("darwin ZH reveal labels = %q, %q", gotZH, gotDocZH)
		}
	case "windows":
		if gotZH != "在资源管理器中显示" || gotDocZH != "在资源管理器中显示文档" {
			t.Fatalf("windows ZH reveal labels = %q, %q", gotZH, gotDocZH)
		}
	default:
		if gotZH != "在文件管理器中显示" || gotDocZH != "在文件管理器中显示文档" {
			t.Fatalf("linux ZH reveal labels = %q, %q", gotZH, gotDocZH)
		}
	}

	i18n.SetLanguage("en")
	gotEN := i18n.RevealInFileManager()
	if runtime.GOOS == "windows" && gotEN != "Show in Explorer" {
		t.Fatalf("windows EN reveal label = %q; want Show in Explorer", gotEN)
	}
	for zh, wantEN := range map[string]string{
		"导入数据":        "Import Data",
		"思维导图":        "Mind Map",
		"页面宽度":        "Page Width",
		"升序排序":        "Sort Ascending",
		"删除属性":        "Delete Property",
		"更改颜色":        "Change Color",
		"折叠此列":        "Collapse Column",
		"重置缩放 (100%)": "Reset Zoom (100%)",
	} {
		if got := i18n.T(zh); got != wantEN {
			t.Errorf("i18n.T(%q) in EN = %q; want %q", zh, got, wantEN)
		}
	}
}
