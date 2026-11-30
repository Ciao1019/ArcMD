package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/history"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func noteSectionFile(t *testing.T, sp *space.Space, rel, text string) {
	t.Helper()
	if err := vault.Write(sp.Root, rel, text); err != nil {
		t.Fatal(err)
	}
}

func checkSectionFile(t *testing.T, a *App, sp *space.Space, rel, targetSpace, targetRel string, refs int) {
	t.Helper()
	text, err := vault.Read(sp.Root, rel)
	if err != nil {
		t.Fatal(err)
	}
	d := openDocument(sp, rel, text, false)
	if d.loadErr != nil {
		t.Fatal(d.loadErr)
	}
	urls := d.ed.ImageURLs()
	if len(urls) != refs {
		t.Fatalf("%s: URLs = %v, text = %q", rel, urls, text)
	}
	for _, ref := range urls {
		resolvedSpace, resolvedRel, heading, err := a.resolveNoteSection(d, ref)
		if err != nil || resolvedSpace.ID != targetSpace || resolvedRel != targetRel || heading != "Details" {
			t.Errorf("%s: %q resolves to %v/%s#%s: %v", rel, ref, resolvedSpace, resolvedRel, heading, err)
		}
	}
	if !strings.Contains(text, "|Shown]]") {
		t.Errorf("alias lost in %q", text)
	}
}

func TestNoteSectionFilesRename(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	other := a.state.Add("Other", t.TempDir())
	noteSectionFile(t, sp, "Sources/Before.md", "# Details\n\nSource")
	noteSectionFile(t, sp, "Host.md", "![[Sources/Before.md#Details|Shown]]\n\n![[Before#Details]]")
	noteSectionFile(t, sp, "Live.md", "![[Sources/Before#Details|Shown]]")
	noteSectionFile(t, other, "Before.md", "# Details\n\nOther")
	noteSectionFile(t, other, "Host.md", "![[Before#Details|Shown]]")
	a.refreshTree()
	a.open("Live.md")
	live := a.doc
	live.source = true
	live.ensureSourceInit()
	live.preview += "\n\nPending source edit"
	a.prefs.NoAutosave = true
	a.renameIn(sp, "Sources/Before.md")
	a.newName = "After"
	a.commitRename()
	if !strings.Contains(live.preview, "After#Details|Shown]]") || !strings.Contains(live.preview, "Pending source edit") {
		t.Fatalf("source buffer = %q", live.preview)
	}
	if !a.flush() {
		t.Fatal("flush")
	}
	checkSectionFile(t, a, sp, "Host.md", sp.ID, "Sources/After.md", 2)
	checkSectionFile(t, a, sp, "Live.md", sp.ID, "Sources/After.md", 1)
	checkSectionFile(t, a, other, "Host.md", other.ID, "Before.md", 1)
}

func TestNoteSectionFilesHostRelocation(t *testing.T) {
	for _, operation := range []string{"move", "copy", "move-space", "copy-space"} {
		t.Run(operation, func(t *testing.T) {
			a, _ := newTestApp(t)
			src := a.state.ActiveSpace()
			noteSectionFile(t, src, "Notes/Source.md", "# Details\n\nReferenced source")
			noteSectionFile(t, src, "Notes/Host.md", "![[Source.md#Details|Shown]]\n\n![[/Notes/Source#Details]]")
			a.refreshTree()
			a.open("Notes/Host.md")
			host := a.doc
			host.ed.Engine.ReplaceDocument(editor.ImportMarkdown("![[Source.md#Details|Shown]]\n\n![[/Notes/Source#Details]]\n\nEdit"))
			if !a.flush() {
				t.Fatal("flush")
			}
			dst := src
			if strings.HasSuffix(operation, "-space") {
				dst = a.state.Add("Other", t.TempDir())
			}
			if err := os.MkdirAll(filepath.Join(dst.Root, "Archive"), 0700); err != nil {
				t.Fatal(err)
			}
			var to string
			if strings.HasPrefix(operation, "copy") {
				var err error
				to, err = a.copyWithResources(src, "Notes/Host.md", dst, "Archive")
				if err != nil {
					t.Fatal(err)
				}
			} else if src == dst {
				a.moveInto("Notes/Host.md", "Archive")
				to = "Archive/Host.md"
			} else {
				to = a.moveAcross(src.ID, "Notes/Host.md", dst.ID, "Archive")
			}
			a.refreshTree()
			checkSectionFile(t, a, dst, to, src.ID, "Notes/Source.md", 2)
			if _, err := os.Stat(filepath.Join(dst.Root, "Archive", "Source.md")); !os.IsNotExist(err) {
				t.Fatalf("source copied as attachment: %v", err)
			}
			if strings.HasPrefix(operation, "move") {
				host.ed.Undo()
				for _, ref := range host.ed.ImageURLs() {
					resolved, rel, _, err := a.resolveNoteSection(host, ref)
					if err != nil || resolved != src || rel != "Notes/Source.md" {
						t.Fatalf("undo reference %q: %v/%s %v", ref, resolved, rel, err)
					}
				}
				versions, err := history.List(dst.Root, to)
				if err != nil || len(versions) == 0 {
					t.Fatalf("history: %v %v", versions, err)
				}
				for _, version := range versions {
					text, err := history.Read(dst.Root, to, version)
					if err != nil {
						t.Fatal(err)
					}
					doc := openDocument(dst, to, text, false)
					for _, ref := range doc.ed.ImageURLs() {
						resolved, rel, _, err := a.resolveNoteSection(doc, ref)
						if err != nil || resolved != src || rel != "Notes/Source.md" {
							t.Fatalf("history reference %q: %v/%s %v", ref, resolved, rel, err)
						}
					}
				}
			}
		})
	}
}

