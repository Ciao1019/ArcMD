package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func clickInputLine(t *testing.T, e *Editor, tt *ui.Tester, id string, rows bool, i int, mods ui.Modifiers) {
	t.Helper()
	b, _ := tt.Find("文档")
	d, _ := e.tableDecoration(id)
	var r ui.Rect
	if rows {
		r = rowBar(d, i)
	} else {
		r = columnBar(d, i)
	}
	p := ui.Point{X: b.X + r.X + r.W/2, Y: b.Y + r.Y + r.H/2}
	tt.HoldModifiers(mods)
	tt.MoveTo(p)
	tt.Frame()
	tt.ClickAt(p)
	tt.HoldModifiers(0)
	tt.Frame()
	if !e.tableSel.matches(id, rows, i) {
		t.Fatalf("handle %d missed", i)
	}
}

func TestTableLineInput(t *testing.T) {
	for _, mode := range []string{"single", "rows", "singleColumn", "columns", "cell", "caret"} {
		for _, action := range []string{"cut", "copy", "paste", "pasteAndMatchStyle", "copyPlain", "directPaste", "menuPaste", "type", "keyThenType", "compose"} {
			t.Run(mode+"/"+action, func(t *testing.T) {
				e, tt := newTester("unrelated text\n\n| A | B | C |\n|---|---|---|\n" + strings.Repeat("| a | keep | c |\n", 10) + "\ntrailing text")
				focus(e, tt)
				tab := e.Doc.Blocks[1]
				switch mode {
				case "singleColumn", "columns":
					l, _ := e.Engine.LeafByID(e.Doc.Blocks[2].ID)
					e.SetSelection(l.Start, l.Start+8)
				case "cell":
					l, _ := e.Engine.LeafByID(tab.Children[1].Children[1].ID)
					e.SetSelection(l.Start, l.Start+2)
				case "caret":
					e.SetSelection(3, 3)
				default:
					e.SetSelection(0, 9)
				}
				tt.Frame()
				rows := mode != "columns" && mode != "singleColumn"
				first := 3
				if !rows {
					first = 0
				}
				clickInputLine(t, e, tt, tab.ID, rows, first, 0)
				want := []int{first}
				if mode != "single" && mode != "singleColumn" {
					clickInputLine(t, e, tt, tab.ID, rows, first+2, ui.Shift)
					want = []int{first, first + 1, first + 2}
					label := "已选 3 行"
					if !rows {
						label = "已选 3 列"
					}
					if !tt.HasText(label) {
						t.Fatalf("missing %s", label)
					}
				}
				selected := func() bool {
					return e.tableSel.ok && e.tableSel.id == tab.ID && e.tableSel.rows == rows && slices.Equal(e.tableSel.indices(), want)
				}
				if !selected() {
					t.Fatalf("unexpected selection: %+v", e.tableSel)
				}
				before := e.Text()
				tt.SetClipboard("X")
				switch action {
				case "cut":
					tt.Key(ui.Cmd, ui.KeyX)
				case "copy":
					tt.Key(ui.Cmd, ui.KeyC)
				case "paste":
					tt.Key(ui.Cmd, ui.KeyV)
				case "pasteAndMatchStyle":
					tt.Key(ui.Cmd|ui.Shift, ui.KeyV)
				case "type":
					tt.Type("X")
				case "keyThenType":
					tt.Key(0, ui.KeyX)
					tt.Type("X")
				case "compose":
					tt.Compose("文", 1)
					tt.Type("文")
				case "directPaste":
					e.command("paste", tt.Clipboard, tt.SetClipboard)
				case "menuPaste":
					b, _ := tt.Find("文档")
					d, _ := e.tableDecoration(tab.ID)
					tt.RightClickAt(ui.Point{X: b.X + d.cols[1] + 25, Y: b.Y + (d.rows[4]+d.rows[5])/2})
					tt.Frame()
					if err := tt.Click("粘贴"); err != nil {
						t.Fatal(err)
					}
				default:
					e.command(action, tt.Clipboard, tt.SetClipboard)
				}
				tt.Frame()
				if e.Text() != before || tt.Clipboard() != "X" || !selected() || e.Anchor != e.Caret || e.Composing() {
					t.Fatalf("old selection used: clip=%q range=%d:%d line=%v changed=%v paragraph=%q", tt.Clipboard(), e.Anchor, e.Caret, e.tableSel.ok, e.Text() != before, e.Doc.Blocks[0].Text())
				}
				if action == "menuPaste" {
					// A disabled menu item leaves its menu open.
					tt.Key(0, ui.KeyEscape)
					tt.Advance(200 * time.Millisecond)
					if e.ctxMenuOpen || !e.focused {
						t.Fatal("dismissing the menu did not restore keyboard focus")
					}
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if e.tableSel.ok || e.Anchor != e.Caret {
					t.Fatal("Escape retained a selection")
				}
			})
		}
	}
}

func TestTableBatchDeleteOffscreenCaret(t *testing.T) {
	e, tt := newTester("| A | B | C |\n|---|---|---|\n" + strings.Repeat("| a | keep | c |\n", 120))
	focus(e, tt)
	tab := e.Doc.Blocks[0]
	id := tab.Children[2].Children[1].ID
	l, _ := e.Engine.LeafByID(id)
	e.SetSelection(l.Start+1, l.Start+1)
	tt.Type("X")
	tt.Advance(time.Second)
	d, _ := e.tableDecoration(tab.ID)
	e.Scroll.SetY(d.rows[59] - 300)
	tt.Frame()
	clickInputLine(t, e, tt, tab.ID, true, 59, 0)
	clickInputLine(t, e, tt, tab.ID, true, 61, ui.Shift)
	if !tt.HasText("已选 3 行") || !slices.Equal(e.tableSel.indices(), []int{59, 60, 61}) {
		t.Fatalf("wrong rows selected: %+v", e.tableSel)
	}
	rowIDs := func() []string {
		var ids []string
		for _, row := range e.Doc.Blocks[0].Children {
			ids = append(ids, row.ID)
		}
		return ids
	}
	before := rowIDs()
	want := slices.Delete(slices.Clone(before), 59, 62)
	y := e.Scroll.Y()
	if y <= d.rows[3] {
		t.Fatal("editing cell still visible")
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(2 * time.Second)
	l = e.Engine.LeafAt(e.Caret)
	if !slices.Equal(rowIDs(), want) {
		t.Fatal("expected only rows 60–62 to be removed")
	}
	t.Logf("scroll %v -> %v, same cell=%v, text=%q, offset=%d", y, e.Scroll.Y(), l.Block.ID == id, l.Block.Text(), e.Caret-l.Start)
	if l.Block.ID != id || l.Block.Text() != "kXeep" || e.Anchor != e.Caret || e.Caret-l.Start != 2 || e.Scroll.Y() != y {
		t.Fatalf("scroll %v -> %v, caret %q +%d", y, e.Scroll.Y(), l.Block.Text(), e.Caret-l.Start)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Advance(time.Second)
	if !slices.Equal(rowIDs(), before) {
		t.Fatal("batch undo failed")
	}
}
