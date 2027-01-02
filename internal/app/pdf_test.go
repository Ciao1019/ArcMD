package app

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func buildRichSamplePDF(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "ArcMD 系统架构蓝皮书")
	w.ReservePages(3)

	// Page 1: Architecture Cover & Executive Summary (A4 Portrait)
	vp1 := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
	vp1.FillRect(0, 0, pdf.A4Width, pdf.A4Height, 0, [4]uint8{255, 255, 255, 255})
	vp1.FillRect(36, 36, pdf.A4Width-72, 92, 10, [4]uint8{32, 68, 168, 255})
	vp1.DrawText("ARCMD TECHNICAL BLUEPRINT · 2026", 58, 68, 0, 10, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{195, 214, 255, 255})
	vp1.DrawText("第一章 统一渲染与虚拟滚动架构", 58, 102, 0, 20, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{255, 255, 255, 255})

	vp1.DrawText("1.1 设计目标与核心原则", 48, 170, 0, 14, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{24, 28, 36, 255})
	vp1.DrawText("纯 Go 零 CGO 原生客户端，兼顾独立 PDF 深度阅读与 Markdown 内联翻页。", 48, 198, 0, 11.5, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{62, 68, 80, 255})
	vp1.DrawText("默认卡片态零滚动陷阱（Zero Scroll-Trap），支持一键分屏与全屏沉浸阅读。", 48, 220, 0, 11.5, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{62, 68, 80, 255})

	// Diagram cards on Page 1
	cards := []struct {
		x     float64
		title string
		sub   string
		fill  [4]uint8
		bd    [4]uint8
	}{
		{48, "PDFKit / Poppler / WinRT", "原生矢量栅格化 · 零 CGO", [4]uint8{239, 246, 255, 255}, [4]uint8{59, 130, 246, 255}},
		{218, "多级 LRU 位图池", "渐进式缩放 · 自动释放内存", [4]uint8{240, 253, 244, 255}, [4]uint8{34, 197, 94, 255}},
		{388, "双向分屏与 AI 引用", "页码锚点同步 · 精准跳转", [4]uint8{255, 247, 237, 255}, [4]uint8{249, 115, 22, 255}},
	}
	for _, c := range cards {
		vp1.FillRect(c.x, 258, 158, 86, 8, c.fill)
		vp1.StrokeRect(c.x, 258, 158, 86, 8, 1.2, c.bd, false)
		vp1.DrawText(c.title, c.x+12, 286, 0, 10.5, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{24, 28, 36, 255})
		vp1.DrawText(c.sub, c.x+12, 312, 0, 9.5, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{75, 85, 99, 255})
	}

	vp1.DrawText("1.2 关键性能指标（P99 帧耗时）", 48, 388, 0, 14, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{24, 28, 36, 255})
	vp1.FillRect(48, 408, pdf.A4Width-96, 112, 8, [4]uint8{248, 250, 252, 255})
	vp1.StrokeRect(48, 408, pdf.A4Width-96, 112, 8, 1, [4]uint8{226, 232, 240, 255}, false)
	vp1.DrawText("• 500 页技术手册打开耗时 < 6 ms（按需虚拟化布局，零全量解码）", 64, 436, 0, 11, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{45, 55, 72, 255})
	vp1.DrawText("• 连续滚动稳定 120 fps，仅渲染视口及前后一屏预取缓冲页", 64, 464, 0, 11, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{45, 55, 72, 255})
	vp1.DrawText("• 侧边栏悬停预览与全文检索自动提取文本及章节书签", 64, 492, 0, 11, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{45, 55, 72, 255})
	if err := w.FinishVectorPage(vp1); err != nil {
		t.Fatalf("FinishVectorPage 1: %v", err)
	}

	// Page 2: Wide Slide Deck Page (16:9 Presentation Slide, 720x405)
	vp2 := w.NewVectorPage(720, 405)
	vp2.FillRect(0, 0, 720, 405, 0, [4]uint8{252, 253, 255, 255})
	vp2.FillRect(0, 0, 720, 68, 0, [4]uint8{18, 118, 110, 255})
	vp2.DrawText("第二章 多级缓存与分屏阅读体验 · Slide 02", 36, 42, 0, 18, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{255, 255, 255, 255})
	vp2.DrawText("左侧编写结构化笔记，右侧同步对照 PDF 指定页码（#page=2）", 36, 108, 0, 13, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{30, 41, 59, 255})

	bars := []struct {
		label string
		pct   float64
		col   [4]uint8
	}{
		{"冷启动首屏渲染 (4.2 ms)", 0.88, [4]uint8{16, 185, 129, 255}},
		{"高倍率无闪烁重采样 (6.8 ms)", 0.74, [4]uint8{59, 130, 246, 255}},
		{"全文检索高亮定位 (2.1 ms)", 0.94, [4]uint8{139, 92, 246, 255}},
	}
	for i, bar := range bars {
		y := 148.0 + float64(i)*68.0
		vp2.DrawText(bar.label, 36, y, 0, 11.5, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{51, 65, 85, 255})
		vp2.FillRect(36, y+10, 640, 22, 6, [4]uint8{226, 232, 240, 255})
		vp2.FillRect(36, y+10, 640*bar.pct, 22, 6, bar.col)
	}
	if err := w.FinishVectorPage(vp2); err != nil {
		t.Fatalf("FinishVectorPage 2: %v", err)
	}

	// Page 3: Disaster Recovery & Deployment (A4 Portrait)
	vp3 := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
	vp3.FillRect(0, 0, pdf.A4Width, pdf.A4Height, 0, [4]uint8{255, 255, 255, 255})
	vp3.FillRect(36, 36, pdf.A4Width-72, 74, 10, [4]uint8{180, 83, 9, 255})
	vp3.DrawText("第三章 灰度容灾与跨平台校验", 56, 80, 0, 18, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{255, 255, 255, 255})
	vp3.DrawText("关键结论：灰度容灾演练通过率 100%，回滚窗口控制在 15 秒以内。", 48, 152, 0, 12, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{30, 41, 59, 255})
	if err := w.FinishVectorPage(vp3); err != nil {
		t.Fatalf("FinishVectorPage 3: %v", err)
	}

	w.SetOutlines([]pdf.OutlineItem{
		{Title: "第一章 统一渲染与虚拟滚动", Page: 0, Y: 48, Level: 1},
		{Title: "1.1 设计目标与原则", Page: 0, Y: 160, Level: 2},
		{Title: "1.2 关键性能指标", Page: 0, Y: 380, Level: 2},
		{Title: "第二章 多级缓存与分屏阅读", Page: 1, Y: 36, Level: 1},
		{Title: "第三章 灰度容灾与跨平台校验", Page: 2, Y: 48, Level: 1},
	})
	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}
	return buf.Bytes()
}

