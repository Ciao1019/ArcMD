package editor

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
)

func blockKindsAndTexts(blocks []*document.Block) []string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = b.Kind + ":" + b.Text()
	}
	return out
}

func TestBlankLinesImportExportRoundTrip(t *testing.T) {
	cases := []struct {
		name       string
		input      string
		wantBlocks []string
		wantExport string
	}{
		{
			name:       "tight single newline",
			input:      "# 标题\n正文\n",
			wantBlocks: []string{"heading:标题", "paragraph:正文"},
			wantExport: "# 标题\n\n正文\n",
		},
		{
			name:       "standard single blank line",
			input:      "第一段\n\n第二段\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:第二段"},
			wantExport: "第一段\n\n第二段\n",
		},
		{
			name:       "one extra blank line (3 newlines)",
			input:      "第一段\n\n\n第二段\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:第二段"},
			wantExport: "第一段\n\n\n第二段\n",
		},
		{
			name:       "two extra blank lines (4 newlines)",
			input:      "第一段\n\n\n\n第二段\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:", "paragraph:第二段"},
			wantExport: "第一段\n\n\n\n第二段\n",
		},
		{
			name:       "three extra blank lines (5 newlines)",
			input:      "第一段\n\n\n\n\n第二段\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:", "paragraph:", "paragraph:第二段"},
			wantExport: "第一段\n\n\n\n\n第二段\n",
		},
		{
			name:       "windows CRLF extra blank line",
			input:      "第一段\r\n\r\n\r\n第二段\r\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:第二段"},
			wantExport: "第一段\n\n\n第二段\n",
		},
		{
			name:       "whitespace-only blank lines",
			input:      "第一段\n   \n\t\n第二段\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:第二段"},
			wantExport: "第一段\n\n\n第二段\n",
		},
		{
			name:       "leading blank line without frontmatter",
			input:      "\n第一段\n",
			wantBlocks: []string{"paragraph:", "paragraph:第一段"},
			wantExport: "\n第一段\n",
		},
		{
			name:       "two leading blank lines without frontmatter",
			input:      "\n\n第一段\n",
			wantBlocks: []string{"paragraph:", "paragraph:", "paragraph:第一段"},
			wantExport: "\n\n第一段\n",
		},
		{
			name:       "frontmatter standard single blank line",
			input:      "---\ntitle: Demo\n---\n\n第一段\n",
			wantBlocks: []string{"paragraph:第一段"},
			wantExport: "---\ntitle: Demo\n---\n\n第一段\n",
		},
		{
			name:       "frontmatter with one extra leading blank line",
			input:      "---\ntitle: Demo\n---\n\n\n第一段\n",
			wantBlocks: []string{"paragraph:", "paragraph:第一段"},
			wantExport: "---\ntitle: Demo\n---\n\n\n第一段\n",
		},
		{
			name:       "trailing double newline does not create ghost block",
			input:      "第一段\n\n",
			wantBlocks: []string{"paragraph:第一段"},
			wantExport: "第一段\n",
		},
		{
			name:       "trailing 3 newlines preserves one blank paragraph",
			input:      "第一段\n\n\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:"},
			wantExport: "第一段\n\n\n",
		},
		{
			name:       "trailing 4 newlines preserves two blank paragraphs",
			input:      "第一段\n\n\n\n",
			wantBlocks: []string{"paragraph:第一段", "paragraph:", "paragraph:"},
			wantExport: "第一段\n\n\n\n",
		},
		{
			name:       "all-whitespace 3 newlines preserves two blank paragraphs",
			input:      "\n\n\n",
			wantBlocks: []string{"paragraph:", "paragraph:"},
			wantExport: "\n\n\n",
		},
		{
			name:       "empty file stays single empty paragraph",
			input:      "",
			wantBlocks: []string{"paragraph:"},
			wantExport: "\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := ImportMarkdown(tc.input)
			if err := doc.Validate(); err != nil {
				t.Fatalf("Validate failed: %v", err)
			}
			got := blockKindsAndTexts(doc.Blocks)
			if strings.Join(got, "|") != strings.Join(tc.wantBlocks, "|") {
				t.Fatalf("blocks = %v; want %v", got, tc.wantBlocks)
			}
			// Fresh export (without ImportSource) must match exact wantExport.
			fresh := doc.Clone()
			fresh.ImportSource = ""
			if md := ExportMarkdown(fresh); md != tc.wantExport {
				t.Fatalf("fresh ExportMarkdown = %q; want %q", md, tc.wantExport)
			}
			// Re-importing exported Markdown must yield identical block sequence.
			reimported := ImportMarkdown(tc.wantExport)
			gotRe := blockKindsAndTexts(reimported.Blocks)
			if strings.Join(gotRe, "|") != strings.Join(tc.wantBlocks, "|") {
				t.Fatalf("reimport(%q) blocks = %v; want %v", tc.wantExport, gotRe, tc.wantBlocks)
			}
		})
	}

	// Tight single newline stays tight when unedited (with ImportSource).
	tightDoc := ImportMarkdown("# 标题\n正文\n")
	if got := ExportMarkdown(tightDoc); got != "# 标题\n正文\n" {
		t.Fatalf("unedited tight single newline = %q; want %q", got, "# 标题\n正文\n")
	}

	// Frontmatter + 2 all-empty paragraphs round-trips cleanly.
	fmEmpty := ImportMarkdown("---\ntitle: Empty\n---\n\n\n\n\n")
	if got := blockKindsAndTexts(fmEmpty.Blocks); strings.Join(got, "|") != "paragraph:|paragraph:" {
		t.Fatalf("frontmatter all-empty blocks = %v", got)
	}
	fmEmptyFresh := fmEmpty.Clone()
	fmEmptyFresh.ImportSource = ""
	if got := ExportMarkdown(fmEmptyFresh); got != "---\ntitle: Empty\n---\n\n\n\n\n" {
		t.Fatalf("frontmatter all-empty export = %q", got)
	}

	// New-document heading + single empty body paragraph keeps existing "# 标题\n\n" output.
	newDoc := document.New()
	h1 := document.NewBlock("heading", "标题")
	h1.Level = 1
	newDoc.Blocks = []*document.Block{h1, document.NewBlock("paragraph", "")}
	if got := ExportMarkdown(newDoc); got != "# 标题\n\n" {
		t.Fatalf("new doc heading+blank = %q; want %q", got, "# 标题\n\n")
	}
}

