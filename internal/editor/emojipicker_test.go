package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCalloutEmojiHeaderStaysClearOnRemount(t *testing.T) {
	state := newEmojiPickerState("green", "")
	shown := ui.NewSignal(true)
	picked := ""
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() {
			t := ui.Current().Theme()
			pal := glassMenuColors(t, pageOf(Page{}, t))
			state.view(pal, nil, 10, func(g string) { picked = g }, func(bool) {})
		})
	}, 352, 300)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	cell, ok := tt.Find("图标：🎯")
	if !ok {
		t.Fatal("missing first row")
	}
	tt.Scroll(ui.Point{X: cell.X + 12, Y: cell.Y + 12}, 0, 114)
	tt.Advance(300 * time.Millisecond)
	// Sample only the empty part of the pinned title, away from the
	// text and scrollbar. A single unclipped frame is visible as a flash.
	x, y := int(cell.X), int(cell.Y)-emojiHeaderH
	before := tt.Image()
	for i := range 10 {
		if i == 2 {
			shown.Set(false)
			tt.Frame()
			shown.Set(true)
		}
		if i < 6 {
			tt.MoveTo(ui.Point{X: cell.X + 10, Y: float32(y + 12 - i%2*30)})
		} else {
			tt.Scroll(ui.Point{X: cell.X + 12, Y: cell.Y + 12}, 0, 43)
		}
		img := tt.Image()
		for dy := 1; dy < emojiHeaderH-1; dy++ {
			for dx := 0; dx < 180; dx++ {
				if img.At(x+dx, y+dy) != before.At(x+dx, y+dy) {
					t.Fatalf("header changed in frame %d at %d,%d", i, x+dx, y+dy)
				}
			}
		}
	}
	tt.ClickAt(ui.Point{X: cell.X + 12, Y: float32(y + 12)})
	if picked != "" {
		t.Fatalf("picked %s through the heading", picked)
	}
}
