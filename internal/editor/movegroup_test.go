package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Dragging a row or a column by its bar past merged cells loses no text, and
// everything shows on the way where it lands.
func TestDragTableLineBesideMergedCells(t *testing.T) {
	rows := "<table>\n<tr><th>Team</th><th>Task</th></tr>\n<tr><td rowspan=\"2\">Design</td><td>logo</td></tr>\n<tr><td>icons</td></tr>\n<tr><td>Engineering</td><td>parser</td></tr>\n</table>"
	columns := "<table>\n<tr><th colspan=\"2\">Name</th><th>City</th></tr>\n<tr><td>a</td><td>b</td><td>c</td></tr>\n</table>"
	for _, tc := range []struct {
		name, source string
		from, to     int
		bar          func(decoration, int) ui.Rect
		order        []string // of the texts after the drag
	}{
		{"a row past a merge", rows, 3, 1, rowBar, []string{"Team", "Task", "Engineering", "parser", "Design", "logo", "icons"}},
		{"a merged row down", rows, 1, 3, rowBar, []string{"Team", "Task", "Engineering", "parser", "Design", "logo", "icons"}},
		{"the row under a merge down", rows, 2, 3, rowBar, []string{"Team", "Task", "Engineering", "parser", "Design", "logo", "icons"}},
		{"a column past a merge", columns, 2, 0, columnBar, []string{"City", "Name", "c", "a", "b"}},
		{"a merged column right", columns, 1, 2, columnBar, []string{"City", "Name", "c", "a", "b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTester(tc.source)
			focus(e, tt)
			table := e.Doc.Blocks[0].ID
			bounds, _ := tt.Find("文档")
			middle := func(i int) ui.Point {
				d, _ := e.tableDecoration(table)
				r := tc.bar(d, i)
				return ui.Point{X: bounds.X + r.X + r.W/2, Y: bounds.Y + r.Y + r.H/2}
			}
			p, q := middle(tc.from), middle(tc.to)
			tt.MoveTo(p)
			tt.Frame()
			tt.Press(p, 0)
			tt.MoveTo(ui.Point{X: (p.X + q.X) / 2, Y: (p.Y + q.Y) / 2})
			tt.MoveTo(q)
			tt.Frame()
			// Where the lines that make room are now, they stay after the drop.
			shown := map[string]ui.Point{}
			for y, line := range e.Doc.Blocks[0].Children {
				for x, cell := range line.Children {
					if cell.Text() == "" || e.tableDrag.active && e.tableDrag.moves(y) || e.tableColDrag.active && e.tableColDrag.moves(x) {
						continue
					}
					row := e.indexedRow(e.rowIDs[cell.ID])
					dx, dy := e.visualOffset(*row)
					shown[cell.ID] = ui.Point{X: row.rect.X + dx, Y: row.rect.Y + dy}
				}
			}
			tt.Release(q)
			tt.Advance(time.Second)
			tt.Frame()
			var got []string
			for _, l := range e.Doc.Leaves() {
				if l.Block.Text() != "" {
					got = append(got, l.Block.Text())
				}
				at, ok := shown[l.Block.ID]
				row := e.indexedRow(e.rowIDs[l.Block.ID])
				if ok && (abs32(at.X-row.rect.X) > 1 || abs32(at.Y-row.rect.Y) > 1) {
					t.Errorf("%q was shown at %v and is at %v", l.Block.Text(), at, row.rect)
				}
			}
			if strings.Join(got, " ") != strings.Join(tc.order, " ") {
				t.Errorf("got %q, want %q", got, tc.order)
			}
		})
	}
}

// Rows that make room for tall ones come from far outside the viewport, and
// show their text all the way.
func TestDragTallTableRowsPaintsTheRowsThatMakeRoom(t *testing.T) {
	group := "<tr><td rowspan=\"14\">Tall</td><td>line</td></tr>\n" + strings.Repeat("<tr><td>line</td></tr>\n", 13)
	single := "<tr><td>Tall</td><td>" + strings.Repeat("line<br>", 24) + "line</td></tr>\n"
	others := strings.Repeat("<tr><td>other</td><td>row</td></tr>\n", 24)
	for _, tc := range []struct {
		name, rows string
		from       int
		scroll, by float32
	}{
		{"merged rows down", group + others, 1, 0, 420},
		{"a tall row down", single + others, 1, 0, 420},
		{"merged rows up", others + group, 25, 1000, -420},
		{"a tall row up", others + single, 25, 1000, -420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTester("<table>\n<tr><th>Team</th><th>Task</th></tr>\n" + tc.rows + "</table>")
			focus(e, tt)
			e.Scroll.ScrollTo(0, tc.scroll)
			tt.Frame()
			bounds, _ := tt.Find("文档")
			d, _ := e.tableDecoration(e.Doc.Blocks[0].ID)
			bar := rowBar(d, tc.from)
			p := ui.Point{X: bounds.X + bar.X + bar.W/2, Y: bounds.Y + bar.Y + 20}
			tt.MoveTo(p)
			tt.Frame()
			tt.Press(p, 0)
			tt.MoveTo(ui.Point{X: p.X, Y: p.Y + tc.by/2})
			tt.MoveTo(ui.Point{X: p.X, Y: p.Y + tc.by})
			tt.Frame()
			if !e.tableDrag.active || e.tableDrag.from == e.tableDrag.to {
				t.Fatalf("the rows do not move: %+v", e.tableDrag)
			}
			img := tt.Image()
			card := d.rows[e.tableDrag.from] + tc.by
			cardEnd := card + e.tableDrag.size(d.rows)
			checked := 0
			for i := range e.rows {
				r := *e.indexedRow(i)
				_, dy := e.visualOffset(r)
				top, bottom := r.rect.Y+dy, r.rect.Y+dy+r.rect.H
				// Leave out the rows under the lifted ones and the pinned header.
				if dy == 0 || e.isTableLiftedRow(r) || bottom > card && top < cardEnd ||
					top < e.Scroll.Y()+80 || bottom > e.Scroll.Y()+e.viewport {
					continue
				}
				checked++
				inked := false
				for y := int(bounds.Y + top); y < int(bounds.Y+bottom) && !inked; y++ {
					for x := int(bounds.X + r.rect.X); x < int(bounds.X+r.rect.X+r.rect.W); x++ {
						if px := img.RGBAAt(x, y); px.R < 128 && px.G < 128 && px.B < 128 {
							inked = true
							break
						}
					}
				}
				if !inked {
					t.Errorf("%q is blank at %v", r.leaf.Block.Text(), top-e.Scroll.Y())
				}
			}
			if checked < 8 {
				t.Errorf("only %d cells made room in view", checked)
			}
		})
	}
}
