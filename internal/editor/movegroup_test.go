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
