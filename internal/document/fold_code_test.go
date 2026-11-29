package document

import "testing"

func TestCodeBlockFoldNeverHidesSiblings(t *testing.T) {
	d := New()
	code := NewBlock("code", "package main\nfunc main() {}")
	code.Language = "go"
	plain := NewBlock("code", "hello")
	after := NewBlock("paragraph", "still visible")
	indentedAfter := NewBlock("paragraph", "indented sibling")
	indentedAfter.Indent = 2
	d.Blocks = []*Block{code, plain, after, indentedAfter}

	e := NewEngine(d)
	for _, b := range []*Block{code, plain} {
		if !e.Doc.CanFold(b.ID) || !e.Doc.FoldableBlocks()[b.ID] {
			t.Fatalf("expected code block %q (%q) to be foldable", b.ID, b.Language)
		}
	}

	e.ToggleFold(code.ID)
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("expected code block to fold")
	}
	hidden := e.Doc.HiddenBlocks()
	if len(hidden) != 0 {
		t.Fatalf("folded code block must never hide sibling blocks, got hidden=%v", hidden)
	}

	// Encode / Decode round-trip preserves Folded on code blocks.
	encoded, err := e.Doc.Encode()
	if err != nil {
		t.Fatalf("encode folded code block: %v", err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatalf("decode folded code block: %v", err)
	}
	if !decoded.Blocks[0].Folded || decoded.Blocks[1].Folded {
		t.Fatalf("unexpected decoded fold states: %v, %v", decoded.Blocks[0].Folded, decoded.Blocks[1].Folded)
	}

	// Editing another block and Undo/Redo preserve code fold state without ToggleFold polluting undo.
	if e.CanUndo() {
		t.Fatal("ToggleFold must not record an undo entry")
	}
	end := Len(e.Doc.PlainText())
	e.Replace(end, end, "!")
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("editing sibling block cleared code fold")
	}
	e.Undo()
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("undo lost code fold")
	}
	e.Redo()
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("redo lost code fold")
	}
}

func TestMermaidAndWhiteboardCodeBlocksDoNotFold(t *testing.T) {
	for _, lang := range []string{"mermaid", "Mermaid", "excalidraw", "whiteboard"} {
		d := New()
		b := NewBlock("code", "graph TD\nA-->B")
		b.Language = lang
		d.Blocks = []*Block{b}
		e := NewEngine(d)
		if e.Doc.CanFold(b.ID) || e.Doc.FoldableBlocks()[b.ID] {
			t.Fatalf("language %q must not be foldable", lang)
		}
		e.ToggleFold(b.ID)
		if e.Doc.Blocks[0].Folded {
			t.Fatalf("ToggleFold must ignore %q block", lang)
		}
		b.Folded = true
		if err := d.Validate(); err == nil {
			t.Fatalf("Validate must reject folded %q code block", lang)
		}
	}

	// Switching a folded Go code block to mermaid automatically clears Folded.
	d := New()
	code := NewBlock("code", "graph TD\nA-->B")
	code.Language = "go"
	d.Blocks = []*Block{code}
	e := NewEngine(d)
	e.ToggleFold(code.ID)
	if !e.Doc.Blocks[0].Folded {
		t.Fatal("expected Go code block to fold")
	}
	e.SetLanguage(code.ID, "mermaid")
	if e.Doc.Blocks[0].Folded {
		t.Fatal("switching language to mermaid should clear Folded")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatalf("document invalid after language switch: %v", err)
	}
}

func TestRevealUnfoldsCodeBlockAndEnclosingHeading(t *testing.T) {
	d := New()
	h := &Block{ID: NewID(), Kind: "heading", Level: 1, Runs: []Run{{Text: "Section"}}, Folded: true}
	code := NewBlock("code", "x := 1")
	code.Language = "go"
	code.Folded = true
	d.Blocks = []*Block{h, code}
	e := NewEngine(d)

	if !e.Reveal(code.ID) {
		t.Fatal("expected Reveal to unfold folded heading and code block")
	}
	if e.Doc.Blocks[0].Folded || e.Doc.Blocks[1].Folded {
		t.Fatalf("expected both heading and code block unfolded, got heading=%v code=%v", e.Doc.Blocks[0].Folded, e.Doc.Blocks[1].Folded)
	}
	if e.Reveal(code.ID) {
		t.Fatal("second Reveal should report false")
	}
}
