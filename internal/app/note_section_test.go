package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

func TestNoteSectionChineseInputAutosaveAndReopen(t *testing.T) {
	for _, mode := range []string{"typing", "auto-closers", "unmark", "paste", "plain-paste"} {
		t.Run(mode, func(t *testing.T) {
			a, tester := newTestApp(t)
			writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n## 这是2级标题\n\n引用正文\n\n### 子标题\n\n子章节内容\n\n## 下一节\n\n不应引用")
			writeElsewhere(t, a, "宿主.md", "")
			a.refreshTree()
			a.open("宿主.md")
			ed := a.doc.ed
			ed.RequestFocus = true
			tester.Frame()
			ref := "![[日记模板.md#这是2级标题]]"
			switch mode {
			case "typing", "auto-closers":
				for _, part := range []string{"!", "[", "[", "日记模板", ".md#", "这是2级标题", "]", "]"} {
					if mode == "auto-closers" && part == "]" {
						continue
					}
					if strings.ContainsAny(part, "日这") {
						tester.Compose(part, ui.UTF16Len(part))
					}
					tester.Type(part)
				}
				if mode == "auto-closers" {
					tester.Frame()
					tester.Advance(600 * time.Millisecond)
					tester.Frame()
				}
			case "unmark":
				tester.Compose(ref, ui.UTF16Len(ref))
				ed.UnmarkText()
			case "paste", "plain-paste":
				tester.SetClipboard(ref)
				mods := ui.Cmd
				if mode == "plain-paste" {
					mods |= ui.Shift
				}
				tester.Key(mods, ui.KeyV)
			}
			tester.Frame()
			if ed.Doc.Blocks[0].Kind != "image" || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
				t.Fatalf("input did not create section: %+v", ed.Doc.Blocks[0])
			}
			if _, found := tester.Find("打开引用章节 日记模板.md#这是2级标题"); !found {
				t.Fatal("section source button missing")
			}
			tester.Advance(autosaveDelay + time.Millisecond)
			stored, err := os.ReadFile(filepath.Join(root(a), "宿主.md"))
			if err != nil || !strings.Contains(string(stored), ref) {
				t.Fatalf("saved escaped literal instead of reference: %q %v", stored, err)
			}
			a.open("日记模板.md")
			a.open("宿主.md")
			tester.Frame()
			if a.doc.ed.Doc.Blocks[0].Kind != "image" {
				t.Fatal("reopened reference became literal")
			}
		})
	}
}

func TestNoteSectionSourceAndNavigation(t *testing.T) {
	a, tt := newTestApp(t)
	writeElsewhere(t, a, "Source.md", "# Details\n\nOriginal\n\n## Child\n\nIncluded\n\n# Stop\n\nExcluded")
	writeElsewhere(t, a, "Host.md", "![[Source#Details]]")
	a.refreshTree()
	a.open("Host.md")
	source := a.doc
	section, err := a.loadNoteSectionFor(source, "Source#Details")
	if err != nil || !strings.Contains(section.Document.PlainText(), "Included") || strings.Contains(section.Document.PlainText(), "Excluded") {
		t.Fatalf("section: %+v %v", section, err)
	}
	a.open("Source.md")
	a.doc.ed.Engine.ReplaceDocument(editor.ImportMarkdown("# Details\n\nUnsaved"))
	live, err := a.loadNoteSectionFor(source, "Source#Details")
	if err != nil || !strings.Contains(live.Document.PlainText(), "Unsaved") || live.Revision == section.Revision {
		t.Fatalf("live: %+v %v", live, err)
	}
	a.doc.source = true
	a.doc.ensureSourceInit()
	a.doc.preview = "# Details\n\nSource buffer"
	live, err = a.loadNoteSectionFor(source, "Source#Details")
	if err != nil || !strings.Contains(live.Document.PlainText(), "Source buffer") {
		t.Fatalf("source mode: %+v %v", live, err)
	}
	a.open("Host.md")
	tt.Frame()
	if err := tt.Click("打开引用章节 Source#Details"); err != nil {
		t.Fatal(err)
	}
	if a.doc.rel != "Source.md" {
		t.Fatalf("opened %s", a.doc.rel)
	}
	if _, err := a.loadNoteSectionFor(source, "Source#Missing"); err == nil {
		t.Fatal("missing heading accepted")
	}
}

func TestNoteSectionSourceSwitchKeepsAutoPairedReference(t *testing.T) {
	a, tester := newTestApp(t)
	writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n## 这是2级标题\n\n正文")
	writeElsewhere(t, a, "宿主.md", "")
	a.refreshTree()
	a.open("宿主.md")
	ed := a.doc.ed
	ed.RequestFocus = true
	tester.Frame()
	for _, part := range []string{"!", "[", "[", "日记模板.md", "#", "这是2级标题"} {
		if part == "日记模板.md" || part == "这是2级标题" {
			tester.Compose(part, ui.UTF16Len(part))
		}
		tester.Type(part)
	}
	a.toggleSource()
	if !strings.Contains(a.doc.preview, "![[日记模板.md#这是2级标题]]") || strings.Contains(a.doc.preview, `!\[\[`) {
		t.Fatalf("source kept escaped literal: %q", a.doc.preview)
	}
}

