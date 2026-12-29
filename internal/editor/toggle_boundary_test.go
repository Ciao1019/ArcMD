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

	doc.ImportSource = ""
	out := ExportMarkdown(doc)
	innerClose := strings.Index(out, "</details>")
	insidePos := strings.Index(out, "outside inner inside outer")
	outerClose := strings.LastIndex(out, "</details>")
	outsidePos := strings.Index(out, "outside outer")
	if innerClose < 0 || insidePos < 0 || outerClose < 0 || outsidePos < 0 || !(innerClose < insidePos && insidePos < outerClose && outerClose < outsidePos) {
		t.Fatalf("nested toggle export moved content across a boundary:\n%s", out)
	}
	html := ExportHTML(doc)
	if hInner := strings.Index(html, "</details>"); hInner < 0 || strings.Index(html, "outside inner inside outer") < hInner {
		t.Fatalf("HTML export swallowed content past inner </details>:\n%s", html)
	}
}

func TestIssue582DivWrapperAfterDetailsStaysOutsideToggle(t *testing.T) {
	md := "<details open>\n<summary>toggle</summary>\n\ninside\n\n</details>\n\n<div data-indent=\"1\">\n\n- item one\n- item two\n\n</div>\n"
	doc := ImportMarkdown(md)
	var toggle, item *document.Block
	for _, b := range doc.Blocks {
		if b.Kind == "toggle" {
			toggle = b
		}
		if strings.Contains(b.Text(), "item one") {
			item = b
		}
	}
	if toggle == nil || item == nil {
		t.Fatalf("expected toggle and wrapped list item, got %#v", doc.Blocks)
	}
	if item.Indent != 1 || item.ToggleBreak != 1 {
		t.Fatalf("wrapped item Indent=%d ToggleBreak=%d", item.Indent, item.ToggleBreak)
	}
	e := document.NewEngine(doc)
	e.ToggleFold(toggle.ID)
	if e.HiddenBlocks()[item.ID] != "" {
		t.Fatal("folded toggle hid the wrapped list item after </details>")
	}
	doc.ImportSource = ""
	out := ExportMarkdown(doc)
	if closeAt, itemAt := strings.Index(out, "</details>"), strings.Index(out, "item one"); closeAt < 0 || itemAt < closeAt {
		t.Fatalf("wrapped item exported inside toggle:\n%s", out)
	}
}

func TestIssue582MapIndentedBlockAfterClosedToggle(t *testing.T) {
	doc := ImportMarkdown("<details open>\n<summary>折叠标题</summary>\n\n折叠内容\n\n</details>\n\n<div data-indent=\"1\">\n\n- 后项\n\n</div>\n")
	depths := map[string]int{}
	walkMapBlocks(doc.Blocks, 0, false, nil, "", func(b *document.Block, depth, listNum int, shown bool) {
		if !shown {
			return
		}
		if text := b.Text(); text == "折叠标题" || text == "折叠内容" || text == "后项" {
			depths[text] = depth
		}
	})
	if len(depths) != 3 || depths["折叠标题"] != 0 || depths["折叠内容"] != 1 || depths["后项"] != 0 {
		t.Fatalf("map depths after closed toggle = %#v, want title 0, content 1, item 0", depths)
	}
}

func TestIssue582MultipleStandaloneBlocksKeepBoundary(t *testing.T) {
	md := "<details open>\n<summary>toggle</summary>\n\ninside\n\n</details>\n\n<p style=\"margin-left:24px\" data-indent=\"1\">first</p>\n\n<p style=\"margin-left:24px\" data-indent=\"1\">second</p>\n"
	doc := ImportMarkdown(md)
	var toggle, first, second *document.Block
	for _, b := range doc.Blocks {
		if b.Kind == "toggle" {
			toggle = b
		}
		if strings.Contains(b.Text(), "first") {
			first = b
		}
		if strings.Contains(b.Text(), "second") {
			second = b
		}
	}
	if toggle == nil || first == nil || second == nil {
		t.Fatalf("missing blocks: %#v", doc.Blocks)
	}
	if first.ToggleBreak != 1 || second.ToggleBreak != 1 {
		t.Fatalf("standalone boundaries first=%d second=%d", first.ToggleBreak, second.ToggleBreak)
	}
	e := document.NewEngine(doc)
	e.DeleteBlock(first.ID)
	e.ToggleFold(toggle.ID)
	if e.HiddenBlocks()[second.ID] != "" {
		t.Fatal("deleting the first standalone block let the toggle absorb the second")
	}
	doc.ImportSource = ""
	out := ExportMarkdown(doc)
	if closeAt, secondAt := strings.Index(out, "</details>"), strings.Index(out, "second"); closeAt < 0 || secondAt < closeAt {
		t.Fatalf("second standalone block exported inside toggle:\n%s", out)
	}
}
