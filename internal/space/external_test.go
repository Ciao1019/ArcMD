package space

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHideExternalRemovesBuiltInCollection(t *testing.T) {
	st := &State{}
	root := t.TempDir()
	ext := st.EnsureExternal("External", root)
	work := st.Add("Work", t.TempDir())
	rel := ext.AddExternal(filepath.Join(root, "one", "README.md"))
	st.ToggleFavorite(ext.ID, rel)
	st.AddBookmark(Bookmark{Space: ext.ID, Path: rel, Block: "b1"})
	if err := st.Remove(ext.ID); err != ErrBuiltIn {
		t.Fatalf("Remove(external) = %v, want ErrBuiltIn", err)
	}
	if err := st.HideExternal(); err != nil {
		t.Fatal(err)
	}
	if st.Get(ExternalID) != nil || len(st.Spaces) != 1 || st.Spaces[0] != work {
		t.Fatalf("after HideExternal: %+v", st.Spaces)
	}
	if len(st.Favorites) != 0 || len(st.Bookmarks) != 0 {
		t.Fatalf("hide left favorites %v or bookmarks %v", st.Favorites, st.Bookmarks)
	}
	if err := st.HideExternal(); err != ErrNotFound {
		t.Fatalf("second HideExternal = %v, want ErrNotFound", err)
	}
}

func TestExternalSpacePersistsAndCannotBeRemoved(t *testing.T) {
	st := &State{}
	root := t.TempDir()
	sp := st.EnsureExternal("External", root)
	first := filepath.Join(root, "one", "README.md")
	second := filepath.Join(root, "two", "README.md")
	a, b := sp.AddExternal(first), sp.AddExternal(second)
	if a == b || a == "" || b == "" || sp.AddExternal(first) != a {
		t.Fatal("file identity was not stable")
	}
	if st.EnsureExternal("External", root) != sp || len(st.Spaces) != 1 {
		t.Fatal("duplicate built-in")
	}
	if err := st.Remove(sp.ID); err != ErrBuiltIn {
		t.Fatal("removed built-in", err)
	}
	store := NewStore(filepath.Join(root, "spaces.json"))
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Get(ExternalID).ExternalFiles[b] != second {
		t.Fatal("file reference not persisted")
	}
	if sp.AddExternal("relative.md") != "" {
		t.Fatal("accepted relative file")
	}
}

func TestExternalDirsNameUniquelyAndPersist(t *testing.T) {
	st := &State{}
	root := t.TempDir()
	sp := st.EnsureExternal("External", root)
	first := filepath.Join(t.TempDir(), "Notes")
	second := filepath.Join(t.TempDir(), "Notes")
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(second, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := sp.AddExternalDir(first); got != "Notes" {
		t.Fatalf("first alias = %q", got)
	}
	if got := sp.AddExternalDir(first); got != "Notes" {
		t.Fatalf("re-import alias = %q", got)
	}
	if got := sp.AddExternalDir(second); got != "Notes 2" {
		t.Fatalf("second alias = %q", got)
	}
	if sp.AddExternalDir("relative") != "" {
		t.Fatal("accepted a relative folder")
	}
	if sp.AddExternalDir(string(filepath.Separator)) != "" && filepath.VolumeName(string(filepath.Separator)) == "" {
		// On Unix the separator is the filesystem root and must be refused.
		t.Fatal("accepted the filesystem root")
	}
	if _, _, ok := sp.ExternalDirOf("README.md"); ok {
		t.Fatal("standalone file treated as imported")
	}
	alias, sub, ok := sp.ExternalDirOf("Notes/sub/a.md")
	if !ok || alias != "Notes" || sub != "sub/a.md" {
		t.Fatalf("ExternalDirOf = %q, %q, %v", alias, sub, ok)
	}

	// A folder named like a file must not be shadowed by a later flat entry.
	clash := filepath.Join(t.TempDir(), "doc.md")
	if err := os.MkdirAll(clash, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := sp.AddExternalDir(clash); got != "doc.md" {
		t.Fatalf("clash alias = %q", got)
	}
	flat := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(flat, []byte("# Doc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := sp.AddExternal("doc.md"); got != "" && got == "doc.md" {
		t.Fatal("flat file reused imported folder's name")
	}
	if got := sp.AddExternal(flat); got != "doc 2.md" {
		t.Fatalf("flat file alias = %q", got)
	}

	store := NewStore(filepath.Join(root, "spaces.json"))
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.Get(ExternalID)
	if got == nil || len(got.ExternalDirs) != 3 || got.ExternalDirs["Notes"] != first || got.ExternalDirs["Notes 2"] != second {
		t.Fatalf("persisted dirs = %+v", got)
	}
}
