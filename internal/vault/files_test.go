package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilesExplicitBoundary(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "chosen.md")
	if err := os.WriteFile(file, []byte("chosen"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sibling.md"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	f := Files{"chosen.md": file, "../escape.md": file, "bad.md": "relative.md"}
	if p, err := f.Resolve("chosen.md"); err != nil || p != file {
		t.Fatal(p, err)
	}
	for _, rel := range []string{"sibling.md", "../escape.md", "bad.md", file} {
		if _, err := f.Resolve(rel); err == nil {
			t.Fatalf("resolved %s", rel)
		}
	}
	if list := f.Tree(); len(list) != 1 || list[0].Dir || list[0].Name != "chosen.md" {
		t.Fatal(list)
	}
	if _, err := Resolve(t.TempDir(), file); err == nil {
		t.Fatal("ordinary boundary weakened")
	}
}

func TestFilesMissingDetection(t *testing.T) {
	root := t.TempDir()
	keptMD := filepath.Join(root, "kept.md")
	keptPDF := filepath.Join(root, "kept.pdf")
	goneMD := filepath.Join(root, "gone.md")
	gonePDF := filepath.Join(root, "gone.pdf")
	goneDir := filepath.Join(root, "vanished")
	goneNested := filepath.Join(goneDir, "nested.md")
	turnedDir := filepath.Join(root, "replaced.md")

	for _, p := range []string{keptMD, keptPDF} {
		if err := os.WriteFile(p, []byte("ok"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(turnedDir, 0700); err != nil {
		t.Fatal(err)
	}

	f := Files{
		"kept.md":     keptMD,
		"kept.pdf":    keptPDF,
		"gone.md":     goneMD,
		"gone.pdf":    gonePDF,
		"nested.md":   goneNested,
		"replaced.md": turnedDir,
	}

	wantMissing := map[string]bool{
		"kept.md":     false,
		"kept.pdf":    false,
		"gone.md":     true,
		"gone.pdf":    true,
		"nested.md":   true,
		"replaced.md": true,
	}

	for rel, want := range wantMissing {
		if got := f.Missing(rel); got != want {
			t.Fatalf("Missing(%q) = %v, want %v", rel, got, want)
		}
	}
	if f.Missing("unregistered.md") {
		t.Fatal("unregistered entry reported missing")
	}

	nodes := f.Tree()
	if len(nodes) != len(wantMissing) {
		t.Fatalf("Tree len = %d, want %d", len(nodes), len(wantMissing))
	}
	for _, n := range nodes {
		if n.Missing != wantMissing[n.Path] {
			t.Fatalf("node %q Missing = %v, want %v", n.Path, n.Missing, wantMissing[n.Path])
		}
		if !n.Missing && n.Modified.IsZero() {
			t.Fatalf("existing node %q has zero Modified time", n.Path)
		}
	}
}

func TestFilesNestedPathsAndTree(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"standalone.md", "notes/a.md", "notes/sub/b.md"} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(rel), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := Files{
		"standalone.md":    filepath.Join(root, "standalone.md"),
		"notes/a.md":       filepath.Join(root, "notes", "a.md"),
		"notes/sub/b.md":   filepath.Join(root, "notes", "sub", "b.md"),
		"../escape.md":     filepath.Join(root, "standalone.md"),
		"notes/../up.md":   filepath.Join(root, "standalone.md"),
		"notes\\win.md":    filepath.Join(root, "standalone.md"),
		"notes//double.md": filepath.Join(root, "standalone.md"),
		"/abs.md":          filepath.Join(root, "standalone.md"),
	}
	for _, rel := range []string{"standalone.md", "notes/a.md", "notes/sub/b.md"} {
		if _, err := f.Resolve(rel); err != nil {
			t.Fatalf("Resolve(%q): %v", rel, err)
		}
	}
	for _, rel := range []string{"../escape.md", "notes/../up.md", "notes\\win.md", "notes//double.md", "/abs.md", "notes"} {
		if _, err := f.Resolve(rel); err == nil {
			t.Fatalf("Resolve(%q) succeeded", rel)
		}
	}
	if docs := f.List(); len(docs) != 3 {
		t.Fatalf("List = %v", docs)
	}
	nodes := f.Tree()
	if len(nodes) != 2 || !nodes[0].Dir || nodes[0].Name != "notes" || nodes[0].Path != "notes" || nodes[1].Dir || nodes[1].Name != "standalone.md" {
		t.Fatalf("top-level tree = %+v", nodes)
	}
	notes := nodes[0]
	if len(notes.Children) != 2 || !notes.Children[0].Dir || notes.Children[0].Name != "sub" || notes.Children[1].Dir || notes.Children[1].Name != "a.md" {
		t.Fatalf("notes children = %+v", notes.Children)
	}
	sub := notes.Children[0]
	if len(sub.Children) != 1 || sub.Children[0].Path != "notes/sub/b.md" || sub.Children[0].Dir {
		t.Fatalf("sub children = %+v", sub.Children)
	}
	if n := Find(nodes, "notes/sub/b.md"); n == nil || n.Dir || n.Missing {
		t.Fatalf("Find nested = %+v", n)
	}
}
