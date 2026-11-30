package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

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
\left[
\begin{array}{|*{2}{r:c@{}}l|ccc|}
\hline
a_1 & a_2 & a_3 & a_4 & a_5 & a_6 & a_7 & a_8\\
b_1 & b_2 & b_3 & b_4 & b_5 & b_6 & b_7 & b_8\\
\hdashline
c_1 & c_2 & c_3 & c_4 & \frac{m}{n} & c_6 & c_7 & c_8\\
d_1 & d_2 & d_3 & d_4 & d_5 & d_6 & d_7 & d_8 & d_9\\
\hline
\end{array}
\right]
$$

Fallback: $\begin{array}{p{2em}} q & r \end{array}$.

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

		tt.SetSize(365, 760)
		tt.SetScale(2)
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-array-narrow-2x.png"), tt)
		tt.SetScale(1)
		tt.SetSize(1200, 760)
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
	for _, want := range []string{"∣x∣", "∥x∥", "abc123456", "a1a2a3a4a5a6a7a8", "c4mn", "d7d8d9", "qr", "∅∅"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text %q does not contain %q", text, want)
		}
	}
}
