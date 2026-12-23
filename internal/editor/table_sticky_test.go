package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStickyTableHeader(t *testing.T) {
	e, tt := newTester("| Name | **Quantity** | Price |\n|---|---|---|\n" + strings.Repeat("| Pear | 4 | 5 |\n", 80) + "\n" + strings.Repeat("After\n\n", 40))
	focus(e, tt)
	id := e.Doc.Blocks[0].ID
	d, _ := e.tableDecoration(id)
	e.Scroll.SetY(d.rows[40] - 300)
	tt.Frame()
	y := e.Scroll.Y()
	bounds, _ := tt.Find("文档")
	point := ui.Point{X: bounds.X + (d.cols[1]+d.cols[2])/2, Y: bounds.Y + y + 34}
	tt.MoveTo(point)
	tt.Frame()
	saveTableFocusSnapshot(t, tt, "sticky-table.png")
	tt.ClickAt(point)
	tt.Frame()
	tt.Advance(time.Second)
	if got := e.Engine.LeafAt(e.Caret).Block; got != e.Doc.Blocks[0].Children[0].Children[1] || e.Scroll.Y() != y {
		t.Fatalf("clicked %q scroll %v want %v", got.Text(), e.Scroll.Y(), y)
	}
	e.Engine.SetTableHeader(id, false)
	e.sync()
	tt.Frame()
	d, _ = e.tableDecoration(id)
	if top, h := e.stickyTableTop(d); top <= d.rect.Y || h != 0 {
		t.Fatalf("expected only bars, got %v %v", top, h)
	}
	point.Y = bounds.Y + e.Scroll.Y() + 9
	tt.MoveTo(point)
	tt.Frame()
	tt.ClickAt(point)
	tt.Frame()
	if !e.tableSel.ok || e.tableSel.rows || e.tableSel.index != 1 {
		t.Fatalf("no-header selection: %+v", e.tableSel)
	}
	tt.Key(0, ui.KeyEscape)
	e.Engine.SetTableHeader(id, true)
	e.sync()
	tt.Frame()
	d, _ = e.tableDecoration(id)
	e.Scroll.SetY(d.rect.Y + d.rect.H - 10)
	tt.Frame()
	if top, h := e.stickyTableTop(d); h <= 0 || top+h != d.rect.Y+d.rect.H {
		t.Fatal("header did not slide out with table")
	}
	e.Scroll.SetY(d.rect.Y + d.rect.H + 30)
	tt.Frame()
	if top, _ := e.stickyTableTop(d); top != d.rect.Y {
		t.Fatal("header outlived table")
	}
}

func saveTableFocusSnapshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
