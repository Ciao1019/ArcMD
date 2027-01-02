package app

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func peekTestApp(t *testing.T) (*App, *ui.Tester) {
	a, tt := newTestApp(t)
	writePage(t, a, "调研.md", "# 用户调研\n\n访谈记录 · 第三组\n\n## 阅读体验\n\n读者希望查完引用后，能回到刚才读到的那一行。\n\n- 保留原来的光标位置\n- 关闭预览后继续写作\n")
	writePage(t, a, "方案.md", "# 产品设计方案\n\n参见 [[调研]] 的访谈记录。\n\n原始数据[^1]，供设计评审使用。\n\n[研究资料](资料.zip)\n\n[^1]: 样本包含 12 位读者。")
	a.open("方案.md")
	settle(tt)
	return a, tt
}

func linkPoint(t *testing.T, tt *ui.Tester, d *document, at int) ui.Point {
	t.Helper()
	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing surface")
	}
	r, _, ok := d.ed.BoundsForRange(ui.TextInputRange{Start: at, End: at})
	if !ok {
		t.Fatal("missing text")
	}
	return ui.Point{X: b.X + r.X + 2, Y: b.Y + r.Y + r.H/2}
}

func clickPeek(t *testing.T, a *App, tt *ui.Tester, leaf, offset int) *linkPeek {
	t.Helper()
	pt := linkPoint(t, tt, a.doc, a.doc.ed.Doc.Leaves()[leaf].Start+offset)
	tt.ClickAt(pt)
	settle(tt)
	if a.linkPeek == nil {
		t.Fatalf("no peek at %v: %q", pt, tt.Texts())
	}
	return a.linkPeek
}

func TestLinkPeekPinned(t *testing.T) {
	for _, act := range []string{"Escape", "在分屏中打开", "打开为整页"} {
		t.Run(act, func(t *testing.T) {
			a, tt := peekTestApp(t)
			d := a.doc
			a.togglePin(d.space, d.rel)
			d.ed.Focus()
			d.ed.SetSelection(d.ed.Len()-4, d.ed.Len()-1)
			settle(tt)
			v, h := d.ed.Version(), len(a.history)
			p := clickPeek(t, a, tt, 1, 6)
			if p.doc == nil || p.doc.rel != "调研.md" || a.doc != d || len(a.history) != h || d.ed.Version() != v {
				t.Fatal("peek navigated or changed source")
			}
			if act == "Escape" {
				tt.Key(0, ui.KeyEscape)
			} else if err := tt.Click(act); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.linkPeek != nil || a.residentDocument(d.space.ID, d.rel) != d || !inPins(d.space, d.rel) {
				t.Fatal("pinned source lost or peek stayed open")
			}
			if d.ed.Anchor != d.ed.Len()-4 || d.ed.Caret != d.ed.Len()-1 {
				t.Fatalf("selection moved: %v:%v", d.ed.Anchor, d.ed.Caret)
			}
			if act == "Escape" {
				if a.doc != d || !d.ed.Focused() || a.residentDocument(d.space.ID, "调研.md") != nil {
					t.Fatalf("focus or residency: %v %v", a.doc.rel, d.ed.Focused())
				}
				tt.Type("🍎")
				tt.Frame()
				if !strings.Contains(d.ed.Text(), "🍎") {
					t.Fatal("keyboard not restored")
				}
			} else if a.doc != p.doc || (act == "在分屏中打开") != (a.split != nil) {
				t.Fatal("promotion lost target")
			}
		})
	}
}

