package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func pastedHTML(t *testing.T, text, html string) string {
	t.Helper()
	e, tt := newTester("")
	focus(e, tt)
	tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)),
		transfer.Bytes(transfer.HTML, []byte(html)),
	)))
	tt.Key(ui.Cmd, ui.KeyV)
	return strings.TrimSpace(ExportMarkdown(e.Committed()))
}

// The weight in an element's style counts more than its tag: Google Docs puts
// all it copies in a <b> of normal weight.
func TestPasteReadsFontWeightOfTags(t *testing.T) {
	for _, tc := range [][2]string{
		{`<b style="font-weight:normal;" id="docs-internal-guid-1"><p dir="ltr"><span style="font-weight:400;">Plain and </span><span style="font-weight:700;">bold</span></p><p dir="ltr"><span style="font-weight:400;">Second</span></p></b>`, "Plain and **bold**\n\nSecond"},
		{`<p><strong style="font-weight: 400 !important">plain</strong> <strong>bold</strong></p>`, "plain **bold**"},
		{`<p><b>bold<span style="font-weight: normal"> plain</span></b></p>`, "**bold** plain"},
		{`<p><b style="font-weight:600">bold</b> <span style="font-weight:900">black</span></p>`, "**bold** **black**"},
		{`<table><tr><td><b style="font-weight:normal">plain</b></td><td><b>bold</b></td></tr></table>`, "| plain | **bold** |\n| --- | --- |"},
		// Pages that set their strong text in a medium weight still mean it.
		{`<p>a <strong style="font-weight:500">medium</strong> z</p>`, "a **medium** z"},
		{`<table><tr><td><strong style="font-weight:500">medium</strong></td><td>b</td></tr></table>`, "| **medium** | b |\n| --- | --- |"},
	} {
		if got := pastedHTML(t, "text", tc[0]); got != tc[1] {
			t.Errorf("%s\n got %q\nwant %q", tc[0], got, tc[1])
		}
	}
}

// A cell keeps the text of a table, a quote or a list in it.
func TestPasteKeepsTextInsideCells(t *testing.T) {
	for _, tc := range [][2]string{
		// A mail in a table that only centers it.
		{`<table width="100%"><tbody><tr><td align="center"><table width="600"><tbody><tr><td>Dear customer</td></tr><tr><td>Your order <b>1042</b> has shipped.</td></tr></tbody></table></td></tr></tbody></table>`, "| Dear customer |\n| --- |\n| Your order **1042** has shipped. |"},
		{`<table><tr><td><p>Before</p><table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table><p>After</p></td></tr></table>`, "Before\n\n| a | b |\n| --- | --- |\n| c | d |\n\nAfter"},
		{`<table><tr><td>Summary<table><tr><td>Invoice</td><td>42</td></tr><tr><td></td><td>43</td></tr></table></td><td>Total</td></tr></table>`, "| Summary<br>Invoice 42<br>43 | Total |\n| --- | --- |"},
		// Mails space their text with empty rows, which are no lines of it.
		{`<table><tr><td>Head<table><tr><td height="20"></td></tr><tr><td>a</td></tr><tr><td>&nbsp;</td></tr><tr><td>b</td></tr></table></td><td>x</td></tr></table>`, "| Head<br>a<br>b | x |\n| --- | --- |"},
		{`<table><tr><td><blockquote><p>one</p><ul><li>two</li></ul></blockquote></td><td>b</td></tr></table>`, "| one<br>two | b |\n| --- | --- |"},
		{`<table><tr><td>Only</td></tr></table>`, "Only"},
		// The outer cell's font goes for its text, its background does not.
		{`<table><tr><td style="font-weight:bold; background-color:#FFF67A">Before<table><tr><td>a</td><td>b</td></tr></table></td></tr></table>`, "**Before**\n\n| a | b |\n| --- | --- |"},
	} {
		if got := pastedHTML(t, "text", tc[0]); got != tc[1] {
			t.Errorf("%s\n got %q\nwant %q", tc[0], got, tc[1])
		}
	}
}

// A link to the cell of a layout table finds it in the reader for web pages.
func TestLayoutCellKeepsItsAnchor(t *testing.T) {
	res := ImportHTMLDocument(`<p>Top</p><table><tr><td id="main"><p>Start</p><table><tr><td>a</td><td>b</td></tr></table></td></tr></table>`, HTMLImportOptions{EmbedImages: true})
	if len(res.Doc.Blocks) != 3 || res.Anchors["main"] != res.Doc.Blocks[1].ID {
		t.Fatalf("anchors %v in %q", res.Anchors, ExportMarkdown(res.Doc))
	}
}

// Inline HTML in Markdown reads the weight the same way.
func TestInlineHTMLReadsFontWeightOfTags(t *testing.T) {
	for source, bold := range map[string]bool{
		`a <b style="font-weight:normal">word</b> z`:        false,
		`a <strong style="font-weight:400">word</strong> z`: false,
		`a <b style="font-weight:600">word</b> z`:           true,
		`a <b>word</b> z`: true,
	} {
		doc := ImportMarkdown(source)
		got := false
		for _, run := range doc.Blocks[0].Runs {
			got = got || run.Style.Bold
		}
		if doc.Blocks[0].Text() != "a word z" || got != bold {
			t.Errorf("%s: text %q, bold %v", source, doc.Blocks[0].Text(), got)
		}
	}
}

// A tag of normal weight typed into the text is read like one in a file.
func TestTypedHTMLReadsFontWeightOfTags(t *testing.T) {
	for _, tc := range []struct {
		typed string
		bold  bool // whether bold is on while typing
		want  string
	}{
		{`a <b style="font-weight:normal">word</b> z`, false, "a word z"},
		{`a <b style="font-weight:normal">word</b> z`, true, "<strong>a </strong>word<strong> z</strong>"},
		{`<b style="font-weight:normal">a **b** c</b>`, false, "a **b** c"},
		{`<span style="font-weight:normal;color:red">a **b** c</span>`, false, `<span style="color:#D83931" data-color="red">a **b** c</span>`},
		{`a <b>word</b> z`, false, "a **word** z"},
	} {
		e, tt := newTester("")
		focus(e, tt)
		if tc.bold {
			tt.Key(ui.Cmd, ui.KeyB)
		}
		typeKeys(tt, tc.typed)
		if got := strings.TrimSpace(ExportMarkdown(e.Committed())); got != tc.want {
			t.Errorf("%s (bold %v)\n got %q\nwant %q", tc.typed, tc.bold, got, tc.want)
		}
	}

	e, tt := newTester("")
	focus(e, tt)
	typed := `<b style="font-weight:normal">word</b>`
	typeKeys(tt, typed)
	tt.Key(0, ui.KeyBackspace)
	if e.Text() != typed {
		t.Errorf("Backspace did not bring the tags back: %q", e.Text())
	}
}