func TestNoteSectionPrefixBangOnExistingLink(t *testing.T) {
	a, tester := newTestApp(t)
	writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n## 这是2级标题\n\n正文")
	writeElsewhere(t, a, "宿主.md", "")
	a.refreshTree()
	a.open("宿主.md")
	ed := a.doc.ed
	ed.RequestFocus = true
	tester.Frame()
	for _, part := range []string{"[", "[", "日记模板.md", "#", "这是2级标题"} {
		if part == "日记模板.md" || part == "这是2级标题" {
			tester.Compose(part, ui.UTF16Len(part))
		}
		tester.Type(part)
	}
	ed.SetSelection(0, 0)
	tester.Frame()
	tester.Type("!")
	if ed.Doc.Blocks[0].Kind != "image" || ed.Doc.Blocks[0].URL != "日记模板.md#这是2级标题" {
		t.Fatalf("prefix ! stayed literal: %+v", ed.Doc.Blocks[0])
	}
	tester.Advance(autosaveDelay + time.Millisecond)
	stored, err := os.ReadFile(filepath.Join(root(a), "宿主.md"))
	if err != nil || strings.Contains(string(stored), `!\[\[`) || !strings.Contains(string(stored), "![[日记模板.md#这是2级标题]]") {
		t.Fatalf("saved escaped literal: %q %v", stored, err)
	}
}

func TestNoteSectionHeadingSuggestions(t *testing.T) {
	a, _ := newTestApp(t)
	writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n###### Status\n\n## 这是2级标题\n\n##### 这是5级标题\n\n## 重复\n\n## 重复\n")
	writeElsewhere(t, a, "宿主.md", "")
	a.refreshTree()
	a.open("宿主.md")
	items := a.wikiHeadingsFor(a.doc, "日记模板", "")
	want := []string{"日记模板", "Status", "这是2级标题", "这是5级标题", "重复"}
	if len(items) != len(want) {
		t.Fatalf("headings = %+v", items)
	}
	for i, name := range want {
		if items[i].Name != name {
			t.Fatalf("heading %d = %q, want %q", i, items[i].Name, name)
		}
	}
	if items[1].Hint != "6 级标题" || items[2].Hint != "2 级标题" || items[3].Hint != "5 级标题" {
		t.Fatalf("heading hints = %+v", items)
	}
	filtered := a.wikiHeadingsFor(a.doc, "日记模板", "5级")
	if len(filtered) != 1 || filtered[0].Name != "这是5级标题" {
		t.Fatalf("filtered headings = %+v", filtered)
	}
}

func TestNoteSectionEmbedCompletionFlow(t *testing.T) {
	a, tester := newTestApp(t)
	writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n## 这是2级标题\n\n正文\n\n##### 这是5级标题\n\n五级正文")
	writeElsewhere(t, a, "宿主.md", "")
	a.refreshTree()
	a.open("宿主.md")
	ed := a.doc.ed
	ed.RequestFocus = true
	tester.Frame()
	for _, part := range []string{"!", "[", "["} {
		tester.Type(part)
	}
	tester.Frame()
	if !tester.HasText("嵌入文档") {
		t.Fatal("embed completion did not open")
	}
	tester.Type("日记模板")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[日记模板]]" {
		t.Fatalf("document completion text %q", got)
	}
	tester.Type("#")
	tester.Frame()
	if !tester.HasText("选择标题") || !tester.HasText("这是2级标题") {
		t.Fatal("heading completion did not open")
	}
	tester.Type("5级")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := ed.Doc.Blocks[0].Text(); got != "![[日记模板#这是5级标题]]" {
		t.Fatalf("heading completion text %q", got)
	}
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if ed.Doc.Blocks[0].Kind != "image" || ed.Doc.Blocks[0].URL != "日记模板#这是5级标题" {
		t.Fatalf("completion did not become a section: %+v", ed.Doc.Blocks[0])
	}
	tester.Advance(autosaveDelay + time.Millisecond)
	stored, err := os.ReadFile(filepath.Join(root(a), "宿主.md"))
	if err != nil || !strings.Contains(string(stored), "![[日记模板#这是5级标题]]") {
		t.Fatalf("saved %q %v", stored, err)
	}
}

