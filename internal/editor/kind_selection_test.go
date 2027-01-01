package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// What stands between the paragraphs of a selection stays when they turn into
// headings, a list or another kind of text.
func TestKindOfSelectionKeepsPicturesBetween(t *testing.T) {
	const source = "one\n\n![Caption](assets/a.png)\n\n---\n\n$$\nx^2\n$$\n\n<!-- note -->\n\n| a | b |\n| --- | --- |\n| c | d |\n\ntwo"
	for name, tc := range map[string]struct {
		change func(e *Editor, tt *ui.Tester)
		kind   string
	}{
		"heading":   {func(_ *Editor, tt *ui.Tester) { tt.Key(ui.Cmd|ui.Alt, ui.Key1) }, "heading"},
		"paragraph": {func(_ *Editor, tt *ui.Tester) { tt.Key(ui.Cmd|ui.Alt, ui.Key0) }, "paragraph"},
		"bullet":    {func(e *Editor, _ *ui.Tester) { e.Engine.SetKind("bullet", 0) }, "bullet"},
		"code":      {func(e *Editor, _ *ui.Tester) { e.Engine.SetKind("code", 0) }, "code"},
	} {
		e, tt := newTester(source)
		focus(e, tt)
		before := ExportMarkdown(e.Doc)
		var kinds []string
		for _, b := range e.Doc.Blocks {
			kinds = append(kinds, b.Kind)
		}
		e.SetSelection(1, e.Len()-1)
		tt.Frame()
		tc.change(e, tt)
		want := slices.Clone(kinds)
		want[0], want[len(want)-1] = tc.kind, tc.kind
		var got []string
		for _, b := range e.Doc.Blocks {
			got = append(got, b.Kind)
		}
		if !slices.Equal(got, want) || e.Doc.Blocks[1].URL != "assets/a.png" {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if name != "paragraph" {
			e.Engine.Undo()
		}
		if out := ExportMarkdown(e.Doc); out != before {
			t.Errorf("%s: afterwards\n%s", name, out)
		}
	}
}

// A table counts as another block, although its cells stay cells.
func TestKindOfPictureAndTableKeepsPicture(t *testing.T) {
	e, tt := newTester("![Caption](assets/a.png)\n\n| a | b |\n| --- | --- |\n| c | d |")
	focus(e, tt)
	before := ExportMarkdown(e.Doc)
	e.SetSelection(0, e.Len())
	tt.Key(ui.Cmd|ui.Alt, ui.Key1)
	if got := ExportMarkdown(e.Doc); got != before {
		t.Errorf("the document is\n%s", got)
	}
}
