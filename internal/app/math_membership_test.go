package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
)

func TestMembershipMathRenderAndExport(t *testing.T) {
	a, tt := newTestApp(t)
	const source = `# Set membership

Inline: $x \in A$ and $y \notin A$.

$$
x \in A \qquad y \notin A \qquad z \not\in A \qquad w ∉ A
$$

$$
\boldsymbol{x \in A \qquad y \notin A}
$$
`
	if err := writeNative(root(a), "Membership.arcmd", source); err != nil {
		t.Fatal(err)
	}
	a.open("Membership.arcmd")
	t.Run("Snapshot", func(t *testing.T) {
		dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render membership symbols")
		tt.Frame()
		savePNG(t, filepath.Join(dir, "math-membership.png"), tt)
	})

	a.exportPDF()
	finishTestPDF(t, a, tt)
	doc, err := pdfdoc.Open(filepath.Join(root(a), "Membership.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	got := strings.TrimSuffix(strings.Join(strings.Fields(doc.PageText(0)), ""), "1/1")
	if strings.Count(got, "∈") != 3 || strings.Count(got, "∉") != 5 || strings.Contains(got, "/") {
		t.Fatalf("expected positive and negative membership to remain distinct in PDF text, got %q", got)
	}
}
