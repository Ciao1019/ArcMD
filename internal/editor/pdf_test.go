package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func buildTestPDF(t testing.TB) (string, *pdfdoc.Document) {
	t.Helper()
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "ArcMD PDF Spec")

	pages := []struct {
		w, h  float64
		band  color.RGBA
		title string
		body  string
	}{
		{pdf.A4Width, pdf.A4Height, color.RGBA{38, 92, 224, 255}, "第一章 架构设计 Architecture", "统一虚拟滚动与双页阅读体验"},
		{800, 450, color.RGBA{34, 156, 98, 255}, "第二章 性能基准 Benchmark", "无阻塞异步位图缓存与多级分辨率"},
		{pdf.A4Width, pdf.A4Height, color.RGBA{222, 112, 36, 255}, "第三章 部署方案 Deployment", "支持 Markdown 内联翻页与分屏联动"},
	}

	for _, pg := range pages {
		vp := w.NewVectorPage(pg.w, pg.h)
		vp.FillRect(0, 0, pg.w, 36, 0, [4]uint8{pg.band.R, pg.band.G, pg.band.B, pg.band.A})
		vp.DrawText(pg.title, 56, 88, 260, 18, pdf.TextStyle{Family: pdf.FontSans, Bold: true}, [4]uint8{20, 20, 20, 255})
		vp.DrawText(pg.body, 56, 124, 260, 14, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{40, 40, 40, 255})
		if err := w.FinishVectorPage(vp); err != nil {
			t.Fatalf("FinishVectorPage: %v", err)
		}
	}
	w.SetOutlines([]pdf.OutlineItem{
		{Title: "第一章 架构设计", Page: 0, Y: 80, Level: 1},
		{Title: "第二章 性能基准", Page: 1, Y: 80, Level: 1},
		{Title: "第三章 部署方案", Page: 2, Y: 80, Level: 1},
	})
	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}

	path := filepath.Join(t.TempDir(), "spec.pdf")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := pdfdoc.Open(path)
	if err != nil {
		t.Fatalf("pdfdoc.Open: %v", err)
	}
	t.Cleanup(func() { doc.Close() })
	return path, doc
}

