package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestToolbarParagraphGrid(t *testing.T) {
	for _, tc := range []struct {
		name, language string
		width          float32
	}{
		{"standard", "zh-Hans", 940},
		{"four-columns", "zh-Hans", 614},
		{"compact", "zh-Hans", 540},
		{"traditional", "zh-Hant", 940},
		{"english", "en", 940},
		{"compact-en", "en", 540},
		{"narrow", "en", 420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer i18n.SetLanguage(i18n.Language())
			a, tt := newTestApp(t)
			a.prefs.Language = tc.language
			a.applyLanguage()
			tt.SetLocale(tc.language)
			tt.Resize(tc.width, 760)
			a.setToolbarItems(nil)
			a.openCustomToolbar()
			settle(tt)
			clickToolbarPicker(t, tt, i18n.T("排版"))
			tt.Scroll(toolbarToolBox(t, tt, i18n.T("粗体")).Center(), 0, 850)
			settle(tt)
			labels := []string{"无序列表", "有序列表", "折叠块", "标题编号", "多级列表编号"}
			ref := toolbarToolBox(t, tt, i18n.T(labels[0]))
			for _, state := range []string{"empty", "added"} {
				if state == "added" {
					for _, label := range labels {
						clickToolbarPicker(t, tt, i18n.T(label))
					}
				}
				tt.MoveTo(ui.Point{X: 1, Y: 1})
				settle(tt)
				for _, label := range labels {
					if tt.Checked(i18n.T(label)) != (state == "added") {
						t.Fatalf("%s: unexpected selection for %q", state, label)
					}
					box := toolbarToolBox(t, tt, i18n.T(label))
					if box.W != ref.W || box.H != ref.H {
						t.Errorf("%s %s: got %v, want same size as %v", state, label, box, ref)
					}
				}
				if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
					savePNG(t, filepath.Join(dir, "toolbar-grid-"+tc.name+"-"+state+".png"), tt)
				}
			}
		})
	}
}