func TestBlankLinesPartialEditDeleteInsertAndStandaloneBr(t *testing.T) {
	// 1. Deleting an imported blank line removes the extra newline while preserving
	// untouched author Markdown syntax (*italic* and Setext heading).
	orig := "Setext Title\n============\n\n\nParagraph with _underscore_.\n"
	doc := ImportMarkdown(orig)
	if len(doc.Blocks) != 3 || doc.Blocks[1].Text() != "" {
		t.Fatalf("unexpected imported blocks: %v", blockKindsAndTexts(doc.Blocks))
	}
	deleted := doc.Clone()
	deleted.Blocks = []*document.Block{deleted.Blocks[0], deleted.Blocks[2]}
	wantDel := "Setext Title\n============\n\nParagraph with _underscore_.\n"
	if got := ExportMarkdown(deleted); got != wantDel {
		t.Fatalf("after deleting blank line:\n got: %q\nwant: %q", got, wantDel)
	}

	// 2. Inserting a blank line between untouched blocks preserves their raw Markdown.
	added := doc.Clone()
	added.Blocks = []*document.Block{added.Blocks[0], added.Blocks[1], document.NewBlock("paragraph", ""), added.Blocks[2]}
	wantAdd := "Setext Title\n============\n\n\n\nParagraph with _underscore_.\n"
	if got := ExportMarkdown(added); got != wantAdd {
		t.Fatalf("after inserting blank line:\n got: %q\nwant: %q", got, wantAdd)
	}

	// 3. Standalone <br> blocks coexist with blank-line paragraphs without stealing chunks.
	mixed := "Alpha\n\n\nBeta\n\n<br>\n\nGamma\n"
	mixedDoc := ImportMarkdown(mixed)
	if got := blockKindsAndTexts(mixedDoc.Blocks); strings.Join(got, "|") != "paragraph:Alpha|paragraph:|paragraph:Beta|paragraph:|paragraph:Gamma" {
		t.Fatalf("mixed blocks = %v", got)
	}
	// Deleting the blank line between Alpha and Beta must keep the <br> between Beta and Gamma verbatim.
	delBlank := mixedDoc.Clone()
	delBlank.Blocks = []*document.Block{delBlank.Blocks[0], delBlank.Blocks[2], delBlank.Blocks[3], delBlank.Blocks[4]}
	wantDelBlank := "Alpha\n\nBeta\n\n<br>\n\nGamma\n"
	if got := ExportMarkdown(delBlank); got != wantDelBlank {
		t.Fatalf("deleting blank before <br>:\n got: %q\nwant: %q", got, wantDelBlank)
	}
	// Inserting a new blank line before Beta when original only had <br> after Beta must NOT steal <br>.
	onlyBr := ImportMarkdown("Alpha\n\nBeta\n\n<br>\n\nGamma\n")
	insBeforeBr := onlyBr.Clone()
	insBeforeBr.Blocks = []*document.Block{insBeforeBr.Blocks[0], document.NewBlock("paragraph", ""), insBeforeBr.Blocks[1], insBeforeBr.Blocks[2], insBeforeBr.Blocks[3]}
	wantInsBeforeBr := "Alpha\n\n\nBeta\n\n<br>\n\nGamma\n"
	if got := ExportMarkdown(insBeforeBr); got != wantInsBeforeBr {
		t.Fatalf("inserting blank before <br>:\n got: %q\nwant: %q", got, wantInsBeforeBr)
	}

	// 4. Inserting a new blank paragraph immediately before, after, or on both sides of
	// a standalone <br> preserves the exact relative order between blank lines and <br>.
	brDocSrc := "Setext Heading\n==============\n\n保留 _斜体_\n\n<br>\n\n尾段\n"
	brDoc := ImportMarkdown(brDocSrc)
	// Insert immediately BEFORE <br> (e.g. pressing Enter at end of "保留 _斜体_").
	beforeBr := brDoc.Clone()
	beforeBr.Blocks = []*document.Block{beforeBr.Blocks[0], beforeBr.Blocks[1], document.NewBlock("paragraph", ""), beforeBr.Blocks[2], beforeBr.Blocks[3]}
	wantBeforeBr := "Setext Heading\n==============\n\n保留 _斜体_\n\n\n<br>\n\n尾段\n"
	if got := ExportMarkdown(beforeBr); got != wantBeforeBr {
		t.Fatalf("inserting blank immediately before <br>:\n got: %q\nwant: %q", got, wantBeforeBr)
	}
	// Insert immediately AFTER <br> (e.g. pressing Enter on the <br> spacer line).
	afterBr := brDoc.Clone()
	afterBr.Blocks = []*document.Block{afterBr.Blocks[0], afterBr.Blocks[1], afterBr.Blocks[2], document.NewBlock("paragraph", ""), afterBr.Blocks[3]}
	wantAfterBr := "Setext Heading\n==============\n\n保留 _斜体_\n\n<br>\n\n\n尾段\n"
	if got := ExportMarkdown(afterBr); got != wantAfterBr {
		t.Fatalf("inserting blank immediately after <br>:\n got: %q\nwant: %q", got, wantAfterBr)
	}
	// Insert on BOTH sides of <br> interactively via Engine.Enter.
	brEd, brTT := newTester(brDocSrc)
	focus(brEd, brTT)
	paraLeaf := brEd.Doc.Leaves()[1]
	brEd.SetSelection(paraLeaf.End, paraLeaf.End)
	brTT.Key(0, ui.KeyEnter) // inserts blank line BEFORE <br>
	brTT.Frame()
	if got := ExportMarkdown(brEd.Doc); got != wantBeforeBr {
		t.Fatalf("interactive Enter before <br>:\n got: %q\nwant: %q", got, wantBeforeBr)
	}
	brLeaf := brEd.Doc.Leaves()[3] // the original <br> block, now at index 3
	brEd.SetSelection(brLeaf.Start, brLeaf.Start)
	brTT.Key(0, ui.KeyEnter) // inserts blank line AFTER <br>
	brTT.Frame()
	wantBothBr := "Setext Heading\n==============\n\n保留 _斜体_\n\n\n<br>\n\n\n尾段\n"
	if got := ExportMarkdown(brEd.Doc); got != wantBothBr {
		t.Fatalf("interactive Enter before and after <br>:\n got: %q\nwant: %q", got, wantBothBr)
	}
	// Deleting <br> and undoing must restore <br> provenance verbatim.
	brEd2, brTT2 := newTester(brDocSrc)
	focus(brEd2, brTT2)
	origBrLeaf := brEd2.Doc.Leaves()[2]
	brEd2.SetSelection(origBrLeaf.Start, origBrLeaf.Start)
	brTT2.Key(0, ui.KeyBackspace)
	brTT2.Frame()
	if got := ExportMarkdown(brEd2.Doc); got != "Setext Heading\n==============\n\n保留 _斜体_\n\n尾段\n" {
		t.Fatalf("after deleting <br>:\n got: %q", got)
	}
	brEd2.Engine.Undo()
	brEd2.sync()
	if got := ExportMarkdown(brEd2.Doc); got != brDocSrc {
		t.Fatalf("after undoing <br> delete:\n got: %q\nwant: %q", got, brDocSrc)
	}
}

