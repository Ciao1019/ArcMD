package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/vault"
)

const matrixDelimiterRows = `x & y & z \\ -1 & 0 & 1 \\ a & b & c \\ d & e & f \\ g & h & i`

const matrixProductExample = `A^{10}=GB^{9}H=` +
	`\begin{pmatrix}1&1\\0&-1\\-1&0\\-1&-2\end{pmatrix}` +
	`\begin{pmatrix}1&-9\\0&1\end{pmatrix}` +
	`\begin{pmatrix}1&0&-1&1\\0&1&1&-1\end{pmatrix}=` +
	`\begin{pmatrix}1&-8&-9&9\\0&-1&-1&1\\-1&9&10&-10\\-1&7&8&-8\end{pmatrix}.`

func TestMatrixDelimitersSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render matrix delimiters")
	var tall []string
	for _, env := range []string{"pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix"} {
		tall = append(tall, `\begin{`+env+`}`+matrixDelimiterRows+`\end{`+env+`}`)
	}
	md := "# 矩阵括号\n\n" + `行内 $\left(x+1\right)$ 与 $\begin{pmatrix}a&b\\c&d\end{pmatrix}$。` +
		"\n\n$$\n" + matrixProductExample + "\n$$\n\n$$\n" + strings.Join(tall, `\quad `) + "\n$$\n\n$$\n" +
		`\left\langle\frac{a}{b}\right\rangle \quad \left\lfloor\frac{x}{y}\right\rfloor` +
		`\quad f(x)=\begin{cases} -x & x < 0 \\ 0 & x=0 \\ x & x>0 \end{cases}` + "\n$$\n"
	a, tt := newTestApp(t)
	tt.SetSize(1180, 770)
	if err := vault.Write(root(a), "Matrices.md", md); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Matrices.md")
	for range 3 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	savePNG(t, filepath.Join(dir, "math-matrix-delimiters.png"), tt)
	tt.SetScale(2)
	tt.Frame()
	savePNG(t, filepath.Join(dir, "math-matrix-delimiters-2x.png"), tt)
}
