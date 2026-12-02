package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func minimapTester(markdown string, minimap bool) (*Editor, *ui.Tester) {
	e := New(markdown)
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{Width: w, Theme: c.Theme(), Minimap: minimap})
	}, 900, 650)
	tt.Frame()
	return e, tt
}

func longMarkdown(paragraphs int) string {
	var b strings.Builder
	for i := 0; i < paragraphs; i++ {
		fmt.Fprintf(&b, "## Section %d\n\nParagraph %d with enough text to wrap across the page and make the document scroll while the minimap shows the whole of it.\n\n", i+1, i+1)
	}
	return b.String()
}

func TestMinimapReserveNarrowAndAccessibility(t *testing.T) {
	e, tt := minimapTester(longMarkdown(20), true)
	if want := float32(900 - minimapWidth); e.width != want {
		t.Fatalf("width with minimap = %v, want %v", e.width, want)
	}
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap is not accessible by name")
	}

	tt.SetSize(560, 650)
	tt.Frame()
	if e.width != 560 {
		t.Fatalf("narrow width = %v, want 560", e.width)
	}
	if _, ok := tt.Find("文档小地图导航"); ok {
		t.Fatal("minimap should hide in a narrow pane")
	}

	off, ttOff := minimapTester(longMarkdown(20), false)
	if off.width != 900 {
		t.Fatalf("width without minimap = %v, want 900", off.width)
	}
	if _, ok := ttOff.Find("文档小地图导航"); ok {
		t.Fatal("minimap should be off by default")
	}
}

func TestMinimapWithRightOutline(t *testing.T) {
	e := New("# Title\n\n## A heading\n\nSome text under the heading.\n\n## Another\n\nMore text.")
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width: w, Theme: c.Theme(), Minimap: true,
			Outline: true, SetOutline: func(bool) {},
			OutlineRight: true,
		})
	}, 900, 650)
	tt.Frame()
	if want := float32(900 - outlineWidth - minimapWidth); e.width != want {
		t.Fatalf("width with a right outline and minimap = %v, want %v", e.width, want)
	}
	if _, ok := tt.Find("文档小地图导航"); !ok {
		t.Fatal("minimap hidden beside a right outline")
	}
}

func TestMinimapProfileToneAndCache(t *testing.T) {
	md := "# Title\n\nA paragraph of text.\n\n## Heading\n\nMore text.\n\n```go\nfmt.Println(1)\n```\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n" + longMarkdown(12)
	e, tt := minimapTester(md, true)
	profile := e.minimapProfile()
	var heading, text, fill bool
	for _, row := range profile.rows {
		switch row.tone {
		case minimapToneHeading:
			heading = true
		case minimapToneText:
			text = true
		case minimapToneFill:
			fill = true
		}
	}
	if !heading || !text || !fill {
		t.Fatalf("profile tones missing: heading=%v text=%v fill=%v", heading, text, fill)
	}

	builds := e.minimap.builds
	tt.Frame()
	e.Scroll.Y = 200
	tt.Frame()
	if e.minimap.builds != builds {
		t.Fatalf("profile rebuilt without a geometry change: %d -> %d", builds, e.minimap.builds)
	}

	tt.SetSize(880, 650)
	tt.Frame()
	if e.minimap.builds == builds {
		t.Fatal("profile did not rebuild after the width changed")
	}
}

func TestMinimapScrollMapping(t *testing.T) {
	const max = 1000
	for _, tc := range []struct {
		name                     string
		y, trackY, trackH, thumb float32
		grab, want               float32
	}{
		{"top", 20, 20, 200, 40, 20, 0},
		{"middle", 120, 20, 200, 40, 20, 1000 * 80 / 160},
		{"bottom", 220, 20, 200, 40, 20, max},
		{"above clamps", -50, 20, 200, 40, 20, 0},
		{"below clamps", 500, 20, 200, 40, 20, max},
		{"no scroll", 120, 20, 200, 200, 100, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := minimapScrollFor(tc.y, tc.trackY, tc.trackH, tc.thumb, tc.grab, max); got != tc.want {
				t.Fatalf("minimapScrollFor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMinimapClickDragAndFocus(t *testing.T) {
	e, tt := minimapTester(longMarkdown(80), true)
	focus(e, tt)
	r, ok := tt.Find("文档小地图导航")
	if !ok {
		t.Fatal("minimap not found")
	}
	if e.outlineState.scrollMax <= 0 {
		t.Fatal("test document does not scroll")
	}
	x := r.X + r.W/2
	tt.ClickAt(x, r.Y+r.H*0.8)
	tt.Frame()
	if e.Scroll.Y <= e.outlineState.scrollMax/2 {
		t.Fatalf("click near the bottom did not scroll: %v / %v", e.Scroll.Y, e.outlineState.scrollMax)
	}
	tt.ClickAt(x, r.Y+r.H*0.05)
	tt.Frame()
	if e.Scroll.Y > 20 {
		t.Fatalf("click near the top did not scroll home: %v", e.Scroll.Y)
	}
	tt.Wheel(x, r.Y+r.H/2, 0, 300)
	tt.Frame()
	if e.Scroll.Y <= 0 {
		t.Fatal("wheel over the minimap did not scroll the page")
	}
	tt.ClickAt(x, r.Y+r.H*0.05)
	tt.Frame()

	_, thumb := e.minimapGeometry()
	e.scrollGlide = scrollGlideState{active: true}
	e.outlineState.jump.id = "heading"
	startY := r.Y + thumb.Y + thumb.H/2
	tt.Press(x, startY)
	tt.Move(x, startY+thumb.H*2)
	tt.Frame()
	tt.Release(x, startY+thumb.H*2)
	tt.Frame()
	if e.Scroll.Y <= 0 {
		t.Fatal("dragging the thumb did not scroll")
	}
	if e.scrollGlide.active || e.outlineState.jump.id != "" {
		t.Fatal("minimap did not cancel the pending glide or jump")
	}
	if !e.focused {
		t.Fatal("minimap stole the editor focus")
	}
}

func TestMinimapLongDocumentProfileCache(t *testing.T) {
	e, tt := minimapTester(longMarkdown(5000), true)
	if !e.hasLazyY {
		t.Fatal("test document did not virtualize")
	}
	for range 2 {
		tt.Frame()
	}
	e.minimapProfile()
	builds := e.minimap.builds
	tt.Frame()
	e.Scroll.Y = 5000
	tt.Frame()
	if e.minimap.builds != builds {
		t.Fatalf("long-document profile rebuilt on scroll: %d -> %d", builds, e.minimap.builds)
	}
	if e.minimap.room != minimapWidth {
		t.Fatalf("minimap room = %v, want %v", e.minimap.room, minimapWidth)
	}
}
