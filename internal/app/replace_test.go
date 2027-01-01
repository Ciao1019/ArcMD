package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/ui"
)

func TestReplaceFold(t *testing.T) {
	if s, n := replaceFold("Go go GO 狗", "go", "Rust"); s != "Rust Rust Rust 狗" || n != 3 {
		t.Fatal(s, n)
	}
	if s, n := replaceFold("abc", "x", "y"); s != "abc" || n != 0 {
		t.Fatal(s, n)
	}
}

func TestReplaceAcrossDocumentsAndUndo(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	for name, md := range map[string]string{"A.md": "# 甲\n\n旧名字出现一次", "Journal/B.md": "# 乙\n\n**旧名字**和旧名字"} {
		if err := vault.Write(root(a), name, md); err != nil {
			t.Fatal(err)
		}
	}
	if err := vault.Write(root(a), "Broken.arcmd", `{"format":"arcmd","version":99,"blocks":[]}`); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("A.md")
	a.refreshSearch()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	if !a.replace.open {
		t.Fatal("⇧⌘R opens the window")
	}
	tt.Type("旧名字")
	if err := tt.Focus("替换为"); err != nil {
		t.Fatal(err)
	}
	tt.Type("新名字")
	tt.Frame()
	if !tt.HasText("2 篇文档，共 3 处") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("全部替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(a.doc.ed.Text(), "新名字出现一次") {
		t.Fatal("the open document", a.doc.ed.Text())
	}
	b, _ := vault.Read(root(a), "Journal/B.md")
	if strings.Contains(b, "旧名字") || !strings.Contains(b, "**新名字**") {
		t.Fatal("the other document keeps its marks", b)
	}
	if !tt.HasText("已在 2 篇文档中替换 3 处") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	b, _ = vault.Read(root(a), "Journal/B.md")
	if !strings.Contains(b, "**旧名字**") || !strings.Contains(a.doc.ed.Text(), "旧名字出现一次") {
		t.Fatal("undo puts both back")
	}
}

// replaceInAll replaces find in every document of the active space and returns
// what the window said it had found.
func replaceInAll(t *testing.T, a *App, tt *ui.Tester, find, with string) string {
	t.Helper()
	a.refreshTree()
	a.refreshSearch()
	a.replace = replaceState{open: true, find: find, with: with}
	a.modelChanged()
	tt.Frame()
	found := ""
	for _, text := range tt.Texts() {
		if strings.Contains(text, " 篇文档，共 ") {
			found = text
		}
	}
	if err := tt.Click("全部替换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return found
}

func writeDocs(t *testing.T, a *App, docs map[string]string) {
	t.Helper()
	for name, text := range docs {
		if err := vault.Write(root(a), name, text); err != nil {
			t.Fatal(err)
		}
	}
}

// What is replaced is what was typed and counted: with its spaces, and also
// where a part of it has other formatting.
func TestReplaceWhatWasFound(t *testing.T) {
	for _, tc := range []struct{ find, with, text, want, found, done string }{
		{"cat ", "dog ", "The cat sat in category one.", "The dog sat in category one.", "1 篇文档，共 1 处", "已在 1 篇文档中替换 1 处"},
		{" cat", "", "A cat and a bobcat.", "A and a bobcat.", "1 篇文档，共 1 处", "已在 1 篇文档中替换 1 处"},
		{"旧的名字", "新名", "这是旧的**名字**，旧的名字。", "这是新名，新名。", "1 篇文档，共 2 处", "已在 1 篇文档中替换 2 处"},
	} {
		for _, open := range []bool{true, false} {
			a, tt := newTestApp(t)
			tt.Frame()
			writeDocs(t, a, map[string]string{"A.md": "# A\n\n" + tc.text + "\n"})
			a.refreshTree()
			if open {
				a.open("A.md")
				tt.Frame()
			}
			if found := replaceInAll(t, a, tt, tc.find, tc.with); found != tc.found {
				t.Errorf("%q: the window says %q, want %q", tc.find, found, tc.found)
			}
			if !tt.HasText(tc.done) {
				t.Errorf("%q: not said to be done: %v", tc.find, tt.Texts())
			}
			saveSettle(tt)
			if got, _ := vault.Read(root(a), "A.md"); got != "# A\n\n"+tc.want+"\n" {
				t.Errorf("%q (open: %v): got %q, want %q", tc.find, open, got, tc.want)
			}
		}
	}
}

// Undoing a replace takes back nothing else: a document that was edited since,
// or whose replace was undone already, stays as it is, and the toast says so.
func TestUndoReplaceLeavesLaterEdits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		since func(a *App, tt *ui.Tester)
		want  string
	}{
		{"typed", func(a *App, tt *ui.Tester) { tt.Type("后来") }, "草稿新名字后来"},
		{"undone with ⌘Z", func(a *App, tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyZ) }, "草稿旧名字"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Frame()
			writeDocs(t, a, map[string]string{"A.md": "旧名字\n", "B.md": "旧名字\n"})
			a.refreshTree()
			a.open("A.md")
			tt.Frame()
			a.doc.ed.Focus()
			a.doc.ed.SetSelection(0, 0)
			tt.Frame()
			tt.Type("草稿")
			tt.Frame()
			saveSettle(tt)
			replaceInAll(t, a, tt, "旧名字", "新名字")
			a.doc.ed.SetSelection(a.doc.ed.Len(), a.doc.ed.Len())
			a.doc.ed.Focus()
			tt.Frame()
			tc.since(a, tt)
			tt.Frame()
			if err := tt.Click("撤销"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := a.doc.ed.Text(); got != tc.want {
				t.Errorf("the open document is %q, want %q", got, tc.want)
			}
			if b, _ := vault.Read(root(a), "B.md"); b != "旧名字\n" {
				t.Errorf("the other document is %q", b)
			}
			if !tt.HasText("1 篇文档在替换后又被修改，没有撤销。") {
				t.Error(tt.Texts())
			}
		})
	}
}

