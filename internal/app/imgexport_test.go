package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func finishTestLongImage(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	for i := 0; i < 600 && a.imgExport != nil; i++ {
		tt.Advance(2 * time.Millisecond)
		tt.Frame()
	}
	if a.imgExport != nil {
		t.Fatal("long image export did not finish")
	}
}

func openMoreExportSubmenu(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click 更多: %v", err)
	}
	settle(tt)
	exportR, ok := tt.Find("导出")
	if !ok {
		t.Fatalf("missing 导出 in 更多 menu; texts=%q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: exportR.X + exportR.W/2, Y: exportR.Y + exportR.H/2})
	settle(tt)
}

func TestLongImageExportMenuAndOptions(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1240, 800)
	settle(tt)

	// 1. Open «更多» -> «导出» -> «导出长图片…» and verify all Markdown export items.
	openMoreExportSubmenu(t, tt)
	for _, want := range []string{
		"导出 PDF",
		"导出 Word (.docx)",
		"导出长图片…",
		"复制为长图片",
		"导出 HTML 网页",
		"导出 Markdown 文件",
		"导出 MDZip (.mdz)",
	} {
		if !tt.HasText(want) {
			t.Fatalf("Markdown 导出 submenu missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("导出长图片…"); err != nil {
		t.Fatalf("click 导出长图片…: %v", err)
	}
	settle(tt)

	for _, want := range []string{
		"导出长图片",
		"纸面外观", "跟随当前", "浅色", "深色",
		"图片格式", "PNG", "JPEG",
		"页面宽度", "紧凑", "标准", "宽幅",
		"清晰度", "高清 2×", "标准 1×",
		"复制到剪贴板", "取消", "导出图片",
	} {
		if !tt.HasText(want) {
			t.Fatalf("导出长图片 modal missing %q; texts=%q", want, tt.Texts())
		}
	}

	// Default export: Match Current (Light), PNG, Standard 820 DIP, Retina 2x -> 1640px wide.
	var revealed string
	a.revealFile = func(p string) { revealed = p }
	if err := tt.Click("导出图片"); err != nil {
		t.Fatalf("click 导出图片: %v", err)
	}
	finishTestLongImage(t, a, tt)

	pngPath := filepath.Join(root(a), "Welcome.png")
	rawPNG, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatalf("missing exported Welcome.png: %v", err)
	}
	img1, err := png.Decode(bytes.NewReader(rawPNG))
	if err != nil {
		t.Fatalf("decode Welcome.png: %v", err)
	}
	if gotW := img1.Bounds().Dx(); gotW != 820*2 {
		t.Fatalf("default 2x Standard PNG width = %d; want %d", gotW, 820*2)
	}
	r1, g1, b1, _ := img1.At(8, 8).RGBA()
	if r1>>8 < 240 || g1>>8 < 240 || b1>>8 < 240 {
		t.Fatalf("expected light paper corner pixel on Welcome.png, got RGB(%d,%d,%d)", r1>>8, g1>>8, b1>>8)
	}
	if revealed != pngPath {
		t.Fatalf("revealFile = %q; want %q", revealed, pngPath)
	}

	// 2. Open via Command Palette -> Dark + JPEG + Compact 480 + Standard 1x -> Welcome.jpg (480px wide, dark paper).
	a.openPalette()
	a.palette.query = "导出长图片"
	a.modelChanged()
	settle(tt)
	if err := tt.Click("导出长图片…"); err != nil {
		t.Fatalf("palette click 导出长图片…: %v", err)
	}
	settle(tt)
	for _, opt := range []string{"深色", "JPEG", "紧凑", "标准 1×"} {
		if err := tt.Click(opt); err != nil {
			t.Fatalf("select option %q: %v", opt, err)
		}
		tt.Frame()
	}
	if err := tt.Click("导出图片"); err != nil {
		t.Fatalf("click 导出图片 (JPEG): %v", err)
	}
	finishTestLongImage(t, a, tt)

	jpgPath := filepath.Join(root(a), "Welcome.jpg")
	rawJPG, err := os.ReadFile(jpgPath)
	if err != nil {
		t.Fatalf("missing exported Welcome.jpg: %v", err)
	}
	img2, err := jpeg.Decode(bytes.NewReader(rawJPG))
	if err != nil {
		t.Fatalf("decode Welcome.jpg: %v", err)
	}
	if gotW := img2.Bounds().Dx(); gotW != 480 {
		t.Fatalf("1x Compact JPEG width = %d; want 480", gotW)
	}
	r2, g2, b2, _ := img2.At(8, 8).RGBA()
	if r2>>8 > 55 || g2>>8 > 55 || b2>>8 > 60 {
		t.Fatalf("expected dark paper corner pixel on Welcome.jpg, got RGB(%d,%d,%d)", r2>>8, g2>>8, b2>>8)
	}

	// 3. Dark system mode + Match Current vs Light override, and numbered non-overwriting output (Welcome 2.png, Wide 1080 * 2x = 2160px).
	tt.SetDark(true)
	settle(tt)
	a.openLongImageExport()
	settle(tt)
	if err := tt.Click("宽幅"); err != nil {
		t.Fatalf("select 宽幅: %v", err)
	}
	tt.Frame()
	if err := tt.Click("导出图片"); err != nil {
		t.Fatalf("click 导出图片 (numbered): %v", err)
	}
	finishTestLongImage(t, a, tt)

	png2Path := filepath.Join(root(a), "Welcome 2.png")
	rawPNG2, err := os.ReadFile(png2Path)
	if err != nil {
		t.Fatalf("missing numbered Welcome 2.png: %v", err)
	}
	img3, err := png.Decode(bytes.NewReader(rawPNG2))
	if err != nil {
		t.Fatalf("decode Welcome 2.png: %v", err)
	}
	if gotW := img3.Bounds().Dx(); gotW != 1080*2 {
		t.Fatalf("2x Wide PNG width = %d; want %d", gotW, 1080*2)
	}
	r3, g3, b3, _ := img3.At(8, 8).RGBA()
	if r3>>8 > 55 || g3>>8 > 55 || b3>>8 > 60 {
		t.Fatalf("expected Match Current in dark mode to render dark paper, got RGB(%d,%d,%d)", r3>>8, g3>>8, b3>>8)
	}
}

func TestLongImageExportMultiPartAndCancel(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1240, 800)

	var sb strings.Builder
	sb.WriteString("# 超长多段文档\n\n")
	for i := 1; i <= 45; i++ {
		sb.WriteString("第 ")
		sb.WriteString(strings.Repeat("段落内容用于分页与条带渲染校验 ", 4))
		sb.WriteString("\n\n")
	}
	if err := writeNative(root(a), "TallDoc.arcmd", sb.String()); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("TallDoc.arcmd")
	settle(tt)

	a.longImageMaxPartPx = 1400
	a.longImageBandHeight = 220

	// 1. Mid-export cancellation cleans up all partial files.
	a.openLongImageExport()
	settle(tt)
	if err := tt.Click("导出图片"); err != nil {
		t.Fatal(err)
	}
	// Advance a few ticks so PlanLongImage and at least 1 part/band execute.
	SawProgress := false
	SawPartIndicator := false
	for range 4 {
		tt.Advance(2 * time.Millisecond)
		tt.Frame()
		if tt.HasText("正在导出长图片") && tt.HasText("已完成") {
			SawProgress = true
		}
		if tt.HasText("张图片") {
			SawPartIndicator = true
		}
	}
	if !SawProgress || !SawPartIndicator {
		t.Fatalf("missing striped progress UI (progress=%v partIndicator=%v); texts=%q", SawProgress, SawPartIndicator, tt.Texts())
	}
	if err := tt.Click("取消导出"); err != nil {
		t.Fatalf("click 取消导出: %v", err)
	}
	tt.Frame()
	if a.imgExport != nil {
		t.Fatal("imgExport job remained after cancellation")
	}
	entries, _ := os.ReadDir(root(a))
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), "TallDoc") && strings.HasSuffix(ent.Name(), ".png") {
			t.Fatalf("cancelled long image export left partial file %q", ent.Name())
		}
	}

	// 2. Complete multi-part export produces TallDoc - 1.png, TallDoc - 2.png, ...
	a.openLongImageExport()
	settle(tt)
	if err := tt.Click("导出图片"); err != nil {
		t.Fatal(err)
	}
	finishTestLongImage(t, a, tt)

	for _, partName := range []string{"TallDoc - 1.png", "TallDoc - 2.png"} {
		full := filepath.Join(root(a), partName)
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing multi-part output %q: %v", partName, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode %q: %v", partName, err)
		}
		if img.Bounds().Dy() > 1400 || img.Bounds().Dy() < 100 {
			t.Fatalf("%q height = %d px; want in [100, 1400]", partName, img.Bounds().Dy())
		}
	}
}

