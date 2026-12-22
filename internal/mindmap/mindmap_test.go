package mindmap

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSingleSideDefaultAndBothSides(t *testing.T) {
	var s State
	var clicked string
	selected := ui.NewSignal("")
	dual := ui.NewSignal(false)
	reveal := ui.NewSignal(false)
	items := ui.NewSignalFunc([]Item{{ID: "a", Text: "Alpha"}, {ID: "leaf", Text: "Leaf", Depth: 1}, {ID: "b", Text: "Beta"}}, nil)
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Overflow(style.ScrollBoth), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Dynamic(func() {
				View(&s, Item{ID: "r", Text: "Root"}, items.Get(), Options{Zoom: 1, BothSides: dual.Get(), Selected: selected.Get(), Reveal: reveal.Get(),
					FoldLabel: "Fold", UnfoldLabel: "Unfold", Chosen: func(id string) { clicked = id }})
			})
		})
	}, 1000, 550)
	tt.Frame()
	x := func(name string) float32 {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		return r.X + r.W/2
	}
	if x("Alpha") <= x("Root") || x("Beta") <= x("Root") {
		t.Fatal("expected right-sided branches")
	}
	if err := tt.Click("Fold"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Leaf"); ok {
		t.Fatal("branch did not fold")
	}
	dual.Set(true)
	tt.Frame()
	if x("Alpha") <= x("Root") || x("Beta") >= x("Root") {
		t.Fatal("expected two-sided branches")
	}
	items.Set(append([]Item{{ID: "new", Text: "New"}}, items.Peek()...))
	tt.Frame()
	if _, ok := tt.Find("Leaf"); ok {
		t.Fatal("insertion or layout change lost the fold")
	}
	selected.Set("leaf")
	reveal.Set(true)
	tt.Frame()
	if _, ok := tt.Find("Leaf"); !ok {
		t.Fatal("moving the caret did not unfold its branch")
	}
	if err := tt.Click("Leaf"); err != nil || clicked != "leaf" {
		t.Fatalf("click got %q: %v", clicked, err)
	}
}

func TestShowDepthFoldSubtreeAndExportSVG(t *testing.T) {
	var s State
	items := []Item{
		{ID: "a", Text: "Alpha", Depth: 0},
		{ID: "a1", Text: "Alpha-1", Depth: 1},
		{ID: "a1a", Text: "Alpha-1-a", Depth: 2},
		{ID: "b", Text: "Beta", Depth: 0},
	}
	var svg string
	tt := ui.NewTester(func() {
		View(&s, Item{ID: "r", Text: "Root"}, items, Options{Zoom: 1, FoldLabel: "Fold", UnfoldLabel: "Unfold"})
		if svg == "" {
			svg = ExportSVG(&s, Item{ID: "r", Text: "Root"}, items, Options{Zoom: 1})
		}
	}, 1000, 600)
	tt.Frame()

	if !s.HasChildren("a") || !s.HasFoldableDescendant("a") {
		t.Fatal("expected Alpha to have foldable descendants")
	}
	s.FoldSubtree(items, "a", true)
	tt.Frame()
	if !s.HasFoldedDescendant(items, "a") || !s.IsFolded("a1") {
		t.Fatal("FoldSubtree(true) did not fold Alpha-1")
	}
	s.FoldSubtree(items, "a", false)
	tt.Frame()
	if s.HasFoldedDescendant(items, "a") || s.IsFolded("a1") {
		t.Fatal("FoldSubtree(false) did not unfold Alpha-1")
	}

	s.ShowDepth(items, 1)
	tt.Frame()
	if !s.IsFolded("a") {
		t.Fatal("ShowDepth(1) did not fold depth-0 branch")
	}
	s.ShowDepth(items, 2)
	tt.Frame()
	if s.IsFolded("a") || !s.IsFolded("a1") {
		t.Fatalf("ShowDepth(2) folded a=%v a1=%v; want false, true", s.IsFolded("a"), s.IsFolded("a1"))
	}
	s.ShowDepth(items, 0)
	tt.Frame()
	if s.HasFolded() {
		t.Fatal("ShowDepth(0) left folded branches")
	}

	if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, "Alpha-1-a") || !strings.Contains(svg, "<path ") {
		t.Fatalf("unexpected SVG output: %.120s", svg)
	}
}