// Folding a section, or typing something and undoing it, is no later edit.
func TestUndoReplaceAfterFoldingOrUndoneTyping(t *testing.T) {
	for name, since := range map[string]func(a *App, tt *ui.Tester){
		"folded": func(a *App, _ *ui.Tester) { a.doc.ed.Engine.ToggleFold(a.doc.ed.Doc.Blocks[0].ID) },
		"typed and undone": func(_ *App, tt *ui.Tester) {
			tt.Type("后来")
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyZ)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Frame()
			writeDocs(t, a, map[string]string{"A.md": "## 标题\n\n旧名字\n"})
			a.refreshTree()
			a.open("A.md")
			tt.Frame()
			replaceInAll(t, a, tt, "旧名字", "新名字")
			a.doc.ed.SetSelection(a.doc.ed.Len(), a.doc.ed.Len())
			a.doc.ed.Focus()
			tt.Frame()
			revision := a.doc.ed.Revision()
			since(a, tt)
			tt.Frame()
			if a.doc.ed.Revision() == revision || !strings.Contains(a.doc.ed.Text(), "新名字") || strings.Contains(a.doc.ed.Text(), "后来") {
				t.Fatalf("the document is %q", a.doc.ed.Text())
			}
			if err := tt.Click("撤销"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := a.doc.ed.Text(); !strings.Contains(got, "旧名字") {
				t.Errorf("not undone: %q, %q", got, tt.Texts())
			}
		})
	}
}

// The window and the replacement agree about the spaces around a whiteboard's
// texts, and moving the canvas is no later edit.
func TestReplaceOnWhiteboard(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	scene := whiteboard.NewScene()
	for i, text := range []string{"a cat ", "cat food"} {
		el := whiteboard.NewElement(whiteboard.KindText, 0, float32(100*i), 200, 40)
		el.Text = text
		scene.Elements = append(scene.Elements, el)
	}
	data, err := whiteboard.ExportEmbeddedSVG(scene, whiteboard.DefaultLightPalette())
	if err != nil {
		t.Fatal(err)
	}
	writeDocs(t, a, map[string]string{"Board.excalidraw.svg": data})
	a.refreshTree()
	a.open("Board.excalidraw.svg")
	tt.Frame()
	texts := func() (out []string) {
		for _, el := range a.doc.board.Scene.Elements {
			out = append(out, el.Text)
		}
		return out
	}
	before := texts()
	if found := replaceInAll(t, a, tt, "cat ", "dog "); found != "1 篇文档，共 1 处" {
		t.Errorf("the window says %q", found)
	}
	if got := texts(); !slices.Equal(got, []string{"a cat ", "dog food"}) || !tt.HasText("已在 1 篇文档中替换 1 处") {
		t.Errorf("the texts are %q, %q", got, tt.Texts())
	}
	a.doc.board.RestoreViewport(40, 40, 1)
	tt.Frame()
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := texts(); !slices.Equal(got, before) {
		t.Errorf("after undoing, the texts are %q", got)
	}
}

// The document may be in the background when its replace is undone.
func TestUndoReplaceAfterSwitchingDocuments(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	writeDocs(t, a, map[string]string{"A.md": "旧名字\n", "B.md": "另一篇\n"})
	a.refreshTree()
	a.open("A.md")
	tt.Frame()
	replaceInAll(t, a, tt, "旧名字", "新名字")
	a.open("B.md")
	tt.Frame()
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	saveSettle(tt)
	if got, _ := vault.Read(root(a), "A.md"); got != "旧名字\n" {
		t.Errorf("the document is %q after undoing", got)
	}
}

