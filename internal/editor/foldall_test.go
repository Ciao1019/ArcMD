package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// FoldAllCodeBlocks folds every open code block, and unfolds them all once every
// one is folded. A diagram keeps its own view, and the fold is stored on the
// block's Folded flag so .arcmd JSON encoding preserves it.
func TestFoldAllCodeBlocksFoldsAndRemembers(t *testing.T) {
	goBlock := document.NewBlock("code", "fmt.Println(1)")
	goBlock.Language = "go"
	pyBlock := document.NewBlock("code", "print(2)")
	pyBlock.Language = "python"
	diagram := document.NewBlock("code", "graph TD")
	diagram.Language = "mermaid"
	doc := document.New()
	doc.Blocks = []*document.Block{goBlock, pyBlock, diagram, document.NewBlock("paragraph", "text")}

	e := FromOwnedDocument(doc)
	e.FoldAllCodeBlocks()
	if !goBlock.Folded || !pyBlock.Folded {
		t.Fatalf("code blocks not folded: go %v, python %v", goBlock.Folded, pyBlock.Folded)
	}
	if diagram.Folded {
		t.Fatal("a diagram was folded")
	}

	// Everything foldable is folded, so the same command opens them again.
	e.FoldAllCodeBlocks()
	if goBlock.Folded || pyBlock.Folded {
		t.Fatal("the second call did not unfold")
	}

	e.FoldAllCodeBlocks()
	encoded, err := e.Doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := document.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Blocks[0].Folded || !again.Blocks[1].Folded || again.Blocks[2].Folded {
		t.Fatalf("reopened folds: go %v, python %v, diagram %v", again.Blocks[0].Folded, again.Blocks[1].Folded, again.Blocks[2].Folded)
	}
}

// A file with no code block is left as it is.
func TestFoldAllCodeBlocksDoesNothingWithoutCode(t *testing.T) {
	doc := document.New()
	doc.Blocks = []*document.Block{document.NewBlock("paragraph", "only text")}
	e := FromOwnedDocument(doc)
	e.FoldAllCodeBlocks()
	if doc.Blocks[0].Folded {
		t.Fatal("a paragraph was folded")
	}
}

// What is read stays where it is on the screen, in every frame, while the cards
// above it fold and open: on short pages, on long ones that measure only the
// blocks that show, and inside a quote. It is the first text in view, also below
// the end of a card, or the text with the caret further down.
func TestFoldAllCodeBlocksStaysAtWhatIsRead(t *testing.T) {
	code := "```go\n" + strings.Repeat("fmt.Println(1)\n", 12) + "```\n\n"
	sections := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "Text %d\n\n%s", i, code)
		}
		return b.String()
	}
	quoted := "> " + strings.ReplaceAll(strings.TrimSpace(code), "\n", "\n> ") + "\n>\n> Quoted\n\n"
	for _, tc := range []struct{ name, text, read string }{
		{"short page", sections(20), "Text 3"}, // moves little enough for blocks to slide
		{"long page", sections(virtualizeLeafThreshold), "Text 400"},
		{"in a quote", sections(3) + quoted + sections(5), "Quoted"},
	} {
		for _, want := range []float32{-4, 30, 300} {
			t.Run(fmt.Sprintf("%s at %v", tc.name, want), func(t *testing.T) {
				e, tt := newTester(tc.text)
				id := ""
				for _, l := range e.Doc.Leaves() {
					if l.Block.Text() == tc.read {
						id = l.Block.ID
						if want == 300 {
							e.SetSelection(l.Start, l.Start)
							tt.Frame()
						}
					}
				}
				for range 3 { // blocks above are measured as they come into view
					e.SetScrollYImmediate(e.indexedRow(e.rowIDs[id]).rect.Y - want)
					tt.Advance(time.Second)
					tt.Frame()
				}
				for _, run := range []string{"folding", "opening"} {
					scroll := e.Scroll.Y()
					e.FoldAllCodeBlocks()
					for frame := range 12 {
						tt.Frame()
						if got := drawnAt(e, id); abs32(got-want) > 1 {
							t.Fatalf("%s moved %q from %v to %v in frame %d", run, tc.read, want, got, frame)
						}
						tt.Advance(20 * time.Millisecond)
					}
					if abs32(e.Scroll.Y()-scroll) < 100 {
						t.Fatalf("%s should have changed the page above %q", run, tc.read)
					}
				}
			})
		}
	}
}

