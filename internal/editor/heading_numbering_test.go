package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHeadingNumbersFollowSections(t *testing.T) {
	const body = "# Title\n\n## Intro\n\n## Method\n\n### Materials\n\n### Tests\n\n##### Samples\n"
	e := New("---\narcmd-heading-numbering: true\n---\n\n" + body)
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: c.Size().Get().Width, Theme: c.Theme(), Outline: true, SetOutline: func(bool) {}})
	}, 1400, 720)
	tt.Frame()

	assertHeading := func(index int, label string, numbered bool) {
		t.Helper()
		if !tt.HasText(label) {
			t.Fatalf("outline missing %q: %v", label, tt.Texts())
		}
		b := e.Doc.Blocks[index]
		r := e.indexedRow(e.rowIDs[b.ID])
		if got := r.x > r.rect.X; got != numbered {
			t.Fatalf("body heading %q: reserved number space = %v, want %v", b.VisibleText(), got, numbered)
		}
	}
	assertHeading(0, "Title", false)
	assertHeading(3, "2.1 Materials", true)
	assertHeading(4, "2.2 Tests", true)
	assertHeading(5, "2.2.1 Samples", true)
	if got := ExportMarkdown(e.Doc); got != "---\narcmd-heading-numbering: true\n---\n\n"+body {
		t.Fatalf("numbering rewrote heading source: %q", got)
	}

	e.Engine.MoveSection(e.Doc.Blocks[2].ID, e.Doc.Blocks[1].ID)
	e.sync()
	e.invalidate()
	tt.Frame()
	assertHeading(2, "1.1 Materials", true)
	assertHeading(4, "1.2.1 Samples", true)

	leaf, _ := e.Engine.LeafByID(e.Doc.Blocks[2].ID)
	e.ReplaceText(&ui.TextInputRange{Start: leaf.Start, End: leaf.End}, "")
	tt.Frame()
	empty := e.indexedRow(e.rowIDs[leaf.Block.ID])
	if empty.x != empty.rect.X {
		t.Fatal("empty heading still reserves number space")
	}
	assertHeading(3, "1.1 Tests", true)
}
