package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
)

func TestIntegralGlyphsRenderAndExport(t *testing.T) {
	a, tt := newTestApp(t)
	const source = `# Integrals

Inline: $\int_A f\,dx,\quad\iint_D f\,d\sigma,\quad\iiint_V f\,dV,\quad\oint_C f\,ds$.

$$
I+\int_{\overline{BA}}=\iint_D 6\,d\sigma=6S_D.
$$

$$
\int_0^1 f\,dx \qquad \iint_D f\,d\sigma \qquad \iiint_V f\,dV \qquad \oint_C f\,ds
$$
`
	if err := writeNative(root(a), "Integrals.arcmd", source); err != nil {
		t.Fatal(err)
	}
	a.open("Integrals.arcmd")
	t.Run("Snapshot", func(t *testing.T) {
		dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render integral glyphs")
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-integrals.png"), tt)
	})

	a.exportPDF()
	finishTestPDF(t, a, tt)
	doc, err := pdfdoc.Open(filepath.Join(root(a), "Integrals.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	text := doc.PageText(0)
	for _, r := range "∫∬∭∮" {
		if n := strings.Count(text, string(r)); n < 2 {
			t.Errorf("want %c from both inline and display math, got %d occurrences in %q", r, n, text)
		}
	}
}
