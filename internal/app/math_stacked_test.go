package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

const stackedMathSource = `r(x)=\prod_{\substack{p\le A\\ p\text{ 为素数}\\p\mid x}}p,`

const stackedMathMarkdown = `# 公式标注

行内：$` + stackedMathSource + `$ 与 $a\overset{!}{=}b$，以及 $a\equiv b\mod -1$。

$$
` + stackedMathSource + `
$$

$$
\underbrace{a+b+c}_{\text{三项}}\quad \overbrace{x+y}^{n}\quad \underbracket{x+y}_{k}\quad \overbracket{x+y}^{m}
$$

$$
a\overset{!}{=}b\quad a\underset{i}{\to}b\quad a\stackrel{\text{def}}{=}b\quad \overset{=}{x}\quad \overline{\text{ }}
$$

$$
\overleftarrow{AB}\quad \overleftrightarrow{AB}\quad \underleftarrow{AB}\quad \underrightarrow{AB}\quad \underleftrightarrow{AB}
$$

$$
a\equiv b\pmod{5}\quad a\equiv b\mod{6}\quad a\equiv b\pod{7}\quad a\bmod 8
\\
a\equiv b\mod p^2\quad (\mod)
$$
`

func openStackedMath(t *testing.T, a *App) {
	t.Helper()
	if err := vault.Write(root(a), "Stacked.md", stackedMathMarkdown); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Stacked.md")
}

func TestStackedMathSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render stacked formulas")
	a, tt := newTestApp(t)
	tt.SetSize(1150, 780)
	openStackedMath(t, a)
	for range 3 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	savePNG(t, filepath.Join(dir, "math-stacked.png"), tt)
}

func TestStackedMathVectorPDF(t *testing.T) {
	a, tt := newTestApp(t)
	openStackedMath(t, a)
	a.exportPDF()
	finishTestPDF(t, a, tt)
	data, err := os.ReadFile(filepath.Join(root(a), "Stacked.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("/ToUnicode")) || bytes.Contains(data, []byte("/Subtype /Image")) {
		t.Fatal("expected searchable, vector-only formula output")
	}
	pdf, err := pdfdoc.OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer pdf.Close()
	text := strings.Join(strings.Fields(pdf.PlainText(pdf.PageCount())), "")
	for _, want := range []string{"∏", "≤", "为素数", "∣", "三项", "def", "!", "(mod5)", "mod6", "(7)", "amod8", "mod−1", "modp2", "(mod)"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text %q does not contain %q", text, want)
		}
	}
	for _, unsupported := range []string{`\substack`, `\underbrace`, `\overset`, `\underleftarrow`, `\pmod`, `\mod`, `\pod`, `\bmod`} {
		if strings.Contains(text, unsupported) {
			t.Errorf("PDF contains an unrendered TeX command %q", unsupported)
		}
	}
}
