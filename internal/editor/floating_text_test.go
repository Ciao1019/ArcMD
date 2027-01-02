package editor

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// All of the text beside a picture aligned left or right is there, with its
// formatting, also after it was edited.
func TestTextBesideFloatingPicture(t *testing.T) {
	for _, picture := range []string{
		`<img src="a.png" align="left">`,
		`<img src="a.png" width="120" align="right">`,
		`<picture><source srcset="d.png"><img src="a.png" align="left"></picture>`,
	} {
		for text, plain := range map[string]string{
			"begin **bold** end":                         "begin bold end",
			"**bold** end":                               "bold end",
			"one *two* three [four](b.md) five":          "one two three four five",
			"one [**two** three](b.md) `four` *five*":    "one two three four five",
			"one <u>two</u> ==three== <!-- note -->four": "one two three four",
			"one two": "one two",
		} {
			doc := ImportMarkdown(picture + " " + text)
			if len(doc.Blocks) != 2 || doc.Blocks[0].Kind != "image" || doc.Blocks[0].URL != "a.png" || doc.Blocks[1].Text() != plain {
				t.Errorf("%s %s is read as %q", picture, text, doc.PlainText())
				continue
			}
			alone := ImportMarkdown(text).Blocks[0]
			if got, want := ExportMarkdown(&document.Document{Blocks: doc.Blocks[1:]}), ExportMarkdown(&document.Document{Blocks: []*document.Block{alone}}); got != want {
				t.Errorf("%s %s is written as %q, want %q", picture, text, got, want)
			}
		}
	}
}
