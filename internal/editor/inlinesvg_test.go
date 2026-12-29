package editor

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
)

const inlineSVGTestSource = `<svg xmlns="http://www.w3.org/2000/svg" width="100%" viewBox="0 0 320 160">` +
	`<title>架构图</title>` +
	`<rect width="320" height="160" fill="#2563eb"/>` +
	`<text x="16" y="40" font-family=""Microsoft YaHei","PingFang SC",sans-serif" fill="#fff">调用链</text></svg>`

func inlineSVGTestEditor(t *testing.T, source string, zoom float32) (*Editor, *ui.Tester) {
	t.Helper()
	e := New(source)
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 900, Theme: c.Theme(), Zoom: zoom})
	}, 900, 700)
	tt.Frame()
	return e, tt
}

func TestImportMarkdownInlineSVGBlockAndRoundTrip(t *testing.T) {
	src := "# 标题\n\n" + inlineSVGTestSource + "\n\n后文\n"
	doc := ImportMarkdown(src)
	if len(doc.Blocks) != 3 {
		t.Fatalf("imported %d blocks, want heading + svg + paragraph", len(doc.Blocks))
	}
	block := doc.Blocks[1]
	if block.Kind != "raw" || !isInlineSVGBlock(block) {
		t.Fatalf("inline SVG block = kind %q, text %.40q", block.Kind, block.Text())
	}
	if block.Text() != inlineSVGTestSource {
		t.Fatalf("import changed SVG source:\n got %s\nwant %s", block.Text(), inlineSVGTestSource)
	}
	if !isAtomicVisualBlock(block) {
		t.Fatal("inline SVG block must behave as an atomic visual block")
	}
	if got := ExportMarkdown(doc); got != src {
		t.Fatalf("Markdown round-trip changed the document:\n got %q\nwant %q", got, src)
	}
}

func TestInlineSVGBlockLayoutsAndPaintsWithoutTextShaping(t *testing.T) {
	e, tt := inlineSVGTestEditor(t, inlineSVGTestSource+"\n\n后文", 1)
	if got := e.wordCount(); got != 2 {
		t.Fatalf("word count = %d, want 2 (only prose, not SVG source)", got)
	}
	if len(e.rows) != 2 {
		t.Fatalf("laid out %d rows, want SVG + paragraph", len(e.rows))
	}
	r := e.rows[0]
	if !r.inlineSVG || r.layout != nil || r.picture != nil {
		t.Fatalf("SVG row should be a dedicated unshaped visual row: %+v", r)
	}
	if math.Abs(float64(r.inlineSVGRect.W-320)) > 0.5 || math.Abs(float64(r.inlineSVGRect.H-160)) > 0.5 {
		t.Fatalf("SVG rect = %+v, want natural 320x160", r.inlineSVGRect)
	}
	svgBottom := r.inlineSVGRect.Y + r.inlineSVGRect.H
	if e.rows[1].rect.Y < svgBottom {
		t.Fatalf("following paragraph overlaps SVG: svg bottom %.1f, paragraph Y %.1f", svgBottom, e.rows[1].rect.Y)
	}
	svg, err := e.inlineSVGDisplay(e.Doc.Blocks[0])
	if err != nil || svg == nil {
		t.Fatalf("inline SVG did not parse for paint: %v", err)
	}
	img := svg.Image(64, 32, nil)
	if c := img.RGBAAt(10, 10); c.A != 0xff || c.R != 0x25 || c.G != 0x63 || c.B != 0xeb {
		t.Fatalf("inline SVG painted pixel %+v, want opaque #2563eb", c)
	}
	if e.inlineClick(r.rect.X+10, r.rect.Y+10) {
		t.Fatal("clicking an inline SVG block must not open a footnote or inline link")
	}
	tt.Frame()
}

func TestInlineSVGBlockScalesWithPageZoom(t *testing.T) {
	e, _ := inlineSVGTestEditor(t, inlineSVGTestSource, 1.5)
	r := e.rows[0]
	if math.Abs(float64(r.inlineSVGRect.W-480)) > 1 || math.Abs(float64(r.inlineSVGRect.H-240)) > 1 {
		t.Fatalf("zoomed SVG rect = %+v, want 480x240", r.inlineSVGRect)
	}
}

func TestInlineSVGNonScalingStrokeStaysConstantWhenScaled(t *testing.T) {
	const strokeSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 160">` +
		`<line x1="20" y1="80" x2="300" y2="80" stroke="#000" stroke-width="4" vector-effect="non-scaling-stroke"/></svg>`
	e := New(strokeSVG + "\n")
	block := e.Doc.Blocks[0]
	for _, width := range []float32{320, 480, 640} {
		svg, err := e.inlineSVGDisplayForWidth(block, width)
		if err != nil {
			t.Fatal(err)
		}
		height := int(math.Round(float64(width) * 160 / 320))
		img := svg.Image(int(width), height, nil)
		x := int(width * 0.5)
		thickness := 0
		for y := 0; y < height; y++ {
			if img.RGBAAt(x, y).A > 128 {
				thickness++
			}
		}
		if thickness < 3 || thickness > 5 {
			t.Fatalf("non-scaling stroke at width %.0f is %dpx thick, want about 4px", width, thickness)
		}
	}
}

