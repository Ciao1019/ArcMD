package app

import (
	"image/color"
	"os"
	"slices"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// A picture that was copied from one document into another is the same file.
// The other document still shows it after the first one is deleted.
func TestDeletedDocumentLeavesPicturesThatOthersShow(t *testing.T) {
	for name, folder := range map[string]string{"named after the document": "计划.assets", "in a folder of assets": "assets/计划"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			a.trashFile = os.RemoveAll
			sp := a.state.ActiveSpace()
			sp.PerDocAssets = folder == "计划.assets"
			sp.DocSubdirAssets = !sp.PerDocAssets
			picture := string(makeActionTestPNG(t, 16, 16, color.RGBA{R: 50, G: 90, B: 180, A: 255}))
			writePage(t, a, folder+"/图.png", picture)
			writePage(t, a, "计划.md", "![]("+folder+"/图.png)\n\n正文\n")
			writePage(t, a, "别的.md", "")
			a.open("计划.md")
			settle(tt)
			a.doc.ed.Focus()
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyC)
			a.open("别的.md")
			settle(tt)
			a.doc.ed.Focus()
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyV)
			saveSettle(tt)
			leadTo(t, a, sp, "别的.md", picture)
			if t.Failed() {
				t.Fatal("not pasted")
			}
			a.trash("计划.md")
			settle(tt)
			leadTo(t, a, sp, "别的.md", picture)
			if err := tt.Click("撤销"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			docs, err := vault.List(sp.Root)
			if err != nil || !slices.Contains(docs, vault.Doc{Path: "计划.md"}) || slices.Contains(docs, vault.Doc{Path: "计划 2.md"}) {
				t.Fatalf("restored as %v, %v", docs, err)
			}
			leadTo(t, a, sp, "计划.md", picture)
			leadTo(t, a, sp, "别的.md", picture)
		})
	}
}
