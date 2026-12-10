package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
)

func TestMathOrderRenderAndExport(t *testing.T) {
	a, tt := newTestApp(t)
	const source = `# Matrix order

Inline $\mathcal I \preceq A_{\rm ref} \succeq I$.

$$
\mathcal{I} \preceq A_{\rm ref} \succeq I
$$
`
	if err := writeNative(root(a), "Order.arcmd", source); err != nil {
		t.Fatal(err)
	}
	a.open("Order.arcmd")
	t.Run("Snapshot", func(t *testing.T) {
		dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render matrix order notation")
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-order.png"), tt)
	})

	a.exportPDF()
	finishTestPDF(t, a, tt)
	doc, err := pdfdoc.Open(filepath.Join(root(a), "Order.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	text := strings.Join(strings.Fields(doc.PageText(0)), "")
	for _, want := range []string{"ℐ", "⪯", "ref", "⪰"} {
		if n := strings.Count(text, want); n != 2 {
			t.Errorf("want %q in inline and display math, got %d occurrences in %q", want, n, text)
		}
	}
	if strings.Contains(text, `\`) {
		t.Errorf("PDF contains an unrendered command: %q", text)
	}
}