func TestInlineSVGMalformedPatternFillKeepsLightBackground(t *testing.T) {
	const patternSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">` +
		`<defs><pattern id="grid" width="10" height="10"><path d="M10 0H0V10" stroke="#e2e8f0" fill="none"/></pattern></defs>` +
		`<rect width="100%" height="100%" fill="#f8fafc"/>` +
		`<rect width="100%" height="100%" fill="url("#grid")"/></svg>`
	e := New(patternSVG + "\n")
	svg, err := e.inlineSVGDisplay(e.Doc.Blocks[0])
	if err != nil {
		t.Fatal(err)
	}
	img := svg.Image(100, 50, nil)
	for _, p := range []image.Point{{X: 25, Y: 25}, {X: 75, Y: 40}} {
		c := img.RGBAAt(p.X, p.Y)
		if c.A < 250 || c.R < 230 || c.G < 230 || c.B < 230 {
			t.Fatalf("pattern-filled background pixel %v = %+v, want opaque light #f8fafc (not black)", p, c)
		}
	}
}

func TestInlineSVGDoesNotOverlapFollowingTextAcrossSizesAndZoom(t *testing.T) {
	src := "前文\n\n" + inlineSVGTestSource + "\n\n后文\n"
	for _, width := range []float32{360, 720, 972, 1400, 1838} {
		for _, zoom := range []float32{0.5, 1, 1.5, 2} {
			e := New(src)
			tt := ui.NewTester(func() {
				c := ui.Current()
				View(e, Options{Width: width, Theme: c.Theme(), Zoom: zoom})
			}, width, 900)
			tt.Frame()
			svgIndex := -1
			for i := range e.rows {
				if e.rows[i].inlineSVG {
					svgIndex = i
					break
				}
			}
			if svgIndex < 0 || svgIndex+1 >= len(e.rows) {
				t.Fatalf("width %.0f zoom %.1f: missing SVG row or following paragraph", width, zoom)
			}
			r := e.rows[svgIndex]
			if bottom := r.inlineSVGRect.Y + r.inlineSVGRect.H; e.rows[svgIndex+1].rect.Y < bottom-0.01 {
				t.Fatalf("width %.0f zoom %.1f: following row Y %.1f overlaps SVG bottom %.1f", width, zoom, e.rows[svgIndex+1].rect.Y, bottom)
			}
			if r.inlineSVGRect.Y+r.inlineSVGRect.H > r.rect.Y+r.rect.H+0.01 {
				t.Fatalf("width %.0f zoom %.1f: SVG rect %+v exceeds row %+v", width, zoom, r.inlineSVGRect, r.rect)
			}
		}
	}
}

func TestInlineSVGFigureMovesWithRow(t *testing.T) {
	e, _ := inlineSVGTestEditor(t, inlineSVGTestSource+"\n\n后文", 1)
	svgIndex := -1
	for i := range e.rows {
		if e.rows[i].inlineSVG {
			svgIndex = i
			break
		}
	}
	if svgIndex < 0 {
		t.Fatal("no inline SVG row")
	}
	r := &e.rows[svgIndex]
	top := r.rect.Y
	svgTop := r.inlineSVGRect.Y
	const dy = float32(37)
	r.moveY(dy)
	if r.rect.Y != top+dy || r.inlineSVGRect.Y != svgTop+dy {
		t.Fatalf("moveY(%v): rect.Y %v -> %v, inlineSVGRect.Y %v -> %v", dy, top, r.rect.Y, svgTop, r.inlineSVGRect.Y)
	}
	if r.inlineSVGRect.Y < r.rect.Y || r.inlineSVGRect.Y+r.inlineSVGRect.H > r.rect.Y+r.rect.H {
		t.Fatalf("inline SVG rect %+v escaped row %+v after moveY", r.inlineSVGRect, r.rect)
	}
}

func TestInlineSVGBlockPointerAndKeyboardInteractions(t *testing.T) {
	src := "前文\n\n" + inlineSVGTestSource + "\n\n后文\n"
	e, tt := inlineSVGTestEditor(t, src, 1)
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("editor surface not found")
	}
	svgIndex := -1
	for i := range e.rows {
		if e.rows[i].inlineSVG {
			svgIndex = i
			break
		}
	}
	if svgIndex < 0 {
		t.Fatal("no inline SVG row was laid out")
	}
	rect := e.rows[svgIndex].inlineSVGRect
	center := ui.Point{X: bounds.X + rect.X + rect.W/2, Y: bounds.Y + rect.Y + rect.H/2}
	tt.MoveTo(center)
	tt.ClickAt(center)
	tt.Frame()
	tt.RightClickAt(center)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.PressButton(center, 0, 2)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	tt.Frame()
}

func TestExportHTMLRendersInlineSVGInsteadOfSource(t *testing.T) {
	doc := ImportMarkdown("# 标题\n\n" + inlineSVGTestSource + "\n\n后文\n")
	out := ExportHTML(doc)
	for _, want := range []string{"<figure class=\"arcmd-inline-svg\">", "<svg", `viewBox="0 0 320 160"`, "调用链"} {
		if !strings.Contains(out, want) {
			t.Errorf("exported HTML missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "&lt;svg") {
		t.Errorf("exported HTML escaped the inline SVG as source:\n%s", out)
	}
}

func TestInlineSVGExportsToVectorPDF(t *testing.T) {
	e, _ := inlineSVGTestEditor(t, inlineSVGTestSource+"\n\n后文", 1)
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "inline-svg")
	vp := w.NewVectorPage(595, 842)
	e.ExportVectorPage(vp, Options{Width: 900, Theme: ui.LightTheme()}, 0, e.contentEnd+20, 0, 1, []float32{0}, 900, 1000, 40)
	if err := w.FinishVectorPage(vp); err != nil {
		t.Fatalf("FinishVectorPage: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("PDF Close: %v", err)
	}
	if buf.Len() == 0 || !strings.Contains(buf.String(), "/Subtype /Image") {
		t.Fatalf("vector PDF did not embed the inline SVG (bytes=%d)", buf.Len())
	}
}
