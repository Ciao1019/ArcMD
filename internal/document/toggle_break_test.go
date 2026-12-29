package document

import (
	"strings"
	"testing"
)

func TestToggleBreakVersion22RoundTrip(t *testing.T) {
	d := New()
	b := NewBlock("paragraph", "outside")
	b.Indent = 1
	b.ToggleBreak = 1
	d.Blocks = []*Block{b}
	saved, err := d.EncodeFile()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saved, `"version": 22`) || !strings.Contains(saved, `"toggleBreak": 1`) {
		t.Fatalf("v22 fields missing:\n%s", saved)
	}
	back, err := Decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Blocks) != 1 || back.Blocks[0].ToggleBreak != 1 || back.Version != 22 {
		t.Fatalf("round trip lost ToggleBreak: %+v version %d", back.Blocks, back.Version)
	}
}

func TestToggleBreakRejectedInVersion21(t *testing.T) {
	d := New()
	b := NewBlock("paragraph", "outside")
	b.ToggleBreak = 1
	d.Blocks = []*Block{b}
	raw, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	raw = strings.Replace(raw, `"version": 22`, `"version": 21`, 1)
	if _, err := Decode(raw); err == nil || !strings.Contains(err.Error(), "version 22") {
		t.Fatalf("v21 with toggleBreak error = %v", err)
	}
}

func TestEncodeFileStaysBelowV22WithoutToggleBreak(t *testing.T) {
	d := New()
	saved, err := d.EncodeFile()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(saved, `"version": 22`) || strings.Contains(saved, "toggleBreak") {
		t.Fatalf("plain document bumped to v22:\n%s", saved)
	}
}

func TestToggleBreakSameBlockDigestAndValidation(t *testing.T) {
	a := NewBlock("paragraph", "x")
	a.Indent = 1
	a.ToggleBreak = 1
	b := a.Clone()
	if !SameBlock(a, b) {
		t.Fatal("clone differs")
	}
	b.ToggleBreak = 2
	if SameBlock(a, b) {
		t.Fatal("SameBlock ignored ToggleBreak")
	}
	d1 := New()
	d1.Blocks = []*Block{a}
	d2 := d1.Clone()
	d2.Blocks[0].ToggleBreak = 2
	h1, err := d1.Digest()
	if err != nil {
		t.Fatal(err)
	}
	h2, err := d2.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("Digest ignored ToggleBreak")
	}
	bad := NewBlock("paragraph", "bad")
	bad.ToggleBreak = 13
	d := New()
	d.Blocks = []*Block{bad}
	if err := d.Validate(); err == nil {
		t.Fatal("ToggleBreak 13 should exceed the Indent maximum")
	}
}

