package app

import (
	"fmt"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/egoist/mygo/ui"
)

// These cases lock the floating-sidebar menu behavior that used to collapse
// while the pointer was in a nested submenu outside the panel.

func TestSidebarPeekSortSubmenu(t *testing.T) {
	for _, reducedMotion := range []bool{false, true} {
		t.Run(fmt.Sprintf("reduced-motion=%v", reducedMotion), func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reducedMotion})
			tt.Key(ui.Cmd, ui.KeyBackslash)
			settle(tt)
			tt.MoveTo(ui.Point{X: 3, Y: 400})
			settle(tt)
			if err := tt.RightClick("Journal"); err != nil {
				t.Fatal(err)
			}
			sort, ok := tt.Find("排序方式")
			if !ok {
				t.Fatal("missing sort submenu", uitest.Menu(tt))
			}
			tt.MoveTo(sort.Center())
			settle(tt)
			choice, ok := tt.Find("按名称")
			if !ok {
				t.Fatal("missing name sort choice", uitest.Menu(tt))
			}
			p := choice.Center()
			if p.X <= sidebarWidth+12 {
				t.Fatal("sort choice must be outside the floating sidebar", p)
			}
			tt.MoveTo(p)
			settle(tt)
			if !a.peek || !tt.HasText("按名称") {
				t.Fatal("moving into the sort submenu closed the floating sidebar")
			}
			tt.ClickAt(p)
			settle(tt)
			if got := a.state.ActiveSpace().SortOf("Journal"); got != "name" {
				t.Fatalf("sort choice was not applied: %q", got)
			}
			if a.peek || !a.sidebarHidden {
				t.Fatal("choosing a sort did not release the floating sidebar")
			}
		})
	}
}

func TestSidebarPeekMenuDismissal(t *testing.T) {
	for _, how := range []string{"escape", "outside-click"} {
		t.Run(how, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Key(ui.Cmd, ui.KeyBackslash)
			settle(tt)
			tt.MoveTo(ui.Point{X: 3, Y: 400})
			settle(tt)
			if err := tt.RightClick("Journal"); err != nil {
				t.Fatal(err)
			}
			tt.MoveTo(ui.Point{X: 900, Y: 400})
			settle(tt)
			if !a.peek || !tt.HasText("排序方式") {
				t.Fatal("an open sidebar menu lost its floating anchor", how, uitest.Menu(tt))
			}
			if how == "outside-click" {
				tt.ClickAt(ui.Point{X: 900, Y: 400})
			} else {
				tt.Key(0, ui.KeyEscape)
			}
			settle(tt)
			if a.peek || !a.sidebarHidden || tt.HasText("排序方式") {
				t.Fatal("dismissing the menu did not release the floating sidebar", how)
			}
		})
	}
}

func TestSidebarPeekIgnoresDocumentMenu(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settle(tt)
	tt.MoveTo(ui.Point{X: 3, Y: 400})
	settle(tt)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 400})
	settle(tt)
	if a.peek || !tt.HasText("导出") {
		t.Fatal("a document toolbar menu kept the floating sidebar open")
	}
}