// buildBlankPDF has nothing on its pages, for pictures that are compared
// pixel by pixel. The system's renderer draws the same text a few pixels
// differently from one time to the next.
func buildBlankPDF(t testing.TB, pages int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Blank")
	w.ReservePages(pages)
	for range pages {
		if err := w.FinishVectorPage(w.NewVectorPage(720, 405)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestStandalonePDFOpenSearchAndQA(t *testing.T) {
	a, tt := newTestApp(t)
	pdfBytes := buildRichSamplePDF(t)
	pdfDiskPath := filepath.Join(root(a), "系统架构蓝皮书.pdf")
	if err := os.WriteFile(pdfDiskPath, pdfBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.refreshSearch()
	tt.Frame()

	// Sidebar shows the standalone PDF document without extension; clicking opens PDFView.
	if err := tt.Click("系统架构蓝皮书"); err != nil {
		t.Fatalf("Click PDF in sidebar: %v", err)
	}
	tt.Frame()
	if a.doc == nil || !a.doc.isPDF() || a.doc.rel != "系统架构蓝皮书.pdf" {
		t.Fatalf("expected standalone PDF open, got %+v", a.doc)
	}
	if tt.HasText("共 3 页") || !tt.HasText("1 / 3") {
		t.Fatalf("expected PDF floating island indicator '1 / 3' without duplicate toolbar '共 3 页', got %v", tt.Texts())
	}

	// Read-only guarantee: advancing past autosave never marks dirty or writes history.
	tt.Advance(2 * autosaveDelay)
	tt.Frame()
	if a.doc.dirty() {
		t.Fatal("standalone PDF should never become dirty")
	}
	if _, err := os.Stat(filepath.Join(root(a), ".arcmd", "history")); err == nil {
		t.Fatal("opening a read-only PDF should not create .arcmd/history")
	}

	// Toggle outline/thumbnail sidebar with ⇧⌘O.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	tt.Frame()
	if !a.doc.pdf.SidebarOpen || !tt.HasText("第二章 多级缓存与分屏阅读") {
		t.Fatalf("expected ⇧⌘O to open PDF outline sidebar, open=%v", a.doc.pdf.SidebarOpen)
	}

	// Full-text search indexes PDF text and openAtText jumps directly to the matching PDF page.
	a.open("Welcome.md")
	tt.Frame()
	spID := a.state.ActiveSpace().ID
	hits := a.textHits("灰度容灾")
	if len(hits) == 0 || hits[0].Path != "系统架构蓝皮书.pdf" {
		t.Fatalf("expected full-text search hit in 系统架构蓝皮书.pdf, got %+v", hits)
	}
	a.openAtText(spID, "系统架构蓝皮书.pdf", "灰度容灾")
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !a.doc.isPDF() || !a.doc.pdf.FindOpen || a.doc.pdf.CurrentPage != 2 {
		t.Fatalf("expected openAtText to open PDF at page 3 (idx 2) with FindOpen, got page=%d find=%v", a.doc.pdf.CurrentPage, a.doc.pdf.FindOpen)
	}

	// Space AI QA reads PDF pages with [第 N 页] markers and citation clicks jump to the cited page.
	qaFS := a.qaSpace(spID)
	page, err := qaFS.Page("系统架构蓝皮书.pdf")
	if err != nil || len(page.Lines) == 0 {
		t.Fatalf("qaSpace.Page failed for PDF: page=%+v err=%v", page, err)
	}
	p2Line := 0
	for i, ln := range page.Lines {
		if strings.Contains(ln, "## Page 2") {
			p2Line = i + 1
			break
		}
	}
	if p2Line == 0 {
		t.Fatalf("expected ## Page 2 heading in QA projection, got %v", page.Lines)
	}
	a.openCitation(spID, agent.Citation{Path: "系统架构蓝皮书.pdf", From: p2Line, To: p2Line})
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !a.doc.isPDF() || a.doc.pdf.CurrentPage != 1 {
		t.Fatalf("expected QA citation click to jump PDF to page 2 (idx 1), got %d", a.doc.pdf.CurrentPage)
	}
}

func TestDropPDFIntoMarkdownRelocateRenameAndSplit(t *testing.T) {
	a, tt := dropApp(t)
	pdfBytes := buildRichSamplePDF(t)
	extPDF := filepath.Join(t.TempDir(), "Quarterly Slides.pdf")
	if err := os.WriteFile(extPDF, pdfBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Drop external PDF from Finder onto "beta" paragraph: copies to assets/ and embeds in one undo step.
	dropAt(t, a, tt, "beta", extPDF)
	want := []string{"Drop", "alpha", "image:assets/Quarterly-Slides.pdf", "beta", "gamma"}
	if got := blockList(a); !slices.Equal(got, want) {
		t.Fatalf("blocks after PDF drop = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(root(a), "assets", "Quarterly-Slides.pdf")); err != nil {
		t.Fatalf("dropped PDF was not copied to assets/: %v", err)
	}

	// Single-step Undo & Redo.
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := blockList(a); slices.Contains(got, "image:assets/Quarterly-Slides.pdf") {
		t.Fatalf("Cmd+Z did not undo PDF drop: %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Frame()
	if got := blockList(a); !slices.Equal(got, want) {
		t.Fatalf("Shift+Cmd+Z did not redo PDF drop: %q", got)
	}

	// Pin #page=2 on a Markdown note, move the note into Journal/, and verify asset + #page=2 relocate cleanly.
	noteMD := "# 架构周会\n\n![季度汇报](assets/Quarterly-Slides.pdf#page=2)\n"
	if err := writeNative(root(a), "架构周会.md", noteMD); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("架构周会.md")
	tt.Frame()

	sp := a.state.ActiveSpace()
	movedTo, _, err := a.moveWithResources(sp, "架构周会.md", sp, "Journal")
	if err != nil {
		t.Fatalf("moveWithResources: %v", err)
	}
	a.refreshTree()
	a.open(movedTo)
	tt.Frame()
	movedRaw, err := vault.Read(root(a), movedTo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(movedRaw, "#page=2") {
		t.Fatalf("moving Markdown document lost #page=2 fragment: %q", movedRaw)
	}
	if _, err := os.Stat(filepath.Join(root(a), "Journal", "assets", "Quarterly-Slides.pdf")); err != nil {
		t.Fatalf("moving Markdown document did not relocate PDF asset into Journal/assets/: %v", err)
	}

	// Space-root standalone PDF: renaming it updates Markdown embeds while preserving #page=3.
	if err := os.WriteFile(filepath.Join(root(a), "蓝皮书.pdf"), pdfBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeNative(root(a), "阅读索引.md", "# 阅读索引\n\n详见 [[蓝皮书]]：\n\n![蓝皮书](蓝皮书.pdf#page=3)\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("阅读索引.md")
	tt.Frame()

	a.startRename("蓝皮书.pdf")
	a.newName = "系统蓝皮书"
	a.commitRename()
	saveSettle(tt)

	relinkedRaw, err := vault.Read(root(a), "阅读索引.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(relinkedRaw, "[[系统蓝皮书]]") || !strings.Contains(relinkedRaw, "系统蓝皮书.pdf#page=3") {
		t.Fatalf("renaming standalone PDF did not relink Markdown wiki & embed with #page=3: %q", relinkedRaw)
	}

	// Clicking "在分屏中阅读" on the inline PDF opens a side-by-side Split Pane jumped to page 3 (idx 2).
	a.open("阅读索引.md")
	tt.Frame()
	a.openPDFFrom(a.doc, "系统蓝皮书.pdf#page=3", true)
	settle(tt)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if a.split == nil || len(a.split.panes) != 2 {
		t.Fatalf("expected Split View with 2 panes, got %+v", a.split)
	}
	rightDoc := a.split.panes[1].doc
	if rightDoc == nil || !rightDoc.isPDF() || rightDoc.rel != "系统蓝皮书.pdf" || rightDoc.pdf.CurrentPage != 2 {
		t.Fatalf("expected right split pane on 系统蓝皮书.pdf page 3 (idx 2), got doc=%+v", rightDoc)
	}
}

func TestPDFTextPreviewOpenOriginal(t *testing.T) {
	a, tt := newTestApp(t)
	data := buildRichSamplePDF(t)
	full := filepath.Join(root(a), "原稿.pdf")
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var opened string
	a.openPath = func(path string) { opened = path }
	a.openImageExternal(a.doc, "原稿.pdf#page=2")
	if opened != full {
		t.Fatalf("嵌入链接打开了 %q", opened)
	}
	opened = ""
	a.refreshTree()
	a.open("原稿.pdf")
	doc, err := pdfdoc.OpenBytesPureGo(data)
	if err != nil {
		t.Fatal(err)
	}
	a.doc.pdf.Close()
	a.doc.pdf = editor.NewPDFViewer(doc, nil)
	defer a.doc.pdf.Close()
	a.modelChanged()
	settle(tt)
	if err := tt.Click("用默认应用打开"); err != nil || opened != full {
		t.Fatalf("打开原文件 %q，错误 %v，界面 %v", opened, err, tt.Texts())
	}
}

func hoverFallbackPDF(t *testing.T, a *App, tt *ui.Tester, data []byte) *editor.PDFViewer {
	t.Helper()
	const rel = "Manual.pdf"
	if err := os.WriteFile(filepath.Join(root(a), rel), data, 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	settle(tt)
	d := a.thumbOf(a.state.ActiveSpace(), rel)
	doc, err := pdfdoc.OpenBytesPureGo(data)
	if err != nil {
		t.Fatal(err)
	}
	d.pdf.Close()
	d.pdf = editor.NewPDFViewer(doc, nil)
	t.Cleanup(d.pdf.Close)
	r := rowRect(a, rel)
	tt.MoveTo(ui.Point{X: r.X + 40, Y: r.Y + r.H/2})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	settle(tt)
	if s := a.preview.shown; s == nil || s.rel != rel || a.thumbOf(s.space, rel) != d {
		t.Fatal("PDF hover preview not shown")
	}
	return d.pdf
}

func TestPDFHoverFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"text", buildRichSamplePDF(t), "ARCMD TECHNICAL BLUEPRINT"},
		{"empty", makeSamplePDFBytes(t), "本页无法预览，也没有可提取的文字。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Resize(1000, 620)
			v := hoverFallbackPDF(t, a, tt, tc.data)
			// Check the content passed to the painter even on hosts without CJK fonts.
			bmp, excerpt := pdfHoverPreview(v)
			if bmp != nil || !strings.Contains(excerpt, tc.want) {
				t.Fatalf("expected a text preview containing %q, got bitmap=%t, excerpt=%q", tc.want, bmp != nil, excerpt)
			}
			if os.Getenv("ARCMD_SNAPSHOT") != "" {
				savePNG(t, filepath.Join(snapshotDir(t, ""), "pdf-hover-"+tc.name+".png"), tt)
			}
		})
	}
}

func TestPDFViewerSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render PDF viewer snapshots")
	pdfBytes := buildRichSamplePDF(t)

	setupPDFSpace := func(t *testing.T, dark bool) (*App, *ui.Tester) {
		t.Helper()
		a, tt := newTestApp(t)
		tt.Resize(1440, 920)
		sp := a.state.ActiveSpace()
		if dark {
			tt.SetDark(true)
			sp.SetTheme(space.Theme{Colors: []string{"#3B5BDB"}, Appearance: space.AppearanceDark, Intensity: 0.52})
		} else {
			sp.SetTheme(space.Theme{Colors: []string{"#DCE8F8", "#E9E6F8"}, Appearance: space.AppearanceLight, Intensity: 0.45})
		}

		if err := os.WriteFile(filepath.Join(root(a), "系统架构蓝皮书.pdf"), pdfBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root(a), "assets"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root(a), "assets", "系统架构蓝皮书.pdf"), pdfBytes, 0o644); err != nil {
			t.Fatal(err)
		}

		noteMD := "# 架构评审纪要 Q4\n\n> [!IMPORTANT]\n> 完整技术细节请参阅 [[系统架构蓝皮书]]，以下内联嵌入了第 2 页关键性能对比，不会抢占正文滚动，也可一键分屏对照阅读。\n\n![系统架构蓝皮书](assets/系统架构蓝皮书.pdf#page=2)\n\n## 评审结论与后续动作\n\n- [x] 原生无 CGO 多平台 PDF 渲染链路验证通过\n- [x] 支持 `![title](doc.pdf#page=2)` 与 `![[doc.pdf#page=2]]` 双语法\n- [ ] 推进灰度发布与压测报告归档\n"
		if err := writeNative(root(a), "架构评审纪要.md", noteMD); err != nil {
			t.Fatal(err)
		}

		a.refreshTree()
		a.refreshSearch()
		return a, tt
	}

	for _, dark := range []bool{false, true} {
		name := "pdf-views-light"
		if dark {
			name = "pdf-views-dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := setupPDFSpace(t, dark)
			if dark {
				tt.Resize(864, 850)
			}
			writePage(t, a, "项目资料.md", `# 项目资料

[系统架构蓝皮书.pdf](assets/系统架构蓝皮书.pdf)

<a href="assets/系统架构蓝皮书.pdf#page=2" data-arcmd-link-view="card">性能基准与测试结果</a>

![系统架构蓝皮书](assets/系统架构蓝皮书.pdf#page=3)
`)
			a.open("项目资料.md")
			settle(tt)
			savePNG(t, filepath.Join(dir, name+".png"), tt)
		})
	}

	t.Run("standalone-light", func(t *testing.T) {
		a, tt := setupPDFSpace(t, false)
		a.open("系统架构蓝皮书.pdf")
		tt.Frame()
		a.doc.pdf.SidebarOpen = true
		a.doc.pdf.SidebarTab = 1 // Outline tab
		for range 4 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "pdf-standalone-light.png"), tt)
	})

	t.Run("standalone-dark-thumbs-search", func(t *testing.T) {
		a, tt := setupPDFSpace(t, true)
		a.open("系统架构蓝皮书.pdf")
		tt.Frame()
		a.doc.pdf.SidebarOpen = true
		a.doc.pdf.SidebarTab = 0 // Thumbnails tab
		a.doc.pdf.FindText("虚拟滚动")
		for range 4 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "pdf-standalone-dark-search.png"), tt)
	})

	t.Run("split-markdown-pdf", func(t *testing.T) {
		a, tt := setupPDFSpace(t, false)
		a.open("架构评审纪要.md")
		tt.Frame()
		a.openPDFFrom(a.doc, "系统架构蓝皮书.pdf#page=2", true)
		settle(tt)
		for range 4 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "pdf-split-markdown.png"), tt)
	})

	t.Run("inline-browsing-markdown", func(t *testing.T) {
		a, tt := setupPDFSpace(t, false)
		a.open("架构评审纪要.md")
		tt.Frame()
		for _, blk := range a.doc.ed.Doc.Blocks {
			if editor.IsPDFURL(blk.URL) {
				a.doc.ed.BrowsePDFBlock(blk.ID)
				break
			}
		}
		for range 4 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		savePNG(t, filepath.Join(dir, "pdf-inline-browsing.png"), tt)
	})
}