func TestBlankLinesSafetyBoundariesAndContainers(t *testing.T) {
	// 1. Blank lines inside code blocks, math blocks, and frontmatter stay untouched.
	src := "---\ntitle: Safe\n\nauthor: ArcMD\n---\n\n```go\nfunc a() {}\n\n\nfunc b() {}\n```\n\n$$\nx = 1\n\n\ny = 2\n$$\n"
	doc := ImportMarkdown(src)
	if got := blockKindsAndTexts(doc.Blocks); strings.Join(got, "|") != "code:func a() {}\n\n\nfunc b() {}|math:x = 1\n\n\ny = 2" {
		t.Fatalf("code/math/fm internal blank lines corrupted: %v", got)
	}

	// 2. Styled empty paragraphs (with background/align/indent) stay semantic HTML, never plain blank lines.
	styled := document.New()
	tintedEmpty := document.NewBlock("paragraph", "")
	tintedEmpty.Background = "blue"
	styled.Blocks = []*document.Block{
		document.NewBlock("paragraph", "上文"),
		tintedEmpty,
		document.NewBlock("paragraph", "下文"),
	}
	styledMD := ExportMarkdown(styled)
	if !strings.Contains(styledMD, `data-bg="blue"`) {
		t.Fatalf("styled empty paragraph lost background markup:\n%s", styledMD)
	}
	styledRT := ImportMarkdown(styledMD)
	if len(styledRT.Blocks) != 3 || styledRT.Blocks[1].Background != "blue" {
		t.Fatalf("styled empty paragraph round-trip failed: %+v", styledRT.Blocks)
	}

	// 3. Lists: loose list (\n\n) stays intact; 3+ newlines splits with empty paragraph & preserves ordered number.
	loose := ImportMarkdown("- one\n\n- two\n")
	if got := blockKindsAndTexts(loose.Blocks); strings.Join(got, "|") != "bullet:one|bullet:two" {
		t.Fatalf("loose list should have 0 extra blank paragraphs, got %v", got)
	}
	splitBullet := ImportMarkdown("- one\n\n\n- two\n")
	if got := blockKindsAndTexts(splitBullet.Blocks); strings.Join(got, "|") != "bullet:one|paragraph:|bullet:two" {
		t.Fatalf("split bullet list blocks = %v", got)
	}
	freshBullet := splitBullet.Clone()
	freshBullet.ImportSource = ""
	if md := ExportMarkdown(freshBullet); md != "- one\n\n\n- two\n" {
		t.Fatalf("split bullet export = %q", md)
	}

	splitNum := ImportMarkdown("1. first\n\n\n2. second\n")
	if got := blockKindsAndTexts(splitNum.Blocks); strings.Join(got, "|") != "numbered:first|paragraph:|numbered:second" {
		t.Fatalf("split numbered list blocks = %v", got)
	}
	if splitNum.Blocks[2].Start != 2 {
		t.Fatalf("split numbered second Start = %d; want 2", splitNum.Blocks[2].Start)
	}
	freshNum := splitNum.Clone()
	freshNum.ImportSource = ""
	if md := ExportMarkdown(freshNum); md != "1. first\n\n\n2. second\n" {
		t.Fatalf("split numbered export = %q", md)
	}

	// 4. Toggle (<details>) preserves blank lines inside its folded body.
	toggleMD := "<details open>\n<summary>展开详情</summary>\n\n第一行\n\n\n第二行\n\n</details>\n"
	toggleDoc := ImportMarkdown(toggleMD)
	if got := blockKindsAndTexts(toggleDoc.Blocks); strings.Join(got, "|") != "toggle:展开详情|paragraph:第一行|paragraph:|paragraph:第二行" {
		t.Fatalf("toggle blocks = %v", got)
	}
	if toggleDoc.Blocks[2].Indent != 1 {
		t.Fatalf("blank paragraph inside toggle Indent = %d; want 1", toggleDoc.Blocks[2].Indent)
	}
	freshToggle := toggleDoc.Clone()
	freshToggle.ImportSource = ""
	if out := ExportMarkdown(freshToggle); out != toggleMD {
		t.Fatalf("toggle round-trip:\n got: %q\nwant: %q", out, toggleMD)
	}

	// 5. Multi-column layout preserves blank lines inside each column.
	colMD := "<div class=\"arcmd-columns\" style=\"display:flex;gap:24px\">\n\n<div class=\"arcmd-column\" style=\"flex:1;min-width:0\">\n\n左一\n\n\n左二\n\n</div>\n\n<div class=\"arcmd-column\" style=\"flex:1;min-width:0\">\n\n右一\n\n</div>\n\n</div>\n"
	colDoc := ImportMarkdown(colMD)
	if len(colDoc.Blocks) != 1 || colDoc.Blocks[0].Kind != "columns" {
		t.Fatalf("expected columns block, got %v", blockKindsAndTexts(colDoc.Blocks))
	}
	leftTexts := blockKindsAndTexts(colDoc.Blocks[0].Children[0].Children)
	if strings.Join(leftTexts, "|") != "paragraph:左一|paragraph:|paragraph:左二" {
		t.Fatalf("left column blocks = %v", leftTexts)
	}
	freshCol := colDoc.Clone()
	freshCol.ImportSource = ""
	if out := ExportMarkdown(freshCol); out != colMD {
		t.Fatalf("columns round-trip:\n got: %q\nwant: %q", out, colMD)
	}

	// 6. Search text extraction skips blank-line injection without errors.
	plain, _ := ExtractMarkdownText("第一段\n\n\n\n第二段\n")
	if !strings.Contains(plain, "第一段") || !strings.Contains(plain, "第二段") {
		t.Fatalf("ExtractMarkdownText = %q", plain)
	}
}

