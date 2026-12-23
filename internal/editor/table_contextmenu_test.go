package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTableHeaderContextMenu(t *testing.T) {
	for _, tc := range []struct {
		name             string
		row, col         int
		scrolled         bool
		wantRow, wantCol bool
	}{
		{"corner", 0, 0, false, true, true},
		{"header", 0, 2, false, true, false},
		{"first-column", 2, 0, false, false, true},
		{"body", 2, 2, false, false, false},
		{"pinned-corner", 0, 0, true, true, true},
		{"pinned-header", 0, 2, true, true, false},
		{"scrolled-body", 60, 2, true, false, false},
		{"scrolled-first-column", 60, 0, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTester("| A | B | C |\n|---|---|---|\n" + strings.Repeat("| a | b | c |\n", 100))
			focus(e, tt)
			table := e.Doc.Blocks[0]
			d, _ := e.tableDecoration(table.ID)
			if tc.scrolled {
				e.Scroll.SetY(d.rows[60] - 300)
				tt.Frame()
			}
			scroll := e.Scroll.Y()
			b, _ := tt.Find("文档")
			y := (d.rows[tc.row] + d.rows[tc.row+1]) / 2
			if tc.scrolled && tc.row == 0 {
				top, h := e.stickyTableTop(d)
				if h == 0 || top <= d.rect.Y {
					t.Fatal("expected a pinned header")
				}
				y = top + h/2
			}
			tt.RightClickAt(ui.Point{X: b.X + (d.cols[tc.col]+d.cols[tc.col+1])/2, Y: b.Y + y})
			tt.Frame()
			if !tt.HasText("选中单元格") || !tt.HasText("表格样式") || tt.HasText("标题行") != tc.wantRow || tt.HasText("标题列") != tc.wantCol {
				t.Fatalf("unexpected menu: %v", tt.Texts())
			}
			if e.Scroll.Y() != scroll {
				t.Fatal("context menu scrolled table")
			}
			if tc.name == "pinned-header" || tc.name == "body" {
				saveTableFocusSnapshot(t, tt, "menu-"+tc.name+".png")
			}
		})
	}
}

func TestTableHeaderContextMenuSelection(t *testing.T) {
	for _, kind := range []string{"lines", "cells", "text"} {
		t.Run(kind, func(t *testing.T) {
			e, tt := newTester("| A | B | C |\n|---|---|---|\n| alpha | beta | gamma |\n| a | b | c |")
			focus(e, tt)
			table := e.Doc.Blocks[0]
			d, _ := e.tableDecoration(table.ID)
			b, _ := tt.Find("文档")
			switch kind {
			case "lines":
				for i := 0; i <= 1; i++ {
					r := rowBar(d, i)
					point := ui.Point{X: b.X + r.X + r.W/2, Y: b.Y + r.Y + r.H/2}
					if i == 1 {
						tt.HoldModifiers(ui.Shift)
					}
					tt.MoveTo(point)
					tt.ClickAt(point)
					tt.HoldModifiers(0)
					tt.Frame()
				}
				if !e.tableSel.ok {
					t.Fatal("expected line selection")
				}
			case "cells":
				a, _ := e.Engine.LeafByID(table.Children[1].Children[1].ID)
				z, _ := e.Engine.LeafByID(table.Children[2].Children[2].ID)
				e.SetSelection(a.Start, z.End)
			case "text":
				leaf, _ := e.Engine.LeafByID(table.Children[1].Children[1].ID)
				e.SetSelection(leaf.Start, leaf.End)
			}
			tt.RightClickAt(ui.Point{X: b.X + d.cols[0] + 30, Y: b.Y + (d.rows[0]+d.rows[1])/2})
			tt.Frame()
			if !tt.HasText("表格样式") || tt.HasText("标题行") != (kind == "text") || tt.HasText("标题列") != (kind == "text") {
				t.Fatalf("unexpected menu: %v", tt.Texts())
			}
		})
	}
}
