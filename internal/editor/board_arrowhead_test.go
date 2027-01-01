package editor

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/ui"
)

// A new arrow has the heads chosen in the style panel, also when that is none.
func TestNewArrowHasTheChosenHeads(t *testing.T) {
	board := NewBoard(whiteboard.NewScene())
	tt := ui.NewTester(func() {
		BoardView(board, BoardOptions{Theme: ui.Current().Theme()})
	}, 960, 900)
	board.Focus()
	tt.Frame()

	draw := func(y float32) *whiteboard.Element {
		t.Helper()
		tt.Drag(ui.Point{X: 460, Y: y}, ui.Point{X: 640, Y: y})
		tt.Frame()
		return board.Scene.Elements[len(board.Scene.Elements)-1]
	}

	tt.Key(0, ui.KeyA)
	tt.Frame()
	if el := draw(200); el.StartArrowhead != whiteboard.ArrowNone || el.EndArrowhead != whiteboard.ArrowOpen {
		t.Fatalf("the first arrow has the heads %q and %q", el.StartArrowhead, el.EndArrowhead)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyA)
	tt.Frame()
	title, ok := tt.Find("终点箭头")
	if !ok {
		t.Fatal("the style panel has no section for the end of an arrow")
	}
	tt.ClickAt(ui.Point{X: title.X + 12, Y: title.Y + title.H + 16})
	tt.Frame()
	if board.Tool != ToolArrow || board.EndArrowhead != whiteboard.ArrowNone {
		t.Fatalf("the tool is %v with the end %q after choosing none", board.Tool, board.EndArrowhead)
	}
	if el := draw(320); el.StartArrowhead != whiteboard.ArrowNone || el.EndArrowhead != whiteboard.ArrowNone {
		t.Errorf("an arrow drawn without heads has %q and %q", el.StartArrowhead, el.EndArrowhead)
	}
}