// What was thrown away with a document that was closed without saving does not
// come back when its replace is undone.
func TestUndoReplaceAfterClosingWithoutSaving(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.NoAutosave = true
	tt.Frame()
	writeDocs(t, a, map[string]string{"A.md": "旧名字\n", "B.md": "另一篇\n"})
	a.refreshTree()
	a.open("A.md")
	tt.Frame()
	a.doc.ed.Focus()
	a.doc.ed.SetSelection(0, 0)
	tt.Frame()
	tt.Type("草稿")
	tt.Frame()
	replaceInAll(t, a, tt, "旧名字", "新名字")
	a.open("B.md")
	tt.Frame()
	if err := tt.Click("不保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, _ := vault.Read(root(a), "A.md"); got != "旧名字\n" {
		t.Errorf("the document is %q after undoing", got)
	}
	if tt.HasText("1 篇文档在替换后又被修改，没有撤销。") {
		t.Error("said to have been changed since")
	}
}

// After more was typed and the document was closed without saving, its file stays
// as it was saved last. Only when that was after the replace, the toast says so.
func TestUndoReplaceAfterThrowingAwayLaterEdits(t *testing.T) {
	save := func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyS) }
	for _, tc := range []struct {
		name          string
		before, after func(tt *ui.Tester) // of typing
		want          string
		told          bool
	}{
		{"nothing saved", nil, nil, "旧名字\n", false},
		{"replace saved", save, nil, "新名字\n", true},
		{"typing saved and undone", nil, func(tt *ui.Tester) {
			save(tt)
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyZ)
		}, "新名字后来\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			a.prefs.NoAutosave = true
			tt.Frame()
			writeDocs(t, a, map[string]string{"A.md": "旧名字\n", "B.md": "另一篇\n"})
			a.refreshTree()
			a.open("A.md")
			tt.Frame()
			replaceInAll(t, a, tt, "旧名字", "新名字")
			if tc.before != nil {
				tc.before(tt)
			}
			a.doc.ed.Focus()
			a.doc.ed.SetSelection(a.doc.ed.Len(), a.doc.ed.Len())
			tt.Frame()
			tt.Type("后来")
			tt.Frame()
			if tc.after != nil {
				tc.after(tt)
				tt.Frame()
			}
			a.open("B.md")
			tt.Frame()
			for _, button := range []string{"不保存", "撤销"} {
				if err := tt.Click(button); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}
			if got, _ := vault.Read(root(a), "A.md"); got != tc.want {
				t.Errorf("the document is %q, want %q", got, tc.want)
			}
			if told := tt.HasText("1 篇文档在替换后又被修改，没有撤销。"); told != tc.told {
				t.Errorf("said to have been changed since: %v", told)
			}
		})
	}
}

// A document that was opened since keeps what is being typed in it, without a
// conflict with its file.
func TestUndoReplaceLeavesDocumentsOpenedSince(t *testing.T) {
	for name, openBefore := range map[string]bool{"closed and opened again": true, "opened": false} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Frame()
			writeDocs(t, a, map[string]string{"A.md": "旧名字\n", "B.md": "另一篇\n"})
			a.refreshTree()
			if openBefore {
				a.open("A.md")
				tt.Frame()
			}
			replaceInAll(t, a, tt, "旧名字", "新名字")
			a.open("B.md")
			tt.Frame()
			a.open("A.md")
			tt.Frame()
			a.doc.ed.Focus()
			a.doc.ed.SetSelection(a.doc.ed.Len(), a.doc.ed.Len())
			tt.Frame()
			tt.Type("后来")
			tt.Frame()
			if err := tt.Click("撤销"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText("1 篇文档在替换后又被修改，没有撤销。") {
				t.Error(tt.Texts())
			}
			saveSettle(tt)
			if got, _ := vault.Read(root(a), "A.md"); got != "新名字后来\n" || a.doc.conflict {
				t.Errorf("the document is %q, in conflict: %v", got, a.doc.conflict)
			}
		})
	}
}

// Documents of other spaces do not take the places of the active space's.
func TestReplaceFindsActiveSpaceBeforeLimit(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	docs := map[string]string{}
	for i := range replaceLimit + 1 {
		docs[fmt.Sprintf("%d.md", i)] = "needle needle\n"
	}
	addSpace(t, a, "Many", docs)
	writeDocs(t, a, map[string]string{"A.md": "needle\n"})
	a.refreshTree()
	a.refreshSearch()
	a.replace.find = "needle"
	if hits := a.replaceHits(); len(hits) != 1 || hits[0].Path != "A.md" {
		t.Errorf("found %d documents", len(hits))
	}
}

func TestExportHTML(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	a.exportHTML()
	a.exportHTML()
	page, err := os.ReadFile(filepath.Join(root(a), "Welcome.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	if !strings.HasPrefix(s, "<!doctype html>") || !strings.Contains(s, "<title>Welcome</title>") || !strings.Contains(s, "<h1>Welcome to ArcMD</h1>") {
		t.Fatal(s[:200])
	}
	if _, err := os.Stat(filepath.Join(root(a), "Welcome 2.html")); err != nil {
		t.Fatal("a second export is numbered, never replacing the first")
	}
}
