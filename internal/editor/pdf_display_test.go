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
	const preview = "# 资料\n\n![report 26.pdf](" + raw + ")\n\n下一段\n"
	const text = "# 资料\n\n[report 26.pdf](" + raw + ")\n\n下一段\n"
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
	if !isWebCard(restored.Blocks[1]) || restored.Blocks[1].Text() != "report 26.pdf" || restored.Blocks[1].Runs[0].Style.Link != raw || e.rows[1].webCard == nil || e.Doc.Blocks[1].ID != id {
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
	if got := ExportMarkdown(e.Doc); got != text {
		t.Fatal(got)
	}
	if loads != before {
		t.Fatalf("PDF reloaded in link views %d -> %d", before, loads)
	}
	pt = hover()
	webSnapshot(t, tt, "pdf-text-toolbar")
	if _, ok := tt.Find("复制"); !ok || tt.HasExactText("report 26.pdf") {
		t.Fatal(tt.Texts())
	}
	opened = ""
	tt.ClickAt(pt)
	tt.Frame()
	if opened != raw {
		t.Fatal("text did not open", opened)
	}
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	hover()
	click("切换 PDF 视图")
	click("预览视图")
	if got := ExportMarkdown(e.Doc); got != preview || !tt.HasText("第 2 / 3 页") {
		t.Fatalf("%s %v", got, tt.Texts())
	}
	e.Undo()
	if got := ExportMarkdown(e.Doc); got != text {
		t.Fatal(got)
	}
	e.Undo()
	if got := ExportMarkdown(e.Doc); got != card {
		t.Fatal(got)
	}
	e.Undo()
	if got := ExportMarkdown(e.Doc); got != src {
		t.Fatal(got)
	}
	e.Redo()
	e.Redo()
	e.Redo()
	if got := ExportMarkdown(e.Doc); got != preview {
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
	inline := New("before [report](a.pdf) after")
	inline.SetSelection(8, 8)
	inline.EditLink()
	if !inline.linkOpen || inline.linkURL != "a.pdf" {
		t.Fatal("inline PDF links should stay editable")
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
	if _, ok := tt.Find("添加链接"); ok {
		t.Fatal("unexpected link action for a PDF attachment")
	}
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

func TestPDFAttachmentToolbarAndCopy(t *testing.T) {
	const file = "2026-年度个人工作总结｜工作概况.pdf"
	const raw = "assets/" + file + "#page=2"
	e, tt := newTester("# 工作总结\n\n" + `<a href="` + raw + `" data-arcmd-link-view="card">工作概况</a>` + "\n\n下一段\n")
	defer tt.Close()
	_, pdf := buildTestPDF(t)
	changeOptions(e, func(o *Options) {
		o.LoadPDF = func(string) (*pdfdoc.Document, uint64, error) { return pdf, 1, nil }
	})
	tt.SetLocale("zh-Hans")
	focus(e, tt)
	hover := func() {
		t.Helper()
		box, _ := tt.Find("文档")
		r := e.rows[1].rect
		tt.MoveTo(ui.Point{X: 5, Y: 5})
		tt.Advance(300 * time.Millisecond)
		tt.MoveTo(ui.Point{X: box.X + r.X + 30, Y: box.Y + r.Y + 24})
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
		if tt.HasText(file) || tt.HasText(raw) || tt.HasText("编辑链接") || tt.HasText("复制链接地址") {
			t.Fatal(tt.Texts())
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	b := e.Doc.Blocks[1]
	leaf, _ := e.Engine.LeafByID(b.ID)
	e.SetSelection(leaf.Start, leaf.End)
	e.EditLink()
	if e.linkOpen {
		t.Fatal("PDF card opened the link editor")
	}
	e.SetSelection(e.Len(), e.Len())
	hover()
	webSnapshot(t, tt, "pdf-attachment-bar")
	for _, label := range []string{"编辑链接", "编辑显示名称", "复制链接地址"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("unexpected PDF toolbar action %q", label)
		}
	}
	copyBtn, ok := tt.Find("复制")
	mode, hasMode := tt.Find("切换 PDF 视图")
	if !ok || !hasMode || copyBtn.W < 48 || copyBtn.X+copyBtn.W > mode.X {
		t.Fatalf("expected a labeled copy button beside the view picker: %+v, %+v", copyBtn, mode)
	}
	tt.MoveTo(ui.Point{X: copyBtn.X + copyBtn.W/2, Y: copyBtn.Y + copyBtn.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasExactText("复制 PDF") {
		t.Fatal("unexpected PDF copy tooltip")
	}
	webSnapshot(t, tt, "pdf-copy-hover")
	click("复制")
	if b.Text() != "工作概况" || !isWebCard(b) || b.Runs[0].Style.Link != raw {
		t.Fatal("copy changed the original card", ExportMarkdown(e.Doc))
	}
	if tt.Clipboard() != file {
		t.Fatal(tt.Clipboard())
	}
	e.SetSelection(e.Len(), e.Len())
	focus(e, tt)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	webSnapshot(t, tt, "pdf-attachment-paste")
	if !tt.HasText("显示为") || !tt.HasText("卡片视图") || !tt.HasText("预览视图") || !tt.HasText("文本视图") {
		t.Fatal(tt.Texts(), ExportMarkdown(e.Doc))
	}
	click("文本视图")
	if len(e.Doc.Blocks) != 4 || !pdfLinkBlock(e.Doc.Blocks[3]) || e.Doc.Blocks[3].Runs[0].Style.Link != raw || e.Doc.Blocks[3].Text() != file || !isWebCard(e.Doc.Blocks[1]) {
		t.Fatal(ExportMarkdown(e.Doc))
	}
	leaf, _ = e.Engine.LeafByID(e.Doc.Blocks[3].ID)
	e.SetSelection(leaf.Start+1, leaf.Start+1)
	e.EditLink()
	if e.linkOpen {
		t.Fatal("PDF text opened the link editor")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if !isPDFEmbed(e.Doc.Blocks[3]) {
		t.Fatal(ExportMarkdown(e.Doc))
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if len(e.Doc.Blocks) != 3 {
		t.Fatal(ExportMarkdown(e.Doc))
	}
	tt.SetClipboard(raw)
	e.SetSelection(e.Len(), e.Len())
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if !strings.HasSuffix(e.Text(), raw) || tt.HasText("显示为") {
		t.Fatal(ExportMarkdown(e.Doc))
	}
}

func TestPDFAttachmentPickerSurvivesCaretScroll(t *testing.T) {
	_, pdf := buildTestPDF(t)
	e, tt := newTester("# Notes\n\n" + strings.Repeat("hello\n\n", 44) + "end")
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	changeOptions(e, func(o *Options) { o.LoadPDF = func(string) (*pdfdoc.Document, uint64, error) { return pdf, 1, nil } })
	focus(e, tt)
	const raw = "assets/report.pdf#page=2"
	e.copyPDF(ImportMarkdown("![Report](" + raw + ")").Blocks[0], raw)
	e.SetSelection(e.Len(), e.Len())
	tt.Key(ui.Cmd, ui.KeyV)
	for range 45 {
		tt.Advance(time.Second / 60)
		tt.Frame()
	}
	webSnapshot(t, tt, "pdf-paste-scroll")
	if !tt.HasText("显示为") || e.Scroll.Y() == 0 {
		t.Fatal(e.Scroll.Y(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("显示为") || !isPDFEmbed(e.Doc.Blocks[len(e.Doc.Blocks)-1]) {
		t.Fatal("dismiss should keep the preview")
	}
}

func TestPDFPartialSelectionStaysInline(t *testing.T) {
	for _, src := range []string{"[Report.pdf](a.pdf)", "See [Report](a.pdf) here"} {
		e, tt := newTester("# Notes\n\n" + src + "\n\nEnd")
		focus(e, tt)
		at := strings.Index(e.Text(), "Report")
		e.SetSelection(at, at+len("Report"))
		tt.Key(ui.Cmd, ui.KeyC)
		e.SetSelection(e.Len(), e.Len())
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Frame()
		if !strings.HasSuffix(e.Text(), "EndReport") || e.web.hover.menu {
			t.Errorf("partial selection became an attachment: %s", ExportMarkdown(e.Doc))
		}
		tt.Close()
	}
}

// A copied PDF keeps the title and view it has in the document. In text it
// is a link like any other; only one on its own offers its views.
func TestPDFCutAndPasteKeepsTitleAndView(t *testing.T) {
	const (
		raw     = "assets/q.pdf#page=2"
		link    = "[季度报告](" + raw + ")"
		card    = `<a href="` + raw + `" data-arcmd-link-view="card">季度报告</a>`
		preview = "![季度报告](" + raw + ")"
	)
	for _, c := range []struct {
		name, src, dst, after, want string
		enter, picker               bool
	}{
		{name: "link in a sentence", src: link, dst: "See here", after: "See ", want: "See " + link + "here"},
		{name: "link in a list item", src: link, dst: "- item", after: "item", want: "- item" + link},
		{name: "link in a cell", src: link, dst: "| A |\n| --- |\n| cell |", after: "cell", want: "| cell" + link + " |"},
		{name: "link on its own", src: link, dst: "End", after: "End", enter: true, want: "End\n\n" + link, picker: true},
		{name: "card on its own", src: card, dst: "End", after: "End", enter: true, want: "End\n\n" + card, picker: true},
		{name: "preview on its own", src: preview, dst: "End", after: "End", enter: true, want: "End\n\n" + preview, picker: true},
		{name: "preview in a sentence", src: preview, dst: "See here", after: "See ", want: "See here\n\n" + preview, picker: true},
	} {
		for _, blocks := range []bool{false, true} {
			if c.src == preview && !blocks {
				continue // Its text is only the caption.
			}
			e, tt := newTester("# Notes\n\n" + c.src + "\n\n" + c.dst + "\n")
			tt.SetLocale("zh-Hans")
			focus(e, tt)
			b := e.Doc.Blocks[1]
			if blocks {
				e.SelectBlocks(b.ID, b.ID)
			} else {
				l, _ := e.Engine.LeafByID(b.ID)
				e.SetSelection(l.Start, l.End)
			}
			tt.Key(ui.Cmd, ui.KeyX)
			tt.Frame()
			if c.src == link && tt.Clipboard() != "季度报告" {
				t.Errorf("%s, blocks %v: other apps get %q", c.name, blocks, tt.Clipboard())
			}
			at := strings.Index(e.Text(), c.after) + len(c.after)
			e.SetSelection(at, at)
			if c.enter {
				tt.Key(0, ui.KeyEnter)
			}
			tt.Key(ui.Cmd, ui.KeyV)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			got := ExportMarkdown(e.Doc)
			if !strings.HasSuffix(got, c.want+"\n") || strings.Count(got, "q.pdf") != 1 {
				t.Errorf("%s, blocks %v:\n%s", c.name, blocks, got)
			}
			if e.web.hover.menu != c.picker || tt.HasText("卡片视图") != c.picker {
				t.Errorf("%s, blocks %v: picker %v, texts %v", c.name, blocks, e.web.hover.menu, tt.Texts())
			}
			if err := e.Doc.Validate(); err != nil {
				t.Errorf("%s, blocks %v: %v", c.name, blocks, err)
			}
			webSnapshot(t, tt, "pdf-cut-"+strings.ReplaceAll(c.name, " ", "-"))
			tt.Close()
		}
	}
}

// The picker of a pasted PDF does not hold up typing, as with a web link.
func TestPDFPastePicker(t *testing.T) {
	const raw = "assets/q.pdf#page=2"
	for view, src := range map[string]string{
		"text":    "[季度报告](" + raw + ")",
		"card":    `<a href="` + raw + `" data-arcmd-link-view="card">季度报告</a>`,
		"preview": "![季度报告](" + raw + ")",
	} {
		t.Run(view, func(t *testing.T) { testPDFPastePicker(t, src, raw) })
	}
}

func testPDFPastePicker(t *testing.T, src, raw string) {
	e, tt := newTester("# Notes\n\n" + src + "\n\n" + strings.Repeat("hello\n\n", 44) + "End\n")
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	focus(e, tt)
	b := e.Doc.Blocks[1]
	e.SelectBlocks(b.ID, b.ID)
	tt.Key(ui.Cmd, ui.KeyX)
	paste := func() {
		t.Helper()
		e.SetSelection(e.Len(), e.Len())
		tt.Key(0, ui.KeyEnter)
		tt.Key(ui.Cmd, ui.KeyV)
		// Revealing the caret scrolls the page under the picker.
		for range 45 {
			tt.Advance(time.Second / 60)
			tt.Frame()
		}
		if e.Scroll.Y() == 0 || !tt.HasText("卡片视图") {
			t.Fatal(e.Scroll.Y(), tt.Texts())
		}
	}
	paste()
	blocks := len(e.Doc.Blocks)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(e.Doc.Blocks) != blocks+1 || tt.HasText("卡片视图") {
		t.Fatal("Enter should close the picker and start a new line", ExportMarkdown(e.Doc))
	}
	tt.Type("Next")
	tt.Frame()
	if got := ExportMarkdown(e.Doc); !strings.HasSuffix(got, src+"\n\nNext\n") {
		t.Fatal(got)
	}
	paste()
	if err := tt.Click("预览视图"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if last := e.Doc.Blocks[len(e.Doc.Blocks)-1]; !isPDFEmbed(last) || last.URL != raw {
		t.Fatal(ExportMarkdown(e.Doc))
	}
}

func TestPDFInlineBrowsingFollowsFile(t *testing.T) {
	_, before := buildTestPDF(t)
	_, after := buildTestPDF(t)
	doc, rev := before, uint64(1)
	e, tt := newTester("# Notes\n\n![Report](a.pdf)\n")
	defer tt.Close()
	changeOptions(e, func(o *Options) {
		o.LoadPDF = func(string) (*pdfdoc.Document, uint64, error) { return doc, rev, nil }
	})
	tt.Frame()
	id := e.Doc.Blocks[1].ID
	e.BrowsePDFBlock(id)
	tt.Frame()
	if v := e.pdfs[id]; v == nil || v.Doc != before {
		t.Fatal("the PDF did not open in place")
	}
	doc, rev = after, 2
	e.invalidate()
	tt.Frame()
	if v := e.pdfs[id]; v == nil || v.Doc != after {
		t.Fatal("the page still shows the PDF as it was before the file changed")
	}
}