func TestBlankLinesEditorLayoutEnterBackspaceAndNoUnfocusedPlaceholder(t *testing.T) {
	normalEd, normalTT := newTester("第一段\n\n第二段\n")
	normalTT.Frame()
	spacedEd, spacedTT := newTester("第一段\n\n\n\n第二段\n")
	spacedTT.Frame()

	normalGap := normalEd.rows[1].y - normalEd.rows[0].y
	spacedGap := spacedEd.rows[3].y - spacedEd.rows[0].y
	if spacedGap <= normalGap+40 {
		t.Fatalf("expected 2 extra blank lines to increase vertical gap significantly: normal=%.1f spaced=%.1f", normalGap, spacedGap)
	}

	// Unfocused empty paragraphs must NOT show the slash placeholder hint; focusing one shows it.
	focus(spacedEd, spacedTT)
	spacedEd.SetSelection(0, 0)
	spacedTT.Frame()
	if spacedTT.HasText("输入「/」插入内容") {
		t.Fatalf("unfocused empty paragraphs should not show placeholder hint: %v", spacedTT.Texts())
	}
	emptyLeaf := spacedEd.Doc.Leaves()[1]
	spacedEd.SetSelection(emptyLeaf.Start, emptyLeaf.Start)
	spacedTT.Frame()
	// Backspace on the empty paragraph removes 1 blank line and persists cleanly.
	spacedTT.Key(0, ui.KeyBackspace)
	spacedTT.Frame()
	if got := ExportMarkdown(spacedEd.Doc); got != "第一段\n\n\n第二段\n" {
		t.Fatalf("after Backspace on one blank line, ExportMarkdown = %q; want %q", got, "第一段\n\n\n第二段\n")
	}

	// Interactive Enter twice at end of paragraph creates 1 blank line that round-trips losslessly.
	ed, tt := newTester("第一段")
	focus(ed, tt)
	end := ui.UTF16Len("第一段")
	ed.SetSelection(end, end)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Type("第二段")
	tt.Frame()
	saved := ExportMarkdown(ed.Doc)
	if saved != "第一段\n\n\n第二段\n" {
		t.Fatalf("Enter x2 saved Markdown = %q; want %q", saved, "第一段\n\n\n第二段\n")
	}
	reopened, rtt := newTester(saved)
	rtt.Frame()
	if len(reopened.Doc.Blocks) != 3 || reopened.Doc.Blocks[1].Text() != "" || reopened.Doc.Blocks[2].Text() != "第二段" {
		t.Fatalf("reopened blocks = %v", blockKindsAndTexts(reopened.Doc.Blocks))
	}
	if abs32((reopened.rows[2].y-reopened.rows[0].y)-(ed.rows[2].y-ed.rows[0].y)) > 0.5 {
		t.Fatalf("reopened vertical spacing drifted: reopened=%.1f orig=%.1f", reopened.rows[2].y-reopened.rows[0].y, ed.rows[2].y-ed.rows[0].y)
	}
}