func TestCorruptedPDFInSpaceDoesNotCrashSearchOrOpen(t *testing.T) {
	a, tt := newTestApp(t)
	root := a.state.ActiveSpace().Root
	if err := os.WriteFile(filepath.Join(root, "broken.pdf"), []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty.pdf"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "good.md"), []byte("# 正常笔记\n用于回归验证搜索索引。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.refreshTree()
	a.refreshSearch()
	tt.Frame()

	// Opening the corrupted PDF renders the friendly error card instead of crashing.
	a.open("broken.pdf")
	tt.Frame()
	if a.doc == nil || !a.doc.isPDF() {
		t.Fatalf("expected broken.pdf to open in PDF viewer error state")
	}

	// Search index still finds valid documents alongside broken PDFs.
	hits := a.search.index.Search("回归验证", nil, 10)
	if len(hits) != 1 || hits[0].Path != "good.md" {
		t.Fatalf("expected search hit on good.md despite corrupted PDFs, got %+v", hits)
	}
}

func TestPDFCornerVerticalAlignment(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "sample.pdf"), buildRichSamplePDF(t), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("sample.pdf")
	settle(tt)

	if tt.HasText("共 3 页") {
		t.Fatalf("unexpected duplicate '共 3 页' in toolbar; texts=%q", tt.Texts())
	}
	badgeRect, ok := tt.Find("1 / 3")
	if !ok {
		t.Fatalf("missing PDF page badge in floating island; texts=%q", tt.Texts())
	}
	outlineBtn, ok := tt.AccessNamed("缩略图与目录")
	if !ok {
		t.Fatal("missing PDF outline island button")
	}
	findBtn, ok := tt.AccessNamed("在 PDF 中查找")
	if !ok {
		t.Fatal("missing PDF find island button")
	}
	addrBox, ok := tt.AccessNamed("文档路径")
	if !ok {
		t.Fatal("missing address bar")
	}
	if outlineBtn.Bounds.Y <= addrBox.Bounds.Y+addrBox.Bounds.H {
		t.Fatalf("PDF outline button (%+v) should live in floating island below toolbar (%+v)", outlineBtn.Bounds, addrBox.Bounds)
	}

	badgeMid := badgeRect.Y + badgeRect.H/2
	btnMid := outlineBtn.Bounds.Y + outlineBtn.Bounds.H/2
	findMid := findBtn.Bounds.Y + findBtn.Bounds.H/2
	if math.Abs(float64(badgeMid-btnMid)) > 2 {
		t.Fatalf("PDF page badge vertical midpoint %.2f differs from outline button %.2f (badge=%+v, btn=%+v)", badgeMid, btnMid, badgeRect, outlineBtn.Bounds)
	}
	if math.Abs(float64(badgeMid-findMid)) > 2 {
		t.Fatalf("PDF page badge vertical midpoint %.2f differs from find button %.2f (badge=%+v, find=%+v)", badgeMid, findMid, badgeRect, findBtn.Bounds)
	}
}

