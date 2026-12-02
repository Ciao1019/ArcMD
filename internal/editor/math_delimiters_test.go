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
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "Matrix delimiters")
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
	if bytes.Count(drawing, []byte(" c\n")) < 8 || bytes.Count(drawing, []byte("\nh\nf\n")) != 2 {
		t.Fatalf("expected both fences as filled cubic outlines, got:\n%s", drawing)
	}
}