func TestAllStructuresGeometryAndSVG(t *testing.T) {
	items := []Item{
		{ID: "a", Text: "Alpha", Depth: 0},
		{ID: "a1", Text: "Alpha-1", Depth: 1},
		{ID: "b", Text: "Beta", Depth: 0},
		{ID: "b1", Text: "Beta-1", Depth: 1},
		{ID: "c", Text: "Gamma", Depth: 0},
	}
	root := Item{ID: "r", Text: "Root"}

	findCenter := func(tt *ui.Tester, name string) ui.Point {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing node %q", name)
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}

	layouts := []LayoutKind{LayoutMindMap, LayoutLogicRight, LayoutLogicLeft, LayoutOrgDown, LayoutOrgUp, LayoutTimeline, LayoutFishbone, LayoutTree}
	shapes := []NodeShape{ShapeRect, ShapePill}
	conns := []ConnectorStyle{ConnectorOrtho, ConnectorRounded, ConnectorCurve}

	for _, layout := range layouts {
		var s State
		var svg string
		tt := ui.NewTester(func() {
			View(&s, root, items, Options{
				Zoom:      1,
				Layout:    layout,
				NodeShape: ShapeRect,
				Connector: ConnectorOrtho,
				SpacingX:  1.1,
				SpacingY:  1.1,
				FoldLabel: "Fold", UnfoldLabel: "Unfold",
			})
			if svg == "" {
				svg = ExportSVG(&s, root, items, Options{
					Layout:    layout,
					NodeShape: ShapePill,
					Connector: ConnectorRounded,
				})
			}
		}, 1400, 900)
		tt.Frame()

		rc := findCenter(tt, "Root")
		ac := findCenter(tt, "Alpha")
		bc := findCenter(tt, "Beta")
		a1c := findCenter(tt, "Alpha-1")

		switch layout {
		case LayoutLogicRight:
			if ac.X <= rc.X || bc.X <= rc.X || a1c.X <= ac.X {
				t.Fatalf("logic-right positions invalid: root=%+v a=%+v b=%+v a1=%+v", rc, ac, bc, a1c)
			}
		case LayoutLogicLeft:
			if ac.X >= rc.X || bc.X >= rc.X || a1c.X >= ac.X {
				t.Fatalf("logic-left positions invalid: root=%+v a=%+v b=%+v a1=%+v", rc, ac, bc, a1c)
			}
		case LayoutOrgDown:
			if ac.Y <= rc.Y || bc.Y <= rc.Y || a1c.Y <= ac.Y {
				t.Fatalf("org-down positions invalid: root=%+v a=%+v b=%+v a1=%+v", rc, ac, bc, a1c)
			}
		case LayoutOrgUp:
			if ac.Y >= rc.Y || bc.Y >= rc.Y || a1c.Y >= ac.Y {
				t.Fatalf("org-up positions invalid: root=%+v a=%+v b=%+v a1=%+v", rc, ac, bc, a1c)
			}
		case LayoutTimeline:
			if ac.X <= rc.X || bc.X <= ac.X || !(ac.Y < rc.Y && bc.Y > rc.Y) {
				t.Fatalf("timeline alternating positions invalid: root=%+v a=%+v b=%+v", rc, ac, bc)
			}
			if !strings.Contains(svg, "<circle ") {
				t.Fatalf("timeline SVG missing spine milestone dot")
			}
		}
		if !strings.Contains(svg, "<svg ") || !strings.Contains(svg, "Alpha-1") {
			t.Fatalf("%s SVG invalid", layout)
		}
	}

	// Verify all 48 combinations produce valid SVG and thumbnail painting does not panic.
	for _, layout := range layouts {
		for _, shape := range shapes {
			for _, conn := range conns {
				var s State
				var svg string
				tt := ui.NewTester(func() {
					ui.Box().Style(style.Width(72), style.Height(42)).Draw(func(p *ui.Painter, r ui.Rect) {
						DrawStructureThumb(p, r, layout, shape, conn, style.RGB(0x33, 0x33, 0x33), style.RGB(0x99, 0x99, 0x99), style.RGB(0x55, 0x55, 0x55))
					})
					if svg == "" {
						svg = ExportSVG(&s, root, items, Options{
							Layout:    layout,
							NodeShape: shape,
							Connector: conn,
							MapTheme: &Theme{
								ID:           "custom",
								Name:         "Custom",
								HasCanvasBg:  true,
								CanvasBg:     style.RGB(0xFA, 0xFA, 0xFF),
								BranchColors: []style.Color{style.RGB(0x4F, 0x46, 0xE5)},
							},
						})
					}
				}, 200, 120)
				tt.Frame()
				if !strings.Contains(svg, "#fafaff") {
					t.Fatalf("theme background missing in SVG for %s/%s/%s", layout, shape, conn)
				}
			}
		}
	}
}

func BenchmarkPanMap(b *testing.B) {
	items := make([]Item, 600)
	for i := range items {
		label := fmt.Sprintf("Node %d", i)
		depth := 1
		if i%12 == 0 {
			depth = 0
		}
		items[i] = Item{ID: label, Text: label, Depth: depth}
	}
	var s State
	scroll := ui.NewSignal(float32(0))
	tt := ui.NewTester(func() {
		ui.DynamicOn(scroll.Get, func(y float32) {
			View(&s, Item{ID: "r", Text: "Root"}, items, Options{LayoutRevision: 1, Visible: ui.Rect{X: 70, Y: y, W: 600, H: 460}, Zoom: 1}).Style(style.Position(style.Absolute), style.Left(-70), style.Top(-y))
		})
	}, 600, 460)
	tt.Frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scroll.Set(float32(5000 + i%120))
		tt.Frame()
	}
}
