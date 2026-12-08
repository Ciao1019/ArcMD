package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/canvasinput"
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMouseWheelLeavesDocumentEdges(t *testing.T) {
	for _, pages := range []struct {
		name       string
		paragraphs int
	}{
		{"ordinary", 60},
		{"virtualized", virtualizeLeafThreshold + 40},
	} {
		t.Run(pages.name, func(t *testing.T) {
			e, tt := newTester(strings.Repeat("A line of text.\n\n", pages.paragraphs))
			at := ui.Point{X: 350, Y: 290}
			tt.MoveTo(at)
			for _, inward := range []float32{99, -99} {
				edge := float32(0)
				if inward < 0 {
					edge = e.Scroll.MaxY()
				}
				tt.Scroll(at, 0, edge-e.Scroll.Y())
				for range 3 {
					tt.Wheel(at, 0, -inward, false, 0)
				}
				if y := e.Scroll.Y(); y != edge {
					t.Fatalf("outward notches moved the document from %v to %v", edge, y)
				}
				tt.Wheel(at, 0, inward, false, 0)
				if y := e.Scroll.Y(); (y-edge)*inward <= 0 {
					t.Fatalf("first inward notch from %v reached %v on the next frame", edge, y)
				}
				tt.Advance(time.Second)
				if y := e.Scroll.Y(); abs32(y-(edge+inward)) > 1 {
					t.Fatalf("inward notch from %v settled at %v, want %v", edge, y, edge+inward)
				}
			}
		})
	}
}

func TestWheelPaintsDestinationOnFirstFrame(t *testing.T) {
	for _, count := range []int{140, virtualizeLeafThreshold + 100} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			doc := document.New()
			doc.Blocks = nil
			for i := range count {
				// Start on a blank viewport. Even a display list without
				// clipped glyphs must be redrawn when the page moves.
				line := ""
				if i >= 50 {
					line = fmt.Sprintf("Row %d. Scroll to read this paragraph.", i)
				}
				doc.Blocks = append(doc.Blocks, document.NewBlock("paragraph", line))
			}
			e := FromOwnedDocument(doc)
			const inset = 120
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Grow(1)).Children(func() {
					ui.Box().Style(style.Height(inset))
					pane := ui.Column().Style(style.Grow(1), style.MinHeight(0))
					if count > virtualizeLeafThreshold {
						// Draw the inset pane in its own coordinate system, as a
						// faded window panel does during a transition.
						pane.Cache()
					}
					pane.Children(func() {
						View(e, Options{Width: 800, Theme: ui.Current().Theme()})
					})
				})
			}, 800, inset+640)
			point := ui.Point{X: 350, Y: 300}
			tt.MoveTo(point)
			tt.Frame()

			tail := len(e.rows) - 30
			if count > virtualizeLeafThreshold && e.indexedRow(tail).layout != nil {
				t.Fatal("expected the destination paragraph to be unshaped")
			}
			for _, index := range []int{tail, 55} {
				y := e.indexedRow(index).rect.Y
				tt.Scroll(point, 0, y-e.Scroll.Y())
				first := tt.Image()
				if abs32(e.Scroll.Y()-y) > 1 {
					t.Fatalf("wheel reached %v, want %v", e.Scroll.Y(), y)
				}
				e.mount.surface.Repaint()
				tt.Frame()
				settled := tt.Image()
				var topHasText, bottomHasText bool
				for y := inset + 10; y < inset+630; y++ {
					paper := settled.RGBAAt(740, y)
					for x := 100; x < 640; x++ {
						want := settled.RGBAAt(x, y)
						if want != paper {
							topHasText = topHasText || y < inset+60
							bottomHasText = bottomHasText || y > inset+580
						}
						if first.RGBAAt(x, y) != want {
							t.Fatalf("row %d first wheel frame differs from settled text at (%d,%d)", index, x, y)
						}
					}
				}
				if !topHasText || !bottomHasText {
					t.Fatalf("row %d missing text near a viewport edge: top=%v bottom=%v", index, topHasText, bottomHasText)
				}
			}
		})
	}
}

func TestWheelKeepsDistanceThroughVirtualReflow(t *testing.T) {
	// The formulas make the first exact layout shorter than its estimate.
	const paragraph = "Consider $\\sum_{i=1}^{n} \\frac{\\alpha_i}{\\sqrt{\\beta_i^2 + \\gamma_i^2}}$ and $\\begin{pmatrix} a_{11} & a_{12} \\\\ a_{21} & a_{22} \\end{pmatrix}$ in the next step.\n\n"
	for _, dy := range []float32{90, -90} {
		land := func(precise, wait bool) (int, float32) {
			e, tt := newTester(strings.Repeat(paragraph, 920))
			at := ui.Point{X: 320, Y: 280}
			tt.MoveTo(at)
			target := e.indexedRow(700).rect.Y + 2
			tt.Scroll(at, 0, target-e.Scroll.Y())
			for range 12 {
				if wait {
					tt.Advance(time.Second)
				}
				if precise {
					tt.Scroll(at, 0, dy)
				} else {
					// Tester.Scroll always reports a precise device.
					e.services.Post(func() {
						if !e.scrollVirtualPage(canvasinput.Event{Kind: canvasinput.Scroll, DY: dy}) {
							t.Fatal("virtual page did not handle the mouse wheel")
						}
					})
					tt.Frame()
				}
			}
			tt.Advance(time.Second)
			anchor := e.resizeAnchor()
			return e.rowIDs[anchor.id], anchor.offset
		}
		// Physical offsets can differ while offscreen rows are estimates.
		// Compare the actual paragraph and offset being read.
		for _, precise := range []bool{true, false} {
			wantRow, wantOffset := land(precise, true)
			row, off := land(precise, false)
			if row != wantRow || abs32(off-wantOffset) > 1 {
				t.Fatalf("12 × %v DIP (precise=%v) reached row %d +%.1f, want %d +%.1f", dy, precise, row, off, wantRow, wantOffset)
			}
		}
	}
}
