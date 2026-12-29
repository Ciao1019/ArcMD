package editor

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

// Issue #582: an indented block right after </details> is not part of the
// toggle, even when no Indent == 0 block separates them.
func TestIssue582IndentedBlockAfterDetailsStaysOutsideToggle(t *testing.T) {
	md := "<details open>\n<summary>展开的折叠块</summary>\n\n![[assets/blue.png|折叠块内]]\n\n</details>\n\n<p style=\"margin-left:24px\" data-indent=\"1\"><img src=\"assets/blue.png\" alt=\"独立缩进图\"></p>\n"
	doc := ImportMarkdown(md)
	if len(doc.Blocks) < 3 {
		t.Fatalf("expected toggle, body and standalone indented block, got %d blocks", len(doc.Blocks))
	}
	toggle := doc.Blocks[0]
	standalone := doc.Blocks[len(doc.Blocks)-1]
	if toggle.Kind != "toggle" {
		t.Fatalf("first block is %q, want toggle", toggle.Kind)
	}
	if standalone.Indent != 1 {
		t.Fatalf("standalone block indent = %d, want 1", standalone.Indent)
	}

	e := document.NewEngine(doc)
	e.ToggleFold(toggle.ID)
	hidden := e.HiddenBlocks()
	if hidden[standalone.ID] != "" {
		t.Fatalf("folded toggle hid the standalone indented block after </details>")
	}
	if len(hidden) == 0 {
		t.Fatalf("folded toggle hid none of its own content")
	}

	doc.ImportSource = ""
	out := ExportMarkdown(doc)
	closeAt := strings.LastIndex(out, "</details>")
	indentedAt := strings.Index(out, `data-indent="1"`)
	if closeAt < 0 || indentedAt < 0 || indentedAt < closeAt {
		t.Fatalf("standalone indented block was serialized inside the toggle:\n%s", out)
	}

	reloaded := ImportMarkdown(out)
	reloaded.ImportSource = ""
	if again := ExportMarkdown(reloaded); again != out {
		t.Fatalf("second export changed the document:\nfirst:\n%s\nsecond:\n%s", out, again)
	}
}

func TestIssue582NestedToggleBoundaryKeepsOuterContent(t *testing.T) {
	md := "<details open>\n<summary>outer</summary>\n\n<details open>\n<summary>inner</summary>\n\ninner body\n\n</details>\n\n<p style=\"margin-left:24px\" data-indent=\"1\">outside inner inside outer</p>\n\n</details>\n\n<p style=\"margin-left:24px\" data-indent=\"1\">outside outer</p>\n"
	doc := ImportMarkdown(md)
	if len(doc.Blocks) < 5 {
		t.Fatalf("expected nested toggles and their blocks, got %d blocks", len(doc.Blocks))
	}
	outer, inner := doc.Blocks[0], doc.Blocks[1]
	if outer.Kind != "toggle" || inner.Kind != "toggle" {
		t.Fatalf("first two blocks are %q and %q, want toggles", outer.Kind, inner.Kind)
	}
	insideOuter := doc.Blocks[len(doc.Blocks)-2]
	outside := doc.Blocks[len(doc.Blocks)-1]
	e := document.NewEngine(doc)

	e.ToggleFold(inner.ID)
	hidden := e.HiddenBlocks()
	if hidden[insideOuter.ID] != "" {
		t.Fatalf("folded inner toggle hid a block that follows its </details> inside the outer toggle")
	}

	e.ToggleFold(inner.ID)
	e.ToggleFold(outer.ID)
	hidden = e.HiddenBlocks()
	if hidden[insideOuter.ID] != outer.ID {
		t.Fatalf("folded outer toggle did not hide its content after the inner </details>: %v", hidden)
	}
	if hidden[outside.ID] != "" {
		t.Fatalf("folded outer toggle hid the block outside it")
	}
}
