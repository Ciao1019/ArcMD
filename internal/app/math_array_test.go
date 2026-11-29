package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
)

func TestMathArrayAndSymbolsRenderAndExport(t *testing.T) {
	a, tt := newTestApp(t)
	const source = `# Array and symbols

Inline norm: $\|x\|_2=\sqrt{\sum_{i=1}^{n}|x_i|^2}$.

$$
\left|x\right|,\quad \left\|x\right\|
$$

$$
\|x\|_2=\sqrt{\sum_{i=1}^{n}|x_i|^2}
$$

$$
\begin{array}{c|c|c}
a & b & c\\
\hline
1 & 2 & 3\\
4 & 5 & 6
\end{array}
$$

$$
\emptyset \qquad \varnothing
$$
`
	if err := writeNative(root(a), "Array.arcmd", source); err != nil {
		t.Fatal(err)
	}
	a.open("Array.arcmd")
	t.Run("Snapshot", func(t *testing.T) {
		dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render arrays and symbols")
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-array-and-symbols.png"), tt)
	})

	a.exportPDF()
	finishTestPDF(t, a, tt)
	doc, err := pdfdoc.Open(filepath.Join(root(a), "Array.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	text := strings.Join(strings.Fields(doc.PageText(0)), "")
	for _, bar := range []string{"∣", "∥"} {
		if n := strings.Count(text, bar); n != 6 {
			t.Errorf("PDF text %q contains %d %s glyphs, want 6", text, n, bar)
		}
	}
	if strings.ContainsAny(text, "|‖") {
		t.Errorf("PDF contains non-math bars: %q", text)
	}
	for _, want := range []string{"∣x∣", "∥x∥", "abc123456", "∅∅"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text %q does not contain %q", text, want)
		}
	}
}
