package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

// The button gives the current space the other appearance and keeps the rest
// of its theme. It changes no text, so it also works in a read-only document
// and in source mode.
func TestToolbarSwitchesTheSpacesAppearance(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Guide.md", "# Guide\n\nHome\n")
	a.open("Guide.md")
	a.setToolbarItems([]string{"bold", "appearance"})
	sp := a.state.ActiveSpace()
	before := space.Theme{Colors: []string{"#3A7BD5", "#D53A7B"}, Intensity: .6, Noise: .3, Appearance: space.AppearanceAuto}
	sp.SetTheme(before)
	a.modelChanged()
	tt.SetDark(false)
	settle(tt)

	press := func(want string) {
		t.Helper()
		if err := tt.Click("亮暗色切换"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		th := space.ThemeOf(sp)
		if th.Appearance != want || a.paperDark != (want == space.AppearanceDark) {
			t.Fatalf("the appearance is %q with a dark page %v, want %q", th.Appearance, a.paperDark, want)
		}
		if th.Intensity != before.Intensity || th.Noise != before.Noise || len(th.Colors) != 2 || th.Colors[0] != before.Colors[0] {
			t.Fatalf("the rest of the theme changed: %+v", th)
		}
		saved, err := a.store.Load()
		if err != nil || space.ThemeOf(saved.Get(sp.ID)).Appearance != want {
			t.Fatalf("%q was not saved: %v", want, err)
		}
	}
	press(space.AppearanceDark) // it follows a light system
	a.doc.ed.ReadOnly = true
	a.modelChanged()
	settle(tt)
	press(space.AppearanceLight)
	a.doc.ed.ReadOnly = false
	a.toggleSource()
	settle(tt)
	press(space.AppearanceDark)

	// The command does the same without the button.
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	tt.Type("亮暗色切换")
	settle(tt)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if got := space.ThemeOf(sp).Appearance; got != space.AppearanceLight || a.paperDark {
		t.Fatalf("the command gave the appearance %q", got)
	}

	// The time of day no longer decides after a press.
	before.TimeGradient = true
	sp.SetTheme(before)
	a.modelChanged()
	settle(tt)
	want := space.AppearanceDark
	if a.paperDark {
		want = space.AppearanceLight
	}
	press(want)
	if space.ThemeOf(sp).IsTimeGradient() {
		t.Fatal("the theme still follows the time of day")
	}
}

// The colors go from light to dark on the way, and back from where they are
// when the button is pressed again.
func TestAppearanceTurnsGradually(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Guide.md", "# Guide\n\nHome\n")
	a.open("Guide.md")
	a.setToolbarItems([]string{"appearance"})
	sp := a.state.ActiveSpace()
	sp.SetTheme(space.Theme{Colors: []string{"#3A7BD5", "#D53A7B"}, Intensity: .6, Appearance: space.AppearanceLight})
	a.modelChanged()
	settle(tt)

	// How light the sidebar and the empty foot of the page are.
	see := func() (side, page int) {
		tt.Frame()
		img := tt.Image()
		b := img.Bounds()
		at := func(x, y float32) int {
			r, g, bl, _ := img.At(b.Min.X+int(float32(b.Dx())*x), b.Min.Y+int(float32(b.Dy())*y)).RGBA()
			return int(r>>8+g>>8+bl>>8) / 3
		}
		return at(.02, .5), at(.6, .9)
	}
	press := func() {
		t.Helper()
		if err := tt.Click("亮暗色切换"); err != nil {
			t.Fatal(err)
		}
	}
	falling := func(steps int, side, page int) (int, int) {
		t.Helper()
		for i := range steps {
			tt.Advance(20 * time.Millisecond)
			s, p := see()
			if s > side || p > page {
				t.Fatalf("frame %d grew lighter: sidebar %d to %d, page %d to %d", i, side, s, page, p)
			}
			if side-s > 60 || page-p > 90 {
				t.Fatalf("frame %d jumped: sidebar %d to %d, page %d to %d", i, side, s, page, p)
			}
			side, page = s, p
		}
		return side, page
	}

	near := func(x, y, by int) bool { return max(x-y, y-x) <= by }
	lightSide, lightPage := see()
	press()
	side, page := see()
	if !near(side, lightSide, 8) || !near(page, lightPage, 8) {
		t.Fatalf("the first frame has other colors: %d, %d, want %d, %d", side, page, lightSide, lightPage)
	}
	darkSide, darkPage := falling(15, side, page)
	if a.turn != nil || !a.paperDark || darkSide > lightSide-60 || darkPage > 60 {
		t.Fatalf("it did not end dark: %d, %d", darkSide, darkPage)
	}
	press()
	settle(tt)

	press()
	for a.turn != nil && a.turn.at < .25 {
		tt.Advance(10 * time.Millisecond)
	}
	side, page = see()
	if a.turn == nil || a.paperDark || side == lightSide {
		t.Fatalf("it is not on its way: %d, %d", side, page)
	}
	// It goes on from there: a click and the frame after it take a few steps of
	// 16 ms, which are all that it may have moved.
	const step = float32(16*time.Millisecond) / float32(appearanceTurnTime)
	left := 1 - a.turn.at
	press()
	s, p := see()
	if a.turn == nil || a.turn.at < left-3*step || a.turn.at > left+3*step {
		t.Fatalf("pressing again did not go back from %v: %+v", left, a.turn)
	}
	if !near(s, side, 40) || !near(p, page, 40) {
		t.Fatalf("pressing again jumped: sidebar %d to %d, page %d to %d", side, s, page, p)
	}
	settle(tt)
	if s, p := see(); s != lightSide || p != lightPage || space.ThemeOf(sp).Appearance != space.AppearanceLight {
		t.Fatalf("it did not go back: %d, %d, want %d, %d", s, p, lightSide, lightPage)
	}

	// With less motion it changes at once.
	tt.SetReduceMotion(true)
	settle(tt)
	press()
	if s, p := see(); a.turn != nil || !near(s, darkSide, 2) || !near(p, darkPage, 2) {
		t.Fatalf("less motion still moves: %d, %d, want %d, %d", s, p, darkSide, darkPage)
	}
}

// After a press the user goes on typing where the caret was.
func TestToolbarAppearanceKeepsTyping(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Guide.md", "# Guide\n\nHome\n")
	a.open("Guide.md")
	a.setToolbarItems([]string{"appearance"})
	settle(tt)
	press := func() {
		t.Helper()
		if err := tt.Click("亮暗色切换"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}

	a.doc.ed.Focus()
	settle(tt)
	press()
	tt.Type("rich")
	settle(tt)
	if text := a.doc.text(); !strings.Contains(text, "rich") {
		t.Fatalf("typing did not reach the page: %q", text)
	}

	a.toggleSource()
	settle(tt)
	press()
	tt.Type("source")
	settle(tt)
	if !strings.Contains(a.doc.preview, "source") {
		t.Fatalf("typing did not reach the source: %q", a.doc.preview)
	}
}

// The phone has the button among its other tools, below the first ones.
func TestPhoneSwitchesTheSpacesAppearance(t *testing.T) {
	const height = 820
	a, tt := phoneTest(t, 390, height)
	phoneTap(t, tt, "新建文档")
	tt.Type("芦苇")
	for _, dark := range []bool{true, false} {
		phoneTap(t, tt, "更多快捷工具")
		for range 6 {
			at := ui.Point{X: 195, Y: height - 90}
			tt.FingerDown(at)
			for range 5 {
				at.Y -= 24
				tt.FingerMove(at)
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(at)
			tt.Advance(time.Second)
		}
		tt.Frame()
		if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
			savePNG(t, filepath.Join(dir, fmt.Sprintf("android-appearance-%v.png", !dark)), tt)
		}
		phoneTap(t, tt, "切换空间的浅色与深色")
		if a.paperDark != dark {
			t.Fatalf("the page is dark: %v, want %v", a.paperDark, dark)
		}
	}
	tt.Type("水边")
	tt.Frame()
	if text := a.doc.text(); !strings.Contains(text, "芦苇水边") {
		t.Fatalf("typing did not reach the page: %q", text)
	}
}

// A document in a window of its own has its space's colors, whatever space
// the main window shows.
func TestToolbarSwitchesTheAppearanceOfAWindowsSpace(t *testing.T) {
	a, tt := newTestApp(t)
	a.newWindow = func(string, func(), func() bool) windowHandle { return &fakeWindow{} }
	writePage(t, a, "Guide.md", "# Guide\n")
	first := a.state.ActiveSpace()
	second := a.state.Add("Second", t.TempDir())
	if err := writeNative(second.Root, "Other.md", "# Other\n"); err != nil {
		t.Fatal(err)
	}
	a.open("Guide.md")
	a.openInWindow(second, "Other.md")
	if len(a.windows) != 1 || a.windows[0].doc == nil {
		t.Fatal("no window opened")
	}
	was := space.ThemeOf(first).Appearance
	a.runToolbarItem(a.windows[0].doc, "appearance")
	if got := space.ThemeOf(second).Appearance; got != space.AppearanceDark && got != space.AppearanceLight {
		t.Fatalf("the window's space has the appearance %q", got)
	}
	if got := space.ThemeOf(first).Appearance; got != was {
		t.Fatalf("the main window's space turned %q", got)
	}
	// The main window can come to that space while it turns, also back.
	a.runToolbarItem(a.windows[0].doc, "appearance")
	tt.Advance(20 * time.Millisecond)
	a.state.Active = second.ID
	a.modelChanged()
	tt.Frame()
	a.runToolbarItem(a.windows[0].doc, "appearance")
	settle(tt)
	if want := space.ThemeOf(second).Appearance == space.AppearanceDark; a.turn != nil || a.paperDark != want {
		t.Fatalf("the main window's page is dark: %v, want %v", a.paperDark, want)
	}
}
