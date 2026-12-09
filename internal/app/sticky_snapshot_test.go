package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestStickyPanelSnapshot renders the quick note panel as the floating window
// shows it, in every state it has, for review.
func TestStickyPanelSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the sticky note panel")
	cases := []struct {
		name  string
		draft string
		setup func(a *App)
	}{
		{name: "empty"},
		{name: "typed", draft: "张永帅北京开往莫斯科的快车\n明天 9:30 出发"},
		{
			name: "saved",
			setup: func(a *App) {
				a.sticky.phase = ui.NewSignal(stickySaved)
				a.sticky.message = "已存入 Personal / 速记.md"
			},
		},
		{
			name:  "recent",
			draft: "正在写的这一条",
			setup: func(a *App) {
				a.sticky.recentOpen = ui.NewSignal(true)
				a.sticky.recent = []stickyNote{
					{when: "今天 17:14", text: "中国开始莫斯科的快车"},
					{when: "今天 17:15", text: "中国开往西伯利亚的火车真的是厉害啊"},
					{when: "今天 18:02", text: "明天 9:30 出发"},
				}
			},
		},
	}
	for _, dark := range []bool{false, true} {
		for _, tc := range cases {
			name := "sticky-note-" + tc.name
			if dark {
				name += "-dark"
			}
			t.Run(name, func(t *testing.T) {
				a, _ := newTestApp(t)
				a.sticky.open = true
				a.sticky.draft = tc.draft
				if tc.setup != nil {
					tc.setup(a)
				}
				tt := ui.NewTesterWith(a.stickyView, stickyWidth, stickyHeight, ui.TesterOptions{Dark: dark})
				tt.SetLocale("zh-Hans")
				for range 3 {
					tt.Frame()
				}
				file, err := os.Create(filepath.Join(dir, name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if err := png.Encode(file, tt.Image()); err != nil {
					t.Fatal(err)
				}
				if !tt.HasText("速记") {
					t.Fatalf("%s: the panel does not name the file: %s", fmt.Sprint(name), tt.Texts())
				}
			})
		}
	}
}
