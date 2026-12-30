package app

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// clickLast ⌘-clicks the [[link]] that ends the open document.
func clickLast(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	ed := a.doc.ed
	leaves := ed.Doc.Leaves()
	at := leaves[len(leaves)-1].Start + 3
	r, _, ok := ed.BoundsForRange(ui.TextInputRange{Start: at, End: at})
	surface, found := tt.Find("文档")
	if !ok || !found {
		t.Fatal("missing link bounds")
	}
	pt := ui.Point{X: surface.X + r.X + 2, Y: surface.Y + r.Y + r.H/2}
	tt.Press(pt, ui.Cmd)
	tt.Release(pt)
	settle(tt)
}

// A file cannot have a question mark or a colon in its name, a [[link]] can.
// The link opens the document that it made before, not another one each time.
func TestLinkToANameNoFileCanHaveMakesOneDocument(t *testing.T) {
	for _, name := range []string{"What is Go?", "ADR 7: Storage"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			writePage(t, a, "Note.md", "# Note\n\n[["+name+"]]\n")
			var opened []string
			for range 3 {
				a.open("Note.md")
				settle(tt)
				clickLast(t, a, tt)
				opened = append(opened, a.doc.rel)
			}
			if opened[1] != opened[0] || opened[2] != opened[0] {
				docs, _ := vault.List(root(a))
				t.Errorf("three clicks on [[%s]] opened %q; the space has %v", name, opened, docs)
			}
		})
	}
}

// The same with a document that has its name from its title.
func TestLinkToATitleNoFileCanHave(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Note.md", "# Note\n\n[[What is Go?]]\n")
	a.newDoc("")
	tt.Frame()
	tt.Type("What is Go?")
	saveSettle(tt)
	made := a.doc.rel
	if !strings.HasPrefix(a.doc.ed.Doc.PlainText(), "What is Go?") {
		t.Fatalf("%q", a.doc.ed.Doc.PlainText())
	}
	a.open("Note.md")
	settle(tt)
	clickLast(t, a, tt)
	if a.doc.rel != made {
		t.Errorf("[[What is Go?]] opened a new %q, not %q with that title", a.doc.rel, made)
	}
}

// A link in a whiteboard makes one document as well.
func TestBoardLinkToANameNoFileCanHaveMakesOneDocument(t *testing.T) {
	a, tt := newTestApp(t)
	a.newWhiteboard("")
	settle(tt)
	board := a.doc
	if !board.isWhiteboard() {
		t.Fatalf("%q is not a whiteboard", board.rel)
	}
	var opened []string
	for range 2 {
		a.open(board.rel)
		settle(tt)
		a.openWikiFromBoard(a.doc, "What is Go?", false)
		settle(tt)
		opened = append(opened, a.doc.rel)
	}
	if opened[0] == board.rel || opened[1] != opened[0] {
		t.Errorf("the link opened %q", opened)
	}
}