func TestNoteSectionFilesSourceMove(t *testing.T) {
	for _, operation := range []string{"folder", "space", "rename-folder"} {
		t.Run(operation, func(t *testing.T) {
			a, _ := newTestApp(t)
			src := a.state.ActiveSpace()
			noteSectionFile(t, src, "Notes/Source.md", "# Details\n\nSource")
			noteSectionFile(t, src, "Host.md", "![[Notes/Source.md#Details|Shown]]\n\n![[Source#Details]]")
			a.refreshTree()
			a.open("Host.md")
			dst, target := src, "Journal/Source.md"
			switch operation {
			case "folder":
				a.moveInto("Notes/Source.md", "Journal")
			case "space":
				dst = a.state.Add("Other", t.TempDir())
				target = a.moveAcross(src.ID, "Notes/Source.md", dst.ID, "")
			case "rename-folder":
				a.renameIn(src, "Notes")
				a.newName = "Renamed"
				a.commitRename()
				target = "Renamed/Source.md"
			}
			a.refreshTree()
			if !a.flush() {
				t.Fatal("flush")
			}
			checkSectionFile(t, a, src, "Host.md", dst.ID, target, 2)
		})
	}
}

func TestNoteSectionFilesDuplicateAndInvalidRefs(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	noteSectionFile(t, sp, "One/Source.md", "# Details\n\nOne")
	noteSectionFile(t, sp, "Two/Source.md", "# Details\n\nTwo")
	noteSectionFile(t, sp, "Two/Host.md", "![[Source#Details|Shown]]\n\n![[../../outside#Details]]\n\n![[Missing#Details]]")
	a.refreshTree()
	a.renameIn(sp, "One/Source.md")
	a.newName = "After"
	a.commitRename()
	text, err := vault.Read(sp.Root, "Two/Host.md")
	if err != nil || !slices.Contains(openDocument(sp, "Two/Host.md", text, false).ed.ImageURLs(), "Source#Details") || strings.Contains(text, "After") {
		t.Fatalf("unrelated source rewritten: %q %v", text, err)
	}
}

func TestNoteSectionFilesFolderRelocation(t *testing.T) {
	for _, operation := range []string{"move", "copy", "move-space", "copy-space", "rename"} {
		t.Run(operation, func(t *testing.T) {
			a, _ := newTestApp(t)
			src := a.state.ActiveSpace()
			noteSectionFile(t, src, "Bundle/Source.md", "# Details\n\nSource")
			noteSectionFile(t, src, "Outside.md", "# Details\n\nOutside")
			noteSectionFile(t, src, "Bundle/Host.md", "![[Source#Details|Shown]]\n\n![[../Outside#Details]]")
			a.refreshTree()
			a.open("Bundle/Host.md")
			host := a.doc
			dst, target := src, "Journal/Bundle"
			if strings.HasSuffix(operation, "-space") {
				dst = a.state.Add("Other", t.TempDir())
				target = "Bundle"
			}
			switch operation {
			case "copy", "copy-space":
				var err error
				target, err = a.copyWithResources(src, "Bundle", dst, parentDir(target))
				if err != nil {
					t.Fatal(err)
				}
			case "move":
				a.moveInto("Bundle", "Journal")
			case "move-space":
				target = a.moveAcross(src.ID, "Bundle", dst.ID, "")
			case "rename":
				a.renameIn(src, "Bundle")
				a.newName = "Renamed"
				a.commitRename()
				target = "Renamed"
			}
			a.refreshTree()
			if !a.flush() {
				t.Fatal("flush after relocation")
			}
			text, err := vault.Read(dst.Root, target+"/Host.md")
			if err != nil {
				t.Fatal(err)
			}
			check := openDocument(dst, target+"/Host.md", text, false)
			urls := check.ed.ImageURLs()
			if len(urls) != 2 {
				t.Fatalf("references = %v", urls)
			}
			for index, want := range []place{{dst.ID, target + "/Source.md"}, {src.ID, "Outside.md"}} {
				sp, rel, _, err := a.resolveNoteSection(check, urls[index])
				if err != nil || sp.ID != want.space || rel != want.rel {
					t.Errorf("%s: %q resolves to %v/%s: %v", operation, urls[index], sp, rel, err)
				}
			}
			if strings.HasPrefix(operation, "move") || operation == "rename" {
				if host.rel != target+"/Host.md" || host.space != dst || !slices.Equal(host.ed.ImageURLs(), urls) {
					t.Errorf("resident host differs: %s %v; disk %v", host.rel, host.ed.ImageURLs(), urls)
				}
			}
		})
	}
}

