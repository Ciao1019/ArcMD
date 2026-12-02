package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
)

func TestSlantedInequalitiesRenderAndExport(t *testing.T) {
	a, tt := newTestApp(t)
	const source = `# Slanted inequalities

Inline: $a \leqslant b \geqslant c$.

$$
a \leqslant b \geqslant c \qquad a \leq b \geq c \qquad \mathit{a⩽b⩾c}
$$
`
	if err := writeNative(root(a), "Slanted inequalities.arcmd", source); err != nil {
		t.Fatal(err)
	}
	a.open("Slanted inequalities.arcmd")
	t.Run("Snapshot", func(t *testing.T) {
		dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render slanted inequalities")
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-slanted-inequalities.png"), tt)
	})

	a.exportPDF()
	finishTestPDF(t, a, tt)
	doc, err := pdfdoc.Open(filepath.Join(root(a), "Slanted inequalities.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	text := doc.PageText(0)
	for _, r := range "⩽⩾" {
		if n := strings.Count(text, string(r)); n != 3 {
			t.Errorf("want %c from inline, display and italic math, got %d occurrences in %q", r, n, text)
		}
	}
}
