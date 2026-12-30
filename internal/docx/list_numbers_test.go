package docx

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// wordListNumbers returns, for each paragraph of an exported document whose
// text is a key of want, the number Word shows before it.
func wordListNumbers(t *testing.T, files map[string][]byte) map[string]int {
	t.Helper()
	numbering, err := parseXMLTree(files["word/numbering.xml"])
	if err != nil {
		t.Fatal(err)
	}
	starts := map[string]int{} // numId/ilvl -> startOverride
	numbering.walk(func(n *xmlNode) {
		if n.Name.Local != "num" {
			return
		}
		id, _ := n.attr("", "numId")
		for _, o := range n.findChildren("", "lvlOverride") {
			lvl, _ := o.attr("", "ilvl")
			for _, s := range o.findChildren("", "startOverride") {
				v, _ := s.attr("", "val")
				var start int
				fmt.Sscan(v, &start)
				starts[id+"/"+lvl] = start
			}
		}
	})
	body, err := parseXMLTree(files["word/document.xml"])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	out := map[string]int{}
	body.walk(func(p *xmlNode) {
		if p.Name.Local != "p" {
			return
		}
		var text strings.Builder
		num, lvl := "", ""
		p.walk(func(n *xmlNode) {
			switch n.Name.Local {
			case "t":
				text.WriteString(n.Text)
			case "numId":
				num, _ = n.attr("", "val")
			case "ilvl":
				lvl, _ = n.attr("", "val")
			}
		})
		start, ordered := starts[num+"/"+lvl]
		if !ordered {
			return
		}
		out[text.String()] = start + seen[num+"/"+lvl]
		seen[num+"/"+lvl]++
	})
	return out
}

// The editor keeps counting an ordered list across the paragraphs, formulas and
// quotes that belong to its items, so Word must show the same numbers.
func TestOrderedListKeepsCountingAcrossItemContent(t *testing.T) {
	inItem := func(kind, text string) *document.Block {
		b := document.NewBlock(kind, text)
		b.Indent = 1
		return b
	}
	for _, tc := range []struct {
		name string
		mid  *document.Block
	}{
		{"paragraph", inItem("paragraph", "More about the first step")},
		{"math", inItem("math", "a^2+b^2=c^2")},
		{"nested bullet", inItem("bullet", "A detail")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := document.New()
			doc.Blocks = []*document.Block{
				document.NewBlock("numbered", "First"),
				tc.mid,
				document.NewBlock("numbered", "Second"),
				document.NewBlock("numbered", "Third"),
			}
			shown := document.ListNumbers(doc.Blocks)
			data, err := Export(doc, Options{})
			if err != nil {
				t.Fatal(err)
			}
			got := wordListNumbers(t, validateDOCXArchive(t, data))
			for i, b := range doc.Blocks {
				if b.Kind == "numbered" && got[b.Text()] != shown[i] {
					t.Errorf("%s is number %d in Word, %d in the editor", b.Text(), got[b.Text()], shown[i])
				}
			}
		})
	}
}