func TestLinkPeekFootnote(t *testing.T) {
	a, tt := peekTestApp(t)
	p := clickPeek(t, a, tt, 2, 4)
	if p.target.Footnote == "" || !tt.HasText("样本包含 12 位读者。") {
		t.Fatalf("no footnote %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.linkPeek != nil {
		t.Fatal("escape did not close footnote")
	}
}

func TestLinkPeekAttachment(t *testing.T) {
	a, tt := peekTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "资料.zip"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	p := clickPeek(t, a, tt, 3, 2)
	if p.file == "" || p.doc != nil {
		t.Fatal("not a file")
	}
	tt.ClickAt(ui.Point{X: 26, Y: 254})
	settle(tt)
	if a.linkPeek != nil || a.doc.rel != "方案.md" {
		t.Fatal("click outside navigated")
	}
}

func TestLinkPeekEdit(t *testing.T) {
	a, tt := peekTestApp(t)
	p := clickPeek(t, a, tt, 1, 6)
	d := p.doc
	d.ed.SetSelection(d.ed.Len(), d.ed.Len())
	d.ed.Focus()
	tt.Frame()
	tt.Type("补充🍎")
	tt.Frame()
	if !strings.Contains(d.text(), "补充🍎") {
		t.Fatal("not editable")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	text, err := vault.Read(root(a), "调研.md")
	if a.linkPeek != nil || err != nil || !strings.Contains(text, "补充🍎") {
		t.Fatalf("not saved: %v %s", err, text)
	}
}

func TestLinkPeekDrag(t *testing.T) {
	a, tt := peekTestApp(t)
	pos := a.doc.ed.Doc.Leaves()[1].Start + 6
	pt := linkPoint(t, tt, a.doc, pos)
	tt.Press(pt, 0)
	pt.X += 75
	tt.MoveTo(pt)
	tt.Release(pt)
	settle(tt)
	if a.linkPeek != nil || a.doc.ed.Anchor == a.doc.ed.Caret {
		t.Fatal("drag must select")
	}
}

func TestLinkPeekSnapshot(t *testing.T) {
	dir := os.Getenv("ARCMD_SNAPSHOT")
	if dir == "" {
		t.Skip()
	}
	for _, test := range []struct {
		name string
		dark bool
		w, h float32
		foot bool
	}{{"light", false, 1200, 760, false}, {"dark", true, 1100, 710, false}, {"narrow", false, 540, 420, false}, {"footnote", false, 980, 620, true}} {
		a, tt := peekTestApp(t)
		theme := alwaysLight
		if test.dark {
			theme = alwaysDark
		}
		a.doc.space.Theme = &theme
		tt.Resize(test.w, test.h)
		settle(tt)
		if test.foot {
			clickPeek(t, a, tt, 2, 4)
		} else {
			a.peekLink(a.doc, editor.PeekTarget{Wiki: "调研"})
			settle(tt)
		}
		tt.Advance(400 * time.Millisecond)
		writePNG(t, filepath.Join(dir, "link-peek-"+test.name+".png"), tt.Image())
	}
}

func TestLinkPeekScrolled(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Target.md", fillerParagraphs(40)+"## Here\n\n"+fillerParagraphs(30))
	writePage(t, a, "Long.md", fillerParagraphs(18)+"Read [[Target#Here|details]] now.\n\n"+fillerParagraphs(35))
	a.open("Long.md")
	settle(tt)
	d := a.doc
	ed := d.ed
	pos := ed.Doc.Leaves()[18].Start
	ed.Focus()
	ed.SetSelection(pos, pos)
	settle(tt)
	r, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: pos, End: pos})
	ed.Scroll.SetY(r.Y - 260)
	settle(tt)
	y := ed.Scroll.Y()
	if y <= 0 {
		t.Fatal("source did not scroll")
	}
	p := clickPeek(t, a, tt, 18, 10)
	if p.target.Heading != "Here" || p.doc.ed.Scroll.Y() <= 0 {
		t.Fatalf("heading not shown: %q %f", p.target.Heading, p.doc.ed.Scroll.Y())
	}
	p.doc.ed.Scroll.SetY(80)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if ed.Anchor != pos || ed.Caret != pos || ed.Scroll.Y() != y || a.linkPeek != nil {
		t.Fatalf("wanted %d at %f, got %d:%d at %f", pos, y, ed.Anchor, ed.Caret, ed.Scroll.Y())
	}
}