func TestLongImageClipboardCopy(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1240, 800)
	settle(tt)

	// 1. Direct «复制为长图片» from «更多» -> «导出» menu.
	openMoreExportSubmenu(t, tt)
	if err := tt.Click("复制为长图片"); err != nil {
		t.Fatalf("click 复制为长图片: %v", err)
	}
	settle(tt)
	if !tt.HasText("已复制长图片") {
		t.Fatalf("missing toast 已复制长图片; texts=%q", tt.Texts())
	}
	clipBytes, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil || len(clipBytes) == 0 {
		t.Fatalf("clipboard missing PNG data: %v", err)
	}
	clipImg, err := png.Decode(bytes.NewReader(clipBytes))
	if err != nil || clipImg.Bounds().Dx() != 820*2 {
		t.Fatalf("direct clipboard PNG invalid: err=%v bounds=%v", err, clipImg.Bounds())
	}

	// 2. Modal «复制到剪贴板» button respects selected Dark + Compact 480 + Standard 1x options.
	a.openLongImageExport()
	settle(tt)
	for _, opt := range []string{"深色", "紧凑", "标准 1×"} {
		if err := tt.Click(opt); err != nil {
			t.Fatalf("click %q: %v", opt, err)
		}
		tt.Frame()
	}
	if err := tt.Click("复制到剪贴板"); err != nil {
		t.Fatalf("click 复制到剪贴板: %v", err)
	}
	settle(tt)
	clipBytes2, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil {
		t.Fatalf("modal clipboard missing PNG: %v", err)
	}
	clipImg2, err := png.Decode(bytes.NewReader(clipBytes2))
	if err != nil || clipImg2.Bounds().Dx() != 480 {
		t.Fatalf("modal clipboard PNG width = %v (err=%v); want 480", clipImg2.Bounds(), err)
	}
	r, g, b, _ := clipImg2.At(6, 6).RGBA()
	if r>>8 > 55 || g>>8 > 55 || b>>8 > 60 {
		t.Fatalf("expected dark clipboard PNG pixel, got RGB(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestWhiteboardPNGExportAndClipboard(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1240, 800)
	settle(tt)

	a.newWhiteboard("")
	settle(tt)
	if a.doc == nil || !a.doc.isWhiteboard() {
		t.Fatal("expected whiteboard document to be open")
	}

	scene := whiteboard.NewScene()
	scene.Elements = append(scene.Elements,
		&whiteboard.Element{
			ID:          "rect-1",
			Kind:        whiteboard.KindRectangle,
			X:           40,
			Y:           40,
			W:           220,
			H:           110,
			StrokeColor: "blue",
			FillColor:   "blue",
			FillStyle:   whiteboard.FillSolid,
			StrokeWidth: 2,
			Roughness:   1,
			Opacity:     100,
			Seed:        42,
		},
		&whiteboard.Element{
			ID:          "txt-1",
			Kind:        whiteboard.KindText,
			X:           80,
			Y:           82,
			W:           140,
			H:           32,
			Text:        "ArcMD Board",
			StrokeColor: "ink",
			FontSize:    20,
			Opacity:     100,
			Seed:        7,
		},
	)
	a.doc.board.ReplaceScene(scene, true)
	_ = a.doc.save()
	settle(tt)

	// 1. Verify Whiteboard «导出» submenu items and trigger «导出 PNG 图片».
	openMoreExportSubmenu(t, tt)
	for _, want := range []string{"导出 PNG 图片", "复制为 PNG 图片", "导出 SVG 文件", "导出 PDF"} {
		if !tt.HasText(want) {
			t.Fatalf("Whiteboard 导出 submenu missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("导出 Word (.docx)") || tt.HasText("导出长图片…") {
		t.Fatalf("Whiteboard 导出 submenu should not list Markdown-only exports; texts=%q", tt.Texts())
	}

	boardTitle := a.doc.title()
	if err := tt.Click("导出 PNG 图片"); err != nil {
		t.Fatalf("click 导出 PNG 图片: %v", err)
	}
	settle(tt)

	pngPath := filepath.Join(root(a), boardTitle+".png")
	rawPNG, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatalf("missing exported whiteboard PNG %q: %v", pngPath, err)
	}
	wbImg, err := png.Decode(bytes.NewReader(rawPNG))
	if err != nil || wbImg.Bounds().Dx() < 200 || wbImg.Bounds().Dy() < 100 {
		t.Fatalf("invalid whiteboard PNG: err=%v bounds=%v", err, wbImg.Bounds())
	}
	// Verify non-uniform drawn pixels exist on light canvas.
	nonWhite := 0
	wbBounds := wbImg.Bounds()
	for y := wbBounds.Min.Y; y < wbBounds.Max.Y; y += 2 {
		for x := wbBounds.Min.X; x < wbBounds.Max.X; x += 2 {
			r, g, b, _ := wbImg.At(x, y).RGBA()
			if r>>8 < 245 || g>>8 < 245 || b>>8 < 245 {
				nonWhite++
			}
		}
	}
	if nonWhite < 50 {
		t.Fatalf("expected drawn shapes in whiteboard PNG, found only %d non-white sampled pixels", nonWhite)
	}

	// Second export creates numbered copy without overwriting.
	a.exportWhiteboardPNG(a.doc)
	if _, err := os.Stat(filepath.Join(root(a), boardTitle+" 2.png")); err != nil {
		t.Fatalf("expected numbered whiteboard PNG copy: %v", err)
	}

	// 2. Command Palette «复制为 PNG 图片».
	a.openPalette()
	a.palette.query = "复制为 PNG 图片"
	a.modelChanged()
	settle(tt)
	if err := tt.Click("复制为 PNG 图片"); err != nil {
		t.Fatalf("palette click 复制为 PNG 图片: %v", err)
	}
	settle(tt)
	if !tt.HasText("已复制白板图片") {
		t.Fatalf("missing toast 已复制白板图片; texts=%q", tt.Texts())
	}
	clipBytes, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil {
		t.Fatalf("missing whiteboard PNG on clipboard: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(clipBytes)); err != nil {
		t.Fatalf("invalid whiteboard clipboard PNG: %v", err)
	}
}

func TestImageExportEnglishTranslations(t *testing.T) {
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })

	for zh, wantEN := range map[string]string{
		"导出 Word (.docx)": "Export Word (.docx)",
		"导出长图片…":          "Export Long Image…",
		"复制为长图片":          "Copy as Long Image",
		"导出 PNG 图片":       "Export PNG Image",
		"复制为 PNG 图片":      "Copy as PNG Image",
		"导出长图片":           "Export Long Image",
		"纸面外观":            "Appearance",
		"跟随当前":            "Match Current",
		"图片格式":            "Format",
		"宽幅":              "Wide",
		"清晰度":             "Resolution",
		"高清 2×":           "Retina 2×",
		"标准 1×":           "Standard 1×",
		"复制到剪贴板":          "Copy to Clipboard",
		"导出图片":            "Export Image",
		"正在导出长图片":         "Exporting Long Image",
		"正在导出 Word 文档":    "Exporting Word Document",
	} {
		if got := i18n.T(zh); got != wantEN {
			t.Errorf("i18n.T(%q) = %q; want %q", zh, got, wantEN)
		}
	}
}

func TestExportUISnapshots(t *testing.T) {
	dir := os.Getenv("ARCMD_EXPORT_SHOTS")
	if dir == "" {
		dir = os.Getenv("ARCMD_SNAPSHOT")
	}
	if dir == "" {
		t.Skip("set ARCMD_EXPORT_SHOTS or ARCMD_SNAPSHOT to render export UI screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	sampleDoc := func() *model.Document {
		doc := editor.ImportMarkdown(`# 产品设计与工程周报

围绕原生排版引擎整理本周发布节奏，支持一键导出 **Word (.docx)** 与 **高清长图片**，让桌面端笔记在团队评审与长图分享间无缝切换。

> [!TIP]
> 长图片支持浅色与深色纸面、紧凑 / 标准 / 宽幅排版，超长文档自动在段落行间安全切分。

## 核心交付概览

| 模块 | 格式 | 状态 |
| --- | --- | --- |
| 长图引擎 | PNG / JPEG (2×) | 已完成 |
| 文档导出 | Office Open XML (.docx) | 已完成 |
| 白板导出 | 矢量 PDF / SVG / PNG | 已完成 |

` + "```go\nfunc ExportDocument(doc *document.Document) error {\n    return nil\n}\n```\n")
		doc.Cover = "gradient:sea"
		doc.Icon = "📘"
		return doc
	}

	// Create a tiny sample image so the space has realistic content.
	makeSampleWorkspace := func(t *testing.T, dark bool) (*App, *ui.Tester) {
		a, tt := newTestApp(t)
		tt.Resize(1240, 800)
		if dark {
			tt.SetDark(true)
		}
		img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 51, G: 109, B: 244, A: 255})
			}
		}
		var pngBuf bytes.Buffer
		_ = png.Encode(&pngBuf, img)
		_ = os.MkdirAll(filepath.Join(root(a), "assets"), 0o755)
		_ = os.WriteFile(filepath.Join(root(a), "assets", "badge.png"), pngBuf.Bytes(), 0o644)

		encoded, err := sampleDoc().Encode()
		if err != nil {
			t.Fatal(err)
		}
		if err := vault.Write(root(a), "产品设计与工程周报.arcmd", encoded); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open("产品设计与工程周报.arcmd")
		for range 4 {
			tt.Frame()
		}
		return a, tt
	}

	for _, dark := range []bool{false, true} {
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		t.Run("menu-"+suffix, func(t *testing.T) {
			_, tt := makeSampleWorkspace(t, dark)
			openMoreExportSubmenu(t, tt)
			// Hover «导出长图片…» so the Liquid Glass accent pill highlights the new entry cleanly.
			if r, ok := tt.Find("导出长图片…"); ok {
				tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				tt.Advance(140 * time.Millisecond)
				tt.Frame()
			}
			savePNG(t, filepath.Join(dir, "export-menu-"+suffix+".png"), tt)
		})

		t.Run("modal-"+suffix, func(t *testing.T) {
			a, tt := makeSampleWorkspace(t, dark)
			a.openLongImageExport()
			settle(tt)
			savePNG(t, filepath.Join(dir, "long-image-modal-"+suffix+".png"), tt)
		})
	}
}
