package app

import (
	"testing"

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

// A document in a window of its own has its space's colors, whatever space
// the main window shows.
func TestToolbarSwitchesTheAppearanceOfAWindowsSpace(t *testing.T) {
	a, _ := newTestApp(t)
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
}
