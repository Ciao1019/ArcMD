package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// The command bar folds all code and opens it again. The caret is out of sight, and
// what is read stays where it is.
func TestFoldAllCodeBlocksCommand(t *testing.T) {
	a, tt := newTestApp(t)
	var text strings.Builder
	for i := range 20 {
		fmt.Fprintf(&text, "Text %d\n\n```go\n%s```\n\n", i, strings.Repeat("fmt.Println(1)\n", 12))
	}
	if err := vault.Write(root(a), "Long.md", text.String()); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Long.md")
	settle(tt)
	ed := a.doc.ed
	read := ed.Doc.Blocks[20].ID
	top, _, _ := ed.BlockBand(read)
	ed.SetScrollYImmediate(top - 30)
	settle(tt)

	for _, want := range []bool{true, false} {
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Type("所有代码块")
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		for _, b := range ed.Doc.Blocks {
			if b.Kind == "code" && ed.IsCodeFolded(b.ID) != want {
				t.Fatalf("code folded: %v, want %v", !want, want)
			}
		}
		if top, _, _ := ed.BlockBand(read); abs32Doc(top-ed.Scroll.Y()-30) > 1 {
			t.Fatalf("the text being read moved from 30 to %v", top-ed.Scroll.Y())
		}
	}
}