func TestNoteSectionFilesSourceModeHostMove(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	noteSectionFile(t, sp, "Notes/Source.md", "# Details\n\nSource")
	noteSectionFile(t, sp, "Notes/Host.md", "Original")
	a.refreshTree()
	a.open("Notes/Host.md")
	a.doc.source = true
	a.doc.ensureSourceInit()
	a.doc.preview = "![[Source#Details|Shown]]\n\nPending text"
	a.moveInto("Notes/Host.md", "Journal")
	if !strings.Contains(a.doc.preview, "Pending text") || !strings.Contains(a.doc.preview, "Source#Details|Shown]]") {
		t.Fatalf("source text lost: %q", a.doc.preview)
	}
	checkSectionFile(t, a, sp, "Journal/Host.md", sp.ID, "Notes/Source.md", 1)
	if !slices.Equal(a.doc.ed.ImageURLs(), openDocument(sp, a.doc.rel, a.doc.diskText, false).ed.ImageURLs()) {
		t.Fatalf("source model differs from disk: %v", a.doc.ed.ImageURLs())
	}
}

func TestNoteSectionFilesMarkdownExtension(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	noteSectionFile(t, sp, "Source.markdown", "# Details\n\nSource")
	noteSectionFile(t, sp, "Host.md", "![[Source#Details|Shown]]")
	a.refreshTree()
	a.renameIn(sp, "Source.markdown")
	a.newName = "After"
	a.commitRename()
	checkSectionFile(t, a, sp, "Host.md", sp.ID, "After.markdown", 1)
}

func TestNoteSectionFilesCrossSpaceNamePriority(t *testing.T) {
	a, _ := newTestApp(t)
	src := a.state.ActiveSpace()
	dst := a.state.Add("Other", t.TempDir())
	noteSectionFile(t, src, "Source.md", "# Details\n\nSource")
	noteSectionFile(t, src, "Host.md", "![[/Source.md#Details|Shown]]")
	noteSectionFile(t, dst, "Source.md", "# Details\n\nDestination")
	a.refreshTree()
	to, err := a.copyWithResources(src, "Host.md", dst, "")
	if err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	checkSectionFile(t, a, dst, to, dst.ID, "Source.md", 1)
	if text, err := vault.Read(dst.Root, "Source.md"); err != nil || text != "# Details\n\nDestination" {
		t.Fatalf("existing destination changed: %q %v", text, err)
	}
}

func TestNoteSectionFilesUnsafeAndMissingReferencesStayReferences(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	outside := filepath.Join(t.TempDir(), "Source.md")
	if err := os.WriteFile(outside, []byte("# Details\n\nOutside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(sp.Root, "Escape")); err != nil {
		t.Fatal(err)
	}
	text := "![[Escape/Source.md#Details|Shown]]\n\n![[Missing#Details]]\n\n![[../../Source.md#Details]]"
	noteSectionFile(t, sp, "Host.md", text)
	a.refreshTree()
	to, err := a.copyWithResources(sp, "Host.md", sp, "Journal")
	if err != nil {
		t.Fatal(err)
	}
	got, err := vault.Read(sp.Root, to)
	if err != nil || got != text {
		t.Fatalf("unresolved references changed: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(sp.Root, "Journal", "Escape")); !os.IsNotExist(err) {
		t.Fatalf("out-of-space source copied: %v", err)
	}
}

func TestNoteSectionFilesRenameToDottedName(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	noteSectionFile(t, sp, "Source.md", "# Details\n\nSource")
	noteSectionFile(t, sp, "Host.md", "![[Source#Details|Shown]]")
	a.refreshTree()
	a.renameIn(sp, "Source.md")
	a.newName = "Source.v2"
	a.commitRename()
	checkSectionFile(t, a, sp, "Host.md", sp.ID, "Source.v2.md", 1)
}
