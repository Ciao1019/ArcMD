package document

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// gridOf makes a table from its rows; "a:2x3" is a cell merged over two columns
// and three rows.
func gridOf(rows ...string) *Block {
	table := &Block{ID: NewID(), Kind: "table"}
	for _, line := range rows {
		row := &Block{ID: NewID(), Kind: "row"}
		for _, text := range strings.Fields(line) {
			text, span, merged := strings.Cut(text, ":")
			cell := NewBlock("cell", strings.Trim(text, "."))
			if merged {
				fmt.Sscanf(span, "%dx%d", &cell.ColSpan, &cell.RowSpan)
			}
			row.Children = append(row.Children, cell)
		}
		table.Children = append(table.Children, row)
	}
	normalizeSpans(table)
	return table
}

func gridText(table *Block) string {
	var rows []string
	for _, row := range table.Children {
		var cells []string
		for _, cell := range row.Children {
			text := cell.Text()
			if text == "" {
				text = "."
			}
			if w, h := Span(cell); w > 1 || h > 1 {
				text += fmt.Sprintf(":%dx%d", w, h)
			}
			cells = append(cells, text)
		}
		rows = append(rows, strings.Join(cells, " "))
	}
	return strings.Join(rows, "\n")
}

// Lines that merged cells tie together move as one, so no text ends up under a
// merge, wherever a line is dropped.
func TestMoveTableLinesBesideMergedCells(t *testing.T) {
	rows := []string{"Team Task", "Design:1x2 logo", ". icons", "Engineering parser", "Sales calls"}
	for move, want := range map[[2]int][]string{
		{3, 2}: {"Team Task", "Engineering parser", "Design:1x2 logo", ". icons", "Sales calls"},
		{3, 1}: {"Team Task", "Engineering parser", "Design:1x2 logo", ". icons", "Sales calls"},
		{1, 3}: {"Team Task", "Engineering parser", "Design:1x2 logo", ". icons", "Sales calls"},
		{2, 3}: {"Team Task", "Engineering parser", "Design:1x2 logo", ". icons", "Sales calls"},
		{2, 4}: {"Team Task", "Engineering parser", "Sales calls", "Design:1x2 logo", ". icons"},
		{4, 3}: {"Team Task", "Design:1x2 logo", ". icons", "Sales calls", "Engineering parser"},
		{1, 2}: rows,
		{2, 1}: rows,
	} {
		e := &Engine{Doc: &Document{Blocks: []*Block{gridOf(rows...)}}}
		before := gridText(e.Doc.Blocks[0])
		e.MoveTableRow(e.Doc.Blocks[0].ID, move[0], move[1])
		if got := gridText(e.Doc.Blocks[0]); got != strings.Join(want, "\n") {
			t.Errorf("row %d to %d:\n%s", move[0], move[1], got)
		}
		if moved := !slices.Equal(rows, want); moved != e.CanUndo() {
			t.Errorf("row %d to %d: undo %v", move[0], move[1], e.CanUndo())
		}
		e.Undo()
		if got := gridText(e.Doc.Blocks[0]); got != before {
			t.Errorf("row %d to %d, undone:\n%s", move[0], move[1], got)
		}
	}
	columns := []string{"Name:2x1 . City", "a b c"}
	for move, want := range map[[2]int][]string{
		{2, 1}: {"City Name:2x1 .", "c a b"},
		{2, 0}: {"City Name:2x1 .", "c a b"},
		{0, 2}: {"City Name:2x1 .", "c a b"},
		{1, 2}: {"City Name:2x1 .", "c a b"},
		{0, 1}: columns,
	} {
		e := &Engine{Doc: &Document{Blocks: []*Block{gridOf(columns...)}}}
		e.Doc.Blocks[0].Widths = []float32{0.2, 0.3, 0.5}
		e.MoveTableColumn(e.Doc.Blocks[0].ID, move[0], move[1])
		if got := gridText(e.Doc.Blocks[0]); got != strings.Join(want, "\n") {
			t.Errorf("column %d to %d:\n%s", move[0], move[1], got)
		}
		widths := []float32{0.5, 0.2, 0.3}
		if move == [2]int{0, 1} {
			widths = []float32{0.2, 0.3, 0.5}
		}
		if got := e.Doc.Blocks[0].Widths; !slices.Equal(got, widths) {
			t.Errorf("column %d to %d: widths %v", move[0], move[1], got)
		}
	}
}