func TestToggleBreakEditLifecycle(t *testing.T) {
	t.Run("Insert keeps boundary on replacement block", func(t *testing.T) {
		toggle := NewBlock("toggle", "sum")
		empty := NewBlock("paragraph", "")
		empty.Indent, empty.ToggleBreak = 1, 1
		d := New()
		d.Blocks = []*Block{toggle, empty}
		e := NewEngine(d)
		e.FocusBlock(empty.ID)
		fresh := NewBlock("paragraph", "fresh")
		e.Insert(fresh)
		if fresh.Indent != 1 || fresh.ToggleBreak != 1 {
			t.Fatalf("inserted block Indent=%d ToggleBreak=%d", fresh.Indent, fresh.ToggleBreak)
		}
	})

	t.Run("splitting a toggle body does not inherit its boundary", func(t *testing.T) {
		toggle := NewBlock("toggle", "sum")
		toggle.ToggleBreak = 1
		d := New()
		d.Blocks = []*Block{toggle}
		e := NewEngine(d)
		e.SetSelection(2, 2)
		e.Replace(2, 2, "\n")
		if len(e.Doc.Blocks) != 2 {
			t.Fatalf("split produced %d blocks", len(e.Doc.Blocks))
		}
		if e.Doc.Blocks[0].ToggleBreak != 1 {
			t.Fatal("toggle lost its own boundary")
		}
		if e.Doc.Blocks[1].ToggleBreak != 0 || e.Doc.Blocks[1].Indent != 1 {
			t.Fatalf("new toggle body Indent=%d ToggleBreak=%d", e.Doc.Blocks[1].Indent, e.Doc.Blocks[1].ToggleBreak)
		}
	})

	t.Run("outdent clears stale boundary", func(t *testing.T) {
		b := NewBlock("paragraph", "x")
		b.Indent, b.ToggleBreak = 1, 1
		d := New()
		d.Blocks = []*Block{b}
		e := NewEngine(d)
		e.SetSelection(1, 1)
		e.Indent(-1)
		if e.Doc.Blocks[0].Indent != 0 || e.Doc.Blocks[0].ToggleBreak != 0 {
			t.Fatalf("Indent left Indent=%d ToggleBreak=%d", e.Doc.Blocks[0].Indent, e.Doc.Blocks[0].ToggleBreak)
		}
		b2 := NewBlock("paragraph", "y")
		b2.Indent, b2.ToggleBreak = 1, 1
		d2 := New()
		d2.Blocks = []*Block{b2}
		e2 := NewEngine(d2)
		e2.IndentBlocks([]string{b2.ID}, -1)
		if e2.Doc.Blocks[0].Indent != 0 || e2.Doc.Blocks[0].ToggleBreak != 0 {
			t.Fatalf("IndentBlocks left Indent=%d ToggleBreak=%d", e2.Doc.Blocks[0].Indent, e2.Doc.Blocks[0].ToggleBreak)
		}
	})

	t.Run("move clears boundary", func(t *testing.T) {
		toggle := NewBlock("toggle", "sum")
		b := NewBlock("paragraph", "outside")
		b.Indent, b.ToggleBreak = 1, 1
		tail := NewBlock("paragraph", "tail")
		d := New()
		d.Blocks = []*Block{toggle, b, tail}
		e := NewEngine(d)
		e.MoveBlock(b.ID, 2)
		for _, got := range e.Doc.Blocks {
			if got.ID == b.ID && got.ToggleBreak != 0 {
				t.Fatalf("MoveBlock kept stale ToggleBreak=%d", got.ToggleBreak)
			}
		}
		b2 := NewBlock("paragraph", "outside2")
		b2.Indent, b2.ToggleBreak = 1, 1
		d2 := New()
		d2.Blocks = []*Block{toggle.Clone(), b2, tail.Clone()}
		e2 := NewEngine(d2)
		e2.MoveBlocks([]string{b2.ID}, 0)
		for _, got := range e2.Doc.Blocks {
			if got.ID == b2.ID && got.ToggleBreak != 0 {
				t.Fatalf("MoveBlocks kept stale ToggleBreak=%d", got.ToggleBreak)
			}
		}
	})
}

func TestFoldBoundaryInsideToggleStopsAtToggleBreak(t *testing.T) {
	toggle := NewBlock("toggle", "outer")
	heading := NewBlock("heading", "inside heading")
	heading.Level = 2
	heading.Indent = 1
	outside := NewBlock("paragraph", "outside")
	outside.Indent, outside.ToggleBreak = 2, 1
	d := New()
	d.Blocks = []*Block{toggle, heading, outside}
	e := NewEngine(d)
	if e.Doc.HiddenBlocks()["outside"] != "" {
		t.Fatal("unfolded heading hid outside block")
	}
	heading.Folded = true
	e = NewEngine(d)
	if e.Doc.HiddenBlocks()[outside.ID] != "" {
		t.Fatal("folded heading crossed the ToggleBreak boundary")
	}

	toggle2 := NewBlock("toggle", "outer2")
	item := NewBlock("bullet", "inside item")
	item.Indent = 1
	outside2 := NewBlock("paragraph", "outside2")
	outside2.Indent, outside2.ToggleBreak = 2, 1
	d2 := New()
	d2.Blocks = []*Block{toggle2, item, outside2}
	e2 := NewEngine(d2)
	if e2.Doc.CanFold(item.ID) || e2.Doc.FoldableBlocks()[item.ID] {
		t.Fatal("list item folded across ToggleBreak boundary")
	}
	item.Folded = true
	e2 = NewEngine(d2)
	if e2.Doc.HiddenBlocks()[outside2.ID] != "" {
		t.Fatal("folded list item crossed ToggleBreak boundary")
	}
}
