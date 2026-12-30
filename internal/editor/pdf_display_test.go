package editor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/egoist/mygo/ui"
)

func TestPDFDisplayViews(t *testing.T) {
	const raw = "assets/report%2026.pdf#page=2"
	const src = "# 资料\n\n![季度报告 📒](" + raw + ")\n\n下一段\n"
	_, doc := buildTestPDF(t)
	e := New(src)
	id := e.Doc.Blocks[1].ID
	loads, opened := 0, ""
	tt := ui.NewTester(func() {
		View(e, Options{
			Width: 880, Theme: ui.Current().Theme(),
			LoadPDF: func(url string) (*pdfdoc.Document, uint64, error) {
				loads++
				return doc, 1, nil
			},
			LoadLink: func(context.Context, string, bool, LinkMetadata, func(LinkMetadata)) {
				t.Fatal("requested web metadata for PDF")
			},
			OpenLink: func(url string) { opened = url },
		})
	}, 960, 760)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v, texts %v", err, tt.Texts())
		}
		tt.Frame()
	}
	hover := func() ui.Point {
		t.Helper()
		tt.Advance(time.Second)
		tt.Frame()
		box, _ := tt.Find("文档")
		r := e.rows[1]
		pt := ui.Point{X: box.X + r.x + 15, Y: box.Y + r.y + 10}
		if r.webCard != nil {
			pt = ui.Point{X: box.X + r.rect.X + 34, Y: box.Y + r.rect.Y + 32}
		}
		tt.MoveTo(pt)
		tt.Advance(420 * time.Millisecond)
		tt.Frame()
		return pt
	}
	step, ok := tt.Find("第 2 / 3 页")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.MoveTo(ui.Point{X: step.X, Y: step.Y})
	tt.Frame()
	click("切换 PDF 视图")
	webSnapshot(t, tt, "pdf-picker")
	click("卡片视图")
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	card := ExportMarkdown(e.Doc)
	restored := ImportMarkdown(card)
	if !isWebCard(restored.Blocks[1]) || restored.Blocks[1].Runs[0].Style.Link != raw || e.rows[1].webCard == nil || e.Doc.Blocks[1].ID != id {
		t.Fatal(card)
	}
	before := loads
	pt := hover()
	webSnapshot(t, tt, "pdf-card")
	tt.ClickAt(pt)
	tt.Frame()
	if opened != raw {
		t.Fatal("card did not open", opened)
	}
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	hover()
	click("切换 PDF 视图")
	click("文本视图")
	if got := ExportMarkdown(e.Doc); got != strings.Replace(src, "![", "[", 1) {
		t.Fatal(got)
	}
	if loads != before {
		t.Fatalf("PDF reloaded in link views %d -> %d", before, loads)
	}
	hover()
	click("切换 PDF 视图")
	click("预览视图")
	if got := ExportMarkdown(e.Doc); got != src || !tt.HasText("第 2 / 3 页") {
		t.Fatalf("%s %v", got, tt.Texts())
	}
	e.Undo()
	if got := ExportMarkdown(e.Doc); got != strings.Replace(src, "![", "[", 1) {
		t.Fatal(got)
	}
	e.Undo()
	if got := ExportMarkdown(e.Doc); got != card {
		t.Fatal(got)
	}
	e.Redo()
	e.Redo()
	if got := ExportMarkdown(e.Doc); got != src {
		t.Fatal(got)
	}
}

func TestPDFDisplayBoundaries(t *testing.T) {
	for _, md := range []string{"before [x](a.pdf) after", "[x](https://example.com/a.pdf)", "[x](a.epub)", "[x](a.html)", "[x](a.zip)"} {
		e := New(md)
		if pdfLinkBlock(e.Doc.Blocks[0]) {
			t.Error(md)
		}
	}
	e := New("![](a.pdf#page=3)")
	b := e.Doc.Blocks[0]
	e.ReadOnly = true
	e.switchPDFView(b.ID, b.URL, viewText)
	e.ReadOnly = false
	e.switchPDFView(b.ID, "other.pdf", viewText)
	if !isPDFEmbed(b) || e.Revision() != 0 {
		t.Fatal(ExportMarkdown(e.Doc))
	}
	e.switchPDFView(b.ID, b.URL, viewText)
	if got := ExportMarkdown(e.Doc); strings.TrimSpace(got) != "[a.pdf](a.pdf#page=3)" {
		t.Fatal(got)
	}
}

func TestPDFDisplayContextMenuAndSameFile(t *testing.T) {
	const raw = "assets/book.pdf#page=2"
	e, tt := newTester("# 资料\n\n[报告](" + raw + ")\n\n![副本](" + raw + ")\n")
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	box, _ := tt.Find("文档")
	r := e.rows[1]
	pt := ui.Point{X: box.X + r.x + 12, Y: box.Y + r.y + 8}
	tt.MoveTo(pt)
	tt.RightClickAt(pt)
	tt.Frame()
	if err := tt.Click("显示为"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("卡片视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !isWebCard(e.Doc.Blocks[1]) || !isPDFEmbed(e.Doc.Blocks[2]) {
		t.Fatal(ExportMarkdown(e.Doc))
	}
	// The second copy has no loader. Its error panel must still offer the picker.
	if err := tt.Click("切换 PDF 视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("文本视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !isWebCard(e.Doc.Blocks[1]) || !pdfLinkBlock(e.Doc.Blocks[2]) || isWebCard(e.Doc.Blocks[2]) {
		t.Fatal(ExportMarkdown(e.Doc))
	}
}

func TestPDFDisplayNarrowKeyboard(t *testing.T) {
	_, doc := buildTestPDF(t)
	e := New("# 资料\n\n![报告](a.pdf#page=3)\n")
	tt := ui.NewTester(func() {
		View(e, Options{Width: 380, Theme: ui.Current().Theme(),
			LoadPDF: func(string) (*pdfdoc.Document, uint64, error) { return doc, 1, nil },
			OpenPDF: func(string, bool) { t.Fatal("unexpected PDF navigation") },
		})
	}, 380, 640)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	step, ok := tt.Find("第 3 / 3 页")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.MoveTo(ui.Point{X: step.X, Y: step.Y})
	tt.Frame()
	if err := tt.Click("切换 PDF 视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	webSnapshot(t, tt, "pdf-narrow")
	if err := tt.Click("文本视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(time.Second)
	box, _ := tt.Find("文档")
	r := e.rows[1]
	tt.MoveTo(ui.Point{X: box.X + r.x + 10, Y: box.Y + r.y + 10})
	tt.Advance(420 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("切换 PDF 视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !isWebCard(e.Doc.Blocks[1]) {
		t.Fatal(ExportMarkdown(e.Doc), tt.Texts())
	}
}