func TestBlankLinesHTMLExportImportPlainCopyAndVectorPDF(t *testing.T) {
	doc := ImportMarkdown("第一段\n\n\n\n第二段\n")

	// 1. HTML export emits <p><br></p> so browsers render real blank-line height.
	htmlOut := ExportHTML(doc)
	if strings.Contains(htmlOut, "<p></p>") {
		t.Fatalf("ExportHTML should not emit zero-height <p></p>: %s", htmlOut)
	}
	if count := strings.Count(htmlOut, "<p><br></p>"); count != 2 {
		t.Fatalf("ExportHTML <p><br></p> count = %d; want 2\n%s", count, htmlOut)
	}
	pageOut := ExportHTMLPage(doc, HTMLTheme{})
	if count := strings.Count(pageOut, "<p><br></p>"); count != 2 {
		t.Fatalf("ExportHTMLPage <p><br></p> count = %d; want 2", count)
	}

	// 2. HTML import restores <p><br></p> as empty paragraphs while ignoring bare <p></p>.
	imported := ImportHTML("<p>第一段</p><p><br></p><p><br></p><p>第二段</p>")
	if got := blockKindsAndTexts(imported.Blocks); strings.Join(got, "|") != "paragraph:第一段|paragraph:|paragraph:|paragraph:第二段" {
		t.Fatalf("ImportHTML(<p><br></p>) blocks = %v", got)
	}
	inlineBr := ImportHTML("<p>甲<br>乙</p><p></p>")
	if got := blockKindsAndTexts(inlineBr.Blocks); strings.Join(got, "|") != "paragraph:甲|paragraph:乙" {
		t.Fatalf("ImportHTML inline <br> + bare <p></p> blocks = %v", got)
	}

	// 3. Copy as Plain Text matches exact blank-line spacing (1 blank para -> 3 newlines).
	oneBlank := ImportMarkdown("第一段\n\n\n第二段\n")
	if got := exportFragmentPlainText(oneBlank); got != "第一段\n\n\n第二段" {
		t.Fatalf("exportFragmentPlainText(1 blank) = %q; want %q", got, "第一段\n\n\n第二段")
	}
	if got := exportFragmentPlainText(doc); got != "第一段\n\n\n\n第二段" {
		t.Fatalf("exportFragmentPlainText(2 blanks) = %q; want %q", got, "第一段\n\n\n\n第二段")
	}

	// 4. Native Vector PDF export carries the same blank-line vertical spacing.
	renderPDFHeight := func(md string) float32 {
		e, tt := newTester(md)
		tt.Frame()
		var pdfBuf bytes.Buffer
		pw := pdf.NewWriter(&pdfBuf, "blanklines")
		vp := pw.NewVectorPage(595.28, 841.89)
		o := Options{Width: 680, Theme: ui.LightTheme()}
		e.ExportVectorPage(vp, o, 0, e.contentEnd+80, 0, 1, []float32{0}, 680, 960, 40)
		if err := pw.FinishVectorPage(vp); err != nil {
			t.Fatalf("FinishVectorPage: %v", err)
		}
		if err := pw.Close(); err != nil {
			t.Fatalf("pdf Close: %v", err)
		}
		if pdfBuf.Len() == 0 {
			t.Fatal("expected non-empty PDF output")
		}
		return e.rows[len(e.rows)-1].y - e.rows[0].y
	}
	pdfNormal := renderPDFHeight("第一段\n\n第二段\n")
	pdfSpaced := renderPDFHeight("第一段\n\n\n\n第二段\n")
	if pdfSpaced <= pdfNormal+40 {
		t.Fatalf("Vector PDF did not preserve blank line spacing: normal=%.1f spaced=%.1f", pdfNormal, pdfSpaced)
	}
}

func TestBlankLinesSnapshot(t *testing.T) {
	dir := os.Getenv("ARCMD_SNAPSHOT")
	if dir == "" {
		t.Skip("set ARCMD_SNAPSHOT to render blank-lines visual snapshot")
	}
	md := strings.Join([]string{
		"# 段落留白排版演示",
		"",
		"第一段与第二段之间是标准单空行（\\n\\n），保持紧凑常规段距。",
		"",
		"第二段与第三段之间连敲 2 次回车（\\n\\n\\n），渲染 1 行干净空白间距：",
		"",
		"",
		"第三段与第四段之间连敲 3 次回车（\\n\\n\\n\\n），渲染 2 行呼吸感留白：",
		"",
		"",
		"",
		"第四段：无需使用 --- 分割线凑间距，保存为纯标准 .md 无损往返。",
	}, "\n") + "\n"
	ed := New(md)
	img := ui.Render(func(c *ui.Context) {
		ui.Box(c).Grow(1).Background(c.Theme().Background).Children(func() {
			View(c, ed, Options{Width: 820, Theme: c.Theme()})
		})
	}, 820, 620, 2)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "blank-lines-editor.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
