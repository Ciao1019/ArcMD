package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestBlankLinesNewDocEnterSaveReopenAndPasteNoTrailingGhost(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()

	// 1. Cmd+N -> type title -> Enter -> write body with blank lines -> Cmd+S.
	// Pressing Enter at the end of the new doc's title must enter the waiting
	// template body paragraph instead of leaving an orphaned trailing blank line.
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if a.doc == nil {
		t.Fatal("Cmd+N did not open a new document")
	}
	tt.Type("空白测试")
	tt.Key(0, ui.KeyEnter)
	tt.Type("段落 A")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Type("段落 B")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Type("段落 C")
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	rel := a.doc.rel
	disk, err := vault.Read(sp.Root, rel)
	if err != nil {
		t.Fatalf("vault.Read(%q): %v", rel, err)
	}
	want := "# 空白测试\n\n段落 A\n\n\n段落 B\n\n\n\n段落 C\n"
	if disk != want {
		t.Fatalf("new doc saved markdown:\n got: %q\nwant: %q", disk, want)
	}

	// Reopening from disk preserves the exact block structure and no ghost trailing block.
	a.open(rel)
	tt.Frame()
	if got := len(a.doc.ed.Doc.Blocks); got != 7 {
		t.Fatalf("reopened block count = %d; want 7", got)
	}
	if last := a.doc.ed.Doc.Blocks[len(a.doc.ed.Doc.Blocks)-1]; last.Text() != "段落 C" {
		t.Fatalf("last block = %q; want 段落 C", last.Text())
	}

	// 2. Cmd+N -> type title -> Enter x2 -> type body -> Cmd+S preserves 1 blank line after title.
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Type("标题后留白")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Type("首段正文")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	disk2, err := vault.Read(sp.Root, a.doc.rel)
	if err != nil {
		t.Fatalf("vault.Read(%q): %v", a.doc.rel, err)
	}
	want2 := "# 标题后留白\n\n\n首段正文\n"
	if disk2 != want2 {
		t.Fatalf("title + Enter x2 saved markdown:\n got: %q\nwant: %q", disk2, want2)
	}

	// 3. Pressing Enter at the end of the title on an existing document that already
	// has content ([heading, empty, body]) still inserts an additional blank line.
	hLeaf := a.doc.ed.Doc.Leaves()[0]
	a.doc.ed.SetSelection(hLeaf.End, hLeaf.End)
	a.doc.ed.RequestFocus = true
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	disk2More, err := vault.Read(sp.Root, a.doc.rel)
	if err != nil {
		t.Fatalf("vault.Read(%q): %v", a.doc.rel, err)
	}
	want2More := "# 标题后留白\n\n\n\n首段正文\n"
	if disk2More != want2More {
		t.Fatalf("Enter at end of heading with body:\n got: %q\nwant: %q", disk2More, want2More)
	}

	// 4. Copy paragraphs with blank line -> Cmd+N -> type title -> Enter -> Cmd+V -> Cmd+S.
	// Pasting into a new doc after Enter must not leave a trailing ghost blank line.
	a.open(rel)
	tt.Frame()
	leaves := a.doc.ed.Doc.Leaves()
	// Select from start of "段落 A" (leaf 1) through end of "段落 B" (leaf 3).
	a.doc.ed.SetSelection(leaves[1].Start, leaves[3].End)
	a.doc.ed.RequestFocus = true
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	tt.Type("粘贴目标")
	tt.Key(0, ui.KeyEnter)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	disk3, err := vault.Read(sp.Root, a.doc.rel)
	if err != nil {
		t.Fatalf("vault.Read(%q): %v", a.doc.rel, err)
	}
	want3 := "# 粘贴目标\n\n段落 A\n\n\n段落 B\n"
	if disk3 != want3 {
		t.Fatalf("new doc paste saved markdown:\n got: %q\nwant: %q", disk3, want3)
	}
}
