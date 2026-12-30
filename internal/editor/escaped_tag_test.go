package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/wiki"
)

// shownTags are the tags that a click finds in e.
func shownTags(e *Editor) (tags []string) {
	for at := 0; at <= e.Len(); at++ {
		if name := e.tagAt(at); name != "" && !slices.Contains(tags, name) {
			tags = append(tags, name)
		}
	}
	return tags
}

// A # typed with a backslash starts no tag, whatever follows it, and is still
// none after the document was saved and opened again.
func TestEscapedHashIsNoTag(t *testing.T) {
	for _, tc := range []struct {
		typed, text, saved string
		tags               []string
	}{
		{`\#abc`, "#abc", `\#abc`, nil},
		{`\#中文`, "#中文", `\#中文`, nil},
		{`\# 中文`, "# 中文", `\# 中文`, nil},
		{`一 \#abc 二`, "一 #abc 二", `一 \#abc 二`, nil},
		{`\#abc #def`, "#abc #def", `\#abc #def`, []string{"def"}},
		{`#def \#abc \#ghi`, "#def #abc #ghi", `#def \#abc \#ghi`, []string{"def"}},
		{`#abc`, "#abc", `#abc`, []string{"abc"}},
		{`a\#b`, "a#b", `a#b`, nil},
		{`\##abc`, "##abc", `##abc`, nil},
		{`\\#abc`, `\#abc`, `\\#abc`, nil},
	} {
		e, tt := newTester("")
		focus(e, tt)
		typeKeys(tt, tc.typed)
		doc := e.Committed()
		if doc.PlainText() != tc.text {
			t.Errorf("typed %q, got %q, want %q", tc.typed, doc.PlainText(), tc.text)
		}
		saved := ExportMarkdown(doc)
		if saved != tc.saved+"\n" {
			t.Errorf("typed %q, saved %q, want %q", tc.typed, saved, tc.saved)
		}
		opened, _ := newTester(saved)
		for _, e := range []*Editor{e, opened} {
			if got := shownTags(e); !slices.Equal(got, tc.tags) {
				t.Errorf("typed %q, the page has the tags %q, want %q", tc.typed, got, tc.tags)
			}
			text, spans := e.Doc.PlainTextAndCodeSpans()
			if got := wiki.TagNamesExcluding(text, spans); !slices.Equal(got, tc.tags) {
				t.Errorf("typed %q, the document has the tags %q, want %q", tc.typed, got, tc.tags)
			}
		}
		text, _, spans := ExtractMarkdownTextAndCodeSpans(saved)
		if got := wiki.TagNamesExcluding(text, spans); !slices.Equal(got, tc.tags) {
			t.Errorf("typed %q, the index has the tags %q, want %q", tc.typed, got, tc.tags)
		}
	}
}

// The backslash is there next to formatting, in cells and in quotes too, and
// stays when the rest of the block changes.
func TestEscapedHashKeepsBackslashWhenEdited(t *testing.T) {
	for _, source := range []string{
		`begin **bold** \#abc end`,
		`begin **\#abc** end`,
		`begin**\#abc** end`,
		`begin [x](u.md#frag) \#abc end`,
		`begin ==light== \#abc end`,
		"begin `\\#code` \\#abc end",
		`begin <span style="color:#2EA121" data-color="green">x</span> \#abc end`,
		`begin ![a](a.png) \#abc end`,
		`begin <!-- #note --> \#abc end`,
		`# begin \#abc end`,
		`> begin \#abc end`,
		`- begin \#abc end`,
		"> [!NOTE]\n> begin \\#abc end",
		"> [!TIP]\n> <span data-emoji=\"🚀\"></span>begin **bold** \\#abc end",
		"Text[^1].\n\n[^1]: begin \\#abc end",
		"| begin | x |\n| --- | --- |\n| a \\#abc | **b** \\#def |",
		`<img src="a.png" align="left">  begin \#abc end`,
	} {
		e, _ := newTester(source)
		if got := shownTags(e); len(got) != 0 {
			t.Errorf("%q has the tags %q", source, got)
		}
		text, _, spans := ExtractMarkdownTextAndCodeSpans(source)
		if got := wiki.TagNamesExcluding(text, spans); len(got) != 0 {
			t.Errorf("%q has the tags %q in the index", source, got)
		}
		at := strings.Index(e.Text(), "begin")
		e.SetSelection(document.Len(e.Text()[:at]), document.Len(e.Text()[:at]))
		e.Buffer.ReplaceText(nil, "We ")
		got, want := ExportMarkdown(e.Committed()), strings.Replace(source, "begin", "We begin", 1)
		if strings.Count(got, `\#`) != strings.Count(want, `\#`) || strings.Contains(got, escapedHash) {
			t.Errorf("%q is saved as %q", source, got)
		}
		opened, _ := newTester(got)
		if tags := shownTags(opened); len(tags) != 0 || opened.Text() != e.Text() {
			t.Errorf("%q is read as %q with the tags %q", got, opened.Text(), tags)
		}
	}
}

// The page and the index agree on a # written as an entity.
func TestHashAsEntityIsNoTag(t *testing.T) {
	const source = "one &#35;abc two &#x23;def #tag"
	e, _ := newTester(source)
	text, _, spans := ExtractMarkdownTextAndCodeSpans(source)
	if page, index := shownTags(e), wiki.TagNamesExcluding(text, spans); !slices.Equal(page, []string{"tag"}) || !slices.Equal(index, page) {
		t.Errorf("the page has the tags %q, the index %q", page, index)
	}
}

// Renaming a tag leaves what is escaped behind its backslash.
func TestEscapedHashAfterRenamedTag(t *testing.T) {
	e, _ := newTester(`#old one \#abc two #old three \*x\* and \#old`)
	e.Engine.MapProse(func(s string) string {
		s, _ = wiki.RenameTag(s, "old", "longer")
		return s
	})
	if got, want := ExportMarkdown(e.Committed()), `#longer one \#abc two #longer three \*x\* and \#longer`+"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := shownTags(e); !slices.Equal(got, []string{"longer"}) {
		t.Errorf("the tags are %q", got)
	}
}

// What is copied from the middle of a paragraph is written with the backslashes
// that are in it, and with no other.
func TestEscapedHashInCopiedPart(t *testing.T) {
	const source = `狗 \#abc and \#abc #tag`
	for from, want := range map[int]string{0: source, 1: ` \#abc and \#abc #tag`, 2: `\#abc and \#abc #tag`, 3: `abc and \#abc #tag`, 7: `and \#abc #tag`, 16: `#tag`} {
		e, _ := newTester(source)
		e.SetSelection(from, e.Len())
		if got := strings.TrimSuffix(ExportMarkdown(e.Engine.Fragment()), "\n"); strings.TrimSpace(got) != strings.TrimSpace(want) {
			t.Errorf("from %d: got %q, want %q", from, got, want)
		}
	}
}