func TestPDFViewsFollowRename(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "手册.pdf"), buildRichSamplePDF(t), 0600); err != nil {
		t.Fatal(err)
	}
	writePage(t, a, "索引.md", `# 索引

[简介](手册.pdf#page=1)

<a href="手册.pdf#page=2" data-arcmd-link-view="card">说明</a>

![结论](手册.pdf#page=3)
`)
	renameTo(a, tt, "手册.pdf", "指南")
	inFile(t, a, "索引.md", "[简介](指南.pdf#page=1)", `<a href="指南.pdf#page=2" data-arcmd-link-view="card">说明</a>`, "![结论](指南.pdf#page=3)")
}

func TestPDFAttachmentDropAndPasteAcrossFolders(t *testing.T) {
	a, tt := dropApp(t)
	extPDF := filepath.Join(t.TempDir(), "Quarterly.pdf")
	if err := os.WriteFile(extPDF, buildRichSamplePDF(t), 0600); err != nil {
		t.Fatal(err)
	}
	dropAt(t, a, tt, "beta", extPDF)
	settle(tt)
	if err := tt.Click("卡片视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settle(tt)
	ed := a.doc.ed
	card := ed.Doc.Blocks[2]
	if !card.Runs[0].Style.Web.Display().Card {
		t.Fatal(a.doc.text())
	}
	surface, _ := tt.Find("文档")
	l, _ := ed.Engine.LeafByID(card.ID)
	r, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: l.Start, End: l.End})
	tt.MoveTo(ui.Point{X: surface.X + r.X + 40, Y: surface.Y + r.Y + 35})
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	writePage(t, a, "Journal/Review.md", "# Review\n\nNotes\n")
	a.open("Journal/Review.md")
	settle(tt)
	ed = a.doc.ed
	ed.SetSelection(ed.Len(), ed.Len())
	ed.Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	settle(tt)
	if err := tt.Click("文本视图"); err != nil {
		t.Fatal(err, tt.Texts(), a.doc.text())
	}
	settle(tt)
	if !strings.Contains(a.doc.text(), "[Quarterly.pdf](../assets/Quarterly.pdf)") {
		t.Fatal(a.doc.text())
	}
}