func TestNoteSectionDiskRefreshAndReveal(t *testing.T) {
	a, _ := newTestApp(t)
	writeElsewhere(t, a, "Notes/Source.md", "# Details\n\nOriginal")
	writeElsewhere(t, a, "Host.md", "![[Notes/Source#Details]]")
	a.refreshTree()
	a.open("Host.md")
	first, err := a.loadNoteSectionFor(a.doc, "Notes/Source#Details")
	if err != nil {
		t.Fatal(err)
	}
	next, err := a.loadNoteSectionFor(a.doc, "Notes/Source#Details")
	if err != nil || next.Document != first.Document || next.Revision != first.Revision {
		t.Fatal("unchanged source cache missed")
	}
	writeElsewhere(t, a, "Notes/Source.md", "# Details\n\nUpdated disk content")
	next, err = a.loadNoteSectionFor(a.doc, "Notes/Source#Details")
	if err != nil || next.Revision == first.Revision || !strings.Contains(next.Document.PlainText(), "Updated") {
		t.Fatalf("disk refresh: %+v %v", next, err)
	}
	revealed := ""
	a.revealFile = func(full string) { revealed = full }
	a.revealNoteSectionFrom(a.doc, "Notes/Source#Details")
	if revealed != filepath.Join(root(a), "Notes/Source.md") {
		t.Fatalf("revealed %q", revealed)
	}
	if err := os.Remove(revealed); err != nil {
		t.Fatal(err)
	}
	if _, err := a.loadNoteSectionFor(a.doc, "Notes/Source#Details"); err == nil {
		t.Fatal("removed source stayed cached")
	}
	for _, ref := range []string{"../../outside.md#Details", "Notes/image.png#Details", "Notes/Source.md#"} {
		if _, _, _, err := a.resolveNoteSection(a.doc, ref); err == nil {
			t.Fatalf("invalid reference accepted: %s", ref)
		}
	}
}

func TestNoteSectionResourceSurvivesDocumentRetirement(t *testing.T) {
	a, _ := newTestApp(t)
	writeElsewhere(t, a, "Source.md", "# Details\n\n![asset](asset.png)")
	writeElsewhere(t, a, "Host.md", "![[Source#Details]]")
	if err := os.WriteFile(filepath.Join(root(a), "asset.png"), encodeTestPNG(t, 24, 16), 0600); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Host.md")
	section, err := a.loadNoteSectionFor(a.doc, "Source#Details")
	if err != nil {
		t.Fatal(err)
	}
	a.withDocument(a.doc, func() {
		if section.Options.LoadImage("asset.png").Bitmap == nil {
			t.Fatal("source image did not load")
		}
	})
	a.retireClosedDocuments()
	if section.Options.LoadImage("asset.png").Bitmap == nil {
		t.Fatal("document retirement closed a cached section resource")
	}
	var resource *document
	for _, cached := range a.noteCache {
		resource = cached.resource
	}
	writeElsewhere(t, a, "Source.md", "# Details\n\nUpdated source")
	if _, err := a.loadNoteSectionFor(a.doc, "Source#Details"); err != nil {
		t.Fatal(err)
	}
	if resource == nil || !resource.closed.Load() {
		t.Fatal("obsolete source resource was not released")
	}
}

func TestNoteSectionCacheEvictsOneOldEntryAtCapacity(t *testing.T) {
	a, _ := newTestApp(t)
	for index := 0; index < 129; index++ {
		writeElsewhere(t, a, fmt.Sprintf("Source%d.md", index), "# Details\n\nSource")
	}
	writeElsewhere(t, a, "Host.md", "host")
	a.refreshTree()
	a.open("Host.md")
	for index := 0; index < 129; index++ {
		if _, err := a.loadNoteSectionFor(a.doc, fmt.Sprintf("Source%d#Details", index)); err != nil {
			t.Fatalf("load source %d: %v", index, err)
		}
	}
	if len(a.noteCache) != 128 {
		t.Fatalf("cache size = %d; want 128", len(a.noteCache))
	}
	last, err := a.loadNoteSectionFor(a.doc, "Source128#Details")
	if err != nil {
		t.Fatal(err)
	}
	again, err := a.loadNoteSectionFor(a.doc, "Source128#Details")
	if err != nil || again.Revision != last.Revision {
		t.Fatalf("recent entry was not retained: revisions %d and %d, error %v", last.Revision, again.Revision, err)
	}
	if _, err := a.loadNoteSectionFor(a.doc, "Source0#Details"); err != nil {
		t.Fatal(err)
	}
	again, err = a.loadNoteSectionFor(a.doc, "Source128#Details")
	if err != nil || again.Revision != last.Revision {
		t.Fatalf("reading one evicted entry disturbed hot entry: revisions %d and %d, error %v", last.Revision, again.Revision, err)
	}
	if len(a.noteCache) != 128 {
		t.Fatalf("cache size = %d; want 128", len(a.noteCache))
	}
}
