package app

import (
	"path"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/wiki"
)

// A wikilink matches case and Unicode variants. A local section follows the
// filesystem, so only an embed that really worked should follow the move.
func TestCrossSpaceLinksFollowPathSpelling(t *testing.T) {
	for _, tc := range []struct{ name, from, child, target string }{
		{"case", "Bundle", "/Trip.md", "/bundle/Trip"},
		{"unicode", "Café", "/Trip.md", "/Cafe\u0301/Trip"},
		{"file", "Trip.md", "", "/trip"},
		{"parent", "Notes/Bundle", "/Trip.md", "/notes/Bundle/Trip"},
		{"dot", "Bundle", "/Trip.md", "./Bundle/Trip"},
		{"slashes", "Bundle", "/Trip.md", "Bundle//Trip"},
		{"invalid section", "Bundle", "/Trip.md", "Other/../Bundle/Trip"},
		{"markdown folder", "Folder.md", "/Trip.md", "/Folder.md/Trip"},
		{"pdf folder", "Folder.pdf", "/Trip.md", "/Folder.pdf/Trip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newTestApp(t)
			src := a.state.ActiveSpace()
			dst := a.state.Add("Other", t.TempDir())
			link := "[[" + tc.target + "#Details|Shown]]"
			body := link + "\n\n!" + link + "\n"
			noteSectionFile(t, src, tc.from+tc.child, "# Details\n\nMoved")
			noteSectionFile(t, src, "Host.md", body)
			noteSectionFile(t, dst, path.Base(tc.from)+tc.child, "# Details\n\nUnrelated")
			a.refreshTree()
			before := openDocument(src, "Host.md", body, false)
			urls := before.ed.ImageURLs()
			if len(urls) != 1 {
				t.Fatalf("missing section in %q", body)
			}
			_, err := a.loadNoteSectionFor(before, urls[0])
			moved := a.moveAcross(src.ID, tc.from, dst.ID, "")
			if moved == "" || moved == path.Base(tc.from) {
				t.Fatalf("expected a numbered destination, got %q", moved)
			}
			got := mustRead(t, src.Root, "Host.md")
			links := wiki.Links(got)
			if len(links) != 1 || links[0].Target != "//"+dst.ID+"/"+moved+tc.child {
				t.Errorf("wrong link in %q", got)
			}
			if err == nil {
				checkSectionFile(t, a, src, "Host.md", dst.ID, moved+tc.child, 1)
			} else if !strings.Contains(got, "!"+link) {
				t.Errorf("rewrote a missing embed in %q", got)
			}
		})
	}
}