// A card that folds while the view is inside it stays in view.
func TestFoldAllCodeBlocksShowsTheCardBeingRead(t *testing.T) {
	text := strings.Repeat("Text\n\n", 40)
	e, tt := newTester(text + "```go\n" + strings.Repeat("fmt.Println(1)\n", 100) + "```\n\n" + text)
	id := e.Doc.Blocks[40].ID
	e.SetScrollYImmediate(e.indexedRow(e.rowIDs[id]).rect.Y + 1000)
	tt.Advance(time.Second)
	tt.Frame()
	for _, run := range []string{"folding", "opening"} {
		e.FoldAllCodeBlocks()
		for frame := range 12 {
			tt.Frame()
			if got := drawnAt(e, id); abs32(got) > 1 {
				t.Fatalf("%s left the card %v from the top of the view in frame %d", run, got, frame)
			}
			tt.Advance(20 * time.Millisecond)
		}
	}
}

// drawnAt is where the text of block id is drawn in the view, its slide included.
func drawnAt(e *Editor, id string) float32 {
	r := *e.indexedRow(e.rowIDs[id])
	_, dy := e.visualOffset(r)
	return r.rect.Y + dy - e.Scroll.Y()
}

// The caret inside a card does not open it again, and the card's language picker
// does not stay behind.
func TestFoldAllCodeBlocksAroundTheCaret(t *testing.T) {
	e, tt := newTester("before\n\n```go\none\ntwo\n```\n\nafter")
	focus(e, tt)
	code := e.Doc.Blocks[1]
	leaf, _ := e.Engine.LeafByID(code.ID)
	e.SetSelection(leaf.Start+2, leaf.Start+2)
	tt.Frame()
	e.toggleLangPicker(code.ID, codeLanguagePillRect(findCodeDecoration(t, e, code.ID), false))
	tt.Frame()
	if !e.langOpen {
		t.Fatal("the language picker is not open")
	}
	e.FoldAllCodeBlocks()
	settleFrames(tt, 5)
	if !code.Folded || e.langOpen || e.Caret != leaf.Start+2 {
		t.Fatalf("folded %v, picker open %v, caret %d; want folded, closed, %d", code.Folded, e.langOpen, e.Caret, leaf.Start+2)
	}
}

// Code inside a folded section does not take a run in which nothing seems to
// happen. With no card in sight, all of the code counts.
func TestFoldAllCodeBlocksGoesByWhatShows(t *testing.T) {
	e, tt := newTester("Text\n\n```go\nshown\n```\n\n## Section\n\n```go\nhidden\n```")
	shown, section, hidden := e.Doc.Blocks[1], e.Doc.Blocks[2], e.Doc.Blocks[3]
	e.ToggleCodeFold(shown.ID)
	e.toggleFold(section.ID)
	tt.Frame()
	if !shown.Folded || hidden.Folded || e.HiddenBlocks()[hidden.ID] == "" {
		t.Fatal("the page should show one folded card, and hide open code")
	}
	e.FoldAllCodeBlocks()
	if shown.Folded {
		t.Fatal("the only card that shows did not open")
	}

	e, tt = newTester("## Section\n\n```go\nhidden\n```")
	section, hidden = e.Doc.Blocks[0], e.Doc.Blocks[1]
	e.toggleFold(section.ID)
	tt.Frame()
	for _, want := range []bool{true, false} {
		e.FoldAllCodeBlocks()
		if hidden.Folded != want {
			t.Fatalf("hidden code folded: %v, want %v", hidden.Folded, want)
		}
	}
}
