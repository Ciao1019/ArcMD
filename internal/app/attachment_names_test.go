package app

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/unicode/norm"
)

// A picture that shows is in use, also when its address spells the name in
// another case or with other accents than the disk, as macOS allows.
func TestAttachmentInUseUnderAnotherSpelling(t *testing.T) {
	png := string(pngBytes(t))
	for _, tc := range []struct{ name, disk, link string }{
		{"the same", "photo.png", "photo.png"},
		{"case", "photo.png", "Photo.PNG"},
		{"accent", norm.NFD.String("Café.png"), "Café.png"},
		{"final sigma", "Λόγος.png", "ΛΌΓΟΣ.png"},
		{"sharp s", "Straße.png", "STRASSE.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			bin := t.TempDir()
			a.trashFile = func(p string) error { return os.Rename(p, filepath.Join(bin, filepath.Base(p))) }
			sp := a.state.ActiveSpace()
			writeSpaceFiles(t, sp, map[string]string{
				"assets/" + tc.disk: png, "assets/unused.png": png + "x",
				"Doc.md":   "# Doc\n\n![](assets/" + tc.link + ")\n",
				"Other.md": "# Other\n\n![](assets/" + tc.disk + ")\n",
			})
			a.refreshTree()
			link, disk := filepath.Join(sp.Root, "assets", tc.link), filepath.Join(sp.Root, "assets", tc.disk)
			if _, err := os.Stat(link); err != nil {
				t.Skip("this disk tells the two names apart")
			}
			if got := a.freshImageRefs(sp).counts[attachmentKey(disk)]; got != 2 {
				t.Errorf("%d references, want 2", got)
			}
			if err := os.Remove(filepath.Join(sp.Root, "Other.md")); err != nil {
				t.Fatal(err)
			}
			if !a.hasLocalImageReferences(sp, disk) {
				t.Error("deleting the picture elsewhere would trash its file")
			}
			a.open("Doc.md")
			settle(tt)
			a.openAttachmentCleanup(sp)
			settle(tt)
			if items := a.cleanupModal.items; len(items) != 1 || items[0].rel != "assets/unused.png" {
				t.Errorf("offered: %+v", items)
			}
			a.runAttachmentCleanup()
			if _, err := os.Stat(disk); err != nil {
				t.Error("the picture is in the trash")
			}
			if _, err := os.Stat(filepath.Join(sp.Root, "assets", "unused.png")); err == nil {
				t.Error("the unused one is still there")
			}
		})
	}
}
