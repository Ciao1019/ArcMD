package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The note's file starts with a title and gets a dated section per commit.
func TestAppendStickyEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), stickyFileName)
	if err := appendStickyEntry(path, "买牛奶"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "# 速记\n") {
		t.Fatalf("file does not start with its title:\n%s", text)
	}
	if !strings.Contains(text, "买牛奶") {
		t.Fatalf("first entry missing:\n%s", text)
	}
	if !strings.Contains(text, "\n## ") {
		t.Fatalf("first entry has no dated heading:\n%s", text)
	}

	if err := appendStickyEntry(path, "再记一条"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text = string(data)
	if !strings.Contains(text, "买牛奶") || !strings.Contains(text, "再记一条") {
		t.Fatalf("second entry replaced the first:\n%s", text)
	}
	if strings.Count(text, "# 速记") != 1 {
		t.Fatalf("title written more than once:\n%s", text)
	}
}

// The last sections of the note are what the "最近" layer lists, newest last.
func TestParseStickyRecent(t *testing.T) {
	body := "# 速记\n\n## 2026-12-08 17:14\n\n第一条\n\n## 2026-12-08 17:15\n\n第二条\n第二行\n"
	notes := parseStickyRecent(body, 3)
	if len(notes) != 2 {
		t.Fatalf("got %d notes, want 2: %#v", len(notes), notes)
	}
	if notes[0].when != "2026-12-08 17:14" || notes[0].text != "第一条" {
		t.Fatalf("first note is %#v", notes[0])
	}
	if notes[1].text != "第二条" {
		t.Fatalf("second note takes its first line, got %q", notes[1].text)
	}
	if tail := parseStickyRecent(body, 1); len(tail) != 1 || tail[0].text != "第二条" {
		t.Fatalf("max keeps the newest, got %#v", tail)
	}
	// A tail cut in the middle of a section loses that section, not the rest.
	cut := "于是一段被切开的文字\n\n## 2026-12-08 18:00\n\n第三条\n"
	if got := parseStickyRecent(cut, 3); len(got) != 1 || got[0].text != "第三条" {
		t.Fatalf("partial first block should be skipped, got %#v", got)
	}
}

// The panel shows the draft as the paper, and Escape puts the words in the
// space's 速记.md after saying so.
func TestStickyPanelShowsDraftAndCommits(t *testing.T) {
	a, _ := newTestApp(t)
	a.sticky.open = true
	a.sticky.draft = "张永帅北京开往莫斯科的快车"
	tt := ui.NewTester(a.stickyView, stickyWidth, stickyHeight)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	field, ok := tt.AccessNamed("速记内容")
	if !ok {
		t.Fatalf("no note field: %q", tt.Texts())
	}
	if field.Value != "张永帅北京开往莫斯科的快车" {
		t.Fatalf("field shows %q, want the draft", field.Value)
	}
	if !tt.HasText("速记") {
		t.Fatalf("panel does not name the file: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.sticky.phase == nil || a.sticky.phase.Get() != stickySaved {
		t.Fatalf("Escape did not show what became of the note")
	}
	if !a.sticky.open {
		t.Fatal("panel closed before the result could be read")
	}

	tt.Advance(stickyEcho + 50*time.Millisecond)
	if a.sticky.open {
		t.Fatal("panel outlived the result line")
	}
	target := filepath.Join(root(a), stickyFileName)
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("note not written to %s: %v", target, err)
	}
	if !strings.Contains(string(data), "张永帅北京开往莫斯科的快车") {
		t.Fatalf("note missing from %s:\n%s", target, data)
	}
	if a.sticky.draft != "" {
		t.Fatalf("draft kept after the commit: %q", a.sticky.draft)
	}
}

// Losing focus is not a commit: the draft stays and nothing is written.
func TestStickyDismissKeepsDraft(t *testing.T) {
	a, _ := newTestApp(t)
	a.sticky.open = true
	a.sticky.draft = "还没写完的一句"
	a.stickyDismiss()

	if a.sticky.open {
		t.Fatal("dismiss left the panel open")
	}
	if a.sticky.draft != "还没写完的一句" {
		t.Fatalf("draft lost on dismiss: %q", a.sticky.draft)
	}
	if !a.sticky.keptDraft {
		t.Fatal("panel does not say the draft was kept")
	}
	target := filepath.Join(root(a), stickyFileName)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("dismiss wrote the file: %v", err)
	}
}

// An empty panel closes without writing anything.
func TestStickyEmptySaveWritesNothing(t *testing.T) {
	a, _ := newTestApp(t)
	a.sticky.open = true
	a.sticky.draft = "  \n\n"
	a.stickySave()

	target := filepath.Join(root(a), stickyFileName)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("an empty note wrote the file: %v", err)
	}
}