// A file manager is still the active window when a file dragged out of it is
// dropped on the page.
func TestPDFDropWhileAnotherWindowIsActive(t *testing.T) {
	a, tt := dropApp(t)
	file := filepath.Join(t.TempDir(), "Quarterly.pdf")
	if err := os.WriteFile(file, buildRichSamplePDF(t), 0600); err != nil {
		t.Fatal(err)
	}
	tt.SetWindowActive(false)
	dropAt(t, a, tt, "beta", file)
	settle(tt)
	if !tt.HasText("卡片视图") {
		t.Fatal("no view picker after the drop", tt.Texts())
	}
	tt.SetWindowActive(true)
	settle(tt)
	if err := tt.Click("卡片视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	settle(tt)
	if card := a.doc.ed.Doc.Blocks[2]; !card.Runs[0].Style.Web.Display().Card {
		t.Fatal(a.doc.text())
	}
}

func TestPDFAttachmentPasteAcrossSpaces(t *testing.T) {
	a, _ := newTestApp(t)
	from := a.state.ActiveSpace()
	dst := a.state.Add("Review", t.TempDir())
	d := a.openDoc(dst, "Notes.md", "# Notes\n", false)
	const raw = "assets/report.pdf#page=2"
	a.copiedPDF = copiedPDF{"copied", raw, from.ID, "Original.md"}
	if got := a.resolvePDFPaste(d, "different", raw); got != raw {
		t.Fatal(got)
	}
	if got := a.resolvePDFPaste(d, "copied", raw); got != "" {
		t.Fatal("missing source", got)
	}
	for _, sp := range []*space.Space{from, dst} {
		if err := vault.Write(sp.Root, "assets/report.pdf", sp.ID); err != nil {
			t.Fatal(err)
		}
	}
	url := a.resolvePDFPaste(d, "copied", raw)
	if url == raw || !strings.HasSuffix(url, ".pdf#page=2") {
		t.Fatal(url)
	}
	if got, err := vault.Read(dst.Root, strings.TrimSuffix(url, "#page=2")); err != nil || got != from.ID {
		t.Fatal(got, err)
	}
	if got, err := vault.Read(dst.Root, "assets/report.pdf"); err != nil || got != dst.ID {
		t.Fatal("overwrote destination", got, err)
	}
	if next := a.resolvePDFPaste(d, "copied", raw); next != url {
		t.Fatal("duplicate attachment", next)
	}
}

func TestPDFTextSelectionPasteAcrossFolders(t *testing.T) {
	a, tt := newTestApp(t)
	if err := vault.Write(root(a), "assets/Q.pdf", string(buildRichSamplePDF(t))); err != nil {
		t.Fatal(err)
	}
	writePage(t, a, "Index.md", "# Index\n\n[Q.pdf](assets/Q.pdf#page=2)\n")
	writePage(t, a, "Journal/Review.md", "# Review\n\nNotes\n")
	a.open("Index.md")
	settle(tt)
	ed := a.doc.ed
	leaf, _ := ed.Engine.LeafByID(ed.Doc.Blocks[1].ID)
	ed.Engine.SetBlockBackground(leaf.Block.ID, "green")
	ed.SetSelection(leaf.Start, leaf.End)
	ed.Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	a.open("Journal/Review.md")
	settle(tt)
	ed = a.doc.ed
	ed.SetSelection(ed.Len(), ed.Len())
	ed.Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	settle(tt)
	if tt.HasText("文本视图") {
		t.Fatal("a link amid text offered its views", a.doc.text())
	}
	// On a line of its own it offers them, and brings its background along.
	tt.Key(0, ui.KeyEnter)
	tt.Key(ui.Cmd, ui.KeyV)
	settle(tt)
	if err := tt.Click("文本视图"); err != nil {
		t.Fatal(err, a.doc.text())
	}
	settle(tt)
	if err := a.doc.save(); err != nil {
		t.Fatal(err)
	}
	inFile(t, a, "Journal/Review.md", "Notes[Q.pdf](../assets/Q.pdf#page=2)", `data-bg="green"><a href="../assets/Q.pdf#page=2">Q.pdf</a>`)
}

// Cutting leaves the clipboard with the only copy, so a PDF that is not on
// disk, as one still to be synced, must come back with its address as it was.
func TestPDFCutAndPasteAcrossFolders(t *testing.T) {
	for _, c := range []struct {
		name, pdf, want string
		stored          bool
	}{
		{"link", "[年度报告](assets/Q.pdf#page=2)", "Notes[年度报告](../assets/Q.pdf#page=2)", true},
		{"preview", "![年度报告](assets/Q.pdf#page=2)", "Notes\n\n![年度报告](../assets/Q.pdf#page=2)", true},
		{"missing link", "[年度报告](assets/Q.pdf#page=2)", "Notes[年度报告](assets/Q.pdf#page=2)", false},
		{"missing preview", "![年度报告](assets/Q.pdf#page=2)", "Notes\n\n![年度报告](assets/Q.pdf#page=2)", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			if c.stored {
				if err := vault.Write(root(a), "assets/Q.pdf", string(buildBlankPDF(t, 3))); err != nil {
					t.Fatal(err)
				}
			}
			writePage(t, a, "Index.md", "# Index\n\n"+c.pdf+"\n")
			writePage(t, a, "Journal/Review.md", "# Review\n\nNotes\n")
			a.open("Index.md")
			settle(tt)
			ed := a.doc.ed
			ed.Focus()
			ed.SelectBlocks(ed.Doc.Blocks[1].ID, ed.Doc.Blocks[1].ID)
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyX)
			settle(tt)
			if strings.Contains(a.doc.text(), "Q.pdf") {
				t.Fatal("not cut", a.doc.text())
			}
			a.open("Journal/Review.md")
			settle(tt)
			ed = a.doc.ed
			ed.SetSelection(ed.Len(), ed.Len())
			ed.Focus()
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyV)
			settle(tt)
			if told := tt.HasText("找不到 PDF「assets/Q.pdf」。"); told == c.stored {
				t.Error("told that the PDF is missing:", told)
			}
			if err := a.doc.save(); err != nil {
				t.Fatal(err)
			}
			inFile(t, a, "Journal/Review.md", c.want)
		})
	}
}

