package editor

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// A picture stays one whatever its caption says, also where that has brackets.
func TestBracketsInCaptionRoundTrip(t *testing.T) {
	for _, caption := range []string{"Fig. [1] Overview", "[1] Overview", "Overview [draft]", "a] b", "a [b", "$x$", "costs $5 and $6"} {
		doc := ImportMarkdown("Text.\n\n![](a.png)\n")
		e := document.NewEngine(doc)
		leaf := e.Doc.Leaves()[1]
		e.Replace(leaf.Start, leaf.End, caption)
		text := ExportMarkdown(e.Doc)
		b := ImportMarkdown(text).Blocks[1]
		if b.Kind != "image" || b.URL != "a.png" || b.Text() != caption {
			t.Errorf("caption %q is written as %q and read as a %s with %q", caption, text, b.Kind, b.Text())
		}
	}
	// The same where the file has such a picture and its caption changes.
	e := document.NewEngine(ImportMarkdown("![Fig. [1] Overview](a.png)\n"))
	typeAt(t, e, "Overview", "New ")
	text := ExportMarkdown(e.Doc)
	if !sameDocumentSemantics(ImportMarkdown(text), e.Doc) {
		t.Errorf("%q is read as something else", text)
	}
}
