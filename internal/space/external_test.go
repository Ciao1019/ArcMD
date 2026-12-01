package space

import (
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