func TestPDFTextPreview(t *testing.T) {
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Preview")
	for _, body := range []string{"这是一段真实的 PDF 文字", ""} {
		page := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
		if body != "" {
			page.DrawText(body, 40, 60, 220, 16, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{0, 0, 0, 255})
		}
		if err := w.FinishVectorPage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := pdfdoc.OpenBytesPureGo(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	e := FromDocument(ImportMarkdown("# 示例\n\n![文件](assets/spec.pdf#page=1)\n"))
	b := e.Doc.Blocks[1]
	var opened string
	tt := ui.NewTester(func() {
		View(e, Options{
			Theme: ui.Current().Theme(), Width: 760,
			LoadPDF:           func(string) (*pdfdoc.Document, uint64, error) { return d, 1, nil },
			OpenImageExternal: func(src string) { opened = src },
		})
	}, 820, 680)
	tt.SetLocale("zh-Hans")
	check := func(label string) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if !tt.HasText(label) {
			t.Fatalf("缺少 %q，当前界面 %v", label, tt.Texts())
		}
		opened = ""
		if err := tt.Click("用默认应用打开"); err != nil || opened != "assets/spec.pdf" {
			t.Fatalf("外部打开 %q，错误 %v", opened, err)
		}
	}
	check("这是一段真实的 PDF 文字")
	body, ok := tt.Find("这是一段真实的 PDF 文字")
	if !ok {
		t.Fatal("缺少可点击的预览文字")
	}
	tt.ClickAt(body.Center())
	tt.PressButton(body.Center(), 0, 2)
	tt.ReleaseButton(body.Center(), 0)
	if e.pdfModalID != b.ID {
		t.Fatal("双击预览文字没有打开全屏阅读")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	e.stepRestPDFPage(b, d, 1)
	check("本页无法预览，也没有可提取的文字。")
	e.BrowsePDFBlock(b.ID)
	check("本页无法预览，也没有可提取的文字。")
	e.pdfs[b.ID].GoToPage(0, true)
	check("无法显示原版，已切换为纯文本预览。")
	e.OpenPDFModal(b.ID)
	check("无法显示原版，已切换为纯文本预览。")
	if b.URL != "assets/spec.pdf#page=1" {
		t.Fatal("预览改变了固定页码")
	}
}

func TestPDFAsyncTextPreviewScroll(t *testing.T) {
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Long page")
	page := w.NewVectorPage(800, 450)
	for i := range 40 {
		page.DrawText("阅读器内的长段落需要在窄窗口中自动换行，确保每行末尾可见。", 10, float64(10+i*10), 300, 9, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{0, 0, 0, 255})
	}
	if err := w.FinishVectorPage(page); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := pdfdoc.OpenBytesPureGo(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	v := NewPDFViewer(d, nil)
	defer v.Close()
	done := make(chan struct{})
	v.pageBitmap(0, 400, time.Time{}, func() { close(done) })
	<-done
	tt := ui.NewTester(func() {
		PDFView(v, PDFOptions{Theme: ui.Current().Theme()})
	}, 440, 420)
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("无法显示原版，已切换为纯文本预览。") || tt.HasText("用默认应用打开") {
		t.Fatalf("未接入外部应用的阅读器提示有误 %v", tt.Texts())
	}
	if v.slots[0].layout == nil {
		t.Fatal("后台文字未显示")
	}
	_, height := v.slots[0].layout.Size()
	if height <= 420 || v.slots[0].rect.H < height || v.Scroll.MaxY()+420 < height {
		t.Fatalf("文字高度 %v，页面高度 %v，最大滚动距离 %v", height, v.slots[0].rect.H, v.Scroll.MaxY())
	}
	tt.Scroll(ui.Point{X: 220, Y: 200}, 0, 280)
	tt.Frame()
	if v.Scroll.Y() <= 0 {
		t.Fatal("长页无法滚动")
	}
}

// In a narrow window the text of a page is taller than the page was, which is
// known only once the page is laid out. The pages above must not push away what
// the reader is at.
func TestPDFTextPreviewKeepsPlace(t *testing.T) {
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Long pages")
	for i := range 10 {
		page := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
		for l := range 46 {
			page.DrawText(fmt.Sprintf("Page %d, line %d is about as long as the lines of a page of text usually are.", i+1, l+1), 40, float64(60+l*16), 0, 10.5, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{0, 0, 0, 255})
		}
		if err := w.FinishVectorPage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	open := func(t *testing.T, width, height float32) (*PDFViewer, *ui.Tester, func()) {
		d, err := pdfdoc.OpenBytesPureGo(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		v := NewPDFViewer(d, nil)
		tt := ui.NewTester(func() { PDFView(v, PDFOptions{Theme: ui.Current().Theme()}) }, width, height)
		settle := func() {
			for range 20 {
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}
		}
		settle()
		return v, tt, settle
	}

	for _, size := range [][2]float32{{390, 760}, {560, 760}, {1100, 800}} {
		for _, tc := range []struct {
			name string
			run  func(v *PDFViewer, tt *ui.Tester, settle func())
			page int
			frac float32
		}{
			{"jump", func(v *PDFViewer, _ *ui.Tester, _ func()) { v.GoToPage(5, true) }, 5, 0},
			{"smooth jump", func(v *PDFViewer, _ *ui.Tester, _ func()) { v.GoToPage(5, false) }, 5, 0},
			{"smooth jump back", func(v *PDFViewer, _ *ui.Tester, settle func()) {
				v.GoToPage(9, true)
				settle()
				v.GoToPage(3, false)
			}, 3, 0},
			{"last page", func(v *PDFViewer, _ *ui.Tester, _ func()) { v.GoToPage(9, false) }, 9, 0},
			{"find", func(v *PDFViewer, _ *ui.Tester, _ func()) { v.FindText("Page 6, line 3 ") }, 5, 0},
			{"restored position", func(v *PDFViewer, _ *ui.Tester, _ func()) { v.RestorePosition(5, .4) }, 5, .4},
			{"zoom", func(v *PDFViewer, _ *ui.Tester, settle func()) {
				v.RestorePosition(5, .4)
				settle()
				v.SetZoom(1.3)
			}, 5, .4},
			{"wider window", func(v *PDFViewer, tt *ui.Tester, settle func()) {
				v.GoToPage(5, true)
				settle()
				for i := range 30 { // as an edge of the window is dragged
					tt.Resize(size[0]+float32(4*i), size[1])
					tt.Frame()
				}
			}, 5, 0},
		} {
			t.Run(fmt.Sprintf("%s/%v", tc.name, size[0]), func(t *testing.T) {
				v, tt, settle := open(t, size[0], size[1])
				tc.run(v, tt, settle)
				settle()
				r := v.slots[tc.page].rect
				want := min(r.Y-v.slotPad+tc.frac*r.H, v.Scroll.MaxY())
				if got := v.Scroll.Y(); v.CurrentPage != tc.page || math.Abs(float64(got-want)) > 16 {
					page, frac := v.Position()
					t.Errorf("the top is at %v%% of page %d, and the toolbar says %d, want %v%% of page %d", int(frac*100), page+1, v.CurrentPage+1, int(tc.frac*100), tc.page+1)
				}
			})
		}
	}

	// Scrolling up meets pages that were not laid out yet.
	v, tt, settle := open(t, 390, 760)
	v.GoToPage(9, true)
	settle()
	for v.Scroll.Y() > 200 {
		before := v.slots[9].rect.Y - v.Scroll.Y()
		tt.Scroll(ui.Point{X: 200, Y: 400}, 0, -200)
		for range 3 {
			tt.Frame()
		}
		if moved := v.slots[9].rect.Y - v.Scroll.Y() - before; math.Abs(float64(moved-200)) > 1 {
			page, _ := v.Position()
			t.Fatalf("scrolling up by 200 at page %d moved the text by %v", page+1, moved)
		}
	}

	// The wheel takes over from a jump on its way.
	v, tt, settle = open(t, 390, 760)
	v.GoToPage(9, false)
	for range 3 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	tt.Scroll(ui.Point{X: 200, Y: 400}, 0, -40)
	tt.Frame()
	page, frac := v.Position()
	settle()
	if gotPage, got := v.Position(); page == 9 || gotPage != page || math.Abs(float64(got-frac)) > .05 {
		t.Fatalf("the jump went on from %v of page %d to %v of page %d", frac, page+1, got, gotPage+1)
	}
}

// Pages fitted into the view change their height with it, as when the notice above
// a text page comes and goes.
func TestPDFTextPreviewKeepsPlaceInFitPage(t *testing.T) {
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Short pages")
	for i := range 40 {
		page := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
		page.DrawText(fmt.Sprintf("Page %d", i+1), 40, 60, 0, 10.5, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{0, 0, 0, 255})
		if err := w.FinishVectorPage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := pdfdoc.OpenBytesPureGo(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	v := NewPDFViewer(d, nil)
	v.SetFitMode(PDFFitPage)
	tt := ui.NewTester(func() { PDFView(v, PDFOptions{Theme: ui.Current().Theme()}) }, 900, 800)
	settle := func() {
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
	}
	height := float32(800)
	drag := func(by float32) { // the lower edge of the window, slowly
		for range 100 {
			height += by
			tt.Resize(900, height)
			tt.Frame()
		}
	}
	for _, step := range []struct {
		name string
		run  func()
		page int
		frac float32
	}{
		{"jump", func() { v.GoToPage(30, false) }, 30, 0},
		{"last page", func() { v.GoToPage(39, false) }, 39, 0},
		{"restored position", func() { v.RestorePosition(20, .4) }, 20, .4},
		{"taller window", func() { drag(1) }, 20, .4},
		{"lower window", func() { drag(-1) }, 20, .4},
	} {
		step.run()
		settle()
		r := v.slots[step.page].rect
		want := min(r.Y-v.slotPad+step.frac*r.H, v.Scroll.MaxY())
		if got := v.Scroll.Y(); v.CurrentPage != step.page || math.Abs(float64(got-want)) > 1 {
			page, frac := v.Position()
			t.Errorf("%s: the top is at %v%% of page %d, and the toolbar says %d, want %v%% of page %d", step.name, int(frac*100), page+1, v.CurrentPage+1, int(step.frac*100), step.page+1)
		}
	}

	v.Scroll.SetY(v.Scroll.MaxY())
	settle()
	drag(1)
	if left := v.Scroll.MaxY() - v.Scroll.Y(); left > 1 {
		t.Errorf("a taller window left the end of the document by %v", left)
	}

	// Between pages with a picture, the notice comes and goes as one scrolls.
	for page := 14; page < 24; page += 2 {
		v.cachePreview(pdfBitmapKey{page: page, widthPx: 512}, pdfdoc.PagePreview{Image: image.NewRGBA(image.Rect(0, 0, 512, 724))}, time.Time{})
	}
	for _, by := range []float32{50, 250} {
		v.GoToPage(14, true)
		settle()
		for range 25 {
			for range 6 {
				tt.Scroll(ui.Point{X: 450, Y: 400}, 0, by)
				tt.Frame()
			}
			settle()
			page := v.CurrentPage
			if tt.Frame(); v.CurrentPage != page {
				t.Fatalf("the view goes back and forth between pages %d and %d", page+1, v.CurrentPage+1)
			}
			if want := v.pageAtScroll(v.Scroll.Y(), v.lastViewH); page != want {
				t.Fatalf("scrolling by %v: the toolbar says %d at page %d", by, page+1, want+1)
			}
		}
	}
}

// A render that fails once, as one size of a page can, must not leave the page
// as plain text for good.
func TestPDFTextPreviewRetries(t *testing.T) {
	_, d := buildTestPDF(t)
	defer d.Close()
	picture := func(w, h int) pdfdoc.PagePreview {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{200, 30, 30, 255}), image.Point{}, draw.Src)
		return pdfdoc.PagePreview{Image: img}
	}
	failed := pdfdoc.PagePreview{Text: "Text of the page"}
	key := func(widthPx, rotate int) pdfBitmapKey { return pdfBitmapKey{page: 0, widthPx: widthPx, rotate: rotate} }

	// A size that fails shows the picture of another size, and is not tried
	// again on every frame.
	v := NewPDFViewer(d, nil)
	small := v.cachePreview(key(512, 0), picture(512, 724), time.Time{})
	v.cachePreview(key(1920, 0), picture(1920, 2715), time.Time{})
	if got := v.cachePreview(key(768, 0), failed, time.Time{}); got != small || v.textPages[0] != nil {
		t.Fatalf("the failed size shows %v, and text %v, want the picture of the nearest size", got, v.textPages[0] != nil)
	}
	if v.pageBitmap(0, 768, time.Time{}, func() { t.Error("the failed size was rendered again") }) != small || len(v.inflight) != 0 {
		t.Fatal("the failed size does not keep the picture of the nearest size")
	}

	// With no picture of it the page is text, until a size can be rendered.
	v = NewPDFViewer(d, nil)
	v.cachePreview(key(768, 0), failed, time.Time{})
	text := v.textPages[0]
	v.cachePreview(key(1024, 0), failed, time.Time{})
	if text == nil || v.textPages[0] != text {
		t.Fatal("a second size that failed replaced the text")
	}
	for _, width := range []int{768, 1024} {
		if v.pageBitmap(0, width, time.Time{}, func() {}) != nil || len(v.inflight) != 0 {
			t.Fatalf("width %d was rendered again", width)
		}
	}
	v.cachePreview(key(1280, 0), picture(1280, 1810), time.Time{})
	if v.textPages[0] != nil {
		t.Fatal("the page stayed text though it was rendered")
	}

	// What fails late, for a way round the page is no longer shown, is nothing
	// to show.
	v = NewPDFViewer(d, nil)
	v.RotateCW()
	v.cachePreview(key(768, 90), picture(768, 543), time.Time{})
	v.cachePreview(key(768, 0), failed, time.Time{})
	if v.textPages[0] != nil {
		t.Fatal("the page became text though it was rendered")
	}

	// A picture that comes late, for the way round the page was shown before,
	// leaves the text of the way it is shown now, and is there to turn back to.
	v = NewPDFViewer(d, nil)
	v.RotateCW()
	v.cachePreview(key(768, 90), failed, time.Time{})
	v.cachePreview(key(768, 0), picture(768, 1086), time.Time{})
	if v.textPages[0] == nil {
		t.Error("a picture of the page another way round took its text away")
	}
	v.cachePreview(key(768, 90), failed, time.Time{})
	for range 3 {
		v.RotateCW()
	}
	if v.textPages[0] != nil {
		t.Error("the page stayed text though it was rendered this way round")
	}
}

func TestPDFURLHelpersAndMarkdownRoundTrip(t *testing.T) {
	if !IsPDFURL("assets/report%202026.pdf#page=4") || !IsPDFURL(`docs\slides.PDF?v=1`) {
		t.Fatal("IsPDFURL rejected valid PDF URLs")
	}
	if IsPDFURL("assets/photo.png") || IsPDFURL(".pdf") {
		t.Fatal("IsPDFURL accepted non-PDF URLs")
	}

	clean, p := ParsePDFURLPage("assets/spec.pdf#page=3")
	if clean != "assets/spec.pdf" || p != 3 {
		t.Fatalf("ParsePDFURLPage(#page=3) = %q, %d", clean, p)
	}
	clean2, p2 := ParsePDFURLPage("assets/spec.pdf#5")
	if clean2 != "assets/spec.pdf" || p2 != 5 {
		t.Fatalf("ParsePDFURLPage(#5) = %q, %d", clean2, p2)
	}
	if got := WithPDFURLPage("assets/spec.pdf#page=3", 1); got != "assets/spec.pdf" {
		t.Fatalf("WithPDFURLPage(..., 1) should strip fragment, got %q", got)
	}
	if got := WithPDFURLPage("assets/spec.pdf", 4); got != "assets/spec.pdf#page=4" {
		t.Fatalf("WithPDFURLPage(..., 4) = %q", got)
	}

	// Standard Markdown + Obsidian PDF embed import/export preservation.
	src := "# 论文笔记\n\n![系统规范](assets/spec.pdf#page=2)\n\n![[slides.pdf#page=3|520]]\n"
	doc := ImportMarkdown(src)
	if len(doc.Blocks) != 3 {
		t.Fatalf("expected 3 blocks, got %d", len(doc.Blocks))
	}
	b1, b2 := doc.Blocks[1], doc.Blocks[2]
	if !isPDFEmbed(b1) || b1.URL != "assets/spec.pdf#page=2" {
		t.Fatalf("unexpected block 1: %+v", b1)
	}
	if !isPDFEmbed(b2) || b2.URL != "slides.pdf#page=3" || b2.ImageWidth != 520 {
		t.Fatalf("unexpected Obsidian PDF block 2: %+v", b2)
	}
	if out := ExportMarkdown(doc); out != src {
		t.Fatalf("unmodified ExportMarkdown changed source:\ngot:  %q\nwant: %q", out, src)
	}
}

func TestStandalonePDFViewNavigationOutlineAndSearch(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	v := NewPDFViewer(pdfDoc, nil)
	defer v.Close()

	tt := ui.NewTester(func() {
		c := ui.Current()
		PDFView(v, PDFOptions{
			Theme: c.Theme(),
			Title: "spec.pdf",
		})
	}, 1040, 720)
	tt.SetLocale("zh-Hans")
	v.Focus()
	tt.Frame()

	if v.CurrentPage != 0 || !tt.HasText("1 / 3") {
		t.Fatalf("expected initial page 1 / 3, got page=%d texts=%v", v.CurrentPage, tt.Texts())
	}

	// Step forward with keyboard Right arrow and settle smooth scroll.
	tt.Key(0, ui.KeyRight)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if v.CurrentPage != 1 || !tt.HasText("2 / 3") {
		t.Fatalf("expected page 2 after KeyRight, got %d", v.CurrentPage)
	}

	// Open Outline/Thumbnail rail with ⇧⌘O and jump to chapter 3 via outline item.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	tt.Frame()
	if !v.SidebarOpen || !tt.HasText("第三章 部署方案") {
		t.Fatalf("expected outline sidebar open with chapter titles, open=%v texts=%v", v.SidebarOpen, tt.Texts())
	}
	if err := tt.Click("第三章 部署方案"); err != nil {
		t.Fatalf("Click outline item: %v", err)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if v.CurrentPage != 2 || !tt.HasText("3 / 3") {
		t.Fatalf("expected outline click to jump to page 3, got %d", v.CurrentPage)
	}

	// Search inside PDF (⌘F -> FindText) jumps directly to matching page.
	v.FindText("Benchmark")
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if len(v.Matches) == 0 || v.CurrentPage != 1 {
		t.Fatalf("expected FindText('Benchmark') to match page 2 (idx 1), matches=%+v page=%d", v.Matches, v.CurrentPage)
	}

	// Zoom in and reset zoom.
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if v.FitMode != PDFFreeZoom || v.Zoom <= 1.0 {
		t.Fatalf("expected Cmd+= to zoom in, mode=%v zoom=%v", v.FitMode, v.Zoom)
	}
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if v.FitMode != PDFFitWidth || v.Zoom != 1.0 {
		t.Fatalf("expected Cmd+0 to reset fit-width, mode=%v zoom=%v", v.FitMode, v.Zoom)
	}
}

func TestInlinePDFBlockStepperPinModalAndExport(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	doc := ImportMarkdown("# 架构说明\n\n![系统规范](assets/spec.pdf)\n\n正文继续保持顺滑滚动。\n")
	e := FromDocument(doc)
	blockID := e.Doc.Blocks[1].ID

	var splitTarget string
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Theme: c.Theme(),
			Width: 880,
			LoadPDF: func(src string) (*pdfdoc.Document, uint64, error) {
				if src == "assets/spec.pdf" {
					return pdfDoc, 1, nil
				}
				return nil, 0, os.ErrNotExist
			},
			OpenPDF: func(target string, split bool) {
				if split {
					splitTarget = target
				}
			},
		})
	}, 960, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	if !tt.HasText("第 1 / 3 页") {
		t.Fatalf("expected rest-mode PDF card stepper '第 1 / 3 页', got %v", tt.Texts())
	}
	revBefore := e.Revision()

	// Flip to page 2 directly on the rest-mode card without modifying the Markdown document.
	e.stepRestPDFPage(e.Doc.Blocks[1], pdfDoc, 1)
	tt.Frame()
	if !tt.HasText("第 2 / 3 页") {
		t.Fatalf("expected rest-mode PDF card to flip to '第 2 / 3 页', got %v", tt.Texts())
	}
	if e.Revision() != revBefore {
		t.Fatal("flipping preview pages in rest mode should not mutate the document")
	}

	// Activate inline interactive browsing and pin page 2 into the Markdown URL (undoable).
	e.BrowsePDFBlock(blockID)
	tt.Frame()
	if e.pdfBrowsing != blockID {
		t.Fatal("expected inline PDF browsing to be active")
	}
	e.pinPDFBlockPage(blockID, 2)
	tt.Frame()
	if got := e.Doc.Blocks[1].URL; got != "assets/spec.pdf#page=2" {
		t.Fatalf("expected pinned URL 'assets/spec.pdf#page=2', got %q", got)
	}
	if md := ExportMarkdown(e.Doc); !strings.Contains(md, "![系统规范](assets/spec.pdf#page=2)") {
		t.Fatalf("expected ExportMarkdown to persist #page=2, got %q", md)
	}
	e.Undo()
	tt.Frame()
	if got := e.Doc.Blocks[1].URL; got != "assets/spec.pdf" {
		t.Fatalf("expected Undo to restore 'assets/spec.pdf', got %q", got)
	}

	// Open full-window modal reader, split-read from modal, and verify Esc closes modal.
	e.OpenPDFModal(blockID)
	tt.Frame()
	if e.pdfModalID != blockID || !tt.HasText("完成") {
		t.Fatalf("expected full-window PDF modal open, modalID=%q texts=%v", e.pdfModalID, tt.Texts())
	}
	if err := tt.Click("在分屏中阅读"); err != nil {
		t.Fatalf("Click split button in modal: %v", err)
	}
	tt.Frame()
	if splitTarget != "assets/spec.pdf#page=2" || e.pdfModalID != "" {
		t.Fatalf("expected modal split button to pass current page 'assets/spec.pdf#page=2' and close modal, got target=%q modal=%q", splitTarget, e.pdfModalID)
	}

	// HTML & Vector PDF exports include the embedded PDF cleanly.
	htmlOut := ExportHTML(e.Doc)
	if !strings.Contains(htmlOut, "assets/spec.pdf") {
		t.Fatalf("ExportHTML missing PDF link: %q", htmlOut)
	}
	th := ui.LightTheme()
	opts := Options{
		Theme: th,
		Width: 680,
		LoadPDF: func(src string) (*pdfdoc.Document, uint64, error) {
			return pdfDoc, 1, nil
		},
	}
	var tops []float32
	ui.Render(func() {
		tops = e.Paginate(opts, 848)
	}, 1, 1, 1)
	if len(tops) == 0 {
		t.Fatal("Paginate returned no pages")
	}
	var pdfBuf bytes.Buffer
	vw := pdf.NewWriter(&pdfBuf, "Exported Note")
	vw.ReservePages(len(tops))
	vp := vw.NewVectorPage(pdf.A4Width, pdf.A4Height)
	e.ExportVectorPage(vp, opts, tops[0], tops[0]+848, 0, len(tops), tops, 680, 920, 36)
	if err := vw.FinishVectorPage(vp); err != nil {
		t.Fatalf("FinishVectorPage: %v", err)
	}
	if err := vw.Close(); err != nil {
		t.Fatalf("Close exported PDF: %v", err)
	}
	if pdfBuf.Len() < 512 {
		t.Fatalf("exported vector PDF suspiciously small: %d bytes", pdfBuf.Len())
	}
}

func TestInlinePDFBrowseClickExpandModalDoesNotPanic(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	doc := ImportMarkdown("# 架构说明\n\n![系统规范](assets/spec.pdf)\n")
	e := FromDocument(doc)
	blockID := e.Doc.Blocks[1].ID

	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Theme: c.Theme(),
			Width: 880,
			LoadPDF: func(src string) (*pdfdoc.Document, uint64, error) {
				if src == "assets/spec.pdf" {
					return pdfDoc, 1, nil
				}
				return nil, 0, os.ErrNotExist
			},
		})
	}, 960, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// Hover rest-mode PDF card and click "内联浏览" pill.
	stepRect, ok := tt.Find("第 1 / 3 页")
	if !ok {
		t.Fatalf("expected rest-mode PDF card, got %v", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: stepRect.X, Y: stepRect.Y})
	tt.Frame()
	if err := tt.Click("内联浏览"); err != nil {
		t.Fatalf("Click 内联浏览: %v", err)
	}
	tt.Frame()
	if e.pdfBrowsing != blockID {
		t.Fatalf("expected inline PDF browsing active, got %q", e.pdfBrowsing)
	}

	// Click the fullscreen expand icon button immediately left of the "完成" button
	// in the inline floating toolbar (issue #116).
	doneRect, ok := tt.Find("完成")
	if !ok {
		t.Fatalf("expected inline PDF toolbar '完成' button, got %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: doneRect.X - 31, Y: doneRect.Y + doneRect.H/2})
	tt.Frame()

	if e.pdfModalID != blockID || !tt.HasText("spec.pdf") || !tt.HasText("完成") {
		t.Fatalf("expected fullscreen PDF modal to open for %q, modal=%q texts=%v", blockID, e.pdfModalID, tt.Texts())
	}

	// Closing the modal via Escape returns cleanly to inline browsing without panic.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.pdfModalID != "" || e.pdfBrowsing != blockID {
		t.Fatalf("expected Escape to return to inline browsing, modal=%q browsing=%q", e.pdfModalID, e.pdfBrowsing)
	}

	// Re-expanding from inline browsing and closing via the modal "完成" button also succeeds.
	doneRect, ok = tt.Find("完成")
	if !ok {
		t.Fatalf("expected inline PDF toolbar '完成' button after closing modal, got %v", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: doneRect.X - 31, Y: doneRect.Y + doneRect.H/2})
	tt.Frame()
	if e.pdfModalID != blockID {
		t.Fatalf("expected second inline->modal expand to open for %q, got %q", blockID, e.pdfModalID)
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("Click modal 完成: %v", err)
	}
	tt.Frame()
	if e.pdfModalID != "" || e.pdfBrowsing != blockID {
		t.Fatalf("expected modal 完成 to return to inline browsing, modal=%q browsing=%q", e.pdfModalID, e.pdfBrowsing)
	}
}

func TestPDFScrollSyncsCurrentPageWithoutCanvasRelayout(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	v := NewPDFViewer(pdfDoc, nil)
	defer v.Close()

	tt := ui.NewTester(func() {
		c := ui.Current()
		PDFView(v, PDFOptions{
			Theme: c.Theme(),
			Title: "spec.pdf",
		})
	}, 1040, 720)
	tt.SetLocale("zh-Hans")
	v.Focus()
	tt.Frame()

	if v.CurrentPage != 0 || len(v.slots) != 3 {
		t.Fatalf("expected initial page 0 with 3 slots, got page=%d slots=%d", v.CurrentPage, len(v.slots))
	}

	revBefore := v.revision.Peek()
	slot1Before := v.slots[1].rect

	// Scrolling within page 0 must not trigger v.changed()/relayout.
	tt.Scroll(ui.Point{X: 520, Y: 360}, 0, 80)
	tt.Frame()
	if v.CurrentPage != 0 {
		t.Fatalf("expected page 0 after small intra-page scroll, got %d", v.CurrentPage)
	}
	if got := v.revision.Peek(); got != revBefore {
		t.Fatalf("same-page scroll bumped PDF revision from %d to %d", revBefore, got)
	}
	if v.slots[1].rect != slot1Before {
		t.Fatalf("same-page scroll altered page 2 slot layout: %+v != %+v", v.slots[1].rect, slot1Before)
	}

	// Scrolling to page 2 updates CurrentPage via ui.Watch + pageAtScroll.
	delta := v.slots[1].rect.Y - v.Scroll.Y() + 120
	tt.Scroll(ui.Point{X: 520, Y: 360}, 0, delta)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if v.CurrentPage != 1 || !tt.HasText("2 / 3") {
		t.Fatalf("expected CurrentPage 1 ('2 / 3') after scrolling to page 2, got %d texts=%v", v.CurrentPage, tt.Texts())
	}
}

func TestPDFViewerScrollbarRevealsOnWheelAndKeys(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	v := NewPDFViewer(pdfDoc, nil)
	defer v.Close()

	th := *ui.LightTheme()
	th.Background = style.RGB(255, 255, 255)
	th.Accent = style.Hex("#2563EB")
	th.ScrollbarStyle = uiscroll.StyleFor(th.Accent, th.Text, false, true)

	const w, h = 1040, 720
	tt := ui.NewTester(func() {
		ui.Themed(&th).Style(style.Width(w), style.Height(h), style.Background(style.RGB(255, 255, 255))).Children(func() {
			PDFView(v, PDFOptions{
				Theme: &th,
				Title: "spec.pdf",
			})
		})
	}, w, h)
	tt.SetLocale("zh-Hans")
	v.Focus()
	tt.Frame()

	if v.Scroll.MaxY() <= 200 {
		t.Fatalf("expected scrollable PDF view, got maxY=%v", v.Scroll.MaxY())
	}

	gutterDiff := func(a, b *image.RGBA) int {
		return diffPixelsInStrip(a, b, w-int(uiscroll.Gutter), w, 0, h-int(uiscroll.Gutter))
	}
	assertBarVisibleThenFades := func(label string, settle time.Duration) {
		t.Helper()
		if settle > 0 {
			tt.Advance(settle)
			tt.Frame()
		}
		shown := tt.Image()
		tt.Advance(uiscroll.FadeDelay + uiscroll.FadeDuration + 200*time.Millisecond)
		tt.Frame()
		faded := tt.Image()
		if px := gutterDiff(faded, shown); px == 0 {
			t.Fatalf("%s: expected vertical scrollbar visible before fade-out", label)
		}
	}

	at := ui.Point{X: 520, Y: 360}
	tt.MoveTo(at)

	// 1. Mouse wheel reveals the vertical scrollbar and scrolls.
	tt.Wheel(at, 0, 120, false, 0)
	assertBarVisibleThenFades("mouse wheel", 200*time.Millisecond)
	if v.Scroll.Y() <= 0 {
		t.Fatalf("expected mouse wheel to scroll PDF, got y=%v", v.Scroll.Y())
	}

	// 2. Click PDF content, then trackpad (precise) scroll re-reveals the scrollbar.
	tt.ClickAt(at)
	tt.Scroll(at, 0, 120)
	assertBarVisibleThenFades("trackpad scroll after click", 0)

	// 3. Cmd+wheel zooms without falsely flashing the scrollbar.
	zoomBefore := v.effectiveZoom()
	tt.Wheel(at, 0, -120, false, ui.Cmd)
	tt.Frame()
	if v.effectiveZoom() <= zoomBefore {
		t.Fatalf("expected Cmd+wheel to zoom in from %v, got %v", zoomBefore, v.effectiveZoom())
	}
	zoomedImg := tt.Image()
	tt.Advance(uiscroll.FadeDelay + uiscroll.FadeDuration + 200*time.Millisecond)
	tt.Frame()
	if px := gutterDiff(tt.Image(), zoomedImg); px != 0 {
		t.Fatalf("expected Cmd+wheel zoom not to flash scrollbar, got %d transient pixels", px)
	}

	// 4. Keyboard scroll (Down and Space) reveals the scrollbar after fade-out.
	tt.ClickAt(at)
	tt.Key(0, ui.KeyDown)
	assertBarVisibleThenFades("KeyDown", 0)

	tt.Key(0, ui.KeySpace)
	assertBarVisibleThenFades("KeySpace", 250*time.Millisecond)
}

func TestPDFViewerDisableWheelZoom(t *testing.T) {
	_, pdfDoc := buildTestPDF(t)
	v := NewPDFViewer(pdfDoc, nil)
	defer v.Close()

	th := *ui.LightTheme()
	th.Background = style.RGB(255, 255, 255)
	th.Accent = style.Hex("#2563EB")
	th.ScrollbarStyle = uiscroll.StyleFor(th.Accent, th.Text, false, true)

	disabled := true
	const w, h = 1040, 720
	tt := ui.NewTester(func() {
		ui.Themed(&th).Style(style.Width(w), style.Height(h), style.Background(style.RGB(255, 255, 255))).Children(func() {
			PDFView(v, PDFOptions{
				Theme:            &th,
				Title:            "spec.pdf",
				DisableWheelZoom: func() bool { return disabled },
			})
		})
	}, w, h)
	tt.SetLocale("zh-Hans")
	v.Focus()
	tt.Frame()

	at := ui.Point{X: 520, Y: 360}
	tt.MoveTo(at)

	zoomBefore := v.effectiveZoom()
	scrollBefore := v.Scroll.Y()
	tt.Wheel(at, 0, 120, false, ui.Cmd)
	tt.Frame()
	if v.effectiveZoom() != zoomBefore {
		t.Fatalf("expected Cmd+wheel zoom disabled, zoom changed %v -> %v", zoomBefore, v.effectiveZoom())
	}
	if v.Scroll.Y() <= scrollBefore {
		t.Fatalf("expected Cmd+wheel to scroll PDF when zoom disabled, scroll %v -> %v", scrollBefore, v.Scroll.Y())
	}

	disabled = false
	tt.Wheel(at, 0, -120, false, ui.Cmd)
	tt.Frame()
	if v.effectiveZoom() <= zoomBefore {
		t.Fatalf("expected Cmd+wheel to zoom in when re-enabled, zoom %v -> %v", zoomBefore, v.effectiveZoom())
	}
}
