package editor

import (
	"testing"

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