func TestLinkPeekUnsaved(t *testing.T) {
	a, tt := peekTestApp(t)
	a.prefs.NoAutosave = true
	p := clickPeek(t, a, tt, 1, 6)
	d := p.doc
	d.ed.SetSelection(d.ed.Len(), d.ed.Len())
	d.ed.Focus()
	tt.Frame()
	tt.Type("unsaved text")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.unsaved.open || a.linkPeek != p {
		t.Fatal("missing save prompt")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.linkPeek != p || !p.doc.hasUnsavedChanges() {
		t.Fatal("cancelling lost edits")
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("不保存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.linkPeek != nil || a.residentDocument(d.space.ID, d.rel) != nil {
		t.Fatal("discard left peek open")
	}
}

func TestLinkPeekFiles(t *testing.T) {
	for _, kind := range []string{"image", "pdf", "md", "self"} {
		t.Run(kind, func(t *testing.T) {
			a, tt := newTestApp(t)
			var data []byte
			var name, link string
			switch kind {
			case "image":
				name = "test.png"
				data = encodeSolidPNG(t, 220, 110, color.RGBA{100, 90, 80, 255})
				link = "![sample](test.png)"
			case "pdf":
				name = "test.pdf"
				data = buildBlankPDF(t, 3)
				link = "![sample](test.pdf#page=2)"
			case "md":
				name = "test.md"
				data = []byte("hello")
				link = "Read [sample](test.md)"
			case "self":
				link = "Read [[From]]"
			}
			if name != "" {
				if err := os.WriteFile(filepath.Join(root(a), name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			writePage(t, a, "From.md", "# From\n\n"+link+"\n\nEnd")
			a.open("From.md")
			settle(tt)
			d := a.doc
			d.ed.SetSelection(2, 2)
			d.ed.Focus()
			settle(tt)
			switch kind {
			case "image", "pdf":
				label := "查看图片：" + name
				if kind == "pdf" {
					label = "PDF: " + name + "#page=2"
				}
				if err := tt.Click(label); err != nil {
					t.Fatalf("%v: %q", err, tt.Texts())
				}
				settle(tt)
			default:
				clickPeek(t, a, tt, 1, 7)
			}
			p := a.linkPeek
			if p == nil || a.doc != d || d.ed.Caret != 2 {
				t.Fatalf("bad peek %v, caret %d", p != nil, d.ed.Caret)
			}
			if kind == "pdf" && (p.doc == nil || !p.doc.isPDF() || p.doc.pdf == nil || p.doc.pdf.CurrentPage != 1) {
				t.Fatal("missing PDF viewer")
			}
			if kind == "image" && (!p.target.Image || p.file == "") {
				t.Fatal("no image")
			}
			if kind == "self" && p.snapshot == nil {
				t.Fatal("mounted the source twice")
			}
			if err := tt.Click("在分屏中打开"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if kind == "self" || kind == "image" {
				if a.peekBeside != p || a.doc != d || a.split != nil {
					t.Fatal("no companion pane")
				}
				if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
					writePNG(t, filepath.Join(dir, "link-peek-side-"+kind+".png"), tt.Image())
				}
				if err := tt.Click("关闭预览"); err != nil {
					t.Fatalf("%v %v", err, center(t, tt, "关闭预览"))
				}
				settle(tt)
			} else if a.split == nil || a.doc != p.doc {
				t.Fatal("missing split")
			}
		})
	}
}

func TestLinkPeekImageViewer(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "sample.png"), encodeSolidPNG(t, 180, 100, color.RGBA{12, 23, 34, 255}), 0600); err != nil {
		t.Fatal(err)
	}
	writePage(t, a, "Photo.md", "# Album\n\n![sample](sample.png)")
	a.open("Photo.md")
	settle(tt)
	if err := tt.Click("查看图片：sample.png"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("打开为整页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.linkPeek != nil || !a.doc.ed.ImageViewerOpen() {
		t.Fatal("full image viewer did not open")
	}
}

func TestLinkPeekAttachmentActions(t *testing.T) {
	a, tt := peekTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "资料.zip"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	opened := ""
	a.openPath = func(path string) { opened = path }
	p := clickPeek(t, a, tt, 3, 2)
	if opened != "" {
		t.Fatal("attachment opened without confirmation")
	}
	if err := tt.Click("用默认应用打开"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if opened != p.file || a.linkPeek != nil {
		t.Fatal("wrong system target")
	}
	clickPeek(t, a, tt, 3, 2)
	if err := tt.Click("编辑链接"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.linkPeek != nil || !tt.HasText("链接地址") {
		t.Fatal("link editing unavailable")
	}
}

func TestLinkPeekMissing(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Index.md", "Read [[Missing]]")
	a.open("Index.md")
	settle(tt)
	clickPeek(t, a, tt, 0, 9)
	if !tt.HasText("尚未创建这篇笔记") {
		t.Fatal("missing note not indicated")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, err := os.Stat(filepath.Join(root(a), "Missing.md")); !os.IsNotExist(err) {
		t.Fatal("preview created a note")
	}
}

func TestLinkPeekImageEscape(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "photo.png"), encodeSolidPNG(t, 180, 100, color.RGBA{12, 23, 34, 255}), 0600); err != nil {
		t.Fatal(err)
	}
	writePage(t, a, "Photo.md", "# Album\n\n![sample](photo.png)")
	a.open("Photo.md")
	settle(tt)
	ed := a.doc.ed
	ed.SetSelection(2, 2)
	ed.Focus()
	settle(tt)
	if err := tt.Click("查看图片：photo.png"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.linkPeek == nil {
		t.Fatal("missing image preview")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.linkPeek != nil || ed.Caret != 2 || ed.Anchor != 2 || !ed.Focused() {
		t.Fatalf("image dismissal: caret %d anchor %d focused %v", ed.Caret, ed.Anchor, ed.Focused())
	}
	tt.Type("图")
	tt.Frame()
	if !strings.Contains(ed.Text(), "Al图bum") {
		t.Fatal("keyboard not restored after closing image")
	}
}

func TestLinkPeekFootnoteActions(t *testing.T) {
	a, tt := peekTestApp(t)
	p := clickPeek(t, a, tt, 2, 4)
	if err := tt.Click("在分屏中打开"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.peekBeside != p || a.doc != p.from {
		t.Fatal("missing footnote beside original")
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	p = clickPeek(t, a, tt, 2, 4)
	if err := tt.Click("打开为整页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	ed := a.doc.ed
	if a.linkPeek != nil || ed.LeafAt(ed.Caret).Block.ID != p.target.Footnote || !ed.ReturnFootnote() || ed.Caret != p.target.Reference {
		t.Fatal("footnote jump did not preserve return path")
	}
}
