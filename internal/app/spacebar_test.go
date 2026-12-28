package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Whichever space is chosen, its icon stands whole beside the library and the
// + button, and none is cut while all of them fit closer together.
func TestSpaceBarKeepsIconsWhole(t *testing.T) {
	for _, width := range []float32{180, 230, 320} {
		for n := 2; n <= 9; n++ {
			t.Run(fmt.Sprintf("%d spaces %v wide", n, width), func(t *testing.T) {
				a, tt := newTestApp(t)
				a.prefs.SidebarWidth = width
				for i := 2; i <= n; i++ {
					a.state.Add(fmt.Sprintf("Space %d", i), t.TempDir())
				}
				a.modelChanged()
				tt.Resize(1000, 500)
				tt.Advance(time.Second)
				library, _ := tt.Find("资料库")
				add, _ := tt.Find("新建空间")
				left, right := library.X+library.W+2, add.X-2
				slot, _ := spaceSlots(n, right-left)
				for i := range n {
					// The first is chosen already, and its key would open
					// nothing: go there last.
					i = (i + 1) % n
					tt.Key(ui.Cmd, ui.Key1+ui.Key(i))
					tt.Advance(2 * time.Second)
					if a.spaceIndex(a.state.Active) != i {
						t.Fatalf("space %d is not chosen", i+1)
					}
					at, end := a.spaceScroll.X(), a.spaceScroll.Track().MaxX()
					if fits := float32(n)*24 <= right-left; fits != (end < 1) {
						t.Fatalf("the row scrolls by %v in %v", end, right-left)
					}
					for j, s := range a.state.Spaces {
						r, ok := tt.Find("切换到 " + s.Name)
						if j != i && end >= 1 {
							continue
						}
						if !ok || r.W < slot-0.5 || r.X < left-0.5 || r.X+r.W > right+0.5 {
							t.Errorf("with space %d chosen, the icon of %d is cut: %+v in %v to %v", i+1, j+1, r, left, right)
						}
						if at >= 1 && r.X < left+spaceRowFade-0.5 || end-at >= 1 && r.X+r.W > right-spaceRowFade+0.5 {
							t.Errorf("the icon of the chosen space %d is faded: %+v in %v to %v", i+1, r, left, right)
						}
					}
				}
			})
		}
	}
}

func TestSpaceBarShowsTheDraftAndKeepsItsPlace(t *testing.T) {
	a, tt := newTestApp(t)
	for i := 2; i <= 9; i++ {
		a.state.Add(fmt.Sprintf("Space %d", i), t.TempDir())
	}
	a.modelChanged()
	tt.Resize(1000, 700)
	tt.Advance(time.Second)
	end := a.spaceScroll.Track().MaxX()
	add, _ := tt.Find("新建空间")

	// What the reader scrolled to stays when something else changes.
	a.spaceScroll.ScrollTo(end/2, 0)
	tt.Advance(time.Second)
	a.modelChanged()
	tt.Advance(time.Second)
	if at := a.spaceScroll.X(); at != end/2 {
		t.Fatalf("the row went from %v to %v on its own", end/2, at)
	}

	a.newSpaceForm()
	tt.Advance(time.Second)
	if r, ok := tt.Find("新空间"); !ok || r.W < 24 || r.X+r.W > add.X {
		t.Fatalf("the draft is not whole in the row: %+v, %v", r, ok)
	}
	a.cancelSpaceForm()
	tt.Advance(time.Second)
	if a.spaceScroll.X() != 0 {
		t.Fatalf("the chosen space is out of sight again: %v", a.spaceScroll.X())
	}
}

func TestFadeSides(t *testing.T) {
	at := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(200), style.Height(40), style.Background(style.RGB(255, 255, 255))).Children(func() {
			list := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(200), style.Height(40)).TrackScroll(at).Scrollbars(false)
			fadeSides(list, 16, at)
			list.Children(func() {
				ui.Box().Style(style.Width(300), style.Height(40), style.NoShrink(true), style.Background(style.RGB(0, 0, 0)))
			})
		})
	}, 200, 40)
	for _, c := range []struct {
		x           float32
		left, right bool // faded
	}{{0, false, true}, {50, true, true}, {100, true, false}} {
		at.ScrollTo(c.x, 0)
		tt.Advance(time.Second)
		img := tt.Image()
		gray := func(x int) uint8 { return img.RGBAAt(x, 20).R }
		if l, r := gray(1) > 200, gray(198) > 200; l != c.left || r != c.right || gray(100) > 5 {
			t.Errorf("scrolled by %v: %d at the start, %d in the middle, %d at the end", c.x, gray(1), gray(100), gray(198))
		}
	}
}
