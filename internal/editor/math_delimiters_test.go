package editor

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/Ciao1019/ArcMD/internal/tex"
	"github.com/egoist/mygo/ui"
)

func TestMatrixDelimitersExportAsCubicContours(t *testing.T) {
	e := New("")
	box, err := tex.Layout(`\begin{pmatrix}1&2\\3&4\\5&6\\7&8\end{pmatrix}`, 20, e.mathMeasurer())
	if err != nil {
		t.Fatal(err)
	}
	// Draw just the fences so the resulting stream contains no glyph or page decorations.
	box.Ops = []tex.Op{box.Ops[0], box.Ops[len(box.Ops)-1]}
	drawing := mathPDFDrawing(t, e, box)
	if bytes.Count(drawing, []byte(" c\n")) < 8 || bytes.Count(drawing, []byte("\nh\nf\n")) != 2 {
		t.Fatalf("expected both fences as filled cubic outlines, got:\n%s", drawing)
	}
}

func TestPDFMathTextUsesLayoutAdvance(t *testing.T) {
	// In KaTeX Main, AA spans 1.5 em. Model a narrower editor font to exercise
	// the same fallback-width difference as a run of calligraphic capitals.
	m := tex.Measure{Text: func(_ tex.Face, _ string, size float32, _, _ bool) (float32, float32, float32) {
		return 1.2 * size, .8 * size, .2 * size
	}}
	box, err := tex.Layout(`\mathrm{AA}`, 20, m)
	if err != nil {
		t.Fatal(err)
	}
	if drawing := mathPDFDrawing(t, New(""), box); !bytes.Contains(drawing, []byte("80.00 Tz")) {
		t.Fatalf("PDF text should fit the measured 1.2 em advance:\n%s", drawing)
	}
}

func mathPDFDrawing(t *testing.T, e *Editor, box tex.Box) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Formula")
	RegisterMathPDFFonts(w)
	page := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
	e.exportVectorFormula(page, box, 48, 48, 1, 1, 1, 0, 0, ui.LightTheme())
	if err := w.FinishVectorPage(page); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_, stream, ok := bytes.Cut(buf.Bytes(), []byte("\nstream\n"))
	if !ok {
		t.Fatal("missing page content stream")
	}
	r, err := zlib.NewReader(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	drawing, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return drawing
}