func TestPDFPreviewSavesAfterBlockBackground(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Notes.md", "# Notes\n\n"+`<a href="assets/Q.pdf#page=2" data-arcmd-link-view="card">Q.pdf</a>`+"\n")
	a.open("Notes.md")
	settle(tt)
	ed := a.doc.ed
	id := ed.Doc.Blocks[1].ID
	ed.Engine.SetBlockBackground(id, "green")
	settle(tt)
	leaf, _ := ed.Engine.LeafByID(id)
	if leaf.Block.Background != "green" {
		t.Fatal("missing test background")
	}
	surface, _ := tt.Find("文档")
	r, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: leaf.Start, End: leaf.End})
	tt.MoveTo(ui.Point{X: surface.X + r.X + 40, Y: surface.Y + r.Y + 35})
	settle(tt)
	for _, label := range []string{"切换 PDF 视图", "预览视图"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle(tt)
	}
	if err := ed.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := a.doc.save(); err != nil {
		t.Fatal(err)
	}
	inFile(t, a, "Notes.md", "![Q.pdf](assets/Q.pdf#page=2)")
	ed.Undo()
	if got := ed.Doc.Blocks[1]; got.ID != id || got.Background != "green" || !got.Runs[0].Style.Web.Display().Card {
		t.Fatal("undo did not restore card background")
	}
}
